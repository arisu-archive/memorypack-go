package memorypack

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"unicode/utf8"
)

//nolint:gochecknoglobals // Type metadata is shared process-wide and immutable once published under the mutex.
var formatterCache = struct {
	mu   sync.RWMutex
	data map[reflect.Type]formatterData
}{data: make(map[reflect.Type]formatterData)}

type formatterData struct {
	fields            []fieldInfo
	generated         *generatedCodec
	versionTolerant   bool
	unmanaged         bool
	customMarshaler   bool
	customUnmarshaler bool
	memberCount       int
	unmanagedSize     int
	unmanagedAlign    int
	unmanagedTailPad  int
	err               error
}

type fieldInfo struct {
	index         []int
	name          string
	typ           reflect.Type
	order         int
	physicalOrder int
	padBefore     int
}

type fieldCollector struct {
	rootType        reflect.Type
	versionTolerant bool
	unmanaged       bool
	nextSlot        int
	fields          []fieldInfo
	err             error
}

func writeStructValue(w *Writer, v reflect.Value) error {
	fd := getFormatterData(v.Type())
	if fd.unmanaged && (fd.customMarshaler || fd.customUnmarshaler) {
		return fd.err
	}
	if fd.customMarshaler {
		if marshaler, ok := marshalerFor(v); ok {
			if err := marshaler.MarshalMemoryPack(w); err != nil {
				return fmt.Errorf("custom serialize %s: %w", v.Type(), err)
			}
			return nil
		}
	}
	return serializeStructWithData(w, v, fd)
}

func serializeStructWithData(w *Writer, v reflect.Value, fd formatterData) error {
	if fd.err != nil {
		return fd.err
	}
	if fd.unmanaged {
		writeUnmanaged(w, v, fd)
		return nil
	}
	if fd.versionTolerant {
		return writeVersionTolerant(w, v, fd)
	}
	if err := w.WriteObjectHeader(len(fd.fields)); err != nil {
		return err
	}
	if fd.generated != nil {
		if len(fd.fields) > 0 {
			if err := w.CheckDepth(); err != nil {
				return err
			}
			w.EndCheckDepth()
		}
		return fd.generated.write(w, v)
	}
	for _, field := range fd.fields {
		if err := writeValue(w, v.FieldByIndex(field.index)); err != nil {
			return fmt.Errorf("%s.%s: %w", v.Type(), field.name, err)
		}
	}
	return nil
}

func readStructValue(r *Reader, v reflect.Value) error {
	fd := getFormatterData(v.Type())
	if fd.unmanaged && (fd.customMarshaler || fd.customUnmarshaler) {
		return fd.err
	}
	if fd.customUnmarshaler {
		if unmarshaler, ok := unmarshalerFor(v); ok {
			if err := unmarshaler.UnmarshalMemoryPack(r); err != nil {
				return fmt.Errorf("custom deserialize %s: %w", v.Type(), err)
			}
			return nil
		}
	}
	return deserializeStructWithData(r, v, fd)
}

func deserializeStructWithData(r *Reader, v reflect.Value, fd formatterData) error {
	if fd.err != nil {
		return fd.err
	}
	if fd.unmanaged {
		return readUnmanaged(r, v, fd)
	}
	count, isNull, err := r.ReadObjectHeader()
	if err != nil {
		return err
	}
	if isNull {
		v.SetZero()
		return nil
	}
	if fd.versionTolerant {
		return readVersionTolerant(r, v, fd, count)
	}
	if count > len(fd.fields) {
		return fmt.Errorf("field count %d exceeds %s schema with %d fields", count, v.Type(), len(fd.fields))
	}
	if fd.generated != nil {
		if count > 0 && r.depth >= MaxDepth {
			return fmt.Errorf("deserialization depth exceeded %d", MaxDepth)
		}
		return fd.generated.read(r, v, count)
	}
	for i, field := range fd.fields {
		value := v.FieldByIndex(field.index)
		if i >= count {
			continue
		}
		if err = readValue(r, value); err != nil {
			return fmt.Errorf("%s.%s: %w", v.Type(), field.name, err)
		}
	}
	return nil
}

func getFormatterData(t reflect.Type) formatterData {
	formatterCache.mu.RLock()
	cached, found := formatterCache.data[t]
	formatterCache.mu.RUnlock()
	if found {
		return cached
	}
	fd := createFormatterData(t)
	formatterCache.mu.Lock()
	defer formatterCache.mu.Unlock()
	if existing, loaded := formatterCache.data[t]; loaded {
		return existing
	}
	formatterCache.data[t] = fd
	return fd
}

func createFormatterData(t reflect.Type) formatterData {
	ptr := reflect.PointerTo(t)
	fd := formatterData{
		versionTolerant:   ptr.Implements(reflect.TypeFor[VersionTolerant]()),
		unmanaged:         ptr.Implements(reflect.TypeFor[Unmanaged]()),
		customMarshaler:   ptr.Implements(reflect.TypeFor[Marshaler]()),
		customUnmarshaler: ptr.Implements(reflect.TypeFor[Unmarshaler]()),
	}
	if fd.unmanaged && fd.versionTolerant {
		fd.err = fmt.Errorf("%s cannot implement both Unmanaged and VersionTolerant", t)
		return fd
	}
	if fd.unmanaged && (fd.customMarshaler || fd.customUnmarshaler) {
		fd.err = fmt.Errorf("unmanaged struct %s cannot implement Marshaler or Unmarshaler", t)
		return fd
	}
	if fd.customMarshaler && fd.customUnmarshaler {
		return fd
	}
	collector := fieldCollector{
		rootType:        t,
		versionTolerant: fd.versionTolerant,
		unmanaged:       fd.unmanaged,
	}
	collector.collect(t, nil, "")
	if collector.err != nil {
		fd.err = collector.err
		return fd
	}
	fd.fields = collector.fields
	slices.SortFunc(fd.fields, func(a, b fieldInfo) int { return cmp.Compare(a.order, b.order) })
	for i, field := range fd.fields {
		if i > 0 && fd.fields[i-1].order == field.order {
			fd.err = fmt.Errorf("duplicate memorypack order %d on %s", field.order, t)
			return fd
		}
	}
	if fd.unmanaged {
		finalizeUnmanagedLayout(t, &fd)
		return fd
	}
	fd.memberCount = len(fd.fields)
	if fd.versionTolerant && len(fd.fields) > 0 {
		last := fd.fields[len(fd.fields)-1].order
		if last >= int(WideTag)-1 {
			fd.err = fmt.Errorf("version-tolerant order %d exceeds 248", last)
			return fd
		}
		fd.memberCount = last + 1
	}
	if fd.memberCount >= int(WideTag) {
		fd.err = fmt.Errorf("too many fields in %s: %d (max 249)", t, fd.memberCount)
	}
	return fd
}

func (c *fieldCollector) collect(t reflect.Type, indexPrefix []int, namePrefix string) {
	// Pass 1: recursively flatten anonymous base structs in base-first order.
	for i := range t.NumField() {
		if c.err != nil {
			return
		}
		field := t.Field(i)
		if !c.shouldFlatten(field) {
			continue
		}
		c.collect(field.Type, appendIndex(indexPrefix, i), joinFieldName(namePrefix, field.Name))
	}
	// Pass 2: visit non-flattened fields in declaration order.
	for i := range t.NumField() {
		if c.err != nil {
			return
		}
		field := t.Field(i)
		if c.shouldFlatten(field) {
			continue
		}
		c.visitOwnField(field, appendIndex(indexPrefix, i), joinFieldName(namePrefix, field.Name))
	}
}

func (c *fieldCollector) shouldFlatten(field reflect.StructField) bool {
	if !field.Anonymous || field.Tag.Get("memorypack") != "" {
		return false
	}
	if field.Type.Kind() != reflect.Struct {
		return false
	}
	if implementsCustomFormatter(field.Type) {
		return false
	}
	if c.unmanaged {
		return isUnmanagedStruct(field.Type)
	}
	return !isUnmanagedStruct(field.Type)
}

func (c *fieldCollector) visitOwnField(field reflect.StructField, index []int, fullName string) {
	slot := c.nextSlot
	c.nextSlot++
	tag := field.Tag.Get("memorypack")
	if tag == "-" {
		return
	}
	if c.unmanaged && field.Anonymous {
		if c.checkUnmanagedAnonymous(field, fullName) {
			return
		}
	}
	if field.PkgPath != "" {
		return
	}
	c.appendLeafField(field, index, fullName, slot)
}

func (c *fieldCollector) checkUnmanagedAnonymous(field reflect.StructField, fullName string) bool {
	if field.Type.Kind() == reflect.Pointer && field.Type.Elem().Kind() == reflect.Struct {
		if field.PkgPath == "" || hasExportedStructFields(field.Type.Elem()) {
			c.err = fmt.Errorf("unmanaged struct %s.%s: pointer type %s is not supported", c.rootType, fullName, field.Type)
		}
		return true
	}
	if field.Type.Kind() == reflect.Struct && !isUnmanagedStruct(field.Type) {
		if field.PkgPath == "" || hasExportedStructFields(field.Type) {
			c.err = fmt.Errorf("unmanaged struct %s.%s: struct type %s does not implement Unmanaged", c.rootType, fullName, field.Type)
		}
		return true
	}
	return false
}

func (c *fieldCollector) appendLeafField(field reflect.StructField, index []int, fullName string, slot int) {
	tag := field.Tag.Get("memorypack")
	physicalOrder := len(c.fields)
	order := slot
	if tag != "" {
		parsed, err := strconv.Atoi(tag)
		if err != nil || parsed < 0 {
			c.err = fmt.Errorf("invalid memorypack order %q on %s.%s", tag, c.rootType, fullName)
			return
		}
		order = parsed
	} else if c.versionTolerant {
		c.err = fmt.Errorf("version-tolerant field %s.%s requires an explicit memorypack order", c.rootType, fullName)
		return
	}
	c.fields = append(c.fields, fieldInfo{
		index:         index,
		name:          fullName,
		typ:           field.Type,
		order:         order,
		physicalOrder: physicalOrder,
	})
}

func appendIndex(prefix []int, i int) []int {
	index := make([]int, len(prefix)+1)
	copy(index, prefix)
	index[len(prefix)] = i
	return index
}

func joinFieldName(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func writeValue(w *Writer, v reflect.Value) error {
	if err := w.CheckDepth(); err != nil {
		return err
	}
	defer w.EndCheckDepth()
	if !v.IsValid() {
		w.WriteByte(NullObject)
		return nil
	}
	if v.Kind() == reflect.Interface {
		return writeUnion(w, v)
	}
	if v.Kind() == reflect.Struct {
		return writeStructValue(w, v)
	}
	if err := checkUnmanagedCustomFormatter(v.Type()); err != nil {
		return err
	}
	if marshaler, ok := marshalerFor(v); ok {
		if v.Kind() == reflect.Pointer && v.IsNil() {
			return fmt.Errorf("nil custom value %s requires an explicit nullable representation", v.Type())
		}
		if err := marshaler.MarshalMemoryPack(w); err != nil {
			return fmt.Errorf("custom serialize %s: %w", v.Type(), err)
		}
		return nil
	}
	if scalarSize(v.Kind()) != 0 {
		writeScalar(w, v)
		return nil
	}
	switch v.Kind() {
	case reflect.String:
		if !utf8.ValidString(v.String()) || v.Len() > math.MaxInt32 {
			return errors.New("invalid or oversized UTF-8 string")
		}
		w.WriteString(v.String())
		return nil
	case reflect.Pointer:
		return writePointer(w, v)
	case reflect.Slice, reflect.Array, reflect.Map:
		return writeCollection(w, v)
	default:
		return fmt.Errorf("unsupported type: %s", v.Type())
	}
}

func writePointer(w *Writer, v reflect.Value) error {
	element := v.Type().Elem()
	if scalarSize(element.Kind()) != 0 {
		value := reflect.Zero(element)
		if !v.IsNil() {
			value = v.Elem()
		}
		writeNullable(w, value, !v.IsNil())
		return nil
	}
	if isUnmanagedStruct(element) {
		return writeNullableUnmanaged(w, v)
	}
	if v.IsNil() {
		switch element.Kind() {
		case reflect.String, reflect.Slice, reflect.Map:
			w.WriteNullCollectionHeader()
		default:
			w.WriteByte(NullObject)
		}
		return nil
	}
	return writeValue(w, v.Elem())
}

func writeCollection(w *Writer, v reflect.Value) error {
	if isNilValue(v) {
		w.WriteNullCollectionHeader()
		return nil
	}
	if v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[byte]() {
		if v.Len() > math.MaxInt32 {
			return errors.New("byte array exceeds int32 length")
		}
		w.WriteBytes(v.Bytes())
		return nil
	}
	if v.Len() > math.MaxInt32 {
		return fmt.Errorf("collection length %d exceeds int32", v.Len())
	}
	w.WriteCollectionHeader(v.Len())
	if v.Kind() == reflect.Map {
		iter := v.MapRange()
		for iter.Next() {
			if err := writeValue(w, iter.Key()); err != nil {
				return err
			}
			if err := writeValue(w, iter.Value()); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range v.Len() {
		if err := writeValue(w, v.Index(i)); err != nil {
			return fmt.Errorf("element %d: %w", i, err)
		}
	}
	return nil
}

func readValue(r *Reader, v reflect.Value) error {
	if r.depth >= MaxDepth {
		return fmt.Errorf("deserialization depth exceeded %d", MaxDepth)
	}
	r.depth++
	defer func() { r.depth-- }()
	if v.Kind() == reflect.Interface {
		return readUnion(r, v)
	}
	if v.Kind() == reflect.Struct {
		return readStructValue(r, v)
	}
	if err := checkUnmanagedCustomFormatter(v.Type()); err != nil {
		return err
	}
	if unmarshaler, ok := unmarshalerFor(v); ok {
		if err := unmarshaler.UnmarshalMemoryPack(r); err != nil {
			return fmt.Errorf("custom deserialize %s: %w", v.Type(), err)
		}
		return nil
	}
	if scalarSize(v.Kind()) != 0 {
		return readScalar(r, v)
	}
	switch v.Kind() {
	case reflect.String:
		value, err := r.ReadString()
		if err == nil {
			v.SetString(value)
		}
		return err
	case reflect.Pointer:
		return readPointer(r, v)
	case reflect.Slice, reflect.Array, reflect.Map:
		return readCollection(r, v)
	default:
		return fmt.Errorf("unsupported type: %s", v.Type())
	}
}

func readPointer(r *Reader, v reflect.Value) error {
	if v.Type().Implements(reflect.TypeFor[Unmarshaler]()) {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		return readValue(r, v.Elem())
	}
	element := v.Type().Elem()
	if scalarSize(element.Kind()) != 0 {
		value := reflect.New(element)
		present, err := readNullable(r, value.Elem())
		if err != nil {
			return err
		}
		if present {
			v.Set(value)
		} else {
			v.SetZero()
		}
		return nil
	}
	if isUnmanagedStruct(element) {
		return readNullableUnmanaged(r, v)
	}
	var width int
	switch element.Kind() {
	case reflect.String, reflect.Slice, reflect.Map:
		width = int32Size
	default:
		width = 1
	}
	marker, err := r.Peek(width)
	if err != nil {
		return err
	}
	isNull := true
	for _, b := range marker {
		isNull = isNull && b == NullObject
	}
	if isNull {
		r.pos += width
		v.SetZero()
		return nil
	}
	if v.IsNil() {
		v.Set(reflect.New(element))
	}
	return readValue(r, v.Elem())
}

func readCollection(r *Reader, v reflect.Value) error {
	if v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[byte]() {
		data, err := r.ReadBytes()
		if err == nil {
			v.SetBytes(data)
		}
		return err
	}
	length, isNull, err := r.ReadCollectionHeader()
	if err != nil {
		return err
	}
	if isNull {
		v.SetZero()
		return nil
	}
	if v.Kind() == reflect.Map {
		return readMap(r, v, length)
	}
	if v.Kind() == reflect.Array {
		if length != v.Len() {
			return fmt.Errorf("array length %d does not match %s", length, v.Type())
		}
		for i := range length {
			if err = readValue(r, v.Index(i)); err != nil {
				return err
			}
		}
		return nil
	}
	// Grow only after a value has been decoded; an untrusted count must not
	// allocate the complete destination before its payload has been checked.
	result := reflect.MakeSlice(v.Type(), 0, 0)
	for i := range length {
		element := reflect.New(v.Type().Elem()).Elem()
		if err = readValue(r, element); err != nil {
			return fmt.Errorf("element %d: %w", i, err)
		}
		result = reflect.Append(result, element)
	}
	v.Set(result)
	return nil
}

func readMap(r *Reader, v reflect.Value, length int) error {
	result := reflect.MakeMap(v.Type())
	for range length {
		key := reflect.New(v.Type().Key()).Elem()
		value := reflect.New(v.Type().Elem()).Elem()
		if err := readValue(r, key); err != nil {
			return err
		}
		if !key.Comparable() {
			return errors.New("decoded map key is not comparable")
		}
		if result.MapIndex(key).IsValid() {
			return errors.New("duplicate map key")
		}
		if err := readValue(r, value); err != nil {
			return err
		}
		result.SetMapIndex(key, value)
	}
	v.Set(result)
	return nil
}

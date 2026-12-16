package memorypack

import (
	"fmt"
	"math"
	"reflect"
)

// Unmanaged opts a struct into C# MemoryPack unmanaged struct encoding.
// Implement the marker on the struct or its pointer. Unmanaged structs are
// encoded without a member-count object header, using C# sequential natural
// alignment and zero-byte padding. Only scalar fields, fixed-size arrays of
// unmanaged types, and nested Unmanaged structs are permitted. An empty
// Unmanaged struct occupies one zero byte, matching C# Unsafe.SizeOf.
type Unmanaged interface {
	MemoryPackUnmanaged()
}

type unmanagedLayout struct {
	size  int
	align int
}

func isUnmanagedStruct(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && reflect.PointerTo(t).Implements(reflect.TypeFor[Unmanaged]())
}

func implementsCustomFormatter(t reflect.Type) bool {
	ptr := reflect.PointerTo(t)
	return ptr.Implements(reflect.TypeFor[Marshaler]()) || ptr.Implements(reflect.TypeFor[Unmarshaler]())
}

func checkUnmanagedCustomFormatter(t reflect.Type) error {
	base := t
	if base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	if isUnmanagedStruct(base) && implementsCustomFormatter(base) {
		return fmt.Errorf("unmanaged struct %s cannot implement Marshaler or Unmarshaler", base)
	}
	return nil
}

func hasExportedStructFields(t reflect.Type) bool {
	for i := range t.NumField() {
		field := t.Field(i)
		if field.Tag.Get("memorypack") == "-" {
			continue
		}
		if field.Anonymous {
			if field.Type.Kind() == reflect.Pointer && field.Type.Elem().Kind() == reflect.Struct {
				return true
			}
			if field.Type.Kind() == reflect.Struct && hasExportedStructFields(field.Type) {
				return true
			}
		}
		if field.PkgPath == "" {
			return true
		}
	}
	return false
}

func finalizeUnmanagedLayout(t reflect.Type, fd *formatterData) {
	for i, field := range fd.fields {
		if field.physicalOrder != i {
			fd.err = fmt.Errorf("unmanaged struct %s cannot reorder field %s with explicit memorypack order", t, field.name)
			return
		}
	}
	if len(fd.fields) == 0 {
		fd.unmanagedSize = 1
		fd.unmanagedAlign = 1
		return
	}
	offset := 0
	maxAlign := 1
	for i := range fd.fields {
		field := &fd.fields[i]
		layout, err := unmanagedTypeLayout(field.typ)
		if err != nil {
			fd.err = fmt.Errorf("unmanaged struct %s.%s: %w", t, field.name, err)
			return
		}
		pad := paddingBytes(offset, layout.align)
		if offset > math.MaxInt-pad || offset+pad > math.MaxInt-layout.size {
			fd.err = fmt.Errorf("unmanaged struct %s exceeds maximum size", t)
			return
		}
		field.padBefore = pad
		offset += pad + layout.size
		if layout.align > maxAlign {
			maxAlign = layout.align
		}
	}
	tailPad := paddingBytes(offset, maxAlign)
	if offset > math.MaxInt-tailPad {
		fd.err = fmt.Errorf("unmanaged struct %s exceeds maximum size", t)
		return
	}
	fd.unmanagedAlign = maxAlign
	fd.unmanagedTailPad = tailPad
	fd.unmanagedSize = offset + tailPad
}

func unmanagedTypeLayout(t reflect.Type) (unmanagedLayout, error) {
	if implementsCustomFormatter(t) {
		return unmanagedLayout{}, fmt.Errorf("custom formatter type %s is not allowed", t)
	}
	if size := scalarSize(t.Kind()); size != 0 {
		return unmanagedLayout{size: size, align: size}, nil
	}
	if t.Kind() == reflect.Array {
		return unmanagedArrayLayout(t)
	}
	if t.Kind() == reflect.Struct {
		if !isUnmanagedStruct(t) {
			return unmanagedLayout{}, fmt.Errorf("struct type %s does not implement Unmanaged", t)
		}
		nested := getFormatterData(t)
		if nested.err != nil {
			return unmanagedLayout{}, nested.err
		}
		return unmanagedLayout{size: nested.unmanagedSize, align: nested.unmanagedAlign}, nil
	}
	return unmanagedLayout{}, fmt.Errorf("unsupported unmanaged field type %s", t)
}

func unmanagedArrayLayout(t reflect.Type) (unmanagedLayout, error) {
	if t.Len() == 0 {
		return unmanagedLayout{}, fmt.Errorf("zero-length array %s is not supported", t)
	}
	elem, err := unmanagedTypeLayout(t.Elem())
	if err != nil {
		return unmanagedLayout{}, err
	}
	if t.Len() > math.MaxInt/elem.size {
		return unmanagedLayout{}, fmt.Errorf("array %s exceeds maximum size", t)
	}
	return unmanagedLayout{size: t.Len() * elem.size, align: elem.align}, nil
}

func paddingBytes(offset, align int) int {
	rem := offset % align
	if rem == 0 {
		return 0
	}
	return align - rem
}

func writeZeroBytes(w *Writer, count int) {
	var zeros [64]byte
	for count > 0 {
		n := min(count, len(zeros))
		w.WriteRaw(zeros[:n])
		count -= n
	}
}

func writeUnmanaged(w *Writer, v reflect.Value, fd formatterData) {
	if len(fd.fields) == 0 {
		w.WriteByte(0)
		return
	}
	for _, field := range fd.fields {
		if field.padBefore > 0 {
			writeZeroBytes(w, field.padBefore)
		}
		writeUnmanagedValue(w, v.FieldByIndex(field.index))
	}
	if fd.unmanagedTailPad > 0 {
		writeZeroBytes(w, fd.unmanagedTailPad)
	}
}

func writeUnmanagedValue(w *Writer, v reflect.Value) {
	if scalarSize(v.Kind()) != 0 {
		writeScalar(w, v)
		return
	}
	switch v.Kind() {
	case reflect.Array:
		for i := range v.Len() {
			writeUnmanagedValue(w, v.Index(i))
		}
	case reflect.Struct:
		writeUnmanaged(w, v, getFormatterData(v.Type()))
	default:
		panic("writeUnmanagedValue called with a non-unmanaged value")
	}
}

func readUnmanaged(r *Reader, v reflect.Value, fd formatterData) error {
	if r.Remaining() < fd.unmanagedSize {
		return fmt.Errorf("truncated unmanaged struct %s: need %d bytes, have %d", v.Type(), fd.unmanagedSize, r.Remaining())
	}
	if len(fd.fields) == 0 {
		_, err := r.ReadRaw(1)
		return err
	}
	for _, field := range fd.fields {
		if field.padBefore > 0 {
			if _, err := r.ReadRaw(field.padBefore); err != nil {
				return err
			}
		}
		if err := readUnmanagedValue(r, v.FieldByIndex(field.index)); err != nil {
			return fmt.Errorf("%s.%s: %w", v.Type(), field.name, err)
		}
	}
	if fd.unmanagedTailPad > 0 {
		if _, err := r.ReadRaw(fd.unmanagedTailPad); err != nil {
			return err
		}
	}
	return nil
}

func readUnmanagedValue(r *Reader, v reflect.Value) error {
	if scalarSize(v.Kind()) != 0 {
		return readScalar(r, v)
	}
	switch v.Kind() {
	case reflect.Array:
		for i := range v.Len() {
			if err := readUnmanagedValue(r, v.Index(i)); err != nil {
				return fmt.Errorf("element %d: %w", i, err)
			}
		}
		return nil
	case reflect.Struct:
		return readUnmanaged(r, v, getFormatterData(v.Type()))
	default:
		return fmt.Errorf("unsupported unmanaged type: %s", v.Type())
	}
}

func writeNullableUnmanaged(w *Writer, v reflect.Value) error {
	fd := getFormatterData(v.Type().Elem())
	if fd.err != nil {
		return fd.err
	}
	present := !v.IsNil()
	w.WriteBool(present)
	if fd.unmanagedAlign > 1 {
		writeZeroBytes(w, fd.unmanagedAlign-1)
	}
	if !present {
		writeZeroBytes(w, fd.unmanagedSize)
		return nil
	}
	writeUnmanaged(w, v.Elem(), fd)
	return nil
}

func readNullableUnmanaged(r *Reader, v reflect.Value) error {
	element := v.Type().Elem()
	fd := getFormatterData(element)
	if fd.err != nil {
		return fd.err
	}
	if r.Remaining() < fd.unmanagedAlign || r.Remaining()-fd.unmanagedAlign < fd.unmanagedSize {
		return fmt.Errorf(
			"truncated nullable unmanaged %s: need %d bytes, have %d",
			element,
			fd.unmanagedAlign+fd.unmanagedSize,
			r.Remaining(),
		)
	}
	header, err := r.ReadRaw(fd.unmanagedAlign)
	if err != nil {
		return err
	}
	if header[0] > 1 {
		return fmt.Errorf("invalid nullable flag: %d", header[0])
	}
	if header[0] == 0 {
		if _, err = r.ReadRaw(fd.unmanagedSize); err != nil {
			return err
		}
		v.SetZero()
		return nil
	}
	target := reflect.New(element)
	if err = readUnmanaged(r, target.Elem(), fd); err != nil {
		return err
	}
	v.Set(target)
	return nil
}

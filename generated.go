package memorypack

import (
	"fmt"
	"reflect"
)

type generatedCodec struct {
	write func(*Writer, reflect.Value) error
	read  func(*Reader, reflect.Value, int) error
}

// RegisterGenerated registers generated field encoders and decoders for
// ordinary struct type T. paths must match the flattened, order-sorted
// dot-separated field paths of T's MemoryPack schema. write encodes only T's
// fields; read decodes at most count fields (0 <= count <= len(paths)) and must
// leave remaining fields untouched. The root package handles object headers,
// null objects, field-count bounds, and depth limits.
//
// RegisterGenerated returns an error if T is not an ordinary struct (including
// non-structs, Unmanaged, VersionTolerant, or types implementing Marshaler or
// Unmarshaler directly, one-way, or via embedding), if T has an invalid schema,
// if write or read is nil, if paths does not match T's schema, or if T already
// has a generated codec registered. It is safe to call concurrently, updates
// any cached reflection metadata for T, and does not retain paths.
func RegisterGenerated[T any](
	paths []string,
	write func(*Writer, *T) error,
	read func(*Reader, *T, int) error,
) error {
	target := reflect.TypeFor[T]()
	if target.Kind() != reflect.Struct {
		return fmt.Errorf("generated codec target must be a struct: %s", target)
	}
	if write == nil || read == nil {
		return fmt.Errorf("generated codec for %s requires non-nil write and read functions", target)
	}
	fd := createFormatterData(target)
	if err := validateGeneratedTarget(target, fd, paths); err != nil {
		return err
	}
	codec := newGeneratedCodec(write, read)

	formatterCache.mu.Lock()
	defer formatterCache.mu.Unlock()
	if existing, loaded := formatterCache.data[target]; loaded {
		if existing.generated != nil {
			return fmt.Errorf("generated codec already registered for %s", target)
		}
		existing.generated = codec
		formatterCache.data[target] = existing
		return nil
	}
	fd.generated = codec
	formatterCache.data[target] = fd
	return nil
}

func validateGeneratedTarget(target reflect.Type, fd formatterData, paths []string) error {
	if fd.unmanaged {
		return fmt.Errorf("generated codec cannot register unmanaged struct %s", target)
	}
	if fd.versionTolerant {
		return fmt.Errorf("generated codec cannot register version-tolerant struct %s", target)
	}
	if fd.customMarshaler || fd.customUnmarshaler {
		return fmt.Errorf("generated codec cannot register custom formatter struct %s", target)
	}
	if fd.err != nil {
		return fd.err
	}
	if len(paths) != len(fd.fields) {
		return fmt.Errorf(
			"generated codec for %s field paths mismatch: got %v, want %v",
			target,
			paths,
			fieldNames(fd.fields),
		)
	}
	for i, field := range fd.fields {
		if paths[i] != field.name {
			return fmt.Errorf(
				"generated codec for %s field path %d mismatch: got %q, want %q",
				target,
				i,
				paths[i],
				field.name,
			)
		}
	}
	return nil
}

func fieldNames(fields []fieldInfo) []string {
	names := make([]string, len(fields))
	for i, field := range fields {
		names[i] = field.name
	}
	return names
}

func newGeneratedCodec[T any](
	write func(*Writer, *T) error,
	read func(*Reader, *T, int) error,
) *generatedCodec {
	return &generatedCodec{
		write: newGeneratedWriter(write),
		read:  newGeneratedReader(read),
	}
}

func newGeneratedWriter[T any](write func(*Writer, *T) error) func(*Writer, reflect.Value) error {
	return func(w *Writer, v reflect.Value) error {
		ptr, err := generatedWriteTarget[T](v)
		if err != nil {
			return err
		}
		if err = write(w, ptr); err != nil {
			return fmt.Errorf("generated serialize %s: %w", v.Type(), err)
		}
		return nil
	}
}

func generatedWriteTarget[T any](v reflect.Value) (*T, error) {
	if v.CanAddr() && v.Addr().CanInterface() {
		ptr, ok := v.Addr().Interface().(*T)
		if !ok {
			return nil, fmt.Errorf("generated writer type mismatch for %s", v.Type())
		}
		return ptr, nil
	}
	if v.CanInterface() {
		value, ok := v.Interface().(T)
		if !ok {
			return nil, fmt.Errorf("generated writer type mismatch for %s", v.Type())
		}
		return &value, nil
	}
	copyValue := reflect.New(v.Type())
	copyValue.Elem().Set(v)
	ptr, ok := copyValue.Interface().(*T)
	if !ok {
		return nil, fmt.Errorf("generated writer type mismatch for %s", v.Type())
	}
	return ptr, nil
}

func newGeneratedReader[T any](read func(*Reader, *T, int) error) func(*Reader, reflect.Value, int) error {
	return func(r *Reader, v reflect.Value, count int) error {
		if !v.CanAddr() || !v.Addr().CanInterface() {
			return fmt.Errorf("generated reader requires addressable %s", v.Type())
		}
		ptr, ok := v.Addr().Interface().(*T)
		if !ok {
			return fmt.Errorf("generated reader type mismatch for %s", v.Type())
		}
		if err := read(r, ptr, count); err != nil {
			return fmt.Errorf("generated deserialize %s: %w", v.Type(), err)
		}
		return nil
	}
}

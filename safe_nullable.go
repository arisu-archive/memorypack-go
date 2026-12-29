package memorypack

import (
	"errors"
	"fmt"
	"math"
	"reflect"
)

// SafeNullable represents C# MemoryPack.SafeNullable<T>, encoding a presence
// flag in a full T-sized section followed by a T-sized payload section with no
// uninitialized alignment padding. T must be a Scalar (encoded by its
// fixed-width underlying kind without invoking custom formatters) or a valid
// Unmanaged struct. A zero value is null; Value is ignored when HasValue is
// false.
type SafeNullable[T any] struct {
	Value    T
	HasValue bool
}

type safeNullableInfo struct {
	size      int
	unmanaged bool
	fd        formatterData
}

// MarshalMemoryPack writes the T-sized presence section and T-sized payload
// section, zeroing all non-flag bytes in the presence section and zeroing the
// payload section when null.
func (n SafeNullable[T]) MarshalMemoryPack(w *Writer) error {
	t := reflect.TypeFor[T]()
	info, err := safeNullableLayout(t)
	if err != nil {
		return err
	}
	if !n.HasValue {
		writeZeroBytes(w, info.size)
		writeZeroBytes(w, info.size)
		return nil
	}
	w.WriteByte(1)
	if info.size > 1 {
		writeZeroBytes(w, info.size-1)
	}
	v := reflect.ValueOf(n.Value)
	if info.unmanaged {
		writeUnmanaged(w, v, info.fd)
		return nil
	}
	writeSafeNullableScalar(w, v)
	return nil
}

// UnmarshalMemoryPack replaces the value, clearing Value when the wire is null.
// Only the first byte of the presence section is inspected: zero denotes null
// and any non-zero byte denotes a present value. Remaining bytes in that
// section are ignored, and the payload section is always consumed.
func (n *SafeNullable[T]) UnmarshalMemoryPack(r *Reader) error {
	if n == nil {
		return errors.New("nil SafeNullable destination")
	}
	t := reflect.TypeFor[T]()
	info, err := safeNullableLayout(t)
	if err != nil {
		return err
	}
	if r.Remaining() < info.size || r.Remaining()-info.size < info.size {
		return fmt.Errorf(
			"truncated SafeNullable[%s]: need %d bytes, have %d",
			t,
			uint64(info.size)*2, //nolint:gosec // info.size is non-negative and bounded by math.MaxInt/2.
			r.Remaining(),
		)
	}
	header, err := r.ReadRaw(info.size)
	if err != nil {
		return err
	}
	if header[0] == 0 {
		if _, err = r.ReadRaw(info.size); err != nil {
			return err
		}
		var zero T
		n.Value = zero
		n.HasValue = false
		return nil
	}
	var value T
	v := reflect.ValueOf(&value).Elem()
	if info.unmanaged {
		if err = readUnmanaged(r, v, info.fd); err != nil {
			return err
		}
	} else if err = readSafeNullableScalar(r, v); err != nil {
		return err
	}
	n.Value = value
	n.HasValue = true
	return nil
}

func safeNullableLayout(t reflect.Type) (safeNullableInfo, error) {
	if size := scalarSize(t.Kind()); size != 0 {
		return safeNullableInfo{size: size}, nil
	}
	if isUnmanagedStruct(t) {
		fd := getFormatterData(t)
		if fd.err != nil {
			return safeNullableInfo{}, fmt.Errorf("SafeNullable element type %s: %w", t, fd.err)
		}
		if fd.unmanagedSize > math.MaxInt/2 {
			return safeNullableInfo{}, fmt.Errorf("SafeNullable element type %s exceeds maximum size", t)
		}
		return safeNullableInfo{size: fd.unmanagedSize, unmanaged: true, fd: fd}, nil
	}
	return safeNullableInfo{}, fmt.Errorf("SafeNullable element type %s must be a scalar or Unmanaged struct", t)
}

func writeSafeNullableScalar(w *Writer, v reflect.Value) {
	if v.Kind() == reflect.Float32 {
		if f, ok := v.Convert(reflect.TypeFor[float32]()).Interface().(float32); ok {
			w.WriteUint32(math.Float32bits(f))
			return
		}
	}
	writeScalar(w, v)
}

func readSafeNullableScalar(r *Reader, v reflect.Value) error {
	if v.Kind() == reflect.Float32 {
		bits, err := r.ReadUint32()
		if err != nil {
			return err
		}
		v.Set(reflect.ValueOf(math.Float32frombits(bits)).Convert(v.Type()))
		return nil
	}
	return readScalar(r, v)
}

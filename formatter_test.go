package memorypack_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

func TestCustomFormatterExactBytes(t *testing.T) {
	value := &CustomFormat{IntValue: 42, StrValue: "x"}
	want := []byte{42, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff, 1, 0, 0, 0, 'x'}
	got, err := memorypack.Serialize(value)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("custom format: got %X, want %X, error %v", got, want, err)
	}
}

func TestCustomFormatterCollections(t *testing.T) {
	value := []CustomFormat{{IntValue: 255, StrValue: "x"}}
	want := []byte{1, 0, 0, 0, 255, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff, 1, 0, 0, 0, 'x'}
	got, err := memorypack.Serialize(value)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("slice custom bytes: got %X, want %X, error %v", got, want, err)
	}
	var decoded []CustomFormat
	if err = memorypack.Deserialize(want, &decoded); err != nil || !reflect.DeepEqual(decoded, value) {
		t.Fatalf("slice custom decode: got %+v, error %v", decoded, err)
	}
	mapValue := map[int32]CustomFormat{1: value[0]}
	// A one-element dictionary starts with its count and then its int32 key.
	want = append([]byte{1, 0, 0, 0}, want...)
	got, err = memorypack.Serialize(mapValue)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("map custom bytes: got %X, want %X, error %v", got, want, err)
	}
	var decodedMap map[int32]CustomFormat
	if err = memorypack.Deserialize(want, &decodedMap); err != nil || !reflect.DeepEqual(decodedMap, mapValue) {
		t.Fatalf("map custom decode: got %+v, error %v", decodedMap, err)
	}
}

type failingFormat struct{ failure error }

func (f failingFormat) MarshalMemoryPack(*memorypack.Writer) error    { return f.failure }
func (f *failingFormat) UnmarshalMemoryPack(*memorypack.Reader) error { return f.failure }

type (
	encodeOnly int32
	decodeOnly int32
)

func (v encodeOnly) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(byte(v))
	return nil
}

func (v *decodeOnly) UnmarshalMemoryPack(r *memorypack.Reader) error {
	b, err := r.ReadByte()
	*v = decodeOnly(b)
	return err
}

func TestFormatterCapabilitiesAndErrors(t *testing.T) {
	data, err := memorypack.Serialize(encodeOnly(42))
	if err != nil || !bytes.Equal(data, []byte{42}) {
		t.Fatalf("one-way marshal: %X, %v", data, err)
	}
	var result decodeOnly
	if err = memorypack.Deserialize([]byte{42}, &result); err != nil || result != 42 {
		t.Fatalf("one-way unmarshal: %d, %v", result, err)
	}
	failure := errors.New("formatter failed")
	value := struct{ Custom failingFormat }{Custom: failingFormat{failure: failure}}
	if _, err = memorypack.Serialize(&value); !errors.Is(err, failure) {
		t.Fatalf("lost custom serialize error: %v", err)
	}
	if err = memorypack.Deserialize([]byte{1}, &value); !errors.Is(err, failure) {
		t.Fatalf("lost custom deserialize error: %v", err)
	}
}

type recursiveFormat struct{}

func (v *recursiveFormat) MarshalMemoryPack(w *memorypack.Writer) error   { return w.WriteValue(v) }
func (v *recursiveFormat) UnmarshalMemoryPack(r *memorypack.Reader) error { return r.ReadValue(v) }

func TestFormatterDepthAndReuse(t *testing.T) {
	value := &recursiveFormat{}
	w := memorypack.NewWriter(1)
	if err := w.WriteValue(value); err == nil {
		t.Fatal("custom writer bypassed depth limit")
	}
	if err := w.WriteValue(int32(42)); err != nil {
		t.Fatalf("writer depth did not recover after error: %v", err)
	}
	r := memorypack.NewReader([]byte{42, 0, 0, 0})
	if err := r.ReadValue(value); err == nil {
		t.Fatal("custom reader bypassed depth limit")
	}
	var number int32
	if err := r.ReadValue(&number); err != nil || number != 42 {
		t.Fatalf("reader did not recover after error: %d, %v", number, err)
	}
}

func TestNestedCustomFormatter(t *testing.T) {
	value := struct{ Custom CustomFormat }{Custom: CustomFormat{IntValue: 255, StrValue: "x"}}
	want := []byte{1, 255, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff, 1, 0, 0, 0, 'x'}
	got, err := memorypack.Serialize(value)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("nested custom format: got %X, want %X, error %v", got, want, err)
	}
	var decoded struct{ Custom CustomFormat }
	if err = memorypack.Deserialize(want, &decoded); err != nil || decoded != value {
		t.Fatalf("nested custom decode: got %+v, error %v", decoded, err)
	}
}

type taggedByte byte

func (v taggedByte) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(0xaa)
	w.WriteByte(byte(v))
	return nil
}

func (v *taggedByte) UnmarshalMemoryPack(r *memorypack.Reader) error {
	marker, err := r.ReadByte()
	if err != nil {
		return err
	}
	if marker != 0xaa {
		return fmt.Errorf("invalid tagged byte marker: %d", marker)
	}
	value, err := r.ReadByte()
	*v = taggedByte(value)
	return err
}

func TestByteElementsRespectCustomFormatters(t *testing.T) {
	value := []taggedByte{7}
	want := []byte{1, 0, 0, 0, 0xaa, 7}
	data, err := memorypack.Serialize(value)
	if err != nil || !bytes.Equal(data, want) {
		t.Fatalf("byte slice bypassed formatter: %X, error %v", data, err)
	}
	var decoded []taggedByte
	if err = memorypack.Deserialize(want, &decoded); err != nil || !reflect.DeepEqual(decoded, value) {
		t.Fatalf("byte slice decode: %v, error %v", decoded, err)
	}
}

var _ memorypack.Formatter = (*CustomFormat)(nil)

type structEncodeOnly struct {
	Value int32
}

func (s structEncodeOnly) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(1)
	w.WriteInt32(s.Value + 100)
	return nil
}

type structDecodeOnly struct {
	Value int32
}

func (s *structDecodeOnly) UnmarshalMemoryPack(r *memorypack.Reader) error {
	count, isNull, err := r.ReadObjectHeader()
	if err != nil || isNull || count != 1 {
		return fmt.Errorf("unexpected header: count=%d null=%v err=%w", count, isNull, err)
	}
	v, err := r.ReadInt32()
	if err != nil {
		return err
	}
	s.Value = v + 200
	return nil
}

type customWithInvalidTag struct {
	Bad int32 `memorypack:"not-a-number"`
}

func (c customWithInvalidTag) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(c.Bad)
	return nil
}

func (c *customWithInvalidTag) UnmarshalMemoryPack(r *memorypack.Reader) error {
	v, err := r.ReadInt32()
	if err != nil {
		return err
	}
	c.Bad = v
	return nil
}

type generatedWithCustomField struct {
	Custom CustomFormat
	Extra  int32
}

func TestStructOneWayCustomFormatters(t *testing.T) {
	// One-way Marshaler struct uses custom encode and reflection decode.
	enc := structEncodeOnly{Value: 5}
	encBytes, err := memorypack.Serialize(&enc)
	if err != nil || !bytes.Equal(encBytes, []byte{1, 105, 0, 0, 0}) {
		t.Fatalf("one-way struct marshal: got %X, err %v", encBytes, err)
	}
	var encDecoded structEncodeOnly
	if err = memorypack.Deserialize(encBytes, &encDecoded); err != nil || encDecoded.Value != 105 {
		t.Fatalf("one-way struct reflection decode: got %+v, err %v", encDecoded, err)
	}

	// One-way Unmarshaler struct uses reflection encode and custom decode.
	dec := structDecodeOnly{Value: 7}
	decBytes, err := memorypack.Serialize(&dec)
	if err != nil || !bytes.Equal(decBytes, []byte{1, 7, 0, 0, 0}) {
		t.Fatalf("one-way struct reflection encode: got %X, err %v", decBytes, err)
	}
	var decDecoded structDecodeOnly
	if err = memorypack.Deserialize(decBytes, &decDecoded); err != nil || decDecoded.Value != 207 {
		t.Fatalf("one-way struct custom decode: got %+v, err %v", decDecoded, err)
	}

	// Full custom Formatter struct ignores invalid struct tags on both encode and decode.
	badTag := customWithInvalidTag{Bad: 19}
	badTagBytes, err := memorypack.Serialize(&badTag)
	if err != nil || !bytes.Equal(badTagBytes, []byte{19, 0, 0, 0}) {
		t.Fatalf("custom struct with invalid tag marshal: got %X, err %v", badTagBytes, err)
	}
	var badTagOut customWithInvalidTag
	if err = memorypack.Deserialize(badTagBytes, &badTagOut); err != nil || badTagOut != badTag {
		t.Fatalf("custom struct with invalid tag unmarshal: got %+v, err %v", badTagOut, err)
	}
}

var (
	generatedCustomFieldOnce sync.Once
	errGeneratedCustomField  error
)

func registerGeneratedCustomField() error {
	return memorypack.RegisterGenerated[generatedWithCustomField](
		[]string{"Custom", "Extra"},
		func(w *memorypack.Writer, v *generatedWithCustomField) error {
			if writeErr := w.WriteValue(&v.Custom); writeErr != nil {
				return writeErr
			}
			w.WriteInt32(v.Extra)
			return nil
		},
		func(r *memorypack.Reader, v *generatedWithCustomField, count int) error {
			if count > 0 {
				if readErr := r.ReadValue(&v.Custom); readErr != nil {
					return readErr
				}
			}
			if count > 1 {
				extra, readErr := r.ReadInt32()
				if readErr != nil {
					return readErr
				}
				v.Extra = extra
			}
			return nil
		},
	)
}

func TestGeneratedWithCustomField(t *testing.T) {
	// Generated struct containing a named CustomFormat field delegates via WriteValue/ReadValue.
	generatedCustomFieldOnce.Do(func() {
		errGeneratedCustomField = registerGeneratedCustomField()
	})
	if errGeneratedCustomField != nil {
		t.Fatalf("register generatedWithCustomField: %v", errGeneratedCustomField)
	}
	holder := generatedWithCustomField{
		Custom: CustomFormat{IntValue: 255, StrValue: "x"},
		Extra:  9,
	}
	wantHolder := []byte{2, 255, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff, 1, 0, 0, 0, 'x', 9, 0, 0, 0}
	gotHolder, err := memorypack.Serialize(&holder)
	if err != nil || !bytes.Equal(gotHolder, wantHolder) {
		t.Fatalf("generated custom field bytes: got %X, want %X, err %v", gotHolder, wantHolder, err)
	}
	var decHolder generatedWithCustomField
	if err = memorypack.Deserialize(wantHolder, &decHolder); err != nil || decHolder != holder {
		t.Fatalf("generated custom field decode: got %+v, want %+v, err %v", decHolder, holder, err)
	}
}

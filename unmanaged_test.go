package memorypack_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

type unmanagedVector2 struct {
	X float32
	Y float32
}

func (unmanagedVector2) MemoryPackUnmanaged() {}

type unmanagedVector3 struct {
	X float32
	Y float32
	Z float32
}

func (*unmanagedVector3) MemoryPackUnmanaged() {}

type essentialCandidateRule struct {
	A int32
	B int32
	C int32
	D int32
}

func (essentialCandidateRule) MemoryPackUnmanaged() {}

type unmanagedPair struct {
	First  int32
	Second int32
}

func (unmanagedPair) MemoryPackUnmanaged() {}

type echelonConstraint struct {
	First  unmanagedPair
	Second unmanagedPair
	Third  unmanagedPair
}

func (echelonConstraint) MemoryPackUnmanaged() {}

type padBoolInt32 struct {
	Flag  bool
	Value int32
}

func (padBoolInt32) MemoryPackUnmanaged() {}

type padInt32Int64 struct {
	Small int32
	Large int64
}

func (padInt32Int64) MemoryPackUnmanaged() {}

type padBoolInt64Bool struct {
	Start  bool
	Middle int64
	End    bool
}

func (padBoolInt64Bool) MemoryPackUnmanaged() {}

type nestedAlignedUnmanaged struct {
	Lead  bool
	Inner padBoolInt32
}

func (nestedAlignedUnmanaged) MemoryPackUnmanaged() {}

type embeddedUnmanaged struct {
	unmanagedVector2
	Z float32
}

func (embeddedUnmanaged) MemoryPackUnmanaged() {}

type paddedUnmanagedBase struct {
	ID      int32
	Enabled bool
}

func (paddedUnmanagedBase) MemoryPackUnmanaged() {}

type flatEmbeddedUnmanaged struct {
	paddedUnmanagedBase
	Code byte
}

func (flatEmbeddedUnmanaged) MemoryPackUnmanaged() {}

type namedNestedUnmanaged struct {
	Inner paddedUnmanagedBase
	Code  byte
}

func (namedNestedUnmanaged) MemoryPackUnmanaged() {}

type PaddedExportedUnmanaged struct {
	ID      int32
	Enabled bool
}

func (PaddedExportedUnmanaged) MemoryPackUnmanaged() {}

type taggedEmbeddedUnmanaged struct {
	PaddedExportedUnmanaged `memorypack:"0"`
	Code                    byte `memorypack:"1"`
}

func (taggedEmbeddedUnmanaged) MemoryPackUnmanaged() {}

type SpecialUnmanagedID uint32

func (id SpecialUnmanagedID) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteUint32(uint32(id))
	return nil
}

func (id *SpecialUnmanagedID) UnmarshalMemoryPack(r *memorypack.Reader) error {
	v, err := r.ReadUint32()
	if err != nil {
		return err
	}
	*id = SpecialUnmanagedID(v)
	return nil
}

type invalidUnmanagedPromotedCustom struct {
	SpecialUnmanagedID
	Count int32
}

func (invalidUnmanagedPromotedCustom) MemoryPackUnmanaged() {}

type invalidUnmanagedPromotedEncodeOnly struct {
	encodeOnly
	Count int32
}

func (invalidUnmanagedPromotedEncodeOnly) MemoryPackUnmanaged() {}

type invalidUnmanagedPromotedDecodeOnly struct {
	decodeOnly
	Count int32
}

func (invalidUnmanagedPromotedDecodeOnly) MemoryPackUnmanaged() {}

type normalPromotedCustom struct {
	SpecialUnmanagedID
	Count int32
}

type invalidUnmanagedEmbeddedPointer struct {
	*IDBase
	Extra int32
}

func (invalidUnmanagedEmbeddedPointer) MemoryPackUnmanaged() {}

type arrayUnmanaged struct {
	Values [3]int32
	Points [2]unmanagedVector2
}

func (arrayUnmanaged) MemoryPackUnmanaged() {}

type emptyUnmanaged struct{}

func (emptyUnmanaged) MemoryPackUnmanaged() {}

type enumCode int32

type sequentialTaggedUnmanaged struct {
	First  enumCode `memorypack:"0"`
	Skip   string   `memorypack:"-"`
	Second int16    `memorypack:"1"`
}

func (sequentialTaggedUnmanaged) MemoryPackUnmanaged() {}

type regularSubStruct struct{ Value int32 }

type invalidUnmanagedString struct{ Text string }

func (invalidUnmanagedString) MemoryPackUnmanaged() {}

type invalidUnmanagedSlice struct{ Items []int32 }

func (invalidUnmanagedSlice) MemoryPackUnmanaged() {}

type invalidUnmanagedMap struct{ Mapping map[int32]int32 }

func (invalidUnmanagedMap) MemoryPackUnmanaged() {}

type invalidUnmanagedInterface struct{ Any any }

func (invalidUnmanagedInterface) MemoryPackUnmanaged() {}

type invalidUnmanagedPointer struct{ Ptr *int32 }

func (invalidUnmanagedPointer) MemoryPackUnmanaged() {}

type invalidUnmanagedStruct struct{ Sub regularSubStruct }

func (invalidUnmanagedStruct) MemoryPackUnmanaged() {}

type invalidUnmanagedEmbeddedStruct struct {
	regularSubStruct
	Extra int32
}

func (invalidUnmanagedEmbeddedStruct) MemoryPackUnmanaged() {}

type invalidUnmanagedVersionTolerant struct {
	Value int32 `memorypack:"0"`
}

func (invalidUnmanagedVersionTolerant) MemoryPackUnmanaged()       {}
func (invalidUnmanagedVersionTolerant) MemoryPackVersionTolerant() {}

type invalidUnmanagedReordered struct {
	First  int32 `memorypack:"1"`
	Second int32 `memorypack:"0"`
}

func (invalidUnmanagedReordered) MemoryPackUnmanaged() {}

type invalidUnmanagedZeroArray struct{ Data [0]int32 }

func (invalidUnmanagedZeroArray) MemoryPackUnmanaged() {}

type invalidUnmanagedCustomField struct{ Custom encodeOnly }

func (invalidUnmanagedCustomField) MemoryPackUnmanaged() {}

func appendUint32LE(dst []byte, v uint32) []byte {
	return binary.LittleEndian.AppendUint32(dst, v)
}

func appendUint64LE(dst []byte, v uint64) []byte {
	return binary.LittleEndian.AppendUint64(dst, v)
}

func checkUnmanagedWire[T any](t *testing.T, name string, value T, want []byte) {
	t.Helper()
	got, err := memorypack.Serialize(&value)
	if err != nil {
		t.Fatalf("%s serialize: %v", name, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s wire bytes:\ngot  %X (%d bytes)\nwant %X (%d bytes)", name, got, len(got), want, len(want))
	}
	reader := memorypack.NewReader(got)
	var decoded T
	if err = reader.ReadValue(&decoded); err != nil {
		t.Fatalf("%s deserialize: %v", name, err)
	}
	if reader.Remaining() != 0 {
		t.Fatalf("%s left %d unread bytes", name, reader.Remaining())
	}
	if !reflect.DeepEqual(decoded, value) {
		t.Fatalf("%s round-trip: got %#v, want %#v", name, decoded, value)
	}
}

func TestUnmanagedCoreWireBytes(t *testing.T) {
	var wantVec2 []byte
	wantVec2 = appendUint32LE(wantVec2, math.Float32bits(1.5))
	wantVec2 = appendUint32LE(wantVec2, math.Float32bits(-2.25))
	checkUnmanagedWire(t, "Vector2", unmanagedVector2{X: 1.5, Y: -2.25}, wantVec2)

	var wantVec3 []byte
	wantVec3 = appendUint32LE(wantVec3, math.Float32bits(1.5))
	wantVec3 = appendUint32LE(wantVec3, math.Float32bits(-2.25))
	wantVec3 = appendUint32LE(wantVec3, math.Float32bits(3.75))
	checkUnmanagedWire(t, "Vector3", unmanagedVector3{X: 1.5, Y: -2.25, Z: 3.75}, wantVec3)

	var wantRule []byte
	wantRule = appendUint32LE(wantRule, 10)
	wantRule = appendUint32LE(wantRule, 20)
	wantRule = appendUint32LE(wantRule, 30)
	wantRule = appendUint32LE(wantRule, 40)
	checkUnmanagedWire(t, "EssentialCandidateRule", essentialCandidateRule{A: 10, B: 20, C: 30, D: 40}, wantRule)

	var wantEchelon []byte
	for _, n := range []uint32{1, 2, 3, 4, 5, 6} {
		wantEchelon = appendUint32LE(wantEchelon, n)
	}
	checkUnmanagedWire(t, "EchelonConstraint", echelonConstraint{
		First:  unmanagedPair{First: 1, Second: 2},
		Second: unmanagedPair{First: 3, Second: 4},
		Third:  unmanagedPair{First: 5, Second: 6},
	}, wantEchelon)
}

func TestUnmanagedAlignmentAndPadding(t *testing.T) {
	wantBoolInt32 := []byte{1, 0, 0, 0, 0x78, 0x56, 0x34, 0x12}
	checkUnmanagedWire(t, "bool+int32", padBoolInt32{Flag: true, Value: 0x12345678}, wantBoolInt32)

	var wantInt32Int64 []byte
	wantInt32Int64 = appendUint32LE(wantInt32Int64, 7)
	wantInt32Int64 = append(wantInt32Int64, 0, 0, 0, 0)
	wantInt32Int64 = appendUint64LE(wantInt32Int64, 0x0102030405060708)
	checkUnmanagedWire(t, "int32+int64", padInt32Int64{Small: 7, Large: 0x0102030405060708}, wantInt32Int64)

	var wantBoolInt64Bool []byte
	wantBoolInt64Bool = append(wantBoolInt64Bool, 1, 0, 0, 0, 0, 0, 0, 0)
	wantBoolInt64Bool = appendUint64LE(wantBoolInt64Bool, 0x1122334455667788)
	wantBoolInt64Bool = append(wantBoolInt64Bool, 1, 0, 0, 0, 0, 0, 0, 0)
	checkUnmanagedWire(t, "bool+int64+bool", padBoolInt64Bool{Start: true, Middle: 0x1122334455667788, End: true}, wantBoolInt64Bool)

	// Non-zero padding bytes from C# stack memory must be skipped cleanly on decode.
	dirty := append([]byte(nil), wantBoolInt64Bool...)
	for i := 1; i < 8; i++ {
		dirty[i] = 0xAA
	}
	for i := 17; i < 24; i++ {
		dirty[i] = 0xBB
	}
	var decoded padBoolInt64Bool
	if err := memorypack.Deserialize(dirty, &decoded); err != nil {
		t.Fatalf("decode with non-zero padding failed: %v", err)
	}
	if decoded != (padBoolInt64Bool{Start: true, Middle: 0x1122334455667788, End: true}) {
		t.Fatalf("decode with non-zero padding mismatch: %+v", decoded)
	}

	// Nested unmanaged struct keeps its natural alignment (4 bytes), not flattened.
	wantNested := []byte{1, 0, 0, 0, 1, 0, 0, 0, 42, 0, 0, 0}
	checkUnmanagedWire(t, "nested-aligned", nestedAlignedUnmanaged{
		Lead:  true,
		Inner: padBoolInt32{Flag: true, Value: 42},
	}, wantNested)

	// Verify exact tail-padding consumption when followed by another field or sentinel byte.
	type tailSentinelWrapper struct {
		Padded   padBoolInt64Bool
		Sentinel int32
	}
	wantWrapper := append([]byte{2}, wantBoolInt64Bool...)
	wantWrapper = appendUint32LE(wantWrapper, 0x55667788)
	checkUnmanagedWire(t, "tail-pad-wrapper", tailSentinelWrapper{
		Padded:   padBoolInt64Bool{Start: true, Middle: 0x1122334455667788, End: true},
		Sentinel: 0x55667788,
	}, wantWrapper)

	withSentinel := append(append([]byte(nil), wantBoolInt64Bool...), 0x5A)
	reader := memorypack.NewReader(withSentinel)
	var decodedWithSentinel padBoolInt64Bool
	if err := reader.ReadValue(&decodedWithSentinel); err != nil {
		t.Fatalf("decode padded with trailing sentinel: %v", err)
	}
	if reader.Remaining() != 1 {
		t.Fatalf("padded unmanaged consumed wrong byte count: remaining %d, want 1", reader.Remaining())
	}
	if b, err := reader.ReadByte(); err != nil || b != 0x5A {
		t.Fatalf("trailing sentinel after padded unmanaged: got %X, err %v", b, err)
	}
}

func TestUnmanagedAnonymousFlatteningVsNamedNesting(t *testing.T) {
	// Anonymous embedded Unmanaged struct flattens its fields (8 bytes: ID@0, Enabled@4, Code@5, 2B tail pad).
	flat := flatEmbeddedUnmanaged{
		paddedUnmanagedBase: paddedUnmanagedBase{ID: 42, Enabled: true},
		Code:                7,
	}
	wantFlat := []byte{0x2a, 0x00, 0x00, 0x00, 0x01, 0x07, 0x00, 0x00}
	checkUnmanagedWire(t, "flat-embedded-unmanaged", flat, wantFlat)

	// Named nested Unmanaged struct retains its own 8-byte layout/alignment (12 bytes total).
	named := namedNestedUnmanaged{
		Inner: paddedUnmanagedBase{ID: 42, Enabled: true},
		Code:  7,
	}
	wantNamed := []byte{0x2a, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x07, 0x00, 0x00, 0x00}
	checkUnmanagedWire(t, "named-nested-unmanaged", named, wantNamed)

	// Explicit numeric tag on an exported anonymous Unmanaged struct keeps nested 12-byte layout.
	tagged := taggedEmbeddedUnmanaged{
		PaddedExportedUnmanaged: PaddedExportedUnmanaged{ID: 42, Enabled: true},
		Code:                    7,
	}
	checkUnmanagedWire(t, "tagged-embedded-unmanaged", tagged, wantNamed)

	// Packed slices []Flat (4 + 2*8 = 20B) vs []Named (4 + 2*12 = 28B) with exact consumption.
	flatSlice := []flatEmbeddedUnmanaged{
		flat,
		{paddedUnmanagedBase: paddedUnmanagedBase{ID: 99, Enabled: false}, Code: 3},
	}
	wantFlatSlice := appendUint32LE(nil, 2)
	wantFlatSlice = append(wantFlatSlice, wantFlat...)
	wantFlatSlice = append(wantFlatSlice, 0x63, 0x00, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00)
	checkUnmanagedWire(t, "slice-flat-embedded", flatSlice, wantFlatSlice)

	namedSlice := []namedNestedUnmanaged{
		named,
		{Inner: paddedUnmanagedBase{ID: 99, Enabled: false}, Code: 3},
	}
	wantNamedSlice := appendUint32LE(nil, 2)
	wantNamedSlice = append(wantNamedSlice, wantNamed...)
	wantNamedSlice = append(wantNamedSlice, 0x63, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00, 0x00)
	checkUnmanagedWire(t, "slice-named-nested", namedSlice, wantNamedSlice)
}

func TestUnmanagedArraysEmbeddedAndEmpty(t *testing.T) {
	var wantArr []byte
	wantArr = appendUint32LE(wantArr, 1)
	wantArr = appendUint32LE(wantArr, 2)
	wantArr = appendUint32LE(wantArr, 3)
	wantArr = appendUint32LE(wantArr, math.Float32bits(4))
	wantArr = appendUint32LE(wantArr, math.Float32bits(5))
	wantArr = appendUint32LE(wantArr, math.Float32bits(6))
	wantArr = appendUint32LE(wantArr, math.Float32bits(7))
	checkUnmanagedWire(t, "inline-arrays", arrayUnmanaged{
		Values: [3]int32{1, 2, 3},
		Points: [2]unmanagedVector2{{X: 4, Y: 5}, {X: 6, Y: 7}},
	}, wantArr)

	var wantEmbed []byte
	wantEmbed = appendUint32LE(wantEmbed, math.Float32bits(1))
	wantEmbed = appendUint32LE(wantEmbed, math.Float32bits(2))
	wantEmbed = appendUint32LE(wantEmbed, math.Float32bits(3))
	checkUnmanagedWire(t, "embedded-unmanaged", embeddedUnmanaged{
		unmanagedVector2: unmanagedVector2{X: 1, Y: 2},
		Z:                3,
	}, wantEmbed)

	checkUnmanagedWire(t, "empty-unmanaged", emptyUnmanaged{}, []byte{0})

	// Sequential memorypack:"0", memorypack:"1" tags and ignored fields are allowed.
	wantSeq := []byte{9, 0, 0, 0, 5, 0, 0, 0}
	seq := sequentialTaggedUnmanaged{First: 9, Skip: "ignored", Second: 5}
	got, err := memorypack.Serialize(&seq)
	if err != nil || !bytes.Equal(got, wantSeq) {
		t.Fatalf("sequential tagged unmanaged: got %X, want %X, err %v", got, wantSeq, err)
	}
	var decodedSeq sequentialTaggedUnmanaged
	if err = memorypack.Deserialize(got, &decodedSeq); err != nil {
		t.Fatalf("sequential tagged decode: %v", err)
	}
	if decodedSeq != (sequentialTaggedUnmanaged{First: 9, Second: 5}) {
		t.Fatalf("sequential tagged decoded %+v", decodedSeq)
	}
}

func TestUnmanagedNullable(t *testing.T) {
	vec := unmanagedVector2{X: 1.5, Y: -2.25}
	vecPtr := &vec
	var wantVecNonNil []byte
	wantVecNonNil = append(wantVecNonNil, 1, 0, 0, 0)
	wantVecNonNil = appendUint32LE(wantVecNonNil, math.Float32bits(1.5))
	wantVecNonNil = appendUint32LE(wantVecNonNil, math.Float32bits(-2.25))
	checkUnmanagedWire(t, "nullable-vec2-non-nil", vecPtr, wantVecNonNil)

	wantVecNil := make([]byte, 12)
	checkUnmanagedWire(t, "nullable-vec2-nil", (*unmanagedVector2)(nil), wantVecNil)

	// 8-byte aligned nullable unmanaged struct: 8-byte header + 24-byte payload = 32 bytes.
	padded := padBoolInt64Bool{Start: true, Middle: 99, End: true}
	paddedPtr := &padded
	var wantPaddedNonNil []byte
	wantPaddedNonNil = append(wantPaddedNonNil, 1, 0, 0, 0, 0, 0, 0, 0)
	wantPaddedNonNil = append(wantPaddedNonNil, 1, 0, 0, 0, 0, 0, 0, 0)
	wantPaddedNonNil = appendUint64LE(wantPaddedNonNil, 99)
	wantPaddedNonNil = append(wantPaddedNonNil, 1, 0, 0, 0, 0, 0, 0, 0)
	checkUnmanagedWire(t, "nullable-padded-non-nil", paddedPtr, wantPaddedNonNil)
	checkUnmanagedWire(t, "nullable-padded-nil", (*padBoolInt64Bool)(nil), make([]byte, 32))

	// 1-byte aligned empty unmanaged struct: 1-byte header + 1-byte payload = 2 bytes.
	empty := emptyUnmanaged{}
	checkUnmanagedWire(t, "nullable-empty-non-nil", &empty, []byte{1, 0})
	checkUnmanagedWire(t, "nullable-empty-nil", (*emptyUnmanaged)(nil), []byte{0, 0})

	// Inside a regular object struct: 1-byte header + raw unmanaged + nullable unmanaged.
	type entity struct {
		ID  int32
		Pos unmanagedVector2
		Opt *unmanagedVector2
	}
	var wantEntity []byte
	wantEntity = append(wantEntity, 3)
	wantEntity = appendUint32LE(wantEntity, 7)
	wantEntity = appendUint32LE(wantEntity, math.Float32bits(1.5))
	wantEntity = appendUint32LE(wantEntity, math.Float32bits(-2.25))
	wantEntity = append(wantEntity, wantVecNonNil...)
	checkUnmanagedWire(t, "object-with-unmanaged", entity{ID: 7, Pos: vec, Opt: &vec}, wantEntity)

	// Wrapper with following sentinel field proves exact byte consumption for both present and nil nullable unmanaged.
	type nullableSentinelWrapper struct {
		Opt      *padBoolInt64Bool
		Sentinel int32
	}
	wantPresentWrapper := append([]byte{2}, wantPaddedNonNil...)
	wantPresentWrapper = appendUint32LE(wantPresentWrapper, 0x13572468)
	checkUnmanagedWire(t, "nullable-padded-present-sentinel", nullableSentinelWrapper{
		Opt:      &padded,
		Sentinel: 0x13572468,
	}, wantPresentWrapper)

	wantNilWrapper := append([]byte{2}, make([]byte, 32)...)
	wantNilWrapper = appendUint32LE(wantNilWrapper, 0x24681357)
	checkUnmanagedWire(t, "nullable-padded-nil-sentinel", nullableSentinelWrapper{
		Opt:      nil,
		Sentinel: 0x24681357,
	}, wantNilWrapper)

	// Verify truncation of BOTH present and null encodings, plus invalid flags, never mutate pointer identity or value.
	t.Run("vec2-errors", func(t *testing.T) {
		checkNullableErrorPreservation(t, &unmanagedVector2{X: 9, Y: 8}, wantVecNonNil, wantVecNil)
	})
	t.Run("padded-errors", func(t *testing.T) {
		checkNullableErrorPreservation(t, &padBoolInt64Bool{Start: false, Middle: 777, End: true}, wantPaddedNonNil, make([]byte, 32))
	})
}

func checkNullableErrorPreservation[T comparable](t *testing.T, initial *T, presentWire, nullWire []byte) {
	t.Helper()
	initialVal := *initial
	dst := initial
	for length := range presentWire {
		if err := memorypack.Deserialize(presentWire[:length], &dst); err == nil {
			t.Errorf("accepted truncated present nullable at %d", length)
		}
		if dst != initial || *dst != initialVal {
			t.Fatalf("truncated present decode at %d mutated destination pointer or value", length)
		}
	}
	for length := range nullWire {
		if err := memorypack.Deserialize(nullWire[:length], &dst); err == nil {
			t.Errorf("accepted truncated null nullable at %d", length)
		}
		if dst != initial || *dst != initialVal {
			t.Fatalf("truncated null decode at %d mutated destination pointer or value", length)
		}
	}
	for _, flag := range []byte{2, 0xff} {
		badFlag := append([]byte(nil), presentWire...)
		badFlag[0] = flag
		if err := memorypack.Deserialize(badFlag, &dst); err == nil {
			t.Errorf("accepted invalid nullable flag %d", flag)
		}
		if dst != initial || *dst != initialVal {
			t.Fatalf("invalid nullable flag %d mutated destination pointer or value", flag)
		}
	}
	reader := memorypack.NewReader(nullWire)
	if err := reader.ReadValue(&dst); err != nil || dst != nil || reader.Remaining() != 0 {
		t.Fatalf("valid null decode failed: dst=%v, remaining=%d, err=%v", dst, reader.Remaining(), err)
	}
}

func TestUnmanagedSlicesAndArrays(t *testing.T) {
	items := []unmanagedVector2{{X: 1, Y: 2}, {X: 3, Y: 4}}
	var want []byte
	want = appendUint32LE(want, 2)
	want = appendUint32LE(want, math.Float32bits(1))
	want = appendUint32LE(want, math.Float32bits(2))
	want = appendUint32LE(want, math.Float32bits(3))
	want = appendUint32LE(want, math.Float32bits(4))
	checkUnmanagedWire(t, "slice-vec2", items, want)
	checkUnmanagedWire(t, "slice-vec2-nil", ([]unmanagedVector2)(nil), []byte{0xff, 0xff, 0xff, 0xff})
	checkUnmanagedWire(t, "slice-vec2-empty", []unmanagedVector2{}, []byte{0, 0, 0, 0})
	checkUnmanagedWire(t, "array-vec2", [2]unmanagedVector2{{X: 1, Y: 2}, {X: 3, Y: 4}}, want)

	// CollectionLimit must apply to slices of unmanaged structs.
	reader := memorypack.NewReader(want)
	reader.CollectionLimit = 1
	var limited []unmanagedVector2
	if err := reader.ReadValue(&limited); err == nil {
		t.Fatal("accepted unmanaged slice exceeding CollectionLimit")
	}
}

func TestUnmanagedTruncationLeavesDestinationUntouched(t *testing.T) {
	wire := []byte{1, 0, 0, 0, 42, 0, 0, 0}
	original := padBoolInt32{Flag: false, Value: 99}
	for length := range wire {
		dst := original
		if err := memorypack.Deserialize(wire[:length], &dst); err == nil {
			t.Errorf("accepted unmanaged struct truncated at %d", length)
		}
		if dst != original {
			t.Fatalf("truncated unmanaged decode mutated destination at %d: %+v", length, dst)
		}
	}
	if err := memorypack.Deserialize(nil, &emptyUnmanaged{}); err == nil {
		t.Fatal("accepted empty input for empty unmanaged struct")
	}
}

func TestUnmanagedRejectsInvalidSchemas(t *testing.T) {
	invalid := []struct {
		name  string
		value any
	}{
		{"string", invalidUnmanagedString{Text: "nope"}},
		{"slice", invalidUnmanagedSlice{Items: []int32{1}}},
		{"map", invalidUnmanagedMap{Mapping: map[int32]int32{1: 2}}},
		{"interface", invalidUnmanagedInterface{Any: 1}},
		{"pointer", invalidUnmanagedPointer{}},
		{"embedded-pointer", invalidUnmanagedEmbeddedPointer{}},
		{"non-unmanaged-struct", invalidUnmanagedStruct{}},
		{"non-unmanaged-embedded", invalidUnmanagedEmbeddedStruct{}},
		{"version-tolerant", invalidUnmanagedVersionTolerant{}},
		{"reordered-tags", invalidUnmanagedReordered{}},
		{"zero-length-array", invalidUnmanagedZeroArray{}},
		{"custom-formatter-field", invalidUnmanagedCustomField{}},
		{"promoted-custom-formatter", invalidUnmanagedPromotedCustom{SpecialUnmanagedID: 11, Count: 22}},
		{"promoted-custom-formatter-ptr", &invalidUnmanagedPromotedCustom{SpecialUnmanagedID: 11, Count: 22}},
		{"promoted-custom-formatter-nil-ptr", (*invalidUnmanagedPromotedCustom)(nil)},
		{"promoted-encode-only", invalidUnmanagedPromotedEncodeOnly{encodeOnly: 11, Count: 22}},
		{"promoted-decode-only", invalidUnmanagedPromotedDecodeOnly{decodeOnly: 11, Count: 22}},
		{"nil-pointer-to-invalid", (*invalidUnmanagedString)(nil)},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := memorypack.Serialize(tc.value); err == nil {
				t.Errorf("Serialize accepted invalid unmanaged struct %s", tc.name)
			}
			ptr := reflect.New(reflect.TypeOf(tc.value))
			ptr.Elem().Set(reflect.ValueOf(tc.value))
			if _, err := memorypack.Serialize(ptr.Interface()); err == nil {
				t.Errorf("Serialize(&value) accepted invalid unmanaged struct %s", tc.name)
			}
			dst := reflect.New(reflect.TypeOf(tc.value)).Interface()
			if err := memorypack.Deserialize(make([]byte, 64), dst); err == nil {
				t.Errorf("Deserialize accepted invalid unmanaged struct %s", tc.name)
			}
		})
	}

	// Valid control: non-Unmanaged struct with promoted custom formatter keeps working.
	normal := normalPromotedCustom{SpecialUnmanagedID: 11, Count: 22}
	wantNormal := []byte{0x0b, 0x00, 0x00, 0x00}
	gotNormal, err := memorypack.Serialize(&normal)
	if err != nil || !bytes.Equal(gotNormal, wantNormal) {
		t.Fatalf("normal promoted custom serialize: got %X, want %X, err %v", gotNormal, wantNormal, err)
	}
	var decodedNormal normalPromotedCustom
	if err = memorypack.Deserialize(wantNormal, &decodedNormal); err != nil {
		t.Fatalf("normal promoted custom deserialize: %v", err)
	}
	if decodedNormal.SpecialUnmanagedID != 11 {
		t.Fatalf("normal promoted custom value: got %+v", decodedNormal)
	}
}

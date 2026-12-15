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
	var decoded T
	if err = memorypack.Deserialize(got, &decoded); err != nil {
		t.Fatalf("%s deserialize: %v", name, err)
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

	// Truncation and invalid presence flag must fail without mutating destination.
	existing := &unmanagedVector2{X: 9, Y: 8}
	for length := range wantVecNonNil {
		if err := memorypack.Deserialize(wantVecNonNil[:length], &existing); err == nil {
			t.Errorf("accepted nullable unmanaged truncated at %d", length)
		}
		if existing == nil || *existing != (unmanagedVector2{X: 9, Y: 8}) {
			t.Fatalf("failed nullable decode mutated destination at %d: %+v", length, existing)
		}
	}
	badFlag := append([]byte(nil), wantVecNonNil...)
	badFlag[0] = 2
	if err := memorypack.Deserialize(badFlag, &existing); err == nil {
		t.Fatal("accepted invalid nullable unmanaged flag")
	}
	if err := memorypack.Deserialize(wantVecNil, &existing); err != nil || existing != nil {
		t.Fatalf("null unmanaged did not clear destination: %+v, err %v", existing, err)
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
		{"non-unmanaged-struct", invalidUnmanagedStruct{}},
		{"non-unmanaged-embedded", invalidUnmanagedEmbeddedStruct{}},
		{"version-tolerant", invalidUnmanagedVersionTolerant{}},
		{"reordered-tags", invalidUnmanagedReordered{}},
		{"zero-length-array", invalidUnmanagedZeroArray{}},
		{"custom-formatter-field", invalidUnmanagedCustomField{}},
		{"nil-pointer-to-invalid", (*invalidUnmanagedString)(nil)},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := memorypack.Serialize(tc.value); err == nil {
				t.Errorf("Serialize accepted invalid unmanaged struct %s", tc.name)
			}
			dst := reflect.New(reflect.TypeOf(tc.value)).Interface()
			if err := memorypack.Deserialize(make([]byte, 64), dst); err == nil {
				t.Errorf("Deserialize accepted invalid unmanaged struct %s", tc.name)
			}
		})
	}
}

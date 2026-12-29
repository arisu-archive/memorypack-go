package memorypack_test

import (
	"bytes"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/arisu-archive/memorypack-go/v2"
)

type safeNullableCustomScalar uint32

func (safeNullableCustomScalar) MarshalMemoryPack(*memorypack.Writer) error {
	return errors.New("custom scalar marshaler must not be invoked by SafeNullable")
}

func (*safeNullableCustomScalar) UnmarshalMemoryPack(*memorypack.Reader) error {
	return errors.New("custom scalar unmarshaler must not be invoked by SafeNullable")
}

type safeNullableNamedFloat32 float32

type safeNullableCustomUnmanaged struct {
	X int32
}

func (safeNullableCustomUnmanaged) MemoryPackUnmanaged() {}

func (safeNullableCustomUnmanaged) MarshalMemoryPack(*memorypack.Writer) error {
	return errors.New("custom unmanaged marshaler must not be invoked")
}

type safeNullableInvalidUnmanaged struct {
	Label string
}

func (safeNullableInvalidUnmanaged) MemoryPackUnmanaged() {}

type safeNullableEmptyUnmanaged struct{}

func (safeNullableEmptyUnmanaged) MemoryPackUnmanaged() {}

func TestSafeNullableWireLayouts(t *testing.T) {
	g, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := memorypack.DecimalFromBits([4]int32{123456700, 0, 0, 0x00040000})
	if err != nil {
		t.Fatal(err)
	}
	dt, err := memorypack.NewDateTime(638712345678901234, memorypack.DateTimeKindUTC)
	if err != nil {
		t.Fatal(err)
	}
	ts := memorypack.TimeSpan(-123456789012345)
	tNeg := time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("", -300*60))
	net10, err := memorypack.Net10DateTimeOffsetFromTime(tNeg)
	if err != nil {
		t.Fatal(err)
	}
	unity, err := memorypack.UnityDateTimeOffsetFromTime(tNeg)
	if err != nil {
		t.Fatal(err)
	}

	checkSafeNullable(t, "bool-true", memorypack.SafeNullable[bool]{Value: true, HasValue: true}, "0101")
	checkSafeNullable(t, "bool-false", memorypack.SafeNullable[bool]{Value: false, HasValue: true}, "0100")
	checkSafeNullable(t, "bool-null", memorypack.SafeNullable[bool]{Value: true, HasValue: false}, "0000")
	checkSafeNullable(t, "int32-present", memorypack.SafeNullable[int32]{Value: 42, HasValue: true}, "010000002a000000")
	checkSafeNullable(t, "int32-null-ignores-value", memorypack.SafeNullable[int32]{Value: 42, HasValue: false}, "0000000000000000")
	checkSafeNullable(t, "datetime-present", memorypack.SafeNullable[memorypack.DateTime]{Value: dt, HasValue: true}, "0100000000000000f2efd88d7e29dd48")
	checkSafeNullable(t, "timespan-present", memorypack.SafeNullable[memorypack.TimeSpan]{Value: ts, HasValue: true}, "01000000000000008720f279b78fffff")
	checkSafeNullable(
		t,
		"guid-present",
		memorypack.SafeNullable[memorypack.Guid]{Value: g, HasValue: true},
		"0100000000000000000000000000000033221100554477668899aabbccddeeff",
	)
	checkSafeNullable(
		t,
		"guid-null-ignores-value",
		memorypack.SafeNullable[memorypack.Guid]{Value: g, HasValue: false},
		"0000000000000000000000000000000000000000000000000000000000000000",
	)
	checkSafeNullable(
		t,
		"decimal-present",
		memorypack.SafeNullable[memorypack.Decimal]{Value: dec, HasValue: true},
		"010000000000000000000000000000000000040000000000bccc5b0700000000",
	)
	checkSafeNullable(
		t,
		"net10-dto-present",
		memorypack.SafeNullable[memorypack.Net10DateTimeOffset]{Value: net10, HasValue: true},
		"01000000000000000000000000000000d4feffff000000008048c606042bdd08",
	)
	checkSafeNullable(
		t,
		"unity-dto-present",
		memorypack.SafeNullable[memorypack.UnityDateTimeOffset]{Value: unity, HasValue: true},
		"010000000000000000000000000000008048c606042bdd08d4fe000000000000",
	)
	checkSafeNullable(
		t,
		"empty-unmanaged-present",
		memorypack.SafeNullable[safeNullableEmptyUnmanaged]{HasValue: true},
		"0100",
	)
	checkSafeNullable(
		t,
		"empty-unmanaged-null",
		memorypack.SafeNullable[safeNullableEmptyUnmanaged]{HasValue: false},
		"0000",
	)

	// Struct with SafeNullable[Guid] + trailing sentinel proves exact 32-byte consumption.
	type envelope struct {
		ID       memorypack.SafeNullable[memorypack.Guid]
		Sentinel int32
	}
	for _, item := range []envelope{
		{ID: memorypack.SafeNullable[memorypack.Guid]{Value: g, HasValue: true}, Sentinel: 0x13572468},
		{ID: memorypack.SafeNullable[memorypack.Guid]{HasValue: false}, Sentinel: 0x24681357},
	} {
		wire, serErr := memorypack.Serialize(item)
		if serErr != nil {
			t.Fatalf("Serialize envelope: %v", serErr)
		}
		if len(wire) != 1+32+4 {
			t.Fatalf("envelope wire len = %d, want 37", len(wire))
		}
		r := memorypack.NewReader(wire)
		decoded := envelope{ID: memorypack.SafeNullable[memorypack.Guid]{Value: g, HasValue: true}}
		if serErr = r.ReadValue(&decoded); serErr != nil || decoded != item || r.Remaining() != 0 {
			t.Fatalf("envelope decode = %+v remaining=%d err=%v, want %+v", decoded, r.Remaining(), serErr, item)
		}
	}
}

func checkSafeNullable[T comparable](t *testing.T, name string, input memorypack.SafeNullable[T], wantHex string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		wantWire := mustDecodeHex(t, wantHex)
		gotWire, err := memorypack.Serialize(input)
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		if !bytes.Equal(gotWire, wantWire) {
			t.Fatalf("wire = %x, want %x", gotWire, wantWire)
		}
		r := memorypack.NewReader(gotWire)
		var decoded memorypack.SafeNullable[T]
		if err = r.ReadValue(&decoded); err != nil {
			t.Fatalf("ReadValue: %v", err)
		}
		expected := input
		if !expected.HasValue {
			var zero T
			expected.Value = zero
		}
		if decoded != expected || r.Remaining() != 0 {
			t.Fatalf("decoded = %+v remaining=%d, want %+v", decoded, r.Remaining(), expected)
		}
	})
}

func TestSafeNullablePaddingFlagsAndErrorPreservation(t *testing.T) {
	g, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}

	// First byte 0 means null; any non-zero first byte (0x01, 0x02, 0xff) means present.
	// Bytes after header[0] are ignored, both sections are consumed, and trailing bytes remain unread.
	for _, flag := range []byte{0x01, 0x02, 0xff} {
		wire := []byte{flag, 0xaa, 0xbb, 0xcc, 0x2a, 0x00, 0x00, 0x00, 0x4d}
		r := memorypack.NewReader(wire)
		var intVal memorypack.SafeNullable[int32]
		if err = r.ReadValue(&intVal); err != nil || !intVal.HasValue || intVal.Value != 42 || r.Remaining() != 1 {
			t.Fatalf("flag 0x%02x decode = %+v remaining=%d err=%v", flag, intVal, r.Remaining(), err)
		}
		if b, readErr := r.ReadByte(); readErr != nil || b != 0x4d {
			t.Fatalf("flag 0x%02x trailing byte = 0x%02x err=%v, want 0x4d", flag, b, readErr)
		}
	}

	// Null with non-zero bytes in header[1:] and non-zero payload clears destination and leaves trailing byte.
	nullDirty := []byte{0x00, 0xaa, 0xbb, 0xcc, 0xde, 0xad, 0xbe, 0xef, 0x4d}
	r := memorypack.NewReader(nullDirty)
	intVal := memorypack.SafeNullable[int32]{Value: 99, HasValue: true}
	if err = r.ReadValue(&intVal); err != nil || intVal.HasValue || intVal.Value != 0 || r.Remaining() != 1 {
		t.Fatalf("dirty null decode = %+v remaining=%d err=%v", intVal, r.Remaining(), err)
	}
	if b, readErr := r.ReadByte(); readErr != nil || b != 0x4d {
		t.Fatalf("dirty null trailing byte = 0x%02x err=%v, want 0x4d", b, readErr)
	}

	// Non-zero first byte also denotes present for unmanaged structs such as Guid.
	presentGuidWire := mustDecodeHex(t, "0100000000000000000000000000000033221100554477668899aabbccddeeff")
	for _, flag := range []byte{0x02, 0xff} {
		wire := append([]byte(nil), presentGuidWire...)
		wire[0] = flag
		wire = append(wire, 0x4d)
		r = memorypack.NewReader(wire)
		var decoded memorypack.SafeNullable[memorypack.Guid]
		if err = r.ReadValue(&decoded); err != nil || !decoded.HasValue || decoded.Value != g || r.Remaining() != 1 {
			t.Fatalf("Guid flag 0x%02x decode = %+v remaining=%d err=%v", flag, decoded, r.Remaining(), err)
		}
	}
}

func TestSafeNullableTruncationAndNilReceiver(t *testing.T) {
	g, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	presentGuidWire := mustDecodeHex(t, "0100000000000000000000000000000033221100554477668899aabbccddeeff")
	initial := memorypack.SafeNullable[memorypack.Guid]{Value: g, HasValue: true}
	nullGuidWire := make([]byte, 32)
	for _, sample := range [][]byte{presentGuidWire, nullGuidWire} {
		for length := range sample {
			dst := initial
			if err = memorypack.Deserialize(sample[:length], &dst); err == nil {
				t.Errorf("accepted truncated SafeNullable[Guid] of length %d", length)
			}
			if dst != initial {
				t.Fatalf("truncated SafeNullable[Guid] at %d mutated destination", length)
			}
		}
	}

	var nilDst *memorypack.SafeNullable[int32]
	if err = nilDst.UnmarshalMemoryPack(memorypack.NewReader(make([]byte, 8))); err == nil {
		t.Error("nil SafeNullable receiver accepted UnmarshalMemoryPack")
	}
}

func TestSafeNullableNamedScalarWithFormatter(t *testing.T) {
	const id safeNullableCustomScalar = 42
	presentWire := mustDecodeHex(t, "010000002a000000")
	nullWire := make([]byte, 8)

	for _, tc := range []struct {
		name    string
		present bool
		wire    []byte
		wantVal safeNullableCustomScalar
	}{
		{name: "present", present: true, wire: presentWire, wantVal: id},
		{name: "null", present: false, wire: nullWire, wantVal: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := memorypack.SafeNullable[safeNullableCustomScalar]{Value: id, HasValue: tc.present}
			got, err := memorypack.Serialize(in)
			if err != nil || !bytes.Equal(got, tc.wire) {
				t.Fatalf("Serialize = %x err=%v, want %x", got, err, tc.wire)
			}
			dst := memorypack.SafeNullable[safeNullableCustomScalar]{Value: 17, HasValue: !tc.present}
			r := memorypack.NewReader(append(bytes.Clone(tc.wire), 0x6d))
			if err = r.ReadValue(&dst); err != nil {
				t.Fatalf("ReadValue: %v", err)
			}
			want := memorypack.SafeNullable[safeNullableCustomScalar]{Value: tc.wantVal, HasValue: tc.present}
			if dst != want || r.Remaining() != 1 {
				t.Fatalf("decoded = %+v remaining=%d, want %+v and 1 remaining", dst, r.Remaining(), want)
			}
			if b, readErr := r.ReadByte(); readErr != nil || b != 0x6d {
				t.Fatalf("trailing byte = 0x%02x err=%v, want 0x6d", b, readErr)
			}
		})
	}
}

type float32BitCase struct {
	name    string
	bits    uint32
	wireHex string
}

func TestSafeNullableFloat32BitPreservation(t *testing.T) {
	cases := []float32BitCase{
		{name: "positive-snan", bits: 0x7f800001, wireHex: "010000000100807f"},
		{name: "negative-snan", bits: 0xffa12345, wireHex: "010000004523a1ff"},
		{name: "quiet-nan-control", bits: 0x7fc00001, wireHex: "010000000100c07f"},
		{name: "negative-zero-control", bits: 0x80000000, wireHex: "0100000000000080"},
	}

	for _, tc := range cases {
		t.Run("float32/"+tc.name, func(t *testing.T) {
			checkFloat32WriteAndRead[float32](t, tc)
		})
		t.Run("named-float32/"+tc.name, func(t *testing.T) {
			checkFloat32WriteAndRead[safeNullableNamedFloat32](t, tc)
		})
	}
}

func checkFloat32WriteAndRead[T ~float32](t *testing.T, tc float32BitCase) {
	t.Helper()
	wantWire := mustDecodeHex(t, tc.wireHex)

	t.Run("write", func(t *testing.T) {
		val := T(math.Float32frombits(tc.bits))
		gotWire, err := memorypack.Serialize(memorypack.SafeNullable[T]{Value: val, HasValue: true})
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		if !bytes.Equal(gotWire, wantWire) {
			t.Fatalf("write wire = %x, want %x", gotWire, wantWire)
		}
	})

	t.Run("read", func(t *testing.T) {
		r := memorypack.NewReader(append(bytes.Clone(wantWire), 0x4d))
		var decoded memorypack.SafeNullable[T]
		if err := r.ReadValue(&decoded); err != nil {
			t.Fatalf("ReadValue: %v", err)
		}
		gotBits := math.Float32bits(float32(decoded.Value))
		if !decoded.HasValue || gotBits != tc.bits || r.Remaining() != 1 {
			t.Fatalf("read = HasValue:%v bits:0x%08x remaining:%d, want true 0x%08x 1", decoded.HasValue, gotBits, r.Remaining(), tc.bits)
		}
	})
}

func TestSafeNullableUnsupportedElementTypes(t *testing.T) {
	type regularStruct struct{ X int32 }

	checkSafeNullableRejected[string](t, "string")
	checkSafeNullableRejected[[]byte](t, "byte-slice")
	checkSafeNullableRejected[[4]byte](t, "fixed-array")
	checkSafeNullableRejected[*int32](t, "pointer")
	checkSafeNullableRejected[any](t, "interface")
	checkSafeNullableRejected[regularStruct](t, "regular-struct")
	checkSafeNullableRejected[safeNullableInvalidUnmanaged](t, "invalid-unmanaged")
	checkSafeNullableRejected[safeNullableCustomUnmanaged](t, "custom-formatter-unmanaged")
	checkSafeNullableRejected[memorypack.SafeNullable[int32]](t, "nested-safe-nullable")
}

func checkSafeNullableRejected[T any](t *testing.T, name string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var zero memorypack.SafeNullable[T]
		if _, err := memorypack.Serialize(zero); err == nil {
			t.Errorf("Serialize(SafeNullable[%s]) unexpectedly succeeded", name)
		}
		if err := memorypack.Deserialize(make([]byte, 64), &zero); err == nil {
			t.Errorf("Deserialize(SafeNullable[%s]) unexpectedly succeeded", name)
		}
	})
}

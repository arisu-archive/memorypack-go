package memorypack_test

import (
	"bytes"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

type decimalCase struct {
	name    string
	bits    [4]int32
	wireHex string
	wantStr string
	wantNeg bool
	wantSc  uint8
}

func TestDecimalWireAndBits(t *testing.T) {
	cases := []decimalCase{
		{
			name:    "positive-trailing-zeros",
			bits:    [4]int32{123456700, 0, 0, 0x00040000},
			wireHex: "0000040000000000bccc5b0700000000",
			wantStr: "12345.6700",
			wantNeg: false,
			wantSc:  4,
		},
		{
			name:    "negative-trailing-zeros",
			bits:    [4]int32{123456700, 0, 0, -0x7ffc0000},
			wireHex: "0000048000000000bccc5b0700000000",
			wantStr: "-12345.6700",
			wantNeg: true,
			wantSc:  4,
		},
		{
			name:    "negative-zero-scale-2",
			bits:    [4]int32{0, 0, 0, -0x7ffe0000},
			wireHex: "00000280000000000000000000000000",
			wantStr: "-0.00",
			wantNeg: true,
			wantSc:  2,
		},
		{
			name:    "max-value",
			bits:    [4]int32{-1, -1, -1, 0},
			wireHex: "00000000ffffffffffffffffffffffff",
			wantStr: "79228162514264337593543950335",
			wantNeg: false,
			wantSc:  0,
		},
		{
			name:    "min-positive-scale-28",
			bits:    [4]int32{1, 0, 0, 28 << 16},
			wireHex: "00001c00000000000100000000000000",
			wantStr: "0.0000000000000000000000000001",
			wantNeg: false,
			wantSc:  28,
		},
		{
			name:    "asymmetric-96-bit",
			bits:    [4]int32{0x11223344, 0x55667788, 0x09abcdef, 0x00020000},
			wireHex: "00000200efcdab094433221188776655",
			wantStr: "29930639036007664683845025.96",
			wantNeg: false,
			wantSc:  2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkDecimalCase(t, tc)
		})
	}
}

func checkDecimalCase(t *testing.T, tc decimalCase) {
	t.Helper()
	d, err := memorypack.DecimalFromBits(tc.bits)
	if err != nil {
		t.Fatalf("DecimalFromBits(%v): %v", tc.bits, err)
	}
	if !d.Valid() {
		t.Fatalf("Decimal.Valid() = false for %+v", d)
	}
	if d.Bits() != tc.bits {
		t.Fatalf("Bits() = %v, want %v", d.Bits(), tc.bits)
	}
	if d.IsNegative() != tc.wantNeg || d.Scale() != tc.wantSc {
		t.Fatalf("IsNegative=%v Scale=%d, want %v %d", d.IsNegative(), d.Scale(), tc.wantNeg, tc.wantSc)
	}
	if d.String() != tc.wantStr {
		t.Fatalf("String() = %q, want %q", d.String(), tc.wantStr)
	}

	wantWire := mustDecodeHex(t, tc.wireHex)
	gotWire, err := memorypack.Serialize(d)
	if err != nil {
		t.Fatalf("Serialize(Decimal): %v", err)
	}
	if !bytes.Equal(gotWire, wantWire) {
		t.Fatalf("wire = %x, want %x", gotWire, wantWire)
	}

	reader := memorypack.NewReader(gotWire)
	var decoded memorypack.Decimal
	if err = reader.ReadValue(&decoded); err != nil {
		t.Fatalf("ReadValue(Decimal): %v", err)
	}
	if decoded != d || reader.Remaining() != 0 {
		t.Fatalf("decoded = %+v (remaining %d), want %+v", decoded, reader.Remaining(), d)
	}
}

func TestDecimalNullableAndValidation(t *testing.T) {
	d, err := memorypack.DecimalFromBits([4]int32{123456700, 0, 0, 0x00040000})
	if err != nil {
		t.Fatal(err)
	}

	// *Decimal matches C# decimal? (8-byte header + 16-byte payload = 24 bytes).
	type holder struct {
		Opt      *memorypack.Decimal
		Sentinel int32
	}
	wantPresent := mustDecodeHex(t, "0201000000000000000000040000000000bccc5b070000000078563412")
	gotPresent, err := memorypack.Serialize(holder{Opt: &d, Sentinel: 0x12345678})
	if err != nil {
		t.Fatalf("Serialize present *Decimal: %v", err)
	}
	if !bytes.Equal(gotPresent, wantPresent) {
		t.Fatalf("present *Decimal = %x, want %x", gotPresent, wantPresent)
	}
	r := memorypack.NewReader(gotPresent)
	var decodedPresent holder
	if err = r.ReadValue(&decodedPresent); err != nil {
		t.Fatalf("ReadValue present *Decimal: %v", err)
	}
	if decodedPresent.Opt == nil || *decodedPresent.Opt != d || decodedPresent.Sentinel != 0x12345678 || r.Remaining() != 0 {
		t.Fatalf("decoded present = %+v, remaining=%d", decodedPresent, r.Remaining())
	}

	wantNil := mustDecodeHex(t, "0200000000000000000000000000000000000000000000000078563412")
	gotNil, err := memorypack.Serialize(holder{Opt: nil, Sentinel: 0x12345678})
	if err != nil {
		t.Fatalf("Serialize nil *Decimal: %v", err)
	}
	if !bytes.Equal(gotNil, wantNil) {
		t.Fatalf("nil *Decimal = %x, want %x", gotNil, wantNil)
	}

	// DecimalFromBits rejects invalid scale (>28) and reserved flag bits.
	invalidFlags := []int32{
		29 << 16,
		255 << 16,
		0x00000001,
		0x00008000,
		0x01000000,
		0x40000000,
	}
	for _, flags := range invalidFlags {
		if _, err = memorypack.DecimalFromBits([4]int32{0, 0, 0, flags}); err == nil {
			t.Errorf("DecimalFromBits accepted invalid flags 0x%08x", uint32(flags))
		}
	}

	// Wire roundtrip preserves raw Decimal values even with non-canonical flags.
	raw := memorypack.Decimal{Flags: 0x001d0001, Hi32: 7, Lo64: 9}
	if raw.Valid() {
		t.Fatal("raw invalid Decimal unexpectedly reported Valid()")
	}
	rawBytes, err := memorypack.Serialize(raw)
	if err != nil {
		t.Fatalf("Serialize raw Decimal: %v", err)
	}
	var roundtripped memorypack.Decimal
	if err = memorypack.Deserialize(rawBytes, &roundtripped); err != nil {
		t.Fatalf("Deserialize raw Decimal: %v", err)
	}
	if roundtripped != raw {
		t.Fatalf("raw Decimal roundtrip = %+v, want %+v", roundtripped, raw)
	}
}

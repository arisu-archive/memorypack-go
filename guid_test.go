package memorypack_test

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

type unmanagedFlagGuid struct {
	Flag bool
	ID   memorypack.Guid
}

func (unmanagedFlagGuid) MemoryPackUnmanaged() {}

func mustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex %q: %v", s, err)
	}
	return b
}

func TestGuidWireAndParse(t *testing.T) {
	const canonical = "00112233-4455-6677-8899-aabbccddeeff"
	wantWire := mustDecodeHex(t, "33221100554477668899aabbccddeeff")

	g, err := memorypack.ParseGuid(canonical)
	if err != nil {
		t.Fatalf("ParseGuid(%q): %v", canonical, err)
	}
	if g.String() != canonical {
		t.Fatalf("Guid.String() = %q, want %q", g.String(), canonical)
	}

	upper, err := memorypack.ParseGuid("00112233-4455-6677-8899-AABBCCDDEEFF")
	if err != nil || upper != g {
		t.Fatalf("ParseGuid uppercase = %+v, err=%v; want %+v", upper, err, g)
	}

	got, err := memorypack.Serialize(g)
	if err != nil {
		t.Fatalf("Serialize(Guid): %v", err)
	}
	if !bytes.Equal(got, wantWire) {
		t.Fatalf("Serialize(Guid) = %x, want %x", got, wantWire)
	}

	reader := memorypack.NewReader(got)
	var decoded memorypack.Guid
	if err = reader.ReadValue(&decoded); err != nil {
		t.Fatalf("ReadValue(Guid): %v", err)
	}
	if decoded != g || reader.Remaining() != 0 {
		t.Fatalf("decoded = %+v (remaining %d), want %+v", decoded, reader.Remaining(), g)
	}

	// Swapping the first four bytes must produce a different Guid.
	swapped := append([]byte(nil), wantWire...)
	swapped[0], swapped[1], swapped[2], swapped[3] = swapped[3], swapped[2], swapped[1], swapped[0]
	var swappedDecoded memorypack.Guid
	if err = memorypack.Deserialize(swapped, &swappedDecoded); err != nil {
		t.Fatalf("Deserialize swapped Guid: %v", err)
	}
	if swappedDecoded == g {
		t.Fatalf("swapping first four bytes unexpectedly decoded to same Guid %s", swappedDecoded)
	}

	// Zero Guid.
	var zero memorypack.Guid
	if zero.String() != "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("zero Guid string = %q", zero.String())
	}
}

func TestGuidNullableSliceAndAlignment(t *testing.T) {
	g, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}

	type nullableHolder struct {
		Opt      *memorypack.Guid
		Sentinel int32
	}

	// *Guid matches C# Guid? (4-byte header + 16-byte payload = 20 bytes).
	wantPresent := mustDecodeHex(t, "020100000033221100554477668899aabbccddeeff78563412")
	gotPresent, err := memorypack.Serialize(nullableHolder{Opt: &g, Sentinel: 0x12345678})
	if err != nil {
		t.Fatalf("Serialize present *Guid: %v", err)
	}
	if !bytes.Equal(gotPresent, wantPresent) {
		t.Fatalf("present *Guid holder = %x, want %x", gotPresent, wantPresent)
	}
	r := memorypack.NewReader(gotPresent)
	var decodedPresent nullableHolder
	if err = r.ReadValue(&decodedPresent); err != nil {
		t.Fatalf("ReadValue present *Guid: %v", err)
	}
	if decodedPresent.Opt == nil || *decodedPresent.Opt != g || decodedPresent.Sentinel != 0x12345678 || r.Remaining() != 0 {
		t.Fatalf("decoded present holder = %+v, remaining=%d", decodedPresent, r.Remaining())
	}

	wantNil := mustDecodeHex(t, "02000000000000000000000000000000000000000021436587")
	gotNil, err := memorypack.Serialize(nullableHolder{Opt: nil, Sentinel: -0x789abcdf})
	if err != nil {
		t.Fatalf("Serialize nil *Guid: %v", err)
	}
	if !bytes.Equal(gotNil, wantNil) {
		t.Fatalf("nil *Guid holder = %x, want %x", gotNil, wantNil)
	}
	r = memorypack.NewReader(gotNil)
	decodedNil := nullableHolder{Opt: &g}
	if err = r.ReadValue(&decodedNil); err != nil {
		t.Fatalf("ReadValue nil *Guid: %v", err)
	}
	if decodedNil.Opt != nil || decodedNil.Sentinel != -0x789abcdf || r.Remaining() != 0 {
		t.Fatalf("decoded nil holder = %+v, remaining=%d", decodedNil, r.Remaining())
	}

	// Slice of Guid: 4-byte count + packed 16-byte values.
	sliceWire, err := memorypack.Serialize([]memorypack.Guid{g, {}})
	if err != nil {
		t.Fatalf("Serialize []Guid: %v", err)
	}
	wantSlice := mustDecodeHex(t, "0200000033221100554477668899aabbccddeeff00000000000000000000000000000000")
	if !bytes.Equal(sliceWire, wantSlice) {
		t.Fatalf("[]Guid wire = %x, want %x", sliceWire, wantSlice)
	}

	// Unmanaged struct containing bool + Guid must pad 3 bytes to 4-byte alignment.
	wantAligned := mustDecodeHex(t, "0100000033221100554477668899aabbccddeeff")
	gotAligned, err := memorypack.Serialize(unmanagedFlagGuid{Flag: true, ID: g})
	if err != nil {
		t.Fatalf("Serialize(unmanagedFlagGuid): %v", err)
	}
	if !bytes.Equal(gotAligned, wantAligned) {
		t.Fatalf("unmanagedFlagGuid wire = %x, want %x", gotAligned, wantAligned)
	}
	var decodedAligned unmanagedFlagGuid
	if err = memorypack.Deserialize(gotAligned, &decodedAligned); err != nil || !decodedAligned.Flag || decodedAligned.ID != g {
		t.Fatalf("unmanagedFlagGuid decode = %+v err=%v", decodedAligned, err)
	}

	gotSinglePtr, err := memorypack.Serialize(&g)
	if err != nil {
		t.Fatalf("Serialize(&Guid): %v", err)
	}
	// Outer pointer to non-nil Guid is an address, not nullable wire header.
	if len(gotSinglePtr) != 16 {
		t.Fatalf("Serialize(&Guid) length = %d, want 16", len(gotSinglePtr))
	}
}

func TestParseGuidErrorsAndTruncation(t *testing.T) {
	badInputs := []string{
		"",
		"00112233445566778899aabbccddeeff",
		"{00112233-4455-6677-8899-aabbccddeeff}",
		"00112233-4455-6677-8899-aabbccddeef",
		"00112233-4455-6677-8899-aabbccddeeff0",
		"00112233_4455-6677-8899-aabbccddeeff",
		"00112233-4455-6677-8899-aabbccddeefg",
		" 0112233-4455-6677-8899-aabbccddeeff",
	}
	for _, input := range badInputs {
		if _, err := memorypack.ParseGuid(input); err == nil {
			t.Errorf("ParseGuid(%q) unexpectedly succeeded", input)
		}
	}

	valid := mustDecodeHex(t, "33221100554477668899aabbccddeeff")
	initial, err := memorypack.ParseGuid("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
	if err != nil {
		t.Fatal(err)
	}
	for length := range valid {
		dst := initial
		if err = memorypack.Deserialize(valid[:length], &dst); err == nil {
			t.Errorf("Deserialize accepted truncated Guid of length %d", length)
		}
		if dst != initial {
			t.Fatalf("truncated Guid decode at %d mutated destination", length)
		}
	}
}

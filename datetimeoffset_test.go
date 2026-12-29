package memorypack_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/arisu-archive/memorypack-go/v2"
)

func TestNet10DateTimeOffsetWireAndInterop(t *testing.T) {
	tNeg := time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("", -300*60))
	tPos := time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("", 540*60))

	net10Neg, err := memorypack.Net10DateTimeOffsetFromTime(tNeg)
	if err != nil {
		t.Fatalf("Net10DateTimeOffsetFromTime(-300): %v", err)
	}
	if net10Neg.RawOffsetMinutes != -300 || net10Neg.OffsetMinutes() != -300 {
		t.Fatalf("net10Neg offsets = raw:%d signed16:%d, want -300", net10Neg.RawOffsetMinutes, net10Neg.OffsetMinutes())
	}
	wantNegWire := mustDecodeHex(t, "d4feffff000000008048c606042bdd08")
	gotNegWire, err := memorypack.Serialize(net10Neg)
	if err != nil || !bytes.Equal(gotNegWire, wantNegWire) {
		t.Fatalf("Net10(-300) wire = %x err=%v, want %x", gotNegWire, err, wantNegWire)
	}

	net10Pos, err := memorypack.Net10DateTimeOffsetFromTime(tPos)
	if err != nil {
		t.Fatalf("Net10DateTimeOffsetFromTime(+540): %v", err)
	}
	wantPosWire := mustDecodeHex(t, "1c02000000000000809808ae8e2add08")
	gotPosWire, err := memorypack.Serialize(net10Pos)
	if err != nil || !bytes.Equal(gotPosWire, wantPosWire) {
		t.Fatalf("Net10(+540) wire = %x err=%v, want %x", gotPosWire, err, wantPosWire)
	}

	// Reading .NET 9 native DateTimeOffset (-300 with zero upper 16 bits, AND with
	// non-zero uninitialized padding in bytes 2..7) must still decode -300 minutes.
	for _, tc := range []struct {
		name string
		hex  string
	}{
		{name: "net9-zero-padding", hex: "d4fe0000000000008048c606042bdd08"},
		{name: "net9-nonzero-padding", hex: "d4feabcd123456788048c606042bdd08"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkNet9DateTimeOffsetRead(t, tc.hex, net10Neg.UTCTicks, tNeg)
		})
	}

	// *Net10DateTimeOffset matches C# Net10DateTimeOffset? (24 bytes).
	type holder struct {
		Opt      *memorypack.Net10DateTimeOffset
		Sentinel int32
	}
	wantNullable := mustDecodeHex(t, "020100000000000000d4feffff000000008048c606042bdd0878563412")
	gotNullable, err := memorypack.Serialize(holder{Opt: &net10Neg, Sentinel: 0x12345678})
	if err != nil || !bytes.Equal(gotNullable, wantNullable) {
		t.Fatalf("*Net10DateTimeOffset holder = %x err=%v, want %x", gotNullable, err, wantNullable)
	}
	r := memorypack.NewReader(gotNullable)
	var decodedHolder holder
	if err = r.ReadValue(&decodedHolder); err != nil || decodedHolder.Opt == nil || *decodedHolder.Opt != net10Neg || decodedHolder.Sentinel != 0x12345678 || r.Remaining() != 0 {
		t.Fatalf("decoded holder = %+v remaining=%d err=%v", decodedHolder, r.Remaining(), err)
	}
}

func checkNet9DateTimeOffsetRead(t *testing.T, wireHex string, wantUTCTicks int64, wantTime time.Time) {
	t.Helper()
	wire := mustDecodeHex(t, wireHex)
	r := memorypack.NewReader(wire)
	var decoded memorypack.Net10DateTimeOffset
	if err := r.ReadValue(&decoded); err != nil {
		t.Fatalf("ReadValue: %v", err)
	}
	if r.Remaining() != 0 {
		t.Fatalf("remaining = %d, want 0", r.Remaining())
	}
	utcTicks, offsetMin := decoded.Parts()
	if utcTicks != wantUTCTicks || offsetMin != -300 {
		t.Fatalf("Parts() = (%d, %d), want (%d, -300)", utcTicks, offsetMin, wantUTCTicks)
	}
	gotTime, err := decoded.Time()
	if err != nil {
		t.Fatalf("Time(): %v", err)
	}
	_, gotOffsetSec := gotTime.Zone()
	if !gotTime.Equal(wantTime) || gotOffsetSec != -300*60 {
		t.Fatalf("Time() = %s (offset %ds), want %s", gotTime.Format(time.RFC3339Nano), gotOffsetSec, wantTime.Format(time.RFC3339Nano))
	}
}

func TestUnityDateTimeOffsetWireAndInterop(t *testing.T) {
	tNeg := time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("", -300*60))
	tPos := time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("", 540*60))

	unityNeg, err := memorypack.UnityDateTimeOffsetFromTime(tNeg)
	if err != nil {
		t.Fatalf("UnityDateTimeOffsetFromTime(-300): %v", err)
	}
	wantNegWire := mustDecodeHex(t, "8048c606042bdd08d4fe000000000000")
	gotNegWire, err := memorypack.Serialize(unityNeg)
	if err != nil || !bytes.Equal(gotNegWire, wantNegWire) {
		t.Fatalf("Unity(-300) wire = %x err=%v, want %x", gotNegWire, err, wantNegWire)
	}

	unityPos, err := memorypack.UnityDateTimeOffsetFromTime(tPos)
	if err != nil {
		t.Fatalf("UnityDateTimeOffsetFromTime(+540): %v", err)
	}
	wantPosWire := mustDecodeHex(t, "809808ae8e2add081c02000000000000")
	gotPosWire, err := memorypack.Serialize(unityPos)
	if err != nil || !bytes.Equal(gotPosWire, wantPosWire) {
		t.Fatalf("Unity(+540) wire = %x err=%v, want %x", gotPosWire, err, wantPosWire)
	}

	// Non-zero tail padding in Unity wire bytes must be ignored and consumed cleanly.
	paddedWire := mustDecodeHex(t, "8048c606042bdd08d4fe112233445566")
	r := memorypack.NewReader(paddedWire)
	var decoded memorypack.UnityDateTimeOffset
	if err = r.ReadValue(&decoded); err != nil {
		t.Fatalf("ReadValue Unity with non-zero tail padding: %v", err)
	}
	if decoded != unityNeg || r.Remaining() != 0 {
		t.Fatalf("decoded = %+v remaining=%d, want %+v", decoded, r.Remaining(), unityNeg)
	}
	gotTime, err := decoded.Time()
	if err != nil {
		t.Fatalf("Unity.Time(): %v", err)
	}
	_, gotOffsetSec := gotTime.Zone()
	if !gotTime.Equal(tNeg) || gotOffsetSec != -300*60 {
		t.Fatalf("Unity.Time() = %s (offset %ds), want %s", gotTime.Format(time.RFC3339Nano), gotOffsetSec, tNeg.Format(time.RFC3339Nano))
	}

	// *UnityDateTimeOffset matches C# UnityDateTimeOffset? (24 bytes).
	type holder struct {
		Opt      *memorypack.UnityDateTimeOffset
		Sentinel int32
	}
	wantNullable := mustDecodeHex(t, "0201000000000000008048c606042bdd08d4fe00000000000078563412")
	gotNullable, err := memorypack.Serialize(holder{Opt: &unityNeg, Sentinel: 0x12345678})
	if err != nil || !bytes.Equal(gotNullable, wantNullable) {
		t.Fatalf("*UnityDateTimeOffset holder = %x err=%v, want %x", gotNullable, err, wantNullable)
	}
}

func TestDateTimeOffsetBoundsAndRawPreservation(t *testing.T) {
	midTicks := int64(638713154450000000)

	// Boundary offsets +-840 minutes succeed.
	for _, offset := range []int16{memorypack.MinOffsetMinutes, 0, memorypack.MaxOffsetMinutes} {
		n, err := memorypack.NewNet10DateTimeOffset(midTicks, offset)
		if err != nil {
			t.Fatalf("NewNet10DateTimeOffset(%d): %v", offset, err)
		}
		if _, err = n.Time(); err != nil {
			t.Fatalf("Net10(%d).Time(): %v", offset, err)
		}
		u, err := memorypack.NewUnityDateTimeOffset(midTicks, offset)
		if err != nil {
			t.Fatalf("NewUnityDateTimeOffset(%d): %v", offset, err)
		}
		if _, err = u.Time(); err != nil {
			t.Fatalf("Unity(%d).Time(): %v", offset, err)
		}
	}

	// Out-of-range offsets (+-841), UTC ticks, and local clock underflow/overflow fail.
	badPairs := [][2]int64{
		{midTicks, int64(memorypack.MinOffsetMinutes - 1)},
		{midTicks, int64(memorypack.MaxOffsetMinutes + 1)},
		{-1, 0},
		{memorypack.MaxDateTimeTicks + 1, 0},
		{0, -1},
		{memorypack.MaxDateTimeTicks, 1},
	}
	for _, pair := range badPairs {
		if _, err := memorypack.NewNet10DateTimeOffset(pair[0], int16(pair[1])); err == nil {
			t.Errorf("NewNet10DateTimeOffset(%d, %d) unexpectedly succeeded", pair[0], pair[1])
		}
		if _, err := memorypack.NewUnityDateTimeOffset(pair[0], int16(pair[1])); err == nil {
			t.Errorf("NewUnityDateTimeOffset(%d, %d) unexpectedly succeeded", pair[0], pair[1])
		}
	}

	// Non-whole-minute zone offset is rejected.
	oddZone := time.Date(2025, 1, 2, 3, 4, 5, 0, time.FixedZone("odd", 90))
	if _, err := memorypack.Net10DateTimeOffsetFromTime(oddZone); err == nil {
		t.Error("Net10DateTimeOffsetFromTime accepted non-whole-minute offset")
	}
	if _, err := memorypack.UnityDateTimeOffsetFromTime(oddZone); err == nil {
		t.Error("UnityDateTimeOffsetFromTime accepted non-whole-minute offset")
	}

	// Wire serialization preserves raw invalid values, while Time() validates.
	rawNet10 := memorypack.Net10DateTimeOffset{RawOffsetMinutes: 900, UTCTicks: -5}
	wire, err := memorypack.Serialize(rawNet10)
	if err != nil {
		t.Fatalf("Serialize raw Net10DateTimeOffset: %v", err)
	}
	var decoded memorypack.Net10DateTimeOffset
	if err = memorypack.Deserialize(wire, &decoded); err != nil || decoded != rawNet10 {
		t.Fatalf("raw Net10 roundtrip = %+v err=%v, want %+v", decoded, err, rawNet10)
	}
	if _, err = decoded.Time(); err == nil {
		t.Error("raw invalid Net10DateTimeOffset.Time() unexpectedly succeeded")
	}
}

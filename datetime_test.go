package memorypack_test

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/arisu-archive/memorypack-go/v2"
)

type dateTimeKindCase struct {
	name      string
	kind      memorypack.DateTimeKind
	wantFlags uint8
	wireHex   string
}

func TestDateTimeWireAndKinds(t *testing.T) {
	const ticks int64 = 638712345678901234
	cases := []dateTimeKindCase{
		{
			name:      "unspecified",
			kind:      memorypack.DateTimeKindUnspecified,
			wantFlags: 0,
			wireHex:   "f2efd88d7e29dd08",
		},
		{
			name:      "utc",
			kind:      memorypack.DateTimeKindUTC,
			wantFlags: 1,
			wireHex:   "f2efd88d7e29dd48",
		},
		{
			name:      "local",
			kind:      memorypack.DateTimeKindLocal,
			wantFlags: 2,
			wireHex:   "f2efd88d7e29dd88",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkDateTimeKindCase(t, ticks, tc)
		})
	}

	// Raw flag 3 (C# local ambiguous DST) preserves all 64 wire bits and reports KindLocal.
	ambiguous := memorypack.DateTime(uint64(ticks) | (uint64(3) << 62))
	if ambiguous.Flags() != 3 || ambiguous.Kind() != memorypack.DateTimeKindLocal || ambiguous.Ticks() != ticks {
		t.Fatalf("ambiguous DST DateTime = flags=%d kind=%d ticks=%d", ambiguous.Flags(), ambiguous.Kind(), ambiguous.Ticks())
	}
	ambWire, err := memorypack.Serialize(ambiguous)
	if err != nil {
		t.Fatalf("Serialize ambiguous DateTime: %v", err)
	}
	var ambDecoded memorypack.DateTime
	if err = memorypack.Deserialize(ambWire, &ambDecoded); err != nil || ambDecoded != ambiguous {
		t.Fatalf("roundtrip ambiguous DateTime = %x err=%v, want %x", uint64(ambDecoded), err, uint64(ambiguous))
	}
}

func checkDateTimeKindCase(t *testing.T, ticks int64, tc dateTimeKindCase) {
	t.Helper()
	dt, err := memorypack.NewDateTime(ticks, tc.kind)
	if err != nil {
		t.Fatalf("NewDateTime: %v", err)
	}
	gotTicks, gotKind := dt.Parts()
	if gotTicks != ticks || gotKind != tc.kind || dt.Flags() != tc.wantFlags {
		t.Fatalf("Parts/Flags = (%d, %d, %d), want (%d, %d, %d)", gotTicks, gotKind, dt.Flags(), ticks, tc.kind, tc.wantFlags)
	}
	wantWire := mustDecodeHex(t, tc.wireHex)
	gotWire, err := memorypack.Serialize(dt)
	if err != nil {
		t.Fatalf("Serialize(DateTime): %v", err)
	}
	if !bytes.Equal(gotWire, wantWire) {
		t.Fatalf("wire = %x, want %x", gotWire, wantWire)
	}
	r := memorypack.NewReader(gotWire)
	var decoded memorypack.DateTime
	if err = r.ReadValue(&decoded); err != nil {
		t.Fatalf("ReadValue(DateTime): %v", err)
	}
	if decoded != dt || r.Remaining() != 0 {
		t.Fatalf("decoded = %x (remaining %d), want %x", uint64(decoded), r.Remaining(), uint64(dt))
	}
}

func TestDateTimeTimeConversion(t *testing.T) {
	timestamps := []time.Time{
		time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(1969, 12, 31, 23, 59, 59, 999999900, time.UTC),
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2025, 1, 2, 3, 4, 5, 123456700, time.UTC),
		time.Date(9999, 12, 31, 23, 59, 59, 999999900, time.UTC),
	}
	for _, ts := range timestamps {
		dt, err := memorypack.DateTimeFromUTC(ts)
		if err != nil {
			t.Fatalf("DateTimeFromUTC(%s): %v", ts.Format(time.RFC3339Nano), err)
		}
		back, err := dt.UTC()
		if err != nil {
			t.Fatalf("DateTime.UTC(): %v", err)
		}
		if !back.Equal(ts) || back.Location() != time.UTC {
			t.Fatalf("UTC roundtrip = %s, want %s", back.Format(time.RFC3339Nano), ts.Format(time.RFC3339Nano))
		}
	}

	// Range and kind validation errors.
	if _, err := memorypack.NewDateTime(-1, memorypack.DateTimeKindUTC); err == nil {
		t.Error("NewDateTime accepted negative ticks")
	}
	if _, err := memorypack.NewDateTime(memorypack.MaxDateTimeTicks+1, memorypack.DateTimeKindUTC); err == nil {
		t.Error("NewDateTime accepted ticks > MaxDateTimeTicks")
	}
	if _, err := memorypack.NewDateTime(0, memorypack.DateTimeKind(3)); err == nil {
		t.Error("NewDateTime accepted invalid kind 3")
	}
	if _, err := memorypack.DateTimeFromUTC(time.Date(0, 12, 31, 23, 59, 59, 999999900, time.UTC)); err == nil {
		t.Error("DateTimeFromUTC accepted year 0")
	}
	if _, err := memorypack.DateTimeFromUTC(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Error("DateTimeFromUTC accepted year 10000")
	}
	nonUTC, err := memorypack.NewDateTime(100, memorypack.DateTimeKindUnspecified)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = nonUTC.UTC(); err == nil {
		t.Error("UTC() accepted DateTimeKindUnspecified")
	}
	rawOutOfRange := memorypack.DateTime(uint64(memorypack.MaxDateTimeTicks+1) | (uint64(1) << 62))
	if _, err = rawOutOfRange.UTC(); err == nil {
		t.Error("UTC() accepted out-of-range raw ticks")
	}
}

func TestDateTimeNullable(t *testing.T) {
	// Nullable[DateTime] and *DateTime match C# DateTime? (16 bytes).
	utcDT, err := memorypack.NewDateTime(638712345678901234, memorypack.DateTimeKindUTC)
	if err != nil {
		t.Fatal(err)
	}
	wantNullable := mustDecodeHex(t, "0100000000000000f2efd88d7e29dd48")
	gotNullable, err := memorypack.Serialize(memorypack.Nullable[memorypack.DateTime]{Value: utcDT, HasValue: true})
	if err != nil || !bytes.Equal(gotNullable, wantNullable) {
		t.Fatalf("Nullable[DateTime] = %x err=%v, want %x", gotNullable, err, wantNullable)
	}

	type holder struct {
		Opt      *memorypack.DateTime
		Sentinel int32
	}
	gotHolder, err := memorypack.Serialize(holder{Opt: &utcDT, Sentinel: 0x11223344})
	if err != nil {
		t.Fatalf("Serialize holder: %v", err)
	}
	r := memorypack.NewReader(gotHolder)
	var decoded holder
	if err = r.ReadValue(&decoded); err != nil || decoded.Opt == nil || *decoded.Opt != utcDT || decoded.Sentinel != 0x11223344 || r.Remaining() != 0 {
		t.Fatalf("holder decode = %+v remaining=%d err=%v", decoded, r.Remaining(), err)
	}
}

func TestTimeSpanWireAndDuration(t *testing.T) {
	pos := memorypack.TimeSpan(123456789012345)
	neg := memorypack.TimeSpan(-123456789012345)

	wantPos := mustDecodeHex(t, "79df0d8648700000")
	wantNeg := mustDecodeHex(t, "8720f279b78fffff")

	gotPos, err := memorypack.Serialize(pos)
	if err != nil || !bytes.Equal(gotPos, wantPos) {
		t.Fatalf("TimeSpan pos wire = %x err=%v, want %x", gotPos, err, wantPos)
	}
	gotNeg, err := memorypack.Serialize(neg)
	if err != nil || !bytes.Equal(gotNeg, wantNeg) {
		t.Fatalf("TimeSpan neg wire = %x err=%v, want %x", gotNeg, err, wantNeg)
	}

	// Extreme signed 64-bit ticks roundtrip intact.
	for _, extreme := range []memorypack.TimeSpan{math.MinInt64, math.MaxInt64, 0} {
		data, serErr := memorypack.Serialize(extreme)
		if serErr != nil {
			t.Fatalf("Serialize(%d): %v", extreme, serErr)
		}
		var out memorypack.TimeSpan
		if serErr = memorypack.Deserialize(data, &out); serErr != nil || out != extreme {
			t.Fatalf("roundtrip(%d) = %d err=%v", extreme, out, serErr)
		}
	}

	// Duration conversions and overflow guards.
	dur := -3*time.Hour - 4*time.Minute - 5*time.Second - 600*time.Nanosecond
	ts := memorypack.TimeSpanFromDuration(dur)
	if ts.Ticks() != int64(dur)/100 {
		t.Fatalf("TimeSpanFromDuration ticks = %d, want %d", ts.Ticks(), int64(dur)/100)
	}
	back, err := ts.Duration()
	if err != nil || back != dur {
		t.Fatalf("Duration() = %v err=%v, want %v", back, err, dur)
	}

	maxDurTicks := memorypack.TimeSpan(math.MaxInt64 / 100)
	if _, err = maxDurTicks.Duration(); err != nil {
		t.Fatalf("max duration ticks failed: %v", err)
	}
	if _, err = (maxDurTicks + 1).Duration(); err == nil {
		t.Error("Duration() accepted maxDurationTicks + 1")
	}
	minDurTicks := memorypack.TimeSpan(math.MinInt64 / 100)
	if _, err = minDurTicks.Duration(); err != nil {
		t.Fatalf("min duration ticks failed: %v", err)
	}
	if _, err = (minDurTicks - 1).Duration(); err == nil {
		t.Error("Duration() accepted minDurationTicks - 1")
	}

	// Nullable[TimeSpan] matches C# TimeSpan? (16 bytes).
	wantNullableNeg := mustDecodeHex(t, "01000000000000008720f279b78fffff")
	gotNullableNeg, err := memorypack.Serialize(memorypack.Nullable[memorypack.TimeSpan]{Value: neg, HasValue: true})
	if err != nil || !bytes.Equal(gotNullableNeg, wantNullableNeg) {
		t.Fatalf("Nullable[TimeSpan] = %x err=%v, want %x", gotNullableNeg, err, wantNullableNeg)
	}
}

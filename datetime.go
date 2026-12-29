package memorypack

import (
	"fmt"
	"math"
	"time"
)

const (
	// TicksPerSecond is the number of .NET 100-nanosecond ticks in one second.
	TicksPerSecond int64 = 10_000_000
	// MaxDateTimeTicks is the maximum valid .NET DateTime tick count
	// (9999-12-31T23:59:59.9999999).
	MaxDateTimeTicks int64 = 3_155_378_975_999_999_999

	// DateTimeKindUnspecified indicates the time is neither UTC nor local.
	DateTimeKindUnspecified DateTimeKind = 0
	// DateTimeKindUTC indicates the time is Coordinated Universal Time.
	DateTimeKindUTC DateTimeKind = 1
	// DateTimeKindLocal indicates the time is local time.
	DateTimeKindLocal DateTimeKind = 2

	nanosecondsPerTick     int64  = 100
	unixEpochSeconds       int64  = 62_135_596_800
	maxDateTimeUnixSeconds int64  = 253_402_300_799
	dateTimeKindShift             = 62
	dateTimeTicksMask      uint64 = (1 << dateTimeKindShift) - 1
	minDurationTicks       int64  = math.MinInt64 / nanosecondsPerTick
	maxDurationTicks       int64  = math.MaxInt64 / nanosecondsPerTick
)

// DateTimeKind identifies whether a DateTime represents an unspecified, UTC, or
// local clock value.
type DateTimeKind uint8

// DateTime represents C# System.DateTime as a 64-bit unsigned scalar holding
// 62 bits of 100-nanosecond ticks since 0001-01-01T00:00:00 and 2 high flag
// bits encoding DateTimeKind. Wire serialization preserves all 64 raw bits.
type DateTime uint64

// TimeSpan represents C# System.TimeSpan as signed 100-nanosecond ticks.
type TimeSpan int64

// NewDateTime constructs a DateTime from ticks and kind, validating that ticks
// is in [0, MaxDateTimeTicks] and kind is Unspecified, UTC, or Local.
func NewDateTime(ticks int64, kind DateTimeKind) (DateTime, error) {
	if ticks < 0 || ticks > MaxDateTimeTicks {
		return 0, fmt.Errorf("datetime ticks %d out of range [0, %d]", ticks, MaxDateTimeTicks)
	}
	if kind > DateTimeKindLocal {
		return 0, fmt.Errorf("invalid datetime kind: %d", kind)
	}
	return DateTime(uint64(ticks) | (uint64(kind) << dateTimeKindShift)), nil
}

// DateTimeFromUTC converts t.UTC() to a DateTime with DateTimeKindUTC,
// truncating sub-100-nanosecond precision toward zero.
func DateTimeFromUTC(t time.Time) (DateTime, error) {
	ticks, err := utcTimeToTicks(t.UTC())
	if err != nil {
		return 0, err
	}
	return NewDateTime(ticks, DateTimeKindUTC)
}

// Ticks returns the 62-bit tick count stored in d.
func (d DateTime) Ticks() int64 {
	return int64(uint64(d) & dateTimeTicksMask)
}

// Flags returns the raw 2-bit flag field stored in the top two bits of d.
func (d DateTime) Flags() uint8 {
	return uint8(uint64(d) >> dateTimeKindShift)
}

// Kind returns the DateTimeKind corresponding to d's flag bits. Raw flag value
// 3 (C# local ambiguous DST) maps to DateTimeKindLocal, matching C# DateTime.
func (d DateTime) Kind() DateTimeKind {
	switch d.Flags() {
	case 0:
		return DateTimeKindUnspecified
	case 1:
		return DateTimeKindUTC
	default:
		return DateTimeKindLocal
	}
}

// Parts decomposes d into its tick count and DateTimeKind.
func (d DateTime) Parts() (int64, DateTimeKind) {
	return d.Ticks(), d.Kind()
}

// UTC converts a UTC DateTime to time.Time. It returns an error if d's kind is
// not DateTimeKindUTC or if its tick count exceeds MaxDateTimeTicks.
func (d DateTime) UTC() (time.Time, error) {
	if d.Kind() != DateTimeKindUTC {
		return time.Time{}, fmt.Errorf("cannot convert DateTime with kind %d to UTC time.Time", d.Kind())
	}
	return ticksToUTC(d.Ticks())
}

// TimeSpanFromDuration converts a Go time.Duration to a TimeSpan, truncating
// sub-100-nanosecond precision toward zero.
func TimeSpanFromDuration(d time.Duration) TimeSpan {
	return TimeSpan(int64(d) / nanosecondsPerTick)
}

// Ticks returns the signed 100-nanosecond tick count.
func (ts TimeSpan) Ticks() int64 {
	return int64(ts)
}

// Duration converts ts to a Go time.Duration, returning an error if ts exceeds
// time.Duration's representable range.
func (ts TimeSpan) Duration() (time.Duration, error) {
	ticks := int64(ts)
	if ticks < minDurationTicks || ticks > maxDurationTicks {
		return 0, fmt.Errorf("timespan ticks %d overflow time.Duration", ticks)
	}
	return time.Duration(ticks * nanosecondsPerTick), nil
}

func utcTimeToTicks(t time.Time) (int64, error) {
	unixSec := t.Unix()
	if unixSec < -unixEpochSeconds || unixSec > maxDateTimeUnixSeconds {
		return 0, fmt.Errorf("time %s out of .NET DateTime range", t.Format(time.RFC3339Nano))
	}
	ticks := (unixSec+unixEpochSeconds)*TicksPerSecond + int64(t.Nanosecond())/nanosecondsPerTick
	if ticks < 0 || ticks > MaxDateTimeTicks {
		return 0, fmt.Errorf("time %s out of .NET DateTime range", t.Format(time.RFC3339Nano))
	}
	return ticks, nil
}

func ticksToUTC(ticks int64) (time.Time, error) {
	if ticks < 0 || ticks > MaxDateTimeTicks {
		return time.Time{}, fmt.Errorf("datetime ticks %d out of range [0, %d]", ticks, MaxDateTimeTicks)
	}
	sec := ticks / TicksPerSecond
	nsec := (ticks % TicksPerSecond) * nanosecondsPerTick
	return time.Unix(sec-unixEpochSeconds, nsec).UTC(), nil
}

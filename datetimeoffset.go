package memorypack

import (
	"fmt"
	"time"
)

const (
	// MinOffsetMinutes is the minimum C# DateTimeOffset UTC offset in minutes (-14 hours).
	MinOffsetMinutes int16 = -840
	// MaxOffsetMinutes is the maximum C# DateTimeOffset UTC offset in minutes (+14 hours).
	MaxOffsetMinutes int16 = 840

	ticksPerMinute   int64 = 60 * TicksPerSecond
	secondsPerMinute       = 60
)

// Net10DateTimeOffset represents C# MemoryPack.Net10DateTimeOffset (and .NET 10
// System.DateTimeOffset), using an unmanaged layout of a 32-bit offset-minutes
// field, 4 bytes of alignment padding, and 64-bit UTC ticks. It can also decode
// .NET 9 and earlier System.DateTimeOffset wire values because OffsetMinutes
// reads the signed low 16 bits. Serialization preserves RawOffsetMinutes and
// UTCTicks verbatim.
type Net10DateTimeOffset struct {
	RawOffsetMinutes int32
	UTCTicks         int64
}

// UnityDateTimeOffset represents C# MemoryPack.UnityDateTimeOffset (and Unity
// System.DateTimeOffset), using an unmanaged layout of 64-bit UTC ticks, a
// 16-bit signed offset-minutes field, and 6 bytes of tail alignment padding.
// Serialization preserves UTCTicks and RawOffsetMinutes verbatim.
type UnityDateTimeOffset struct {
	UTCTicks         int64
	RawOffsetMinutes int16
}

// MemoryPackUnmanaged marks Net10DateTimeOffset as using C# unmanaged struct layout.
func (Net10DateTimeOffset) MemoryPackUnmanaged() {}

// MemoryPackUnmanaged marks UnityDateTimeOffset as using C# unmanaged struct layout.
func (UnityDateTimeOffset) MemoryPackUnmanaged() {}

// NewNet10DateTimeOffset constructs a Net10DateTimeOffset, validating UTC ticks,
// offset minutes within [-840, 840], and local clock bounds. OffsetMinutes is
// sign-extended into the 32-bit wire field.
func NewNet10DateTimeOffset(utcTicks int64, offsetMinutes int16) (Net10DateTimeOffset, error) {
	if err := validateDateTimeOffset(utcTicks, offsetMinutes); err != nil {
		return Net10DateTimeOffset{}, err
	}
	return Net10DateTimeOffset{
		RawOffsetMinutes: int32(offsetMinutes),
		UTCTicks:         utcTicks,
	}, nil
}

// Net10DateTimeOffsetFromTime converts t to a Net10DateTimeOffset, truncating
// sub-100-nanosecond precision toward zero. The zone offset must be a whole
// number of minutes within [-840, 840].
func Net10DateTimeOffsetFromTime(t time.Time) (Net10DateTimeOffset, error) {
	utcTicks, offsetMinutes, err := dateTimeOffsetFromTime(t)
	if err != nil {
		return Net10DateTimeOffset{}, err
	}
	return Net10DateTimeOffset{
		RawOffsetMinutes: int32(offsetMinutes),
		UTCTicks:         utcTicks,
	}, nil
}

// OffsetMinutes returns the signed 16-bit UTC offset in minutes from the low 16
// bits of RawOffsetMinutes, supporting both .NET 9 and .NET 10 wire values.
func (d Net10DateTimeOffset) OffsetMinutes() int16 {
	return int16(d.RawOffsetMinutes) //nolint:gosec // Intentionally read the signed low 16 bits for .NET 9/10 compatibility.
}

// Parts decomposes d into its UTC ticks and signed 16-bit offset in minutes.
func (d Net10DateTimeOffset) Parts() (int64, int16) {
	return d.UTCTicks, d.OffsetMinutes()
}

// Time converts d to a time.Time with a matching fixed UTC offset, validating
// that UTC ticks, offset minutes, and local clock time are in range.
func (d Net10DateTimeOffset) Time() (time.Time, error) {
	return dateTimeOffsetToTime(d.UTCTicks, d.OffsetMinutes())
}

// NewUnityDateTimeOffset constructs a UnityDateTimeOffset, validating UTC ticks,
// offset minutes within [-840, 840], and local clock bounds.
func NewUnityDateTimeOffset(utcTicks int64, offsetMinutes int16) (UnityDateTimeOffset, error) {
	if err := validateDateTimeOffset(utcTicks, offsetMinutes); err != nil {
		return UnityDateTimeOffset{}, err
	}
	return UnityDateTimeOffset{
		UTCTicks:         utcTicks,
		RawOffsetMinutes: offsetMinutes,
	}, nil
}

// UnityDateTimeOffsetFromTime converts t to a UnityDateTimeOffset, truncating
// sub-100-nanosecond precision toward zero. The zone offset must be a whole
// number of minutes within [-840, 840].
func UnityDateTimeOffsetFromTime(t time.Time) (UnityDateTimeOffset, error) {
	utcTicks, offsetMinutes, err := dateTimeOffsetFromTime(t)
	if err != nil {
		return UnityDateTimeOffset{}, err
	}
	return UnityDateTimeOffset{
		UTCTicks:         utcTicks,
		RawOffsetMinutes: offsetMinutes,
	}, nil
}

// OffsetMinutes returns the signed 16-bit UTC offset in minutes.
func (d UnityDateTimeOffset) OffsetMinutes() int16 {
	return d.RawOffsetMinutes
}

// Parts decomposes d into its UTC ticks and signed 16-bit offset in minutes.
func (d UnityDateTimeOffset) Parts() (int64, int16) {
	return d.UTCTicks, d.RawOffsetMinutes
}

// Time converts d to a time.Time with a matching fixed UTC offset, validating
// that UTC ticks, offset minutes, and local clock time are in range.
func (d UnityDateTimeOffset) Time() (time.Time, error) {
	return dateTimeOffsetToTime(d.UTCTicks, d.RawOffsetMinutes)
}

func validateDateTimeOffset(utcTicks int64, offsetMinutes int16) error {
	if offsetMinutes < MinOffsetMinutes || offsetMinutes > MaxOffsetMinutes {
		return fmt.Errorf("datetimeoffset offset %d minutes out of range [%d, %d]", offsetMinutes, MinOffsetMinutes, MaxOffsetMinutes)
	}
	if utcTicks < 0 || utcTicks > MaxDateTimeTicks {
		return fmt.Errorf("datetimeoffset UTC ticks %d out of range [0, %d]", utcTicks, MaxDateTimeTicks)
	}
	localTicks := utcTicks + int64(offsetMinutes)*ticksPerMinute
	if localTicks < 0 || localTicks > MaxDateTimeTicks {
		return fmt.Errorf("datetimeoffset local ticks %d out of range [0, %d]", localTicks, MaxDateTimeTicks)
	}
	return nil
}

func dateTimeOffsetFromTime(t time.Time) (int64, int16, error) {
	_, offsetSeconds := t.Zone()
	if offsetSeconds%secondsPerMinute != 0 {
		return 0, 0, fmt.Errorf("datetimeoffset UTC offset %d seconds must be a whole number of minutes", offsetSeconds)
	}
	offsetMin := offsetSeconds / secondsPerMinute
	if offsetMin < int(MinOffsetMinutes) || offsetMin > int(MaxOffsetMinutes) {
		return 0, 0, fmt.Errorf("datetimeoffset offset %d minutes out of range [%d, %d]", offsetMin, MinOffsetMinutes, MaxOffsetMinutes)
	}
	utcTicks, err := utcTimeToTicks(t.UTC())
	if err != nil {
		return 0, 0, err
	}
	offsetMinutes := int16(offsetMin)
	if err = validateDateTimeOffset(utcTicks, offsetMinutes); err != nil {
		return 0, 0, err
	}
	return utcTicks, offsetMinutes, nil
}

func dateTimeOffsetToTime(utcTicks int64, offsetMinutes int16) (time.Time, error) {
	if err := validateDateTimeOffset(utcTicks, offsetMinutes); err != nil {
		return time.Time{}, err
	}
	utc, err := ticksToUTC(utcTicks)
	if err != nil {
		return time.Time{}, err
	}
	if offsetMinutes == 0 {
		return utc, nil
	}
	return utc.In(time.FixedZone("", int(offsetMinutes)*secondsPerMinute)), nil
}

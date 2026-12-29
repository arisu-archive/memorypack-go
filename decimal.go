package memorypack

import (
	"fmt"
	"strings"
)

const (
	decimalSignMask   uint32 = 0x80000000
	decimalScaleMask  uint32 = 0x00FF0000
	decimalScaleShift        = 16
	decimalMaxScale          = 28
)

// Decimal represents C# System.Decimal using its 16-byte unmanaged memory
// layout (Flags, Hi32, Lo64). It preserves sign, 96-bit integer significand,
// and scale, including negative zero and trailing zeros. Serialization and
// deserialization preserve raw field bits; use DecimalFromBits to validate
// flags. Because its alignment is 8 bytes, *Decimal matches C# decimal?
// (24 bytes) and SafeNullable[Decimal] matches C# SafeNullable<decimal>
// (32 bytes).
type Decimal struct {
	Flags int32
	Hi32  uint32
	Lo64  uint64
}

// MemoryPackUnmanaged marks Decimal as using C# unmanaged struct layout.
func (Decimal) MemoryPackUnmanaged() {}

// DecimalFromBits constructs a Decimal from C# decimal.GetBits order
// ([lo, mid, hi, flags]), validating that reserved flag bits are zero and the
// scale is within [0, 28].
//
//nolint:gosec // Reinterpret two's-complement 32-bit patterns matching C# decimal.GetBits.
func DecimalFromBits(bits [4]int32) (Decimal, error) {
	uflags := uint32(bits[3])
	if uflags&^(decimalSignMask|decimalScaleMask) != 0 {
		return Decimal{}, fmt.Errorf("invalid decimal flags 0x%08x: reserved bits must be zero", uflags)
	}
	scale := (uflags & decimalScaleMask) >> decimalScaleShift
	if scale > decimalMaxScale {
		return Decimal{}, fmt.Errorf("invalid decimal scale %d: must be in [0, %d]", scale, decimalMaxScale)
	}
	return Decimal{
		Flags: bits[3],
		Hi32:  uint32(bits[2]),
		Lo64:  uint64(uint32(bits[0])) | (uint64(uint32(bits[1])) << 32),
	}, nil
}

// Bits returns the four 32-bit words in C# decimal.GetBits order
// ([lo, mid, hi, flags]).
//
//nolint:gosec // Reinterpret 32-bit bit patterns into C# decimal.GetBits int32 words.
func (d Decimal) Bits() [4]int32 {
	return [4]int32{
		int32(uint32(d.Lo64)),
		int32(uint32(d.Lo64 >> 32)),
		int32(d.Hi32),
		d.Flags,
	}
}

// IsNegative reports whether the sign bit is set, including negative zero.
func (d Decimal) IsNegative() bool {
	return d.Flags < 0
}

// Scale returns the base-10 scale byte stored in Flags.
//
//nolint:gosec // Masked and shifted to an 8-bit field (bits 16..23).
func (d Decimal) Scale() uint8 {
	return uint8((uint32(d.Flags) & decimalScaleMask) >> decimalScaleShift)
}

// Valid reports whether Flags has zero reserved bits and a scale in [0, 28].
//
//nolint:gosec // Inspect raw bit pattern of signed Flags field.
func (d Decimal) Valid() bool {
	uflags := uint32(d.Flags)
	if uflags&^(decimalSignMask|decimalScaleMask) != 0 {
		return false
	}
	return (uflags&decimalScaleMask)>>decimalScaleShift <= decimalMaxScale
}

// String formats d as a base-10 decimal string preserving sign (including
// negative zero) and trailing zeros. If d has invalid Flags bits, String
// returns a diagnostic representation instead of panicking.
func (d Decimal) String() string {
	if !d.Valid() {
		return fmt.Sprintf("Decimal(invalid flags=0x%08x, hi=%d, lo=%d)", uint32(d.Flags), d.Hi32, d.Lo64) //nolint:gosec // Format raw Flags bit pattern.
	}
	var digits [32]byte
	raw := formatUint96(d.Lo64, d.Hi32, &digits)
	scale := int(d.Scale())

	var sb strings.Builder
	sb.Grow(len(raw) + scale + 3)
	if d.IsNegative() {
		sb.WriteByte('-')
	}
	switch {
	case scale == 0:
		sb.Write(raw)
	case len(raw) <= scale:
		sb.WriteString("0.")
		for range scale - len(raw) {
			sb.WriteByte('0')
		}
		sb.Write(raw)
	default:
		split := len(raw) - scale
		sb.Write(raw[:split])
		sb.WriteByte('.')
		sb.Write(raw[split:])
	}
	return sb.String()
}

func formatUint96(lo64 uint64, hi32 uint32, buf *[32]byte) []byte {
	words := [3]uint32{
		uint32(lo64), //nolint:gosec // Low 32 bits of Lo64.
		uint32(lo64 >> 32),
		hi32,
	}
	pos := len(buf)
	for words[0] != 0 || words[1] != 0 || words[2] != 0 {
		var rem uint64
		for i := len(words) - 1; i >= 0; i-- {
			cur := (rem << 32) | uint64(words[i])
			words[i] = uint32(cur / 10) //nolint:gosec // Quotient of (<10*2^32)/10 fits in uint32.
			rem = cur % 10
		}
		pos--
		buf[pos] = byte('0' + rem)
	}
	if pos == len(buf) {
		pos--
		buf[pos] = '0'
	}
	return buf[pos:]
}

package memorypack

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const (
	guidStringLength = 36
	guidHexLength    = 32
	guidByteLength   = 16
)

// Guid represents C# System.Guid using its mixed-endian unmanaged memory layout:
// A (uint32), B (uint16), and C (uint16) are little-endian on the wire,
// followed by the 8 raw bytes of D. Because its alignment is 4 bytes, *Guid
// matches C# Guid? (20 bytes) and SafeNullable[Guid] matches C#
// SafeNullable<Guid> (32 bytes).
type Guid struct {
	A uint32
	B uint16
	C uint16
	D [8]byte
}

// MemoryPackUnmanaged marks Guid as using C# unmanaged struct layout.
func (Guid) MemoryPackUnmanaged() {}

// ParseGuid parses a canonical hyphenated GUID string
// ("xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx", case-insensitive hex).
func ParseGuid(s string) (Guid, error) {
	if len(s) != guidStringLength || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return Guid{}, fmt.Errorf("invalid guid %q: expected xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx", s)
	}
	var hexBuf [guidHexLength]byte
	copy(hexBuf[0:8], s[0:8])
	copy(hexBuf[8:12], s[9:13])
	copy(hexBuf[12:16], s[14:18])
	copy(hexBuf[16:20], s[19:23])
	copy(hexBuf[20:32], s[24:36])

	var raw [guidByteLength]byte
	if _, err := hex.Decode(raw[:], hexBuf[:]); err != nil {
		return Guid{}, fmt.Errorf("invalid guid %q: %w", s, err)
	}
	var d [8]byte
	copy(d[:], raw[8:16])
	return Guid{
		A: binary.BigEndian.Uint32(raw[0:4]),
		B: binary.BigEndian.Uint16(raw[4:6]),
		C: binary.BigEndian.Uint16(raw[6:8]),
		D: d,
	}, nil
}

// String formats g in canonical lowercase hyphenated form
// ("xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx").
func (g Guid) String() string {
	var raw [guidByteLength]byte
	binary.BigEndian.PutUint32(raw[0:4], g.A)
	binary.BigEndian.PutUint16(raw[4:6], g.B)
	binary.BigEndian.PutUint16(raw[6:8], g.C)
	copy(raw[8:16], g.D[:])

	var dst [guidStringLength]byte
	hex.Encode(dst[0:8], raw[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], raw[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], raw[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], raw[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], raw[10:16])
	return string(dst[:])
}

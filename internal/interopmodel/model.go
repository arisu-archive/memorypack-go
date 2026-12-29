// Package interopmodel defines shared Go models used to verify C# MemoryPack
// 1.22.0 interoperability, generated-vs-reflection parity, and codegen
// benchmarks.
package interopmodel

import (
	"fmt"

	"github.com/arisu-archive/memorypack-go/v2"
)

//go:generate go run github.com/arisu-archive/memorypack-go/v2/cmd/memorypackgen Base BaseExtra CustomHolder DepthNode MixedRecord Order ScalarRecord

// Union is implemented directly by generated concrete types and
// BaseExtraReflection so union dispatch exercises generated codecs directly
// without wrapper structs.
type Union interface {
	isInteropUnion()
}

// ReflectionUnion mirrors Union on reflection-only concrete types for
// byte-for-byte union parity checks.
type ReflectionUnion interface {
	isReflectionUnion()
}

// Base is a generated embedded base struct matching C# OrderBase.
type Base struct {
	ID int32
}

// ReflectionBase is an ungenerated base struct with the same wire layout as
// Base, used by reflection-only comparison models.
type ReflectionBase struct {
	ID int32
}

// BaseExtra declares Extra before its embedded Base to verify base-first
// flattening when both Base and BaseExtra have generated codecs.
type BaseExtra struct {
	Extra int32
	Base
}

func (*BaseExtra) isInteropUnion() {}

// BaseExtraReflection declares Extra before its embedded generated Base without
// generating a codec for BaseExtraReflection itself. It verifies that
// generating only Base never drops outer fields.
type BaseExtraReflection struct {
	Extra int32
	Base
}

func (*BaseExtraReflection) isInteropUnion() {}

// Order matches the C# 1.22.0 Order integration schema and uses a generated
// codec.
type Order struct {
	Base
	RequestID     memorypack.Guid
	Amount        memorypack.Decimal
	CreatedAt     memorypack.DateTime
	Duration      memorypack.TimeSpan
	ScheduledAt   memorypack.Net10DateTimeOffset
	LegacyAt      memorypack.UnityDateTimeOffset
	OptionalGuid  *memorypack.Guid
	NullGuid      *memorypack.Guid
	SafeGuid      memorypack.SafeNullable[memorypack.Guid]
	SafeGuidNull  memorypack.SafeNullable[memorypack.Guid]
	SafeAmount    memorypack.SafeNullable[memorypack.Decimal]
	OptionalCount *int32
	Note          *string
	Tail          uint32
}

func (*Order) isInteropUnion() {}

// ReflectionOrder has the identical wire layout to Order but is never passed to
// memorypackgen, exercising the reflection path for parity and benchmarks.
type ReflectionOrder struct {
	ReflectionBase
	RequestID     memorypack.Guid
	Amount        memorypack.Decimal
	CreatedAt     memorypack.DateTime
	Duration      memorypack.TimeSpan
	ScheduledAt   memorypack.Net10DateTimeOffset
	LegacyAt      memorypack.UnityDateTimeOffset
	OptionalGuid  *memorypack.Guid
	NullGuid      *memorypack.Guid
	SafeGuid      memorypack.SafeNullable[memorypack.Guid]
	SafeGuidNull  memorypack.SafeNullable[memorypack.Guid]
	SafeAmount    memorypack.SafeNullable[memorypack.Decimal]
	OptionalCount *int32
	Note          *string
	Tail          uint32
}

func (*ReflectionOrder) isReflectionUnion() {}

// ScalarRecord is a pure built-in scalar struct with a generated codec.
type ScalarRecord struct {
	A bool
	B int8
	C uint8
	D int16
	E uint16
	F int32
	G uint32
	H int64
	I uint64
	J float64
	K int
	L uint
}

func (ScalarRecord) isInteropUnion() {}

// ReflectionScalarRecord matches ScalarRecord's layout on the reflection path.
type ReflectionScalarRecord struct {
	A bool
	B int8
	C uint8
	D int16
	E uint16
	F int32
	G uint32
	H int64
	I uint64
	J float64
	K int
	L uint
}

func (ReflectionScalarRecord) isReflectionUnion() {}

// MixedRecord combines embedded fields, direct built-in scalars, strings,
// nullable pointers, slices, and .NET value types with a generated codec.
type MixedRecord struct {
	Base
	Active    bool
	Count     int32
	Score     float64
	Name      string
	Note      *string
	Tags      []int32
	RequestID memorypack.Guid
	Tail      uint32
}

// ReflectionMixedRecord matches MixedRecord's layout on the reflection path.
type ReflectionMixedRecord struct {
	ReflectionBase
	Active    bool
	Count     int32
	Score     float64
	Name      string
	Note      *string
	Tags      []int32
	RequestID memorypack.Guid
	Tail      uint32
}

// CustomTag is a hand-written custom formatter used as a field inside a
// generated struct.
type CustomTag struct {
	Value uint32
}

// MarshalMemoryPack writes Value inverted so custom-formatter dispatch is
// observable on the wire.
func (c CustomTag) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteUint32(^c.Value)
	return nil
}

// UnmarshalMemoryPack reads the inverted Value written by MarshalMemoryPack.
func (c *CustomTag) UnmarshalMemoryPack(r *memorypack.Reader) error {
	raw, err := r.ReadUint32()
	if err != nil {
		return fmt.Errorf("read custom tag: %w", err)
	}
	c.Value = ^raw
	return nil
}

// CustomHolder embeds Base and carries a custom-formatter field on a generated
// struct.
type CustomHolder struct {
	Base
	Tag  CustomTag
	Tail uint32
}

// ReflectionCustomHolder matches CustomHolder's layout on the reflection path.
type ReflectionCustomHolder struct {
	ReflectionBase
	Tag  CustomTag
	Tail uint32
}

// DepthNode is a self-referential generated struct used to verify MaxDepth
// enforcement.
type DepthNode struct {
	Value int32
	Next  *DepthNode
}

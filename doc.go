// Package memorypack encodes and decodes the C# MemoryPack binary format.
// The format is schema-dependent: both sides must agree on field order, scalar
// widths, union tags, and whether an object uses version-tolerant encoding.
// No format-version byte is automatically prepended.
//
// # Type mapping
//
// Fixed-width Go integers map to their corresponding C# widths. Go int and uint
// use 64-bit wire values on all architectures; use int32 for a C# int. Named
// scalar types, including enums, preserve the underlying scalar representation.
// Structs use the MemoryPack object layout by default, flattening untagged
// anonymous embedded structs in base-first declaration order to match C# class
// inheritance. Structs implementing Unmanaged (MemoryPackUnmanaged()) instead
// use C# sequential unmanaged layout with natural alignment and zero padding.
// Slices and arrays use collection headers, and maps use dictionary headers.
// Map entry order is unspecified. Nil and empty slices and maps remain distinct.
//
// Maps write keys and values sequentially without KeyValuePair<TKey, TValue>
// padding, preserving compatibility with existing Go-serialized map data.
// C# MemoryPack writes unmanaged KeyValuePair<TKey, TValue> entries using
// their in-memory struct size, which can include both inter-field alignment
// padding (such as 4 bytes between int and long in Dictionary<int, long>) and
// trailing padding at the end of the pair (such as 4 bytes after int in
// Dictionary<long, int> or Dictionary<TimeSpan, int>, making each pair 16
// bytes instead of 12). C# Dictionary<TKey, TValue> matches Go only when key
// and value wire encodings match and C# adds neither inter-field nor trailing
// padding (for example Dictionary<int, int>, Dictionary<long, long>, or pairs
// containing a reference type such as Dictionary<string, int>), and map entry
// order remains unspecified.
//
// Strings default to UTF-8. SerializeWithOptions can select UTF16; the reader
// detects either encoding automatically. A string decodes C# null as empty;
// use *string to retain the null distinction. Go strings must contain valid
// UTF-8. Unpaired C# UTF-16 surrogates are rejected because Go has no corresponding
// Unicode scalar value.
//
// # .NET value types and SafeNullable
//
// Built-in .NET value types preserve exact C# wire layouts and precision:
//
//   - Guid uses C#'s 16-byte mixed-endian unmanaged layout (ParseGuid, String).
//     *Guid matches C# Guid? (20 bytes); SafeNullable[Guid] matches
//     SafeNullable<Guid> (32 bytes).
//   - Decimal uses C#'s 16-byte unmanaged layout (Flags, Hi32, Lo64) and
//     preserves sign, 96-bit significand, and scale including negative zero
//     and trailing zeros (DecimalFromBits, Bits).
//   - DateTime is a 64-bit unsigned scalar packing 62-bit 100-nanosecond ticks
//     and 2 high DateTimeKind flag bits (NewDateTime, DateTimeFromUTC, Parts,
//     UTC).
//   - TimeSpan is a 64-bit signed 100-nanosecond tick count
//     (TimeSpanFromDuration, Ticks, Duration).
//   - Net10DateTimeOffset matches C# MemoryPack.Net10DateTimeOffset and .NET 10
//     System.DateTimeOffset (32-bit sign-extended offset minutes, 4-byte
//     padding, 64-bit UTC ticks) and also decodes .NET 9 System.DateTimeOffset
//     values by reading the signed low 16 bits in OffsetMinutes.
//   - UnityDateTimeOffset matches C# MemoryPack.UnityDateTimeOffset (64-bit
//     UTC ticks, 16-bit signed offset minutes, 6-byte tail padding).
//   - SafeNullable[T] matches C# MemoryPack.SafeNullable<T> (two T-sized
//     sections with zero uninitialized padding) for scalars and valid Unmanaged
//     structs.
//
// Constructors and conversion helpers validate ranges (such as [-840, 840]
// offset minutes and decimal scale [0, 28]); wire serialization and
// deserialization preserve raw bit patterns verbatim.
//
// # Addresses and nullable values
//
// Serialize(&value) treats the outer pointer as the address of the wire value.
// This preserves an interface's static schema and is the recommended form for
// unions and nullable pointers. Passing a non-nil pointer directly to a scalar
// instead encodes the addressed scalar. Nullable[T] gives scalar nullability an
// explicit representation without this address distinction.
//
// Within an object or collection, a pointer to a scalar or Unmanaged struct
// maps to C# Nullable<T>, including its presence flag and alignment padding
// (for example, *Guid is 20 bytes and *Decimal is 24 bytes). At the top level,
// pass the address of a pointer variable (var p *Guid = &g; Serialize(&p)) to
// encode Guid?; passing p directly encodes the addressed 16-byte Guid.
// Nullable[T] is restricted to Scalar types (including DateTime and TimeSpan)
// and does not accept Unmanaged structs such as Guid or Decimal. A pointer to
// an ordinary struct maps to a nullable C# object; pointers to strings and
// collections use their own four-byte null headers. Reference identity and
// cycles are not serialized.
//
// # Unions, object schemas, and optional code generation
//
// RegisterUnion[T] associates an interface T with explicit UnionMember tags.
// Serialize(&interfaceValue) retains T; Serialize(interfaceValue) sees only its
// concrete Go type. Registered schemas are immutable and safe for concurrent use.
// Reader and Writer instances themselves belong to one caller at a time.
//
// Exported fields are serialized in declaration order. The memorypack:"-" tag
// omits a field, and numeric tags specify field order. Duplicate, negative, or
// malformed orders are errors. Unexported fields are omitted.
// Ordinary objects may read an older schema with fewer trailing fields, but
// cannot skip unknown fields. VersionTolerant opts a struct into length-delimited
// fields that allow additions and removals with permanent explicit field orders.
// Missing fields retain their destination values, matching C# overwrite behavior.
// Use a zero destination when missing fields should default to zero.
//
// Optional generated codecs for named, non-generic ordinary structs can be
// created with cmd/memorypackgen and registered via RegisterGenerated[T].
// Dispatch uses the exact concrete type in the formatter cache rather than
// adding methods to model structs, so generating a codec for an embedded base
// struct never promotes methods onto outer structs or drops outer fields.
// RegisterGenerated validates flattened field paths against the live struct
// schema to catch stale generated files. Removing the generated file reverts
// transparently to reflection. The root library and generated files do not
// import CLI dependencies.
//
// # Custom formatters
//
// Marshaler.MarshalMemoryPack and Unmarshaler.UnmarshalMemoryPack supply custom
// wire representations independently; Formatter combines both. They run at
// every nesting level. Pointer receiver methods also work for non-addressable
// values, including map values, through a temporary copy when marshaling.
// Use Writer.WriteValue and Reader.ReadValue for nested values to preserve the
// current encoding, depth budget and collection limit.
// Nil custom pointers require an explicit nullable representation or a union,
// whose outer tag handles null. The codec cannot infer null from arbitrary
// custom payload bytes. Custom formatters are responsible for validating their
// own payloads and for bounded work within their methods.
//
// # Decoding limits and ownership
//
// Deserialize reads one value and permits trailing bytes. Reader.ReadValue can
// consume consecutive values, and Reader.Remaining reports unread bytes. Failed
// decoding may partially update the destination. CollectionLimit defaults to
// DefaultCollectionLimit and can be raised on a Reader for trusted larger inputs.
// Byte slices are bounded by available bytes; recursive decoding uses MaxDepth.
// Reader.ReadRaw borrows input bytes, while ReadBytes and decoded byte slices
// copy them. Writer.GetBytes borrows the writer buffer; WriteRaw copies input.
//
// This package does not implement C# reference tracking, compression, framework
// integration, or arbitrary unmanaged .NET struct layouts. Compatibility fixtures
// are verified against pinned C# MemoryPack 1.21.4 (tests/testdata/csharp) and 1.22.0
// on .NET 9 and .NET 10 (tests/testdata/csharp122).
package memorypack

<div align="center">

# MemoryPack-Go

A Go implementation of the [MemoryPack binary format](https://github.com/Cysharp/MemoryPack#binary-wire-format-specification) with .NET value types, optional code generation, and bidirectional C# compatibility fixtures.

[![Go Reference](https://pkg.go.dev/badge/github.com/arisu-archive/memorypack-go/v2.svg)](https://pkg.go.dev/github.com/arisu-archive/memorypack-go/v2)
[![CI](https://github.com/arisu-archive/memorypack-go/actions/workflows/ci.yml/badge.svg)](https://github.com/arisu-archive/memorypack-go/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[Features](#features) · [Installation](#installation) · [Quick Start](#quick-start) · [.NET Value Types](#net-value-types) · [Optional Codegen](#optional-code-generation) · [Compatibility](#compatibility-and-migration) · [Testing](#testing)

</div>

Both applications must share the same schema; MemoryPack does not embed type metadata or format version bytes on the wire.

## Features

- **Core primitives & containers** — fixed-width integers, floats, booleans, UTF-8/UTF-16 strings (including `*string` nullability), byte slices, slices, arrays, and maps.
- **.NET value types** — exact wire-layout `Guid`, `Decimal`, `DateTime`, `TimeSpan`, `Net10DateTimeOffset`, `UnityDateTimeOffset`, and `SafeNullable[T]`.
- **Struct layouts & evolution** — explicit `memorypack:"N"` field ordering, `memorypack:"-"` omission, base-first anonymous embedded struct flattening, opt-in `Unmanaged` sequential structs, and `VersionTolerant` objects.
- **Unions & custom formatters** — interface unions (`RegisterUnion[T]`) with small and wide tags, plus `MarshalMemoryPack` / `UnmarshalMemoryPack` at every nesting level.
- **Optional code generation** — opt-in `cmd/memorypackgen` generates per-type codecs registered by exact type without adding methods to model structs; delete the generated file to fall back to reflection.
- **Bounded decoding** — rejects malformed headers, invalid UTF-8/unpaired UTF-16 surrogates, excessive recursion (`MaxDepth`), and oversized collections (`Reader.CollectionLimit`).
- **C# compatibility fixtures** — verified against pinned C# MemoryPack 1.21.4 fixtures (.NET 9) and 1.22.0 bidirectional fixtures (.NET 9 and .NET 10); library fixture tests (such as `go test -count=1 -run '^TestCSharp122$' ./tests`) run without .NET or third-party Go modules, while running the full test suite (`go test ./...`) or `cmd/memorypackgen` requires the module dependencies in `go.mod`.

See the [package documentation](https://pkg.go.dev/github.com/arisu-archive/memorypack-go/v2) for complete API details, buffer ownership, and reader limits.

## Installation

Requires Go 1.22.5 or later. The root library has zero third-party dependencies (`cmd/memorypackgen` keeps its CLI dependencies isolated under `cmd/` and `internal/cli/`).

```sh
go get github.com/arisu-archive/memorypack-go/v2
```

## Quick Start

Import `github.com/arisu-archive/memorypack-go/v2` as `memorypack`. Define an interface union and its concrete types:

```go
type Event interface{ isEvent() }

type Created struct {
	ID        int32
	RequestID memorypack.Guid
}

func (*Created) isEvent() {}
```

Register the union schema once, then pass the interface by address to preserve its declared union type:

```go
err := memorypack.RegisterUnion[Event](
	memorypack.UnionMember{Tag: 0, Value: (*Created)(nil)},
)
if err != nil {
	panic(err)
}

id, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
if err != nil {
	panic(err)
}

var event Event = &Created{ID: 42, RequestID: id}
data, err := memorypack.Serialize(&event)
if err != nil {
	panic(err)
}

var decoded Event
if err := memorypack.Deserialize(data, &decoded); err != nil {
	panic(err)
}
// decoded contains *Created{ID: 42, RequestID: id}.
```

## .NET Value Types

| Go Type | C# Type | Wire Size | Notes |
| --- | --- | --- | --- |
| `memorypack.Guid` | `System.Guid` | 16 B | Mixed-endian unmanaged layout; `ParseGuid`, `String` |
| `memorypack.Decimal` | `System.Decimal` | 16 B | Preserves sign (incl. `-0`), 96-bit integer, and scale (`DecimalFromBits`, `Bits`) |
| `memorypack.DateTime` | `System.DateTime` | 8 B | 62-bit 100 ns ticks + 2-bit `DateTimeKind` (`NewDateTime`, `DateTimeFromUTC`, `Parts`, `UTC`) |
| `memorypack.TimeSpan` | `System.TimeSpan` | 8 B | Signed 100 ns ticks (`TimeSpanFromDuration`, `Ticks`, `Duration`) |
| `memorypack.Net10DateTimeOffset` | `Net10DateTimeOffset` / .NET 10 `DateTimeOffset` | 16 B | Sign-extended 32-bit offset minutes + UTC ticks; also decodes .NET 9 `DateTimeOffset` via low 16 bits in `OffsetMinutes` |
| `memorypack.UnityDateTimeOffset` | `UnityDateTimeOffset` | 16 B | 64-bit UTC ticks + 16-bit offset minutes + 6 B zero tail padding |
| `memorypack.Nullable[T]` | `T?` for scalar `T` | `align(T) + size(T)` | **Scalar-only** (`Scalar` constraint: integers, floats, `bool`, `DateTime`, `TimeSpan`); does **not** accept unmanaged structs such as `Guid` or `Decimal` |
| `*T` (field, element, or `Serialize(&p)`) | `T?` (`Nullable<T>`) | `align(T) + size(T)` | Use pointer fields (`*Guid` = 20 B, `*Decimal` = 24 B, `*Net10DateTimeOffset` = 24 B) for nullable unmanaged structs; at the root, `p := &guid; Serialize(&p)` writes 20 B (`Guid?`) while `Serialize(p)` writes 16 B (`Guid`) |
| `memorypack.SafeNullable[T]` | `SafeNullable<T>` | `2 * size(T)` | Two `T`-sized sections with zero uninitialized padding (e.g. `SafeNullable[Guid]` = 32 B, `SafeNullable[Decimal]` = 32 B, `SafeNullable[int32]` = 8 B); accepts both scalars and valid `Unmanaged` structs |

> [!TIP]
> For C# `Guid?`, use `*memorypack.Guid` inside structs/collections (or `var p *memorypack.Guid = &g; memorypack.Serialize(&p)` at the root), or `memorypack.SafeNullable[memorypack.Guid]` for C# `SafeNullable<Guid>`. `memorypack.Nullable[T]` is strictly for scalar types such as `int32`, `DateTime`, and `TimeSpan`. Constructors (`ParseGuid`, `DecimalFromBits`, `NewDateTime`, `NewNet10DateTimeOffset`, `NewUnityDateTimeOffset`) validate .NET ranges such as scale `[0, 28]` and offset minutes `[-840, 840]`; wire serialization and deserialization preserve raw field bits verbatim.

## Optional Code Generation

Reflection works out of the box for all supported types. For hot ordinary structs, `cmd/memorypackgen` generates type-specific encoders and decoders into a single `zz_memorypack_gen.go` file without modifying your model structs:

```go
//go:generate go run -mod=mod github.com/arisu-archive/memorypack-go/v2/cmd/memorypackgen Base Order

type Base struct {
	ID int32
}

type Order struct {
	Base
	Note *string
	Tail uint32
}
```

Run `go generate ./...` in the model package. The generated file registers codecs during `init()` via `memorypack.RegisterGenerated[T]`, so existing `Serialize`, `Deserialize`, `Writer.WriteValue`, and `Reader.ReadValue` calls (including inside slices, maps, and unions) automatically dispatch to the generated functions by exact concrete type.

Because no methods are added to model structs, generating a codec for an embedded `Base` never promotes methods onto outer structs or drops outer fields. If a model's field layout changes without regenerating, `RegisterGenerated` rejects the stale field paths instead of silently reading or writing the wrong wire layout. Deleting `zz_memorypack_gen.go` reverts cleanly to reflection.

### Generator Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--dir` | `.` | Target Go package directory |
| `-o`, `--output` | `zz_memorypack_gen.go` | Output Go source file name (must be an active non-test `.go` file in `--dir`) |
| `--tags` | `""` | Comma-separated build tags passed to `go list` |

`memorypackgen` targets named, non-generic ordinary structs in the target package. `Unmanaged`, `VersionTolerant`, and custom-formatter structs already use dedicated formats and are supported as fields inside generated structs, not as direct generator targets. Existing files without the `// Code generated by memorypackgen; DO NOT EDIT.` header are never overwritten.

## Compatibility and Migration

- **Integer widths & structs**: Go `int` and `uint` use 64-bit wire values; use `int32` for C# `int` and `uint32` for C# `uint`. Ordinary structs flatten untagged anonymous embedded structs base-first to match C# inheritance. `Unmanaged` structs use C# sequential layout with natural alignment and zero padding.
- **Addresses & nullability**: `Serialize(&value)` treats the outer pointer as an address (recommended for unions and nullable pointers). `Serialize(interfaceValue)` encodes the concrete type; `Serialize(&interfaceValue)` uses the registered union.
- **Schema evolution**: Ordinary objects can decode older payloads with fewer trailing fields. `VersionTolerant` structs use length-delimited fields with permanent numeric `memorypack:"N"` orders to support additions and removals. Missing fields preserve existing destination values on overwrite.
- **Maps vs C# `Dictionary<TKey, TValue>`**: Go writes map keys and values sequentially without `KeyValuePair<TKey, TValue>` padding, keeping existing Go-serialized map payloads readable without migration. C# MemoryPack serializes unmanaged `KeyValuePair<TKey, TValue>` entries using their in-memory struct size, which can add **inter-field alignment padding** (e.g. `Dictionary<int, long>` inserts 4 bytes between `int` and `long`) and/or **trailing padding at the end of the pair** (e.g. `Dictionary<long, int>` and `Dictionary<TimeSpan, int>` place `int` at offset 8 with no gap, yet pad the pair from 12 to 16 bytes with 4 trailing bytes). C# `Dictionary<TKey, TValue>` matches Go only when key and value wire encodings match and C# adds neither inter-field nor trailing padding (such as `Dictionary<int, int>`, `Dictionary<long, long>`, or pairs with a reference type like `Dictionary<string, int>`). Map entry order is unspecified on both sides.
- **`DateTimeOffset` across .NET versions**: `.NET 10` widened `System.DateTimeOffset`'s offset-minutes field from 16 to 32 bits, while Unity uses a ticks-first layout. Select `Net10DateTimeOffset` or `UnityDateTimeOffset` to match the C# schema; `Net10DateTimeOffset` can decode both `.NET 9` and `.NET 10` wire values.
- **Out of scope**: Compression (Brotli/BitPack), circular reference tracking, streaming, framework integrations, and arbitrary unmanaged .NET struct layouts remain outside this package. Map entry order is unspecified. Unpaired UTF-16 surrogates are rejected.

<details>
<summary>v2 restoration breaking-change notes</summary>

The v2 restoration corrected several wire-format contracts:

- Custom formatters implement `MarshalMemoryPack(*Writer) error` and `UnmarshalMemoryPack(*Reader) error`.
- Scalar pointer fields use C# `Nullable<T>` flags and alignment padding; null strings and collection pointers use four-byte null headers.
- UTF-8 string headers count UTF-16 code units to match C#.
- Custom formatters write their payload once and run at every nesting level.

Data written with pre-v2 layouts requires the old decoder and an explicit re-encoding migration because MemoryPack payloads are not self-describing.

</details>

## Testing

Library tests live in `tests/` and consume checked-in C# fixtures under `tests/testdata/` without requiring `.NET` or third-party Go modules (for example, `go test -count=1 -run '^TestCSharp122$' ./tests` works with `GOPROXY=off` and an empty module cache). Run `go test ./tests` for the library suite alone or `go test ./...` for the full suite; running codegen rebuild tests (included in `./tests`), `cmd/memorypackgen`, or `internal/cli` requires the module dependencies in `go.mod` to be cached or fetched:

```sh
go build ./...
go vet -stdmethods=false ./...
go test -race -count=1 ./...
go test -run '^$' -fuzz '^FuzzDecode$' -fuzztime 30s ./tests
go test -run '^$' -bench '^BenchmarkCodegen' -benchmem -benchtime 100ms -count 1 ./tests
```

To regenerate the checked-in interop model codecs (overwriting `internal/interopmodel/zz_memorypack_gen.go` if out of date):

```sh
go generate ./internal/interopmodel
```

To verify that the checked-in generated file is already up to date without silently accepting drift or generation failures (the same check CI runs):

```sh
(
  set -eu
  f=internal/interopmodel/zz_memorypack_gen.go
  a=$(mktemp)
  trap 'rm -f "$a"' EXIT
  cp "$f" "$a"
  go generate ./internal/interopmodel
  cmp "$f" "$a"
)
```

With the .NET 9 and .NET 10 SDKs/runtimes installed, verify the legacy C# 1.21.4 fixtures (.NET 9), verify the C# 1.22.0 fixtures (.NET 9 and .NET 10), and run reverse Go → C# 1.22.0 decoding verification:

```sh
(
  set -eu

  # Legacy C# MemoryPack 1.21.4 fixtures (.NET 9, one-way fixture check)
  dotnet restore tests/testdata/csharp/Fixtures.csproj --locked-mode
  dotnet run --project tests/testdata/csharp/Fixtures.csproj --no-restore -- --check tests/testdata/compatibility.json

  # C# MemoryPack 1.22.0 fixtures (.NET 9 and .NET 10)
  dotnet restore tests/testdata/csharp122/Fixtures122.csproj --locked-mode
  dotnet run --project tests/testdata/csharp122/Fixtures122.csproj -f net9.0 --no-restore -- --check tests/testdata/compatibility-1.22.json
  dotnet run --project tests/testdata/csharp122/Fixtures122.csproj -f net10.0 --no-restore -- --check tests/testdata/compatibility-1.22.json

  # Reverse Go -> C# 1.22.0 verification (.NET 9 and .NET 10)
  d=$(mktemp -d)
  trap 'rm -f "$d/go.json"; rmdir "$d"' EXIT
  MEMORYPACK_GO_OUTPUT="$d/go.json" go test -count=1 -run '^TestCSharp122$' ./tests
  test -s "$d/go.json"
  for f in net9.0 net10.0; do
    dotnet run --project tests/testdata/csharp122/Fixtures122.csproj -f "$f" --no-restore -- --verify-go "$d/go.json"
  done
)
```

Use `--write` instead of `--check` only when intentionally regenerating fixtures, then review the byte diffs against the C# schemas.

## License

[MIT](LICENSE).

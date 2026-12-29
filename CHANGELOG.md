# Changelog

## [2.2.0](https://github.com/arisu-archive/memorypack-go/compare/v2.1.0...v2.2.0) (2026-12-29)


### Features

* add .NET value types and optional Go codecs for MemoryPack v2 ([#7](https://github.com/arisu-archive/memorypack-go/issues/7)) ([805fdaa](https://github.com/arisu-archive/memorypack-go/commit/805fdaaf57e89254917956f4ab2b8217bd178e99))

## [2.1.0](https://github.com/arisu-archive/memorypack-go/compare/v2.0.0...v2.1.0) (2026-12-16)


### Features

* fix /v2 module path, add Unmanaged structs, and flatten embedded structs ([779f90d](https://github.com/arisu-archive/memorypack-go/commit/779f90d8c7f80e297fb5f1256e9af8203e8093cc))
* support unmanaged layouts and embedded structs in memorypack-go/v2 ([96e922f](https://github.com/arisu-archive/memorypack-go/commit/96e922fefa8d60c123dfe2a20420bac932dc9a6f))


### Bug Fixes

* address Round 1 review findings for ordering, embedding, and unmanaged validation ([49d3fb7](https://github.com/arisu-archive/memorypack-go/commit/49d3fb79fb812fb1354b6c925ca7f02fe4de5389))

## [2.0.0](https://github.com/arisu-archive/memorypack-go/compare/v1.0.0...v2.0.0) (2026-09-12)


### ⚠ BREAKING CHANGES

* custom formatters now use MarshalMemoryPack and UnmarshalMemoryPack. Nullable pointer and UTF-8 string layouts now follow C# MemoryPack. Migrate incompatible old data by decoding with the prior implementation and re-encoding.

### Features

* restore core format compatibility ([#3](https://github.com/arisu-archive/memorypack-go/issues/3)) ([f9b7580](https://github.com/arisu-archive/memorypack-go/commit/f9b7580e38ea6bf055a1ec75c269d4b80210e8e1))

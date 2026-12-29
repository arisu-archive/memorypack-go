using MemoryPack;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Text;
using System.Text.Json;

// Independent MemoryPack 1.22.0 wire-format oracle for .NET 9 and .NET 10.
// Modes:
//   --write PATH      Generate/update PATH with all 1.22.0 fixtures (preserves the
//                     other TFM's native System.DateTimeOffset fixture if present).
//   --check PATH      Verify PATH matches MemoryPack 1.22.0 output without modifying PATH.
//   --verify-go PATH  Strictly decode and verify Go-serialized payloads emitted by TestCSharp122.

var suite = new Fixture122Suite();
if (args.Length != 2)
    throw new ArgumentException("Usage: --write PATH | --check PATH | --verify-go PATH");

switch (args[0])
{
    case "--write":
        suite.WriteFixtures(args[1]);
        break;
    case "--check":
        suite.CheckFixtures(args[1]);
        break;
    case "--verify-go":
        suite.VerifyGoFile(args[1]);
        break;
    default:
        throw new ArgumentException("Usage: --write PATH | --check PATH | --verify-go PATH");
}

sealed class Fixture122Suite
{
    // Shared reference values for compatibility-1.22.json and --verify-go.
    // Keep these values aligned with compatibility122_test.go and internal/interopmodel.
    static readonly Guid GuidAsymmetric = Guid.Parse("00112233-4455-6677-8899-aabbccddeeff");
    static readonly Guid GuidSecond = Guid.Parse("fedcba98-7654-3210-0123-456789abcdef");

    static readonly decimal DecimalPositiveTrailing = 12345.6700m;
    static readonly decimal DecimalNegativeAsymmetric = new(0x11223344, 0x55667788, 0x09ABCDEF, isNegative: true, scale: 5);
    static readonly decimal DecimalNegativeZero = new(0, 0, 0, isNegative: true, scale: 2);

    // 2025-01-02T03:04:05.6780009 (ticks = 638713838456780009): non-zero sub-millisecond ticks.
    static readonly long SampleTicks = new DateTime(2025, 1, 2, 3, 4, 5, 678, DateTimeKind.Utc).Ticks + 9;
    static readonly DateTime DateTimeUnspecified = new(SampleTicks, DateTimeKind.Unspecified);
    static readonly DateTime DateTimeUtc = new(SampleTicks, DateTimeKind.Utc);
    static readonly DateTime DateTimeLocal = new(SampleTicks, DateTimeKind.Local);

    static readonly TimeSpan TimeSpanNegative = TimeSpan.FromTicks(-123456789012345L);
    static readonly TimeSpan TimeSpanPositive = TimeSpan.FromTicks(987654321098765L);

    // DateTimeOffsetNeg300: 2025-01-02T03:04:05.6780009-05:00 (UtcTicks = 638714018456780009, OffsetMinutes = -300)
    // DateTimeOffsetPos540: 2025-01-02T03:04:05.6780009+09:00 (UtcTicks = 638713514456780009, OffsetMinutes = +540)
    static readonly DateTimeOffset DateTimeOffsetNeg300 = new(new DateTime(SampleTicks, DateTimeKind.Unspecified), TimeSpan.FromMinutes(-300));
    static readonly DateTimeOffset DateTimeOffsetPos540 = new(new DateTime(SampleTicks, DateTimeKind.Unspecified), TimeSpan.FromMinutes(540));

    static readonly Net10DateTimeOffset Net10Neg300 = new(DateTimeOffsetNeg300);
    static readonly Net10DateTimeOffset Net10Pos540 = new(DateTimeOffsetPos540);
    static readonly UnityDateTimeOffset UnityNeg300 = new(DateTimeOffsetNeg300);
    static readonly UnityDateTimeOffset UnityPos540 = new(DateTimeOffsetPos540);

    static readonly BaseExtra BaseExtraSample = new() { Id = 11, Extra = 22 };

    static readonly Order OrderFull = new()
    {
        Id = 101,
        RequestId = GuidAsymmetric,
        Amount = DecimalNegativeAsymmetric,
        CreatedAt = DateTimeUtc,
        Duration = TimeSpanNegative,
        ScheduledAt = Net10Neg300,
        LegacyAt = UnityNeg300,
        OptionalGuid = GuidSecond,
        NullGuid = null,
        SafeGuid = new SafeNullable<Guid>(GuidAsymmetric),
        SafeGuidNull = new SafeNullable<Guid>(),
        SafeAmount = new SafeNullable<decimal>(DecimalNegativeZero),
        OptionalCount = -77,
        Note = "interop-order-界",
        Tail = 0xCAFEBABEu,
    };

    static readonly Order OrderNulls = new()
    {
        Id = 202,
        RequestId = GuidSecond,
        Amount = DecimalPositiveTrailing,
        CreatedAt = DateTimeLocal,
        Duration = TimeSpanPositive,
        ScheduledAt = Net10Pos540,
        LegacyAt = UnityPos540,
        OptionalGuid = null,
        NullGuid = null,
        SafeGuid = new SafeNullable<Guid>(),
        SafeGuidNull = new SafeNullable<Guid>(),
        SafeAmount = new SafeNullable<decimal>(),
        OptionalCount = null,
        Note = null,
        Tail = 0x12345678u,
    };

    static readonly Dictionary<int, int> DictIntInt = new() { [7] = 42 };
    static readonly Dictionary<string, int> DictStringInt = new() { ["alpha"] = 7 };
    static readonly Dictionary<int, long> DictIntLong = new() { [7] = 0x1122334455667788L };

    const string NativeNet9Key = "datetimeoffset-native-net9";
    const string NativeNet10Key = "datetimeoffset-native-net10";

#if NET10_0_OR_GREATER
    const string CurrentTfm = "net10.0";
    const string CurrentNativeDtoKey = NativeNet10Key;
    const string OtherNativeDtoKey = NativeNet9Key;
    static readonly (int Offset, int Length)[] CurrentNativeDtoPadding = [(4, 4)];
#else
    const string CurrentTfm = "net9.0";
    const string CurrentNativeDtoKey = NativeNet9Key;
    const string OtherNativeDtoKey = NativeNet10Key;
    static readonly (int Offset, int Length)[] CurrentNativeDtoPadding = [(2, 6)];
#endif

    // Proven uninitialized Nullable<T> padding offsets inside Order:
    // header(1) + Id(4) + RequestId(16) + Amount(16) + CreatedAt(8) + Duration(8)
    // + ScheduledAt(16) + LegacyAt(16) = 85 -> OptionalGuid(Guid?, 20) pad [86..88]
    // 105 -> NullGuid(Guid?, 20) pad [106..108]
    // 125 -> SafeGuid(32), 157 -> SafeGuidNull(32), 189 -> SafeAmount(32)
    // 221 -> OptionalCount(int?, 8) pad [222..224]
    static readonly (int Offset, int Length)[] OrderPadding = [(86, 3), (106, 3), (222, 3)];

    readonly Dictionary<string, Action<byte[]>> _goVerifiers;

    public Fixture122Suite()
    {
        _goVerifiers = BuildGoVerifiers();
    }

    public void WriteFixtures(string path)
    {
        var fixtures = BuildFixtures();
        RunSelfChecks(fixtures);

        if (File.Exists(path))
        {
            MergeOtherTfmFixtureForWrite(fixtures, File.ReadAllBytes(path));
        }

        File.WriteAllText(path, CommonFixtures.FormatJson(fixtures));
        Console.WriteLine($"Wrote {fixtures.Count} C# MemoryPack 1.22.0 fixtures ({CurrentTfm}).");
    }

    public void CheckFixtures(string path)
    {
        var fixtures = BuildFixtures();
        RunSelfChecks(fixtures);

        var rawText = File.ReadAllText(path).Replace("\r\n", "\n");
        var checkedIn = ParseStrictJson(rawText);

        if (!checkedIn.TryGetValue(OtherNativeDtoKey, out var otherHex))
            throw new Exception($"Checked-in fixture file is missing {OtherNativeDtoKey}");

        VerifyOtherTfmNativeDateTimeOffset(otherHex, fixtures["net10-datetimeoffset-neg300"]);
        fixtures[OtherNativeDtoKey] = otherHex;

        var expectedJson = CommonFixtures.FormatJson(fixtures);
        if (rawText != expectedJson)
        {
            DescribeFixtureDiff(checkedIn, fixtures);
            throw new Exception($"Checked-in fixture bytes differ from MemoryPack 1.22.0 ({CurrentTfm}) output");
        }

        Console.WriteLine($"Verified {fixtures.Count} C# MemoryPack 1.22.0 fixtures ({CurrentTfm}).");
    }

    public void VerifyGoFile(string path)
    {
        var rawText = File.ReadAllText(path);
        var entries = ParseStrictJson(rawText);
        VerifyGoEntries(entries);
        Console.WriteLine($"Verified {entries.Count} Go MemoryPack payloads against C# MemoryPack 1.22.0 ({CurrentTfm}).");
    }

    void VerifyGoEntries(Dictionary<string, string> entries)
    {
        var missing = _goVerifiers.Keys.Where(k => !entries.ContainsKey(k)).OrderBy(k => k, StringComparer.Ordinal).ToList();
        if (missing.Count > 0)
            throw new Exception($"Go output is missing expected case(s): {string.Join(", ", missing)}");

        var unexpected = entries.Keys.Where(k => !_goVerifiers.ContainsKey(k)).OrderBy(k => k, StringComparer.Ordinal).ToList();
        if (unexpected.Count > 0)
            throw new Exception($"Go output contains unexpected case(s): {string.Join(", ", unexpected)}");

        foreach (var (name, verify) in _goVerifiers)
        {
            byte[] payload;
            try
            {
                payload = Convert.FromHexString(entries[name]);
            }
            catch (FormatException ex)
            {
                throw new Exception($"Case {name}: invalid hex payload", ex);
            }
            verify(payload);
        }
    }

    SortedDictionary<string, string> BuildFixtures()
    {
        var fixtures = new SortedDictionary<string, string>(StringComparer.Ordinal);
        CommonFixtures.AddAll(fixtures);

        // .NET scalar & value types (zero uninitialized padding; never normalized)
        AddExact(fixtures, "guid-asymmetric", GuidAsymmetric, (a, b) => a == b);
        AddExact(fixtures, "decimal-positive-trailing", DecimalPositiveTrailing, DecimalExactEquals);
        AddExact(fixtures, "decimal-negative-asymmetric", DecimalNegativeAsymmetric, DecimalExactEquals);
        AddExact(fixtures, "decimal-negative-zero", DecimalNegativeZero, DecimalExactEquals);
        AddExact(fixtures, "datetime-unspecified", DateTimeUnspecified, DateTimeExactEquals);
        AddExact(fixtures, "datetime-utc", DateTimeUtc, DateTimeExactEquals);
        AddExact(fixtures, "datetime-local", DateTimeLocal, DateTimeExactEquals);
        AddExact(fixtures, "timespan-negative", TimeSpanNegative, (a, b) => a.Ticks == b.Ticks);
        AddExact(fixtures, "timespan-positive", TimeSpanPositive, (a, b) => a.Ticks == b.Ticks);
        AddExact(fixtures, "net10-datetimeoffset-neg300", Net10Neg300, Net10DtoEquals);
        AddExact(fixtures, "net10-datetimeoffset-pos540", Net10Pos540, Net10DtoEquals);
        AddExact(fixtures, "unity-datetimeoffset-neg300", UnityNeg300, UnityDtoEquals);
        AddExact(fixtures, "unity-datetimeoffset-pos540", UnityPos540, UnityDtoEquals);

        // Native System.DateTimeOffset for the current TFM (proven uninitialized padding only)
        AddWithPadding(fixtures, CurrentNativeDtoKey, DateTimeOffsetNeg300, DateTimeOffsetExactEquals, CurrentNativeDtoPadding);

        // Ordinary Nullable<T> (proven uninitialized alignment padding [1..align-1])
        AddWithPadding<Guid?>(fixtures, "nullable-guid-value", GuidAsymmetric, NullableEquals<Guid>((a, b) => a == b), (1, 3));
        AddWithPadding<Guid?>(fixtures, "nullable-guid-null", null, NullableEquals<Guid>((a, b) => a == b), (1, 3));
        AddWithPadding<decimal?>(fixtures, "nullable-decimal-value", DecimalNegativeAsymmetric, NullableEquals<decimal>(DecimalExactEquals), (1, 7));
        AddWithPadding<decimal?>(fixtures, "nullable-decimal-null", null, NullableEquals<decimal>(DecimalExactEquals), (1, 7));
        AddWithPadding<DateTime?>(fixtures, "nullable-datetime-value", DateTimeUtc, NullableEquals<DateTime>(DateTimeExactEquals), (1, 7));
        AddWithPadding<DateTime?>(fixtures, "nullable-datetime-null", null, NullableEquals<DateTime>(DateTimeExactEquals), (1, 7));
        AddWithPadding<TimeSpan?>(fixtures, "nullable-timespan-value", TimeSpanNegative, NullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks), (1, 7));
        AddWithPadding<TimeSpan?>(fixtures, "nullable-timespan-null", null, NullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks), (1, 7));
        AddWithPadding<Net10DateTimeOffset?>(fixtures, "nullable-net10-datetimeoffset-value", Net10Neg300, NullableEquals<Net10DateTimeOffset>(Net10DtoEquals), (1, 7));
        AddWithPadding<Net10DateTimeOffset?>(fixtures, "nullable-net10-datetimeoffset-null", null, NullableEquals<Net10DateTimeOffset>(Net10DtoEquals), (1, 7));
        AddWithPadding<UnityDateTimeOffset?>(fixtures, "nullable-unity-datetimeoffset-value", UnityNeg300, NullableEquals<UnityDateTimeOffset>(UnityDtoEquals), (1, 7));
        AddWithPadding<UnityDateTimeOffset?>(fixtures, "nullable-unity-datetimeoffset-null", null, NullableEquals<UnityDateTimeOffset>(UnityDtoEquals), (1, 7));

        // SafeNullable<T> (zero uninitialized padding; never normalized)
        AddExact(fixtures, "safe-nullable-guid-value", new SafeNullable<Guid>(GuidAsymmetric), SafeNullableEquals<Guid>((a, b) => a == b));
        AddExact(fixtures, "safe-nullable-guid-null", new SafeNullable<Guid>(), SafeNullableEquals<Guid>((a, b) => a == b));
        AddExact(fixtures, "safe-nullable-decimal-value", new SafeNullable<decimal>(DecimalNegativeAsymmetric), SafeNullableEquals<decimal>(DecimalExactEquals));
        AddExact(fixtures, "safe-nullable-decimal-null", new SafeNullable<decimal>(), SafeNullableEquals<decimal>(DecimalExactEquals));
        AddExact(fixtures, "safe-nullable-datetime-value", new SafeNullable<DateTime>(DateTimeUtc), SafeNullableEquals<DateTime>(DateTimeExactEquals));
        AddExact(fixtures, "safe-nullable-datetime-null", new SafeNullable<DateTime>(), SafeNullableEquals<DateTime>(DateTimeExactEquals));
        AddExact(fixtures, "safe-nullable-timespan-value", new SafeNullable<TimeSpan>(TimeSpanNegative), SafeNullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        AddExact(fixtures, "safe-nullable-timespan-null", new SafeNullable<TimeSpan>(), SafeNullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        AddExact(fixtures, "safe-nullable-net10-datetimeoffset-value", new SafeNullable<Net10DateTimeOffset>(Net10Neg300), SafeNullableEquals<Net10DateTimeOffset>(Net10DtoEquals));
        AddExact(fixtures, "safe-nullable-net10-datetimeoffset-null", new SafeNullable<Net10DateTimeOffset>(), SafeNullableEquals<Net10DateTimeOffset>(Net10DtoEquals));
        AddExact(fixtures, "safe-nullable-unity-datetimeoffset-value", new SafeNullable<UnityDateTimeOffset>(UnityNeg300), SafeNullableEquals<UnityDateTimeOffset>(UnityDtoEquals));
        AddExact(fixtures, "safe-nullable-unity-datetimeoffset-null", new SafeNullable<UnityDateTimeOffset>(), SafeNullableEquals<UnityDateTimeOffset>(UnityDtoEquals));
        AddExact(fixtures, "safe-nullable-int-value", new SafeNullable<int>(255), SafeNullableEquals<int>((a, b) => a == b));
        AddExact(fixtures, "safe-nullable-int-null", new SafeNullable<int>(), SafeNullableEquals<int>((a, b) => a == b));

        // Arrays
        AddExact(fixtures, "guid-array", new[] { GuidAsymmetric, GuidSecond }, ArrayEquals<Guid>((a, b) => a == b));
        AddExact(fixtures, "decimal-array", new[] { DecimalPositiveTrailing, DecimalNegativeAsymmetric, DecimalNegativeZero }, ArrayEquals<decimal>(DecimalExactEquals));
        AddExact(fixtures, "datetime-array", new[] { DateTimeUnspecified, DateTimeUtc, DateTimeLocal }, ArrayEquals<DateTime>(DateTimeExactEquals));
        AddExact(fixtures, "timespan-array", new[] { TimeSpanNegative, TimeSpanPositive }, ArrayEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        AddExact(fixtures, "net10-datetimeoffset-array", new[] { Net10Neg300, Net10Pos540 }, ArrayEquals<Net10DateTimeOffset>(Net10DtoEquals));
        AddExact(fixtures, "unity-datetimeoffset-array", new[] { UnityNeg300, UnityPos540 }, ArrayEquals<UnityDateTimeOffset>(UnityDtoEquals));
        AddExact(
            fixtures,
            "safe-nullable-guid-array",
            new[] { new SafeNullable<Guid>(GuidAsymmetric), new SafeNullable<Guid>(), new SafeNullable<Guid>(GuidSecond) },
            ArrayEquals<SafeNullable<Guid>>(SafeNullableEquals<Guid>((a, b) => a == b)));

        // Single-key dictionaries: Go-compatible vs unmanaged KVP alignment padding (int, long)
        AddExact(fixtures, "dict-int-int", DictIntInt, DictEquals<int, int>((a, b) => a == b));
        AddExact(fixtures, "dict-string-int", DictStringInt, DictEquals<string, int>((a, b) => a == b));
        // Dictionary<int, long> serializes KeyValuePair<int, long> as unmanaged (4-byte count + 4-byte key + 4-byte padding + 8-byte value = 20 bytes).
        AddWithPadding(fixtures, "dict-int-long", DictIntLong, DictEquals<int, long>((a, b) => a == b), (8, 4));

        // Inheritance & trailing-field integration objects
        AddExact(fixtures, "base-extra", BaseExtraSample, BaseExtraEquals);
        AddOrderWithPadding(fixtures, "order-full", OrderFull);
        AddOrderWithPadding(fixtures, "order-nulls", OrderNulls);

        return fixtures;
    }

    Dictionary<string, Action<byte[]>> BuildGoVerifiers()
    {
        var v = new Dictionary<string, Action<byte[]>>(StringComparer.Ordinal);
        void Expect<T>(string name, T expected, Func<T, T, bool> equals, Action<byte[]>? extraCheck = null)
        {
            v.Add(name, bytes =>
            {
                VerifyExactDecode(name, bytes, expected, equals);
                extraCheck?.Invoke(bytes);
            });
        }

        Expect("guid-asymmetric", GuidAsymmetric, (a, b) => a == b);
        Expect("decimal-positive-trailing", DecimalPositiveTrailing, DecimalExactEquals);
        Expect("decimal-negative-asymmetric", DecimalNegativeAsymmetric, DecimalExactEquals);
        Expect("decimal-negative-zero", DecimalNegativeZero, DecimalExactEquals);
        Expect("datetime-unspecified", DateTimeUnspecified, DateTimeExactEquals);
        Expect("datetime-utc", DateTimeUtc, DateTimeExactEquals);
        Expect("datetime-local", DateTimeLocal, DateTimeExactEquals);
        Expect("timespan-negative", TimeSpanNegative, (a, b) => a.Ticks == b.Ticks);
        Expect("timespan-positive", TimeSpanPositive, (a, b) => a.Ticks == b.Ticks);

        Expect("net10-datetimeoffset-neg300", Net10Neg300, Net10DtoEquals, bytes =>
        {
#if NET10_0_OR_GREATER
            VerifyExactDecode("net10-datetimeoffset-neg300 (native DateTimeOffset)", bytes, DateTimeOffsetNeg300, DateTimeOffsetExactEquals);
#endif
        });
        Expect("net10-datetimeoffset-pos540", Net10Pos540, Net10DtoEquals, bytes =>
        {
#if NET10_0_OR_GREATER
            VerifyExactDecode("net10-datetimeoffset-pos540 (native DateTimeOffset)", bytes, DateTimeOffsetPos540, DateTimeOffsetExactEquals);
#endif
        });
        Expect("unity-datetimeoffset-neg300", UnityNeg300, UnityDtoEquals);
        Expect("unity-datetimeoffset-pos540", UnityPos540, UnityDtoEquals);

        Expect<Guid?>("nullable-guid-value", GuidAsymmetric, NullableEquals<Guid>((a, b) => a == b));
        Expect<Guid?>("nullable-guid-null", null, NullableEquals<Guid>((a, b) => a == b));
        Expect("safe-nullable-guid-value", new SafeNullable<Guid>(GuidAsymmetric), SafeNullableEquals<Guid>((a, b) => a == b));
        Expect("safe-nullable-guid-null", new SafeNullable<Guid>(), SafeNullableEquals<Guid>((a, b) => a == b));

        Expect<decimal?>("nullable-decimal-value", DecimalNegativeAsymmetric, NullableEquals<decimal>(DecimalExactEquals));
        Expect<decimal?>("nullable-decimal-null", null, NullableEquals<decimal>(DecimalExactEquals));
        Expect("safe-nullable-decimal-value", new SafeNullable<decimal>(DecimalNegativeAsymmetric), SafeNullableEquals<decimal>(DecimalExactEquals));
        Expect("safe-nullable-decimal-null", new SafeNullable<decimal>(), SafeNullableEquals<decimal>(DecimalExactEquals));

        Expect<DateTime?>("nullable-datetime-value", DateTimeUtc, NullableEquals<DateTime>(DateTimeExactEquals));
        Expect<DateTime?>("nullable-datetime-null", null, NullableEquals<DateTime>(DateTimeExactEquals));
        Expect("safe-nullable-datetime-value", new SafeNullable<DateTime>(DateTimeUtc), SafeNullableEquals<DateTime>(DateTimeExactEquals));
        Expect("safe-nullable-datetime-null", new SafeNullable<DateTime>(), SafeNullableEquals<DateTime>(DateTimeExactEquals));

        Expect<TimeSpan?>("nullable-timespan-value", TimeSpanNegative, NullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        Expect<TimeSpan?>("nullable-timespan-null", null, NullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        Expect("safe-nullable-timespan-value", new SafeNullable<TimeSpan>(TimeSpanNegative), SafeNullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        Expect("safe-nullable-timespan-null", new SafeNullable<TimeSpan>(), SafeNullableEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));

        Expect<Net10DateTimeOffset?>("nullable-net10-datetimeoffset-value", Net10Neg300, NullableEquals<Net10DateTimeOffset>(Net10DtoEquals));
        Expect<Net10DateTimeOffset?>("nullable-net10-datetimeoffset-null", null, NullableEquals<Net10DateTimeOffset>(Net10DtoEquals));
        Expect<UnityDateTimeOffset?>("nullable-unity-datetimeoffset-value", UnityNeg300, NullableEquals<UnityDateTimeOffset>(UnityDtoEquals));
        Expect<UnityDateTimeOffset?>("nullable-unity-datetimeoffset-null", null, NullableEquals<UnityDateTimeOffset>(UnityDtoEquals));
        Expect("safe-nullable-net10-datetimeoffset-value", new SafeNullable<Net10DateTimeOffset>(Net10Neg300), SafeNullableEquals<Net10DateTimeOffset>(Net10DtoEquals));
        Expect("safe-nullable-net10-datetimeoffset-null", new SafeNullable<Net10DateTimeOffset>(), SafeNullableEquals<Net10DateTimeOffset>(Net10DtoEquals));
        Expect("safe-nullable-unity-datetimeoffset-value", new SafeNullable<UnityDateTimeOffset>(UnityNeg300), SafeNullableEquals<UnityDateTimeOffset>(UnityDtoEquals));
        Expect("safe-nullable-unity-datetimeoffset-null", new SafeNullable<UnityDateTimeOffset>(), SafeNullableEquals<UnityDateTimeOffset>(UnityDtoEquals));

        Expect("safe-nullable-int-value", new SafeNullable<int>(255), SafeNullableEquals<int>((a, b) => a == b), bytes =>
        {
            VerifyExactDecode("safe-nullable-int-value (as int?)", bytes, (int?)255, NullableEquals<int>((a, b) => a == b));
        });
        Expect("safe-nullable-int-null", new SafeNullable<int>(), SafeNullableEquals<int>((a, b) => a == b), bytes =>
        {
            VerifyExactDecode("safe-nullable-int-null (as int?)", bytes, (int?)null, NullableEquals<int>((a, b) => a == b));
        });

        Expect("guid-array", new[] { GuidAsymmetric, GuidSecond }, ArrayEquals<Guid>((a, b) => a == b));
        Expect("decimal-array", new[] { DecimalPositiveTrailing, DecimalNegativeAsymmetric, DecimalNegativeZero }, ArrayEquals<decimal>(DecimalExactEquals));
        Expect("datetime-array", new[] { DateTimeUnspecified, DateTimeUtc, DateTimeLocal }, ArrayEquals<DateTime>(DateTimeExactEquals));
        Expect("timespan-array", new[] { TimeSpanNegative, TimeSpanPositive }, ArrayEquals<TimeSpan>((a, b) => a.Ticks == b.Ticks));
        Expect("net10-datetimeoffset-array", new[] { Net10Neg300, Net10Pos540 }, ArrayEquals<Net10DateTimeOffset>(Net10DtoEquals));
        Expect("unity-datetimeoffset-array", new[] { UnityNeg300, UnityPos540 }, ArrayEquals<UnityDateTimeOffset>(UnityDtoEquals));
        Expect(
            "safe-nullable-guid-array",
            new[] { new SafeNullable<Guid>(GuidAsymmetric), new SafeNullable<Guid>(), new SafeNullable<Guid>(GuidSecond) },
            ArrayEquals<SafeNullable<Guid>>(SafeNullableEquals<Guid>((a, b) => a == b)));

        Expect("dict-int-int", DictIntInt, DictEquals<int, int>((a, b) => a == b));
        Expect("dict-string-int", DictStringInt, DictEquals<string, int>((a, b) => a == b));

        Expect("base-extra", BaseExtraSample, BaseExtraEquals);
        Expect("order-generated", OrderFull, OrderEquals);
        Expect("order-reflection", OrderFull, OrderEquals);
        Expect("order-nulls-generated", OrderNulls, OrderEquals);
        Expect("order-nulls-reflection", OrderNulls, OrderEquals);

        return v;
    }

    void RunSelfChecks(SortedDictionary<string, string> fixtures)
    {
        // 1. Prove that Net10DateTimeOffset, UnityDateTimeOffset, and SafeNullable<T>
        //    have zero uninitialized padding even over dirty 0xAA memory.
        VerifyNoUninitializedPadding(() => new Net10DateTimeOffset(DateTimeOffsetNeg300), fixtures["net10-datetimeoffset-neg300"]);
        VerifyNoUninitializedPadding(() => new UnityDateTimeOffset(DateTimeOffsetNeg300), fixtures["unity-datetimeoffset-neg300"]);
        VerifyNoUninitializedPadding(() => new SafeNullable<Guid>(GuidAsymmetric), fixtures["safe-nullable-guid-value"]);
        VerifyNoUninitializedPadding(() => new SafeNullable<Guid>(), fixtures["safe-nullable-guid-null"]);
        VerifyNoUninitializedPadding(() => new SafeNullable<decimal>(DecimalNegativeAsymmetric), fixtures["safe-nullable-decimal-value"]);

        // 2. Verify Net10DateTimeOffset decodes .NET 9 native layout even with non-zero bytes in [2..7].
        var net9Dirty = Convert.FromHexString(fixtures["net10-datetimeoffset-neg300"]);
        FillRanges(net9Dirty, (2, 6));
        VerifyExactDecode("net10-from-dirty-net9", net9Dirty, Net10Neg300, Net10DtoEquals);

        // 3. Verify SafeNullable<Guid> decodes when non-zero bytes occupy bytes [1..15] of hasValue.
        var safeDirtyVal = Convert.FromHexString(fixtures["safe-nullable-guid-value"]);
        FillRanges(safeDirtyVal, (1, 15));
        VerifyExactDecode("safe-nullable-guid-dirty-hasvalue-true", safeDirtyVal, new SafeNullable<Guid>(GuidAsymmetric), SafeNullableEquals<Guid>((a, b) => a == b));

        var safeDirtyNull = Convert.FromHexString(fixtures["safe-nullable-guid-null"]);
        FillRanges(safeDirtyNull, (1, 15));
        VerifyExactDecode("safe-nullable-guid-dirty-hasvalue-false", safeDirtyNull, new SafeNullable<Guid>(), SafeNullableEquals<Guid>((a, b) => a == b));

        // 4. Verify exact layout expectations from the specification.
        if (fixtures["guid-asymmetric"] != "33221100554477668899AABBCCDDEEFF")
            throw new Exception($"Unexpected guid-asymmetric bytes: {fixtures["guid-asymmetric"]}");
        if (fixtures["base-extra"] != "020B00000016000000")
            throw new Exception($"Unexpected base-extra bytes: {fixtures["base-extra"]}");
        if (Convert.FromHexString(fixtures["nullable-guid-value"]).Length != 20)
            throw new Exception("nullable-guid-value must be 20 bytes");
        if (Convert.FromHexString(fixtures["safe-nullable-guid-value"]).Length != 32)
            throw new Exception("safe-nullable-guid-value must be 32 bytes");
        if (Convert.FromHexString(fixtures["dict-int-long"]).Length != 20)
            throw new Exception("dict-int-long must be 20 bytes (includes 4-byte KVP alignment padding)");

#if NET10_0_OR_GREATER
        if (fixtures[NativeNet10Key] != fixtures["net10-datetimeoffset-neg300"])
            throw new Exception("On .NET 10, native DateTimeOffset must match Net10DateTimeOffset");
#else
        if (fixtures[NativeNet9Key] == fixtures["net10-datetimeoffset-neg300"])
            throw new Exception("On .NET 9, native DateTimeOffset for -300 minutes must differ from Net10DateTimeOffset");
#endif

        // 5. Negative self-checks: mutations and malformed inputs MUST fail verification.
        var swappedGuid = Convert.FromHexString(fixtures["guid-asymmetric"]);
        (swappedGuid[0], swappedGuid[3]) = (swappedGuid[3], swappedGuid[0]);
        (swappedGuid[1], swappedGuid[2]) = (swappedGuid[2], swappedGuid[1]);
        ExpectThrows("swapped Guid first 4 bytes", () => VerifyExactDecode("guid-swapped", swappedGuid, GuidAsymmetric, (a, b) => a == b));

        var trailingGuid = Convert.FromHexString(fixtures["guid-asymmetric"]).Concat(new byte[] { 0x00 }).ToArray();
        ExpectThrows("trailing byte on Guid", () => VerifyExactDecode("guid-trailing", trailingGuid, GuidAsymmetric, (a, b) => a == b));

        var trailingOrder = Convert.FromHexString(fixtures["order-full"]).Concat(new byte[] { 0x00 }).ToArray();
        ExpectThrows("trailing byte on Order", () => VerifyExactDecode("order-trailing", trailingOrder, OrderFull, OrderEquals));

        ExpectThrows("duplicate JSON keys", () => ParseStrictJson("""{"a":"01","a":"02"}"""));
        ExpectThrows("negative zero vs positive zero decimal", () => VerifyExactDecode("dec-zero-sign", MemoryPackSerializer.Serialize(0.00m), DecimalNegativeZero, DecimalExactEquals));
        ExpectThrows("DateTime kind mismatch", () => VerifyExactDecode("dt-kind", Convert.FromHexString(fixtures["datetime-utc"]), DateTimeLocal, DateTimeExactEquals));

        // 6. Cross-TFM native DateTimeOffset canonical fixture checks (positive control + altered-byte regressions).
        var net10Hex = fixtures["net10-datetimeoffset-neg300"];
        var canonicalNet9Hex = ExpectedCanonicalNativeNet9Hex(net10Hex);
#if NET10_0_OR_GREATER
        var expectedOtherNativeHex = canonicalNet9Hex;
        var wrongTfmNativeHex = net10Hex;
#else
        var expectedOtherNativeHex = net10Hex;
        var wrongTfmNativeHex = canonicalNet9Hex;
#endif
        VerifyOtherTfmNativeDateTimeOffset(expectedOtherNativeHex, net10Hex);
        ExpectThrows($"{OtherNativeDtoKey} with wrong TFM layout", () => VerifyOtherTfmNativeDateTimeOffset(wrongTfmNativeHex, net10Hex));
        foreach (var byteOffset in new[] { 2, 3, 4, 5, 6, 7, 8 })
        {
            var mutated = Convert.FromHexString(expectedOtherNativeHex);
            mutated[byteOffset] ^= 0x4D;
            var mutatedHex = Convert.ToHexString(mutated);
            ExpectThrows(
                $"{OtherNativeDtoKey} mutated at byte {byteOffset}",
                () => VerifyOtherTfmNativeDateTimeOffset(mutatedHex, net10Hex));
        }

        // 7. Existing-file merge behavior for --write: zero-byte files start fresh,
        //    valid other-TFM fixtures are preserved, and malformed or mutated nonempty JSON fails.
        var emptyMerge = new SortedDictionary<string, string>(fixtures, StringComparer.Ordinal);
        MergeOtherTfmFixtureForWrite(emptyMerge, Array.Empty<byte>());
        if (emptyMerge.Count != fixtures.Count || emptyMerge.ContainsKey(OtherNativeDtoKey))
            throw new Exception("Zero-byte existing file must leave current-TFM fixtures unchanged");

        var validOtherJson = Encoding.UTF8.GetBytes(
            CommonFixtures.FormatJson(new SortedDictionary<string, string>(StringComparer.Ordinal)
            {
                [OtherNativeDtoKey] = expectedOtherNativeHex,
            }));
        var preservedMerge = new SortedDictionary<string, string>(fixtures, StringComparer.Ordinal);
        MergeOtherTfmFixtureForWrite(preservedMerge, validOtherJson);
        if (!preservedMerge.TryGetValue(OtherNativeDtoKey, out var preservedHex) || preservedHex != expectedOtherNativeHex)
            throw new Exception($"Valid {OtherNativeDtoKey} was not preserved during --write merge");

        var bomPrefixedJson = Encoding.UTF8.GetPreamble().Concat(validOtherJson).ToArray();
        var bomMerge = new SortedDictionary<string, string>(fixtures, StringComparer.Ordinal);
        MergeOtherTfmFixtureForWrite(bomMerge, bomPrefixedJson);
        if (!bomMerge.TryGetValue(OtherNativeDtoKey, out var bomPreservedHex) || bomPreservedHex != expectedOtherNativeHex)
            throw new Exception($"Valid BOM-prefixed {OtherNativeDtoKey} was not preserved during --write merge");

        ExpectThrows("ParseStrictJson rejects empty input", () => ParseStrictJson(string.Empty));
        ExpectThrows("BOM-only nonempty file on --write", () => MergeOtherTfmFixtureForWrite(new SortedDictionary<string, string>(fixtures, StringComparer.Ordinal), Encoding.UTF8.GetPreamble()));
        ExpectThrows("malformed nonempty JSON on --write", () => MergeOtherTfmFixtureForWrite(new SortedDictionary<string, string>(fixtures, StringComparer.Ordinal), Encoding.UTF8.GetBytes("{")));
        ExpectThrows("whitespace-only nonempty JSON on --write", () => MergeOtherTfmFixtureForWrite(new SortedDictionary<string, string>(fixtures, StringComparer.Ordinal), Encoding.UTF8.GetBytes(" \n")));
    }

    static void MergeOtherTfmFixtureForWrite(SortedDictionary<string, string> fixtures, byte[] existingBytes)
    {
        if (existingBytes.Length == 0)
            return;

        using var reader = new StreamReader(new MemoryStream(existingBytes, writable: false), Encoding.UTF8, detectEncodingFromByteOrderMarks: true);
        var existing = ParseStrictJson(reader.ReadToEnd());
        if (existing.TryGetValue(OtherNativeDtoKey, out var otherHex))
        {
            VerifyOtherTfmNativeDateTimeOffset(otherHex, fixtures["net10-datetimeoffset-neg300"]);
            fixtures[OtherNativeDtoKey] = otherHex;
        }
    }

    static string ExpectedCanonicalNativeNet9Hex(string net10ExpectedHex)
    {
        var expected = Convert.FromHexString(net10ExpectedHex);
        if (expected.Length != 16)
            throw new Exception($"Unexpected {NativeNet10Key} length: {expected.Length}");
        // .NET 9 System.DateTimeOffset stores short _offsetMinutes at [0..1],
        // 6 bytes of alignment padding at [2..7] (zeroed in the canonical fixture),
        // and DateTime _dateTime (UTC ticks) at [8..15].
        Array.Clear(expected, 2, 6);
        return Convert.ToHexString(expected);
    }

    static void VerifyOtherTfmNativeDateTimeOffset(string otherHex, string net10ExpectedHex)
    {
        var bytes = Convert.FromHexString(otherHex);
        if (bytes.Length != 16)
            throw new Exception($"{OtherNativeDtoKey} must be 16 bytes, got {bytes.Length}");
        VerifyExactDecode(OtherNativeDtoKey, bytes, Net10Neg300, Net10DtoEquals);

#if NET10_0_OR_GREATER
        // Other TFM is net9.0: require the entire canonical .NET 9 native fixture (including bytes [2..7] == 0).
        // Separate non-zero padding decode coverage is preserved in RunSelfChecks.
        var expectedNet9Hex = ExpectedCanonicalNativeNet9Hex(net10ExpectedHex);
        if (otherHex == net10ExpectedHex)
            throw new Exception($"{NativeNet9Key} must preserve .NET 9 16-bit offset layout, not .NET 10 layout");
        if (otherHex != expectedNet9Hex)
            throw new Exception($"{NativeNet9Key} must match canonical .NET 9 layout ({expectedNet9Hex}), got {otherHex}");
#else
        // Other TFM is net10.0: must match Net10DateTimeOffset byte-for-byte.
        if (otherHex != net10ExpectedHex)
            throw new Exception($"{NativeNet10Key} must match Net10DateTimeOffset ({net10ExpectedHex}), got {otherHex}");
#endif
    }

    static void AddExact<T>(SortedDictionary<string, string> fixtures, string name, T value, Func<T, T, bool> equals)
    {
        var bytes = MemoryPackSerializer.Serialize(value);
        VerifyExactDecode(name, bytes, value, equals);
        var decoded = default(T);
        MemoryPackSerializer.Deserialize(bytes, ref decoded);
        if (!bytes.AsSpan().SequenceEqual(MemoryPackSerializer.Serialize(decoded)))
            throw new Exception($"Reference round trip differs for {name}");
        fixtures.Add(name, Convert.ToHexString(bytes));
    }

    static void AddWithPadding<T>(
        SortedDictionary<string, string> fixtures,
        string name,
        T value,
        Func<T, T, bool> equals,
        params (int Offset, int Length)[] paddingRanges)
    {
        var bytes = MemoryPackSerializer.Serialize(value);
        ZeroRanges(bytes, paddingRanges);
        VerifyExactDecode(name, bytes, value, equals);

        // Verify decoding also succeeds with non-zero bytes in every proven padding range.
        var dirty = (byte[])bytes.Clone();
        FillRanges(dirty, paddingRanges);
        VerifyExactDecode($"{name} (non-zero padding)", dirty, value, equals);

        fixtures.Add(name, Convert.ToHexString(bytes));
    }

    static void AddOrderWithPadding(SortedDictionary<string, string> fixtures, string name, Order value)
    {
        var bytes = MemoryPackSerializer.Serialize(value);
        AssertOrderPaddingAnchors(bytes, value);
        ZeroRanges(bytes, OrderPadding);
        VerifyExactDecode(name, bytes, value, OrderEquals);

        var dirty = (byte[])bytes.Clone();
        FillRanges(dirty, OrderPadding);
        VerifyExactDecode($"{name} (non-zero padding)", dirty, value, OrderEquals);

        fixtures.Add(name, Convert.ToHexString(bytes));
    }

    static void AssertOrderPaddingAnchors(byte[] bytes, Order value)
    {
        if (bytes.Length < 233 || bytes[0] != 15)
            throw new Exception($"Unexpected Order header/length: len={bytes.Length}, header={bytes[0]}");
        byte wantOptGuid = value.OptionalGuid.HasValue ? (byte)1 : (byte)0;
        byte wantNullGuid = value.NullGuid.HasValue ? (byte)1 : (byte)0;
        byte wantOptCount = value.OptionalCount.HasValue ? (byte)1 : (byte)0;
        if (bytes[85] != wantOptGuid || bytes[105] != wantNullGuid || bytes[221] != wantOptCount)
            throw new Exception("Order Nullable<T> padding anchor offsets do not match expected flags");
    }

    static void VerifyExactDecode<T>(string name, byte[] bytes, T expected, Func<T, T, bool> equals)
    {
        T? decoded = default;
        int consumed = MemoryPackSerializer.Deserialize(bytes.AsSpan(), ref decoded);
        if (consumed != bytes.Length)
            throw new Exception($"{name}: consumed {consumed} bytes, want {bytes.Length}");
        if (!equals(decoded!, expected))
            throw new Exception($"{name}: decoded value differs from expected");
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    static void VerifyNoUninitializedPadding<T>(Func<T> ctor, string expectedHex) where T : struct
    {
        T target = default;
        MemoryMarshal.CreateSpan(ref Unsafe.As<T, byte>(ref target), Unsafe.SizeOf<T>()).Fill(0xAA);
        target = ctor();
        var actualHex = Convert.ToHexString(MemoryPackSerializer.Serialize(target));
        if (actualHex != expectedHex)
            throw new Exception($"Type {typeof(T).Name} leaked uninitialized padding: got {actualHex}, want {expectedHex}");
    }

    static void ZeroRanges(byte[] bytes, (int Offset, int Length)[] ranges)
    {
        foreach (var (offset, length) in ranges)
            Array.Clear(bytes, offset, length);
    }

    static void FillRanges(byte[] bytes, params (int Offset, int Length)[] ranges)
    {
        foreach (var (offset, length) in ranges)
            bytes.AsSpan(offset, length).Fill(0xA5);
    }

    static void ExpectThrows(string label, Action action)
    {
        try
        {
            action();
        }
        catch
        {
            return;
        }
        throw new Exception($"Expected failure did not occur for: {label}");
    }

    static Dictionary<string, string> ParseStrictJson(string json)
    {
        using var doc = JsonDocument.Parse(json);
        if (doc.RootElement.ValueKind != JsonValueKind.Object)
            throw new Exception("Fixture JSON root must be an object");

        var result = new Dictionary<string, string>(StringComparer.Ordinal);
        foreach (var prop in doc.RootElement.EnumerateObject())
        {
            if (prop.Value.ValueKind != JsonValueKind.String)
                throw new Exception($"Fixture key {prop.Name} must have a hex string value");
            if (!result.TryAdd(prop.Name, prop.Value.GetString()!))
                throw new Exception($"Duplicate JSON key: {prop.Name}");
        }
        return result;
    }

    static void DescribeFixtureDiff(Dictionary<string, string> actual, SortedDictionary<string, string> expected)
    {
        foreach (var key in expected.Keys.Where(k => !actual.ContainsKey(k)))
            Console.Error.WriteLine($"Missing fixture: {key}");
        foreach (var key in actual.Keys.Where(k => !expected.ContainsKey(k)))
            Console.Error.WriteLine($"Unexpected fixture: {key}");
        foreach (var (key, want) in expected)
        {
            if (actual.TryGetValue(key, out var got) && got != want)
                Console.Error.WriteLine($"Mismatch {key}:\n  got : {got}\n  want: {want}");
        }
    }

    static bool DecimalExactEquals(decimal a, decimal b) => decimal.GetBits(a).SequenceEqual(decimal.GetBits(b));
    static bool DateTimeExactEquals(DateTime a, DateTime b) => Unsafe.BitCast<DateTime, ulong>(a) == Unsafe.BitCast<DateTime, ulong>(b);
    static bool DateTimeOffsetExactEquals(DateTimeOffset a, DateTimeOffset b) => a.UtcTicks == b.UtcTicks && a.Offset == b.Offset;
    static bool Net10DtoEquals(Net10DateTimeOffset a, Net10DateTimeOffset b) => DateTimeOffsetExactEquals(a.ToDateTimeOffset(), b.ToDateTimeOffset());
    static bool UnityDtoEquals(UnityDateTimeOffset a, UnityDateTimeOffset b) => DateTimeOffsetExactEquals(a.ToDateTimeOffset(), b.ToDateTimeOffset());

    static Func<T?, T?, bool> NullableEquals<T>(Func<T, T, bool> inner) where T : struct =>
        (a, b) => a.HasValue == b.HasValue && (!a.HasValue || inner(a.GetValueOrDefault(), b.GetValueOrDefault()));

    static Func<SafeNullable<T>, SafeNullable<T>, bool> SafeNullableEquals<T>(Func<T, T, bool> inner) where T : unmanaged =>
        (a, b) => a.HasValue == b.HasValue && (!a.HasValue || inner(a.Value, b.Value));

    static Func<T[]?, T[]?, bool> ArrayEquals<T>(Func<T, T, bool> inner) =>
        (a, b) =>
        {
            if (ReferenceEquals(a, b)) return true;
            if (a is null || b is null || a.Length != b.Length) return false;
            for (int i = 0; i < a.Length; i++)
            {
                if (!inner(a[i], b[i])) return false;
            }
            return true;
        };

    static Func<Dictionary<TKey, TVal>?, Dictionary<TKey, TVal>?, bool> DictEquals<TKey, TVal>(Func<TVal, TVal, bool> valEquals) where TKey : notnull =>
        (a, b) =>
        {
            if (ReferenceEquals(a, b)) return true;
            if (a is null || b is null || a.Count != b.Count) return false;
            foreach (var (k, v) in b)
            {
                if (!a.TryGetValue(k, out var got) || !valEquals(got, v)) return false;
            }
            return true;
        };

    static bool BaseExtraEquals(BaseExtra? a, BaseExtra? b) =>
        a is not null && b is not null && a.Id == b.Id && a.Extra == b.Extra;

    static bool OrderEquals(Order? a, Order? b) =>
        a is not null && b is not null &&
        a.Id == b.Id &&
        a.RequestId == b.RequestId &&
        DecimalExactEquals(a.Amount, b.Amount) &&
        DateTimeExactEquals(a.CreatedAt, b.CreatedAt) &&
        a.Duration.Ticks == b.Duration.Ticks &&
        Net10DtoEquals(a.ScheduledAt, b.ScheduledAt) &&
        UnityDtoEquals(a.LegacyAt, b.LegacyAt) &&
        NullableEquals<Guid>((x, y) => x == y)(a.OptionalGuid, b.OptionalGuid) &&
        NullableEquals<Guid>((x, y) => x == y)(a.NullGuid, b.NullGuid) &&
        SafeNullableEquals<Guid>((x, y) => x == y)(a.SafeGuid, b.SafeGuid) &&
        SafeNullableEquals<Guid>((x, y) => x == y)(a.SafeGuidNull, b.SafeGuidNull) &&
        SafeNullableEquals<decimal>(DecimalExactEquals)(a.SafeAmount, b.SafeAmount) &&
        NullableEquals<int>((x, y) => x == y)(a.OptionalCount, b.OptionalCount) &&
        a.Note == b.Note &&
        a.Tail == b.Tail;
}

[MemoryPackable]
public partial class OrderBase
{
    public int Id { get; set; }
}

[MemoryPackable]
public partial class BaseExtra : OrderBase
{
    public int Extra { get; set; }
}

[MemoryPackable]
public partial class Order : OrderBase
{
    public Guid RequestId { get; set; }
    public decimal Amount { get; set; }
    public DateTime CreatedAt { get; set; }
    public TimeSpan Duration { get; set; }
    public Net10DateTimeOffset ScheduledAt { get; set; }
    public UnityDateTimeOffset LegacyAt { get; set; }
    public Guid? OptionalGuid { get; set; }
    public Guid? NullGuid { get; set; }
    public SafeNullable<Guid> SafeGuid { get; set; }
    public SafeNullable<Guid> SafeGuidNull { get; set; }
    public SafeNullable<decimal> SafeAmount { get; set; }
    public int? OptionalCount { get; set; }
    public string? Note { get; set; }
    public uint Tail { get; set; }
}

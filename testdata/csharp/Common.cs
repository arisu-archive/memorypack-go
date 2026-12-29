using MemoryPack;
using System.Text.Json;

public static class CommonFixtures
{
    public static void Add<T>(SortedDictionary<string, string> fixtures, string name, T value, MemoryPackSerializerOptions? options = null)
    {
        var bytes = MemoryPackSerializer.Serialize(value, options);
        fixtures.Add(name, Convert.ToHexString(bytes));
        // Verify that the reference decoder accepts the fixture as its declared schema and consumes all bytes.
        T? decoded = default;
        var consumed = MemoryPackSerializer.Deserialize(bytes.AsSpan(), ref decoded);
        if (consumed != bytes.Length)
            throw new Exception($"Reference decode consumed {consumed} of {bytes.Length} bytes for {name}");
        if (!bytes.AsSpan().SequenceEqual(MemoryPackSerializer.Serialize(decoded, options)))
            throw new Exception($"Reference round trip differs for {name}");
    }

    public static void AddAll(SortedDictionary<string, string> fixtures)
    {
        Add(fixtures, "int8-negative", (sbyte)-128);
        Add(fixtures, "uint8", byte.MaxValue);
        Add(fixtures, "uint16", ushort.MaxValue);
        Add(fixtures, "uint32", uint.MaxValue);
        Add(fixtures, "uint64", ulong.MaxValue);
        Add(fixtures, "utf8", "A界\U0001D11E");
        Add(fixtures, "utf16", "A界\U0001D11E", MemoryPackSerializerOptions.Utf16);
        Add<string?>(fixtures, "string-null", null);
        Add(fixtures, "string-empty", "");
        Add<bool?>(fixtures, "nullable-bool", true);
        Add<byte?>(fixtures, "nullable-byte", 255);
        Add<short?>(fixtures, "nullable-short", -255);
        Add<int?>(fixtures, "nullable-int", 255);
        Add<uint?>(fixtures, "nullable-uint", uint.MaxValue);
        Add<long?>(fixtures, "nullable-long", -1);
        Add<ulong?>(fixtures, "nullable-ulong", ulong.MaxValue);
        Add<float?>(fixtures, "nullable-float", 1.5f);
        Add<double?>(fixtures, "nullable-double", -2.25);
        Add<int?>(fixtures, "nullable-int-null", null);
        Add<long?>(fixtures, "nullable-long-null", null);
        Add<IMessage>(fixtures, "union-small", new NumberMessage { Value = 42 });
        Add<IMessage>(fixtures, "union-249", new BoundaryMessage { Value = -1 });
        Add<IMessage>(fixtures, "union-wide", new TextMessage { Value = "hello" });
        Add<IMessage>(fixtures, "union-max", new MaxMessage { Value = 65535 });
        Add<IMessage?>(fixtures, "union-null", null);
        Add(fixtures, "union-list", new IMessage?[] { new NumberMessage { Value = 42 }, null, new TextMessage { Value = "hello" } });
        Add(fixtures, "union-holder", new Envelope { Message = new TextMessage { Value = "hello" } });
        Add(fixtures, "union-map", new Dictionary<string, IMessage> { ["item"] = new NumberMessage { Value = 42 } });
        Add(fixtures, "object-old", new OldObject { Value = 42 });
        Add(fixtures, "object-new", new NewObject { Value = 42, Text = "hello" });
        Add(fixtures, "version-old", new OldVersion { Value = 42, Removed = 999, Text = "hello" });
        Add(fixtures, "version-new", new NewVersion { Value = 42, Text = "hello", Added = 7 });
        Add(fixtures, "version-long", new LongVersion { Text = new string('a', 120) });
        Add(fixtures, "nullable-holder", new NullableHolder { Number = 255, Text = null });

        var evolved = MemoryPackSerializer.Deserialize<NewVersion>(Convert.FromHexString(fixtures["version-old"]))!;
        if (evolved.Value != 42 || evolved.Text != "hello" || evolved.Added != 0)
            throw new Exception("Old-to-new version-tolerant schema failed");
        var previous = MemoryPackSerializer.Deserialize<OldVersion>(Convert.FromHexString(fixtures["version-new"]))!;
        if (previous.Value != 42 || previous.Text != "hello" || previous.Removed != 0)
            throw new Exception("New-to-old version-tolerant schema failed");
        NewObject? existing = new() { Text = "existing" };
        MemoryPackSerializer.Deserialize(Convert.FromHexString(fixtures["object-old"]), ref existing);
        if (existing!.Value != 42 || existing.Text != "existing")
            throw new Exception("Ordinary overwrite must preserve absent members");
        NewVersion? existingVersion = new() { Added = 100 };
        MemoryPackSerializer.Deserialize(Convert.FromHexString(fixtures["version-old"]), ref existingVersion);
        if (existingVersion!.Added != 100)
            throw new Exception("Version overwrite must preserve absent members");
        OldVersion? existingOldVersion = new() { Removed = 100 };
        MemoryPackSerializer.Deserialize(Convert.FromHexString(fixtures["version-new"]), ref existingOldVersion);
        if (existingOldVersion!.Removed != 100)
            throw new Exception("Version overwrite must preserve deleted members");
    }

    public static string FormatJson(SortedDictionary<string, string> fixtures)
    {
        return JsonSerializer.Serialize(fixtures, new JsonSerializerOptions { WriteIndented = true }).Replace("\r\n", "\n") + "\n";
    }
}

[MemoryPackable]
[MemoryPackUnion(0, typeof(NumberMessage))]
[MemoryPackUnion(249, typeof(BoundaryMessage))]
[MemoryPackUnion(250, typeof(TextMessage))]
[MemoryPackUnion(65535, typeof(MaxMessage))]
public partial interface IMessage { }

[MemoryPackable]
public partial class NumberMessage : IMessage { public int Value { get; set; } }
[MemoryPackable]
public partial class BoundaryMessage : IMessage { public int Value { get; set; } }
[MemoryPackable]
public partial class TextMessage : IMessage { public string? Value { get; set; } }
[MemoryPackable]
public partial class MaxMessage : IMessage { public ushort Value { get; set; } }
[MemoryPackable]
public partial class Envelope { public IMessage? Message { get; set; } }
[MemoryPackable]
public partial class OldObject { public int Value { get; set; } }
[MemoryPackable]
public partial class NewObject { public int Value { get; set; } public string? Text { get; set; } }
[MemoryPackable]
public partial class NullableHolder { public int? Number { get; set; } public string? Text { get; set; } }

[MemoryPackable(GenerateType.VersionTolerant)]
public partial class OldVersion
{
    [MemoryPackOrder(0)] public int Value { get; set; }
    [MemoryPackOrder(1)] public long Removed { get; set; }
    [MemoryPackOrder(2)] public string? Text { get; set; }
}
[MemoryPackable(GenerateType.VersionTolerant)]
public partial class NewVersion
{
    [MemoryPackOrder(0)] public int Value { get; set; }
    [MemoryPackOrder(2)] public string? Text { get; set; }
    [MemoryPackOrder(3)] public short Added { get; set; }
}
[MemoryPackable(GenerateType.VersionTolerant)]
public partial class LongVersion
{
    [MemoryPackOrder(0)] public string? Text { get; set; }
}

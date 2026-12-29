// This executable is the independent wire-format oracle for the Go tests.
var fixtures = new SortedDictionary<string, string>();
CommonFixtures.AddAll(fixtures);

var json = CommonFixtures.FormatJson(fixtures);
if (args.Length != 2 || (args[0] != "--write" && args[0] != "--check"))
    throw new ArgumentException("Usage: --write PATH | --check PATH");
if (args[0] == "--write")
    File.WriteAllText(args[1], json);
else if (File.ReadAllText(args[1]).Replace("\r\n", "\n") != json)
    throw new Exception("Checked-in fixture bytes differ from MemoryPack 1.21.4 output");
Console.WriteLine($"Verified {fixtures.Count} C# MemoryPack 1.21.4 fixtures.");

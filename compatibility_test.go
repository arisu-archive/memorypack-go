package memorypack_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

func parseStrictFixtureJSON(data []byte) (map[string][]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := expectJSONDelim(dec, '{'); err != nil {
		return nil, err
	}

	fixtures := make(map[string][]byte)
	for dec.More() {
		key, decoded, err := readFixtureEntry(dec)
		if err != nil {
			return nil, err
		}
		if _, dup := fixtures[key]; dup {
			return nil, fmt.Errorf("duplicate fixture key %q", key)
		}
		fixtures[key] = decoded
	}

	if err := expectJSONDelim(dec, '}'); err != nil {
		return nil, err
	}
	extraTok, err := dec.Token()
	if !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("trailing malformed fixture JSON: %w", err)
		}
		return nil, fmt.Errorf("unexpected trailing JSON token %v", extraTok)
	}
	return fixtures, nil
}

func expectJSONDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("read fixture JSON delimiter %q: %w", want, err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != want {
		return fmt.Errorf("expected fixture JSON delimiter %q, got %v", want, tok)
	}
	return nil
}

func readFixtureEntry(dec *json.Decoder) (string, []byte, error) {
	keyTok, err := dec.Token()
	if err != nil {
		return "", nil, fmt.Errorf("read fixture key: %w", err)
	}
	key, ok := keyTok.(string)
	if !ok {
		return "", nil, fmt.Errorf("fixture key must be string, got %T", keyTok)
	}
	valTok, err := dec.Token()
	if err != nil {
		return "", nil, fmt.Errorf("read fixture value for %q: %w", key, err)
	}
	encoded, ok := valTok.(string)
	if !ok {
		return "", nil, fmt.Errorf("fixture %q value must be string, got %T", key, valTok)
	}
	decoded, err := hex.DecodeString(encoded)
	if err != nil {
		return "", nil, fmt.Errorf("fixture %q invalid hex: %w", key, err)
	}
	return key, decoded, nil
}

func loadFixtureFile(t *testing.T, path string) map[string][]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := parseStrictFixtureJSON(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return fixtures
}

func csharpFixture(t *testing.T, name string) []byte {
	t.Helper()
	fixtures := loadFixtureFile(t, "testdata/compatibility.json")
	data, ok := fixtures[name]
	if !ok {
		t.Fatalf("missing C# fixture %q", name)
	}
	return data
}

func decodeExact[T any](data []byte, dst *T) error {
	r := memorypack.NewReader(data)
	if err := r.ReadValue(dst); err != nil {
		return err
	}
	if r.Remaining() != 0 {
		return &unexpectedTrailingBytesError{remaining: r.Remaining(), total: len(data)}
	}
	return nil
}

type unexpectedTrailingBytesError struct {
	remaining int
	total     int
}

func (e *unexpectedTrailingBytesError) Error() string {
	return fmt.Sprintf("decoded value left %d trailing bytes out of %d", e.remaining, e.total)
}

func checkCSharpFixture[T any](t *testing.T, name string, value T) {
	t.Helper()
	expected := csharpFixture(t, name)
	actual, err := memorypack.Serialize(&value)
	if err != nil {
		t.Errorf("%s encode: %v", name, err)
	} else if !bytes.Equal(actual, expected) {
		t.Errorf("%s bytes: got %X, want C# %X", name, actual, expected)
	}
	var decoded T
	if err = decodeExact(expected, &decoded); err != nil {
		t.Errorf("%s decode: %v", name, err)
	} else if !reflect.DeepEqual(decoded, value) {
		t.Errorf("%s value: got %#v, want %#v", name, decoded, value)
	}
}

func TestCSharpPrimitiveFixtures(t *testing.T) {
	checkCSharpFixture(t, "int8-negative", int8(-128))
	checkCSharpFixture(t, "uint8", uint8(255))
	checkCSharpFixture(t, "uint16", uint16(65535))
	checkCSharpFixture(t, "uint32", uint32(4294967295))
	checkCSharpFixture(t, "uint64", uint64(18446744073709551615))
	checkCSharpFixture(t, "utf8", "A界\U0001D11E")
	checkCSharpFixture(t, "string-empty", "")
	checkCSharpFixture(t, "string-null", (*string)(nil))
}

func TestCSharpUTF16Decode(t *testing.T) {
	var decoded string
	if err := memorypack.Deserialize(csharpFixture(t, "utf16"), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded != "A界\U0001D11E" {
		t.Fatalf("UTF-16 decoded %q, want %q", decoded, "A界\U0001D11E")
	}
}

func TestParseStrictFixtureJSON(t *testing.T) {
	valid, err := parseStrictFixtureJSON([]byte(`{"a":"0102","b":"FF"}`))
	if err != nil {
		t.Fatalf("valid fixture JSON failed: %v", err)
	}
	if !bytes.Equal(valid["a"], []byte{1, 2}) || !bytes.Equal(valid["b"], []byte{0xFF}) {
		t.Fatalf("unexpected parsed fixture values: %v", valid)
	}

	invalidCases := []struct {
		name string
		raw  string
	}{
		{name: "duplicate-key", raw: `{"guid-asymmetric":"FF","guid-asymmetric":"33221100554477668899AABBCCDDEEFF"}`},
		{name: "malformed-json", raw: `{"a":"01"`},
		{name: "trailing-object", raw: `{"a":"01"} {"b":"02"}`},
		{name: "trailing-garbage", raw: `{"a":"01"} trailing`},
		{name: "non-object-root", raw: `["01"]`},
		{name: "non-string-value", raw: `{"a":123}`},
		{name: "invalid-hex", raw: `{"a":"ZZ"}`},
	}
	for _, tc := range invalidCases {
		if _, parseErr := parseStrictFixtureJSON([]byte(tc.raw)); parseErr == nil {
			t.Errorf("%s: expected error for %s, got nil", tc.name, tc.raw)
		}
	}
}

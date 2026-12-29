package memorypack_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
	"github.com/arisu-archive/memorypack-go/v2/internal/interopmodel"
)

const (
	csharp122FixturePath = "testdata/compatibility-1.22.json"
	goOutputEnvVar       = "MEMORYPACK_GO_OUTPUT"

	// 2025-01-02T03:04:05.6780009 (ticks = 638713838456780009): matches Program.cs.
	sampleDateTimeTicks  = int64(638713838456780009)
	sampleUTCTicksNeg300 = sampleDateTimeTicks + 300*60*memorypack.TicksPerSecond
	sampleUTCTicksPos540 = sampleDateTimeTicks - 540*60*memorypack.TicksPerSecond
)

type csharp122Harness struct {
	t        *testing.T
	fixtures map[string][]byte
	checked  map[string]bool
	goOut    map[string]string
}

func newCSharp122Harness(t *testing.T) *csharp122Harness {
	t.Helper()
	return &csharp122Harness{
		t:        t,
		fixtures: loadFixtureFile(t, csharp122FixturePath),
		checked:  make(map[string]bool),
		goOut:    make(map[string]string),
	}
}

func (h *csharp122Harness) fixture(name string) []byte {
	h.t.Helper()
	data, ok := h.fixtures[name]
	if !ok {
		h.t.Fatalf("missing C# 1.22 fixture %q", name)
	}
	h.checked[name] = true
	return data
}

func (h *csharp122Harness) recordGoOutput(name string, payload []byte) {
	h.t.Helper()
	if _, dup := h.goOut[name]; dup {
		h.t.Fatalf("duplicate Go output case %q", name)
	}
	h.goOut[name] = strings.ToUpper(hex.EncodeToString(payload))
}

func checkFixture122[T any](h *csharp122Harness, name string, value T, emitGo bool) {
	h.t.Helper()
	expected := h.fixture(name)
	actual, err := memorypack.Serialize(&value)
	if err != nil {
		h.t.Errorf("%s encode: %v", name, err)
		return
	}
	if !bytes.Equal(actual, expected) {
		h.t.Errorf("%s bytes: got %X, want C# %X", name, actual, expected)
	}
	if emitGo {
		h.recordGoOutput(name, actual)
	}
	var decoded T
	if err = decodeExact(expected, &decoded); err != nil {
		h.t.Errorf("%s decode: %v", name, err)
	} else if !reflect.DeepEqual(decoded, value) {
		h.t.Errorf("%s value: got %#v, want %#v", name, decoded, value)
	}
}

type interopReferenceValues struct {
	guidAsymmetric            memorypack.Guid
	guidSecond                memorypack.Guid
	decimalPositiveTrailing   memorypack.Decimal
	decimalNegativeAsymmetric memorypack.Decimal
	decimalNegativeZero       memorypack.Decimal
	dateTimeUnspecified       memorypack.DateTime
	dateTimeUTC               memorypack.DateTime
	dateTimeLocal             memorypack.DateTime
	timeSpanNegative          memorypack.TimeSpan
	timeSpanPositive          memorypack.TimeSpan
	net10Neg300               memorypack.Net10DateTimeOffset
	net10Pos540               memorypack.Net10DateTimeOffset
	unityNeg300               memorypack.UnityDateTimeOffset
	unityPos540               memorypack.UnityDateTimeOffset
	orderFull                 interopmodel.Order
	orderNulls                interopmodel.Order
	reflOrderFull             interopmodel.ReflectionOrder
	reflOrderNulls            interopmodel.ReflectionOrder
}

func buildInteropReferenceValues(t *testing.T) interopReferenceValues {
	t.Helper()

	guidAsymmetric, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	guidSecond, err := memorypack.ParseGuid("fedcba98-7654-3210-0123-456789abcdef")
	if err != nil {
		t.Fatal(err)
	}

	const signBit int32 = -1 << 31
	decPosTrailing, err := memorypack.DecimalFromBits([4]int32{123456700, 0, 0, 4 << 16})
	if err != nil {
		t.Fatal(err)
	}
	decNegAsym, err := memorypack.DecimalFromBits([4]int32{0x11223344, 0x55667788, 0x09ABCDEF, signBit | (5 << 16)})
	if err != nil {
		t.Fatal(err)
	}
	decNegZero, err := memorypack.DecimalFromBits([4]int32{0, 0, 0, signBit | (2 << 16)})
	if err != nil {
		t.Fatal(err)
	}

	dtUnspec, err := memorypack.NewDateTime(sampleDateTimeTicks, memorypack.DateTimeKindUnspecified)
	if err != nil {
		t.Fatal(err)
	}
	dtUTC, err := memorypack.NewDateTime(sampleDateTimeTicks, memorypack.DateTimeKindUTC)
	if err != nil {
		t.Fatal(err)
	}
	dtLocal, err := memorypack.NewDateTime(sampleDateTimeTicks, memorypack.DateTimeKindLocal)
	if err != nil {
		t.Fatal(err)
	}

	tsNeg := memorypack.TimeSpan(-123456789012345)
	tsPos := memorypack.TimeSpan(987654321098765)

	net10Neg300, err := memorypack.NewNet10DateTimeOffset(sampleUTCTicksNeg300, -300)
	if err != nil {
		t.Fatal(err)
	}
	net10Pos540, err := memorypack.NewNet10DateTimeOffset(sampleUTCTicksPos540, 540)
	if err != nil {
		t.Fatal(err)
	}
	unityNeg300, err := memorypack.NewUnityDateTimeOffset(sampleUTCTicksNeg300, -300)
	if err != nil {
		t.Fatal(err)
	}
	unityPos540, err := memorypack.NewUnityDateTimeOffset(sampleUTCTicksPos540, 540)
	if err != nil {
		t.Fatal(err)
	}

	optGuid := guidSecond
	optCount := int32(-77)
	note := "interop-order-界"

	orderFull := interopmodel.Order{
		Base:          interopmodel.Base{ID: 101},
		RequestID:     guidAsymmetric,
		Amount:        decNegAsym,
		CreatedAt:     dtUTC,
		Duration:      tsNeg,
		ScheduledAt:   net10Neg300,
		LegacyAt:      unityNeg300,
		OptionalGuid:  &optGuid,
		NullGuid:      nil,
		SafeGuid:      memorypack.SafeNullable[memorypack.Guid]{Value: guidAsymmetric, HasValue: true},
		SafeGuidNull:  memorypack.SafeNullable[memorypack.Guid]{},
		SafeAmount:    memorypack.SafeNullable[memorypack.Decimal]{Value: decNegZero, HasValue: true},
		OptionalCount: &optCount,
		Note:          &note,
		Tail:          0xCAFEBABE,
	}
	orderNulls := interopmodel.Order{
		Base:        interopmodel.Base{ID: 202},
		RequestID:   guidSecond,
		Amount:      decPosTrailing,
		CreatedAt:   dtLocal,
		Duration:    tsPos,
		ScheduledAt: net10Pos540,
		LegacyAt:    unityPos540,
		Tail:        0x12345678,
	}

	reflOptGuid := guidSecond
	reflOptCount := int32(-77)
	reflNote := "interop-order-界"
	reflOrderFull := interopmodel.ReflectionOrder{
		ReflectionBase: interopmodel.ReflectionBase{ID: 101},
		RequestID:      guidAsymmetric,
		Amount:         decNegAsym,
		CreatedAt:      dtUTC,
		Duration:       tsNeg,
		ScheduledAt:    net10Neg300,
		LegacyAt:       unityNeg300,
		OptionalGuid:   &reflOptGuid,
		NullGuid:       nil,
		SafeGuid:       memorypack.SafeNullable[memorypack.Guid]{Value: guidAsymmetric, HasValue: true},
		SafeGuidNull:   memorypack.SafeNullable[memorypack.Guid]{},
		SafeAmount:     memorypack.SafeNullable[memorypack.Decimal]{Value: decNegZero, HasValue: true},
		OptionalCount:  &reflOptCount,
		Note:           &reflNote,
		Tail:           0xCAFEBABE,
	}
	reflOrderNulls := interopmodel.ReflectionOrder{
		ReflectionBase: interopmodel.ReflectionBase{ID: 202},
		RequestID:      guidSecond,
		Amount:         decPosTrailing,
		CreatedAt:      dtLocal,
		Duration:       tsPos,
		ScheduledAt:    net10Pos540,
		LegacyAt:       unityPos540,
		Tail:           0x12345678,
	}

	return interopReferenceValues{
		guidAsymmetric:            guidAsymmetric,
		guidSecond:                guidSecond,
		decimalPositiveTrailing:   decPosTrailing,
		decimalNegativeAsymmetric: decNegAsym,
		decimalNegativeZero:       decNegZero,
		dateTimeUnspecified:       dtUnspec,
		dateTimeUTC:               dtUTC,
		dateTimeLocal:             dtLocal,
		timeSpanNegative:          tsNeg,
		timeSpanPositive:          tsPos,
		net10Neg300:               net10Neg300,
		net10Pos540:               net10Pos540,
		unityNeg300:               unityNeg300,
		unityPos540:               unityPos540,
		orderFull:                 orderFull,
		orderNulls:                orderNulls,
		reflOrderFull:             reflOrderFull,
		reflOrderNulls:            reflOrderNulls,
	}
}

func TestCSharp122(t *testing.T) {
	if err := registerMessages(); err != nil {
		t.Fatal(err)
	}

	h := newCSharp122Harness(t)
	v := buildInteropReferenceValues(t)

	verifyCSharp122CommonFixtures(h)
	verifyCSharp122DotNetValues(h, v)
	verifyCSharp122Nullables(h, v)
	verifyCSharp122ArraysAndDictionaries(h, v)
	verifyCSharp122Objects(h, v)
	verifyCSharp122NegativeAndPaddingCases(h, v)

	for name := range h.fixtures {
		if !h.checked[name] {
			t.Errorf("C# 1.22 fixture %q was not verified by TestCSharp122", name)
		}
	}

	if outPath := os.Getenv(goOutputEnvVar); outPath != "" && !t.Failed() {
		writeGoVerificationFile(t, outPath, h.goOut)
	}
}

func verifyCSharp122CommonFixtures(h *csharp122Harness) {
	h.t.Helper()
	fixtures121 := loadFixtureFile(h.t, "testdata/compatibility.json")
	for name, want121 := range fixtures121 {
		got122 := h.fixture(name)
		if !bytes.Equal(got122, want121) {
			h.t.Errorf("common fixture %q drifted between 1.21.4 (%X) and 1.22.0 (%X)", name, want121, got122)
		}
	}

	// Re-verify representative common cases directly against the 1.22.0 fixtures.
	checkFixture122(h, "int8-negative", int8(-128), false)
	checkFixture122(h, "uint8", uint8(255), false)
	checkFixture122(h, "uint16", uint16(65535), false)
	checkFixture122(h, "uint32", uint32(4294967295), false)
	checkFixture122(h, "uint64", uint64(18446744073709551615), false)
	checkFixture122(h, "utf8", "A界\U0001D11E", false)
	checkFixture122(h, "string-empty", "", false)
	checkFixture122(h, "string-null", (*string)(nil), false)
	var utf16Decoded string
	if err := decodeExact(h.fixture("utf16"), &utf16Decoded); err != nil || utf16Decoded != "A界\U0001D11E" {
		h.t.Errorf("utf16 1.22 decode: got %q, err %v", utf16Decoded, err)
	}
	checkFixture122[message](h, "union-small", &numberMessage{Value: 42}, false)
	checkFixture122[message](h, "union-wide", &textMessage{Value: "hello"}, false)
	checkFixture122[message](h, "union-max", &maxMessage{Value: 65535}, false)
	checkFixture122(h, "version-old", oldVersion{Value: 42, Removed: 999, Text: "hello"}, false)
	checkFixture122(h, "version-new", newVersion{Value: 42, Text: "hello", Added: 7}, false)
}

func verifyCSharp122DotNetValues(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	checkFixture122(h, "guid-asymmetric", v.guidAsymmetric, true)
	checkFixture122(h, "decimal-positive-trailing", v.decimalPositiveTrailing, true)
	checkFixture122(h, "decimal-negative-asymmetric", v.decimalNegativeAsymmetric, true)
	checkFixture122(h, "decimal-negative-zero", v.decimalNegativeZero, true)
	checkFixture122(h, "datetime-unspecified", v.dateTimeUnspecified, true)
	checkFixture122(h, "datetime-utc", v.dateTimeUTC, true)
	checkFixture122(h, "datetime-local", v.dateTimeLocal, true)
	checkFixture122(h, "timespan-negative", v.timeSpanNegative, true)
	checkFixture122(h, "timespan-positive", v.timeSpanPositive, true)
	checkFixture122(h, "net10-datetimeoffset-neg300", v.net10Neg300, true)
	checkFixture122(h, "net10-datetimeoffset-pos540", v.net10Pos540, true)
	checkFixture122(h, "unity-datetimeoffset-neg300", v.unityNeg300, true)
	checkFixture122(h, "unity-datetimeoffset-pos540", v.unityPos540, true)

	// Native System.DateTimeOffset layouts for .NET 10 and .NET 9.
	checkFixture122(h, "datetimeoffset-native-net10", v.net10Neg300, false)
	var decodedNet9 memorypack.Net10DateTimeOffset
	net9Wire := h.fixture("datetimeoffset-native-net9")
	if err := decodeExact(net9Wire, &decodedNet9); err != nil {
		h.t.Errorf("datetimeoffset-native-net9 decode: %v", err)
	} else if ticks, offset := decodedNet9.Parts(); ticks != sampleUTCTicksNeg300 || offset != -300 {
		h.t.Errorf("datetimeoffset-native-net9 parts: got (%d, %d), want (%d, -300)", ticks, offset, sampleUTCTicksNeg300)
	}
}

func verifyCSharp122Nullables(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	guidPtr := &v.guidAsymmetric
	decPtr := &v.decimalNegativeAsymmetric
	dtPtr := &v.dateTimeUTC
	tsPtr := &v.timeSpanNegative
	net10Ptr := &v.net10Neg300
	unityPtr := &v.unityNeg300

	// Ordinary Nullable<T> via *T pointers.
	checkFixture122(h, "nullable-guid-value", guidPtr, true)
	checkFixture122(h, "nullable-guid-null", (*memorypack.Guid)(nil), true)
	checkFixture122(h, "nullable-decimal-value", decPtr, true)
	checkFixture122(h, "nullable-decimal-null", (*memorypack.Decimal)(nil), true)
	checkFixture122(h, "nullable-datetime-value", dtPtr, true)
	checkFixture122(h, "nullable-datetime-null", (*memorypack.DateTime)(nil), true)
	checkFixture122(h, "nullable-timespan-value", tsPtr, true)
	checkFixture122(h, "nullable-timespan-null", (*memorypack.TimeSpan)(nil), true)
	checkFixture122(h, "nullable-net10-datetimeoffset-value", net10Ptr, true)
	checkFixture122(h, "nullable-net10-datetimeoffset-null", (*memorypack.Net10DateTimeOffset)(nil), true)
	checkFixture122(h, "nullable-unity-datetimeoffset-value", unityPtr, true)
	checkFixture122(h, "nullable-unity-datetimeoffset-null", (*memorypack.UnityDateTimeOffset)(nil), true)

	// Explicit Nullable[T] for scalar DateTime and TimeSpan also matches byte-for-byte.
	checkFixture122(h, "nullable-datetime-value", memorypack.Nullable[memorypack.DateTime]{Value: v.dateTimeUTC, HasValue: true}, false)
	checkFixture122(h, "nullable-datetime-null", memorypack.Nullable[memorypack.DateTime]{}, false)
	checkFixture122(h, "nullable-timespan-value", memorypack.Nullable[memorypack.TimeSpan]{Value: v.timeSpanNegative, HasValue: true}, false)
	checkFixture122(h, "nullable-timespan-null", memorypack.Nullable[memorypack.TimeSpan]{}, false)

	// SafeNullable<T> (two T-sized sections, zero padding).
	checkFixture122(h, "safe-nullable-guid-value", memorypack.SafeNullable[memorypack.Guid]{Value: v.guidAsymmetric, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-guid-null", memorypack.SafeNullable[memorypack.Guid]{}, true)
	checkFixture122(h, "safe-nullable-decimal-value", memorypack.SafeNullable[memorypack.Decimal]{Value: v.decimalNegativeAsymmetric, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-decimal-null", memorypack.SafeNullable[memorypack.Decimal]{}, true)
	checkFixture122(h, "safe-nullable-datetime-value", memorypack.SafeNullable[memorypack.DateTime]{Value: v.dateTimeUTC, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-datetime-null", memorypack.SafeNullable[memorypack.DateTime]{}, true)
	checkFixture122(h, "safe-nullable-timespan-value", memorypack.SafeNullable[memorypack.TimeSpan]{Value: v.timeSpanNegative, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-timespan-null", memorypack.SafeNullable[memorypack.TimeSpan]{}, true)
	checkFixture122(h, "safe-nullable-net10-datetimeoffset-value", memorypack.SafeNullable[memorypack.Net10DateTimeOffset]{Value: v.net10Neg300, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-net10-datetimeoffset-null", memorypack.SafeNullable[memorypack.Net10DateTimeOffset]{}, true)
	checkFixture122(h, "safe-nullable-unity-datetimeoffset-value", memorypack.SafeNullable[memorypack.UnityDateTimeOffset]{Value: v.unityNeg300, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-unity-datetimeoffset-null", memorypack.SafeNullable[memorypack.UnityDateTimeOffset]{}, true)
	checkFixture122(h, "safe-nullable-int-value", memorypack.SafeNullable[int32]{Value: 255, HasValue: true}, true)
	checkFixture122(h, "safe-nullable-int-null", memorypack.SafeNullable[int32]{}, true)
}

func verifyCSharp122ArraysAndDictionaries(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	checkFixture122(h, "guid-array", []memorypack.Guid{v.guidAsymmetric, v.guidSecond}, true)
	checkFixture122(h, "decimal-array", []memorypack.Decimal{
		v.decimalPositiveTrailing,
		v.decimalNegativeAsymmetric,
		v.decimalNegativeZero,
	}, true)
	checkFixture122(h, "datetime-array", []memorypack.DateTime{
		v.dateTimeUnspecified,
		v.dateTimeUTC,
		v.dateTimeLocal,
	}, true)
	checkFixture122(h, "timespan-array", []memorypack.TimeSpan{v.timeSpanNegative, v.timeSpanPositive}, true)
	checkFixture122(h, "net10-datetimeoffset-array", []memorypack.Net10DateTimeOffset{v.net10Neg300, v.net10Pos540}, true)
	checkFixture122(h, "unity-datetimeoffset-array", []memorypack.UnityDateTimeOffset{v.unityNeg300, v.unityPos540}, true)
	checkFixture122(h, "safe-nullable-guid-array", []memorypack.SafeNullable[memorypack.Guid]{
		{Value: v.guidAsymmetric, HasValue: true},
		{},
		{Value: v.guidSecond, HasValue: true},
	}, true)

	// Single-key dictionaries that match C# byte-for-byte.
	checkFixture122(h, "dict-int-int", map[int32]int32{7: 42}, true)
	checkFixture122(h, "dict-string-int", map[string]int32{"alpha": 7}, true)

	// Documented compatibility boundary: C# serializes unmanaged KeyValuePair<int, long>
	// with 4 bytes of inter-field alignment padding (20 bytes total), whereas Go preserves
	// its unpadded key-then-value wire format (16 bytes total) so existing Go map data
	// remains readable without migration.
	dictIntLong := map[int32]int64{7: 0x1122334455667788}
	csharpDictIntLong := h.fixture("dict-int-long")
	goDictIntLong, err := memorypack.Serialize(&dictIntLong)
	if err != nil {
		h.t.Fatalf("serialize dict-int-long: %v", err)
	}
	wantGoDictIntLong, err := hex.DecodeString("01000000070000008877665544332211")
	if err != nil {
		h.t.Fatal(err)
	}
	if !bytes.Equal(goDictIntLong, wantGoDictIntLong) {
		h.t.Errorf("Go dict-int-long bytes: got %X, want %X", goDictIntLong, wantGoDictIntLong)
	}
	if len(csharpDictIntLong) != 20 {
		h.t.Errorf("C# dict-int-long length: got %d, want 20", len(csharpDictIntLong))
	} else {
		checkCSharpPaddedDictIntLong(h.t, csharpDictIntLong, 7, 0x1122334455667788)
	}
	if bytes.Equal(goDictIntLong, csharpDictIntLong) {
		h.t.Error("expected Go map[int32]int64 bytes to differ from C# padded KeyValuePair<int, long>")
	}
	var roundTripped map[int32]int64
	if err = decodeExact(goDictIntLong, &roundTripped); err != nil || !reflect.DeepEqual(roundTripped, dictIntLong) {
		h.t.Errorf("Go dict-int-long round-trip: got %v, err %v", roundTripped, err)
	}
	var misread map[int32]int64
	if err = decodeExact(csharpDictIntLong, &misread); err == nil {
		h.t.Errorf("expected C# padded dict-int-long not to consume cleanly as Go unpadded map, got %v", misread)
	}
}

func checkCSharpPaddedDictIntLong(t *testing.T, wire []byte, wantKey int32, wantVal int64) {
	t.Helper()
	r := memorypack.NewReader(wire)
	count, err := r.ReadInt32()
	if err != nil || count != 1 {
		t.Errorf("C# dict-int-long count: got %d, err %v, want 1", count, err)
		return
	}
	key, err := r.ReadInt32()
	if err != nil || key != wantKey {
		t.Errorf("C# dict-int-long key: got %d, err %v, want %d", key, err, wantKey)
		return
	}
	if _, err = r.ReadRaw(4); err != nil {
		t.Errorf("C# dict-int-long 4-byte alignment gap: %v", err)
		return
	}
	val, err := r.ReadInt64()
	if err != nil || val != wantVal {
		t.Errorf("C# dict-int-long value: got %#x, err %v, want %#x", val, err, wantVal)
		return
	}
	if r.Remaining() != 0 {
		t.Errorf("C# dict-int-long trailing bytes: remaining %d", r.Remaining())
	}
}

func verifyCSharp122Objects(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	baseExtra := interopmodel.BaseExtra{Extra: 22, Base: interopmodel.Base{ID: 11}}
	checkFixture122(h, "base-extra", baseExtra, true)

	baseExtraRefl := interopmodel.BaseExtraReflection{Extra: 22, Base: interopmodel.Base{ID: 11}}
	checkFixture122(h, "base-extra", baseExtraRefl, false)

	// Verify both generated Order and reflection ReflectionOrder match C# 1.22.0 fixtures
	// and emit all four order payloads for C# --verify-go.
	checkOrderCase(h, "order-full", "order-generated", v.orderFull)
	checkOrderCase(h, "order-full", "order-reflection", v.reflOrderFull)
	checkOrderCase(h, "order-nulls", "order-nulls-generated", v.orderNulls)
	checkOrderCase(h, "order-nulls", "order-nulls-reflection", v.reflOrderNulls)
}

func checkOrderCase[T any](h *csharp122Harness, fixtureName, goCaseName string, value T) {
	h.t.Helper()
	expected := h.fixture(fixtureName)
	actual, err := memorypack.Serialize(&value)
	if err != nil {
		h.t.Errorf("%s (%s) encode: %v", goCaseName, fixtureName, err)
		return
	}
	if !bytes.Equal(actual, expected) {
		h.t.Errorf("%s (%s) bytes:\n got %X\nwant %X", goCaseName, fixtureName, actual, expected)
	}
	h.recordGoOutput(goCaseName, actual)
	var decoded T
	if err = decodeExact(expected, &decoded); err != nil {
		h.t.Errorf("%s (%s) decode: %v", goCaseName, fixtureName, err)
	} else if !reflect.DeepEqual(decoded, value) {
		h.t.Errorf("%s (%s) value:\n got %#v\nwant %#v", goCaseName, fixtureName, decoded, value)
	}
}

func verifyCSharp122NegativeAndPaddingCases(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	verifyCSharp122MutationsFail(h, v)
	verifyCSharp122NonZeroPaddingDecodes(h, v)
}

func verifyCSharp122MutationsFail(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	// Swapping the first 4 bytes of Guid must fail value verification.
	swappedGuid := append([]byte(nil), h.fixture("guid-asymmetric")...)
	if len(swappedGuid) != 16 {
		h.t.Errorf("guid-asymmetric length: got %d, want 16", len(swappedGuid))
	} else {
		swappedGuid[0], swappedGuid[3] = swappedGuid[3], swappedGuid[0]
		swappedGuid[1], swappedGuid[2] = swappedGuid[2], swappedGuid[1]
		var decodedSwapped memorypack.Guid
		if err := decodeExact(swappedGuid, &decodedSwapped); err != nil {
			h.t.Errorf("decode swapped guid: %v", err)
		} else if decodedSwapped == v.guidAsymmetric {
			h.t.Error("swapping first 4 bytes of Guid unexpectedly matched original Guid")
		}
	}

	// Trailing byte must fail exact-consumption verification for both Guid and Order.
	trailingGuid := append(append([]byte(nil), h.fixture("guid-asymmetric")...), 0x00)
	var decodedGuid memorypack.Guid
	if err := decodeExact(trailingGuid, &decodedGuid); err == nil {
		h.t.Error("expected trailing byte on Guid to fail exact decode")
	}
	trailingOrder := append(append([]byte(nil), h.fixture("order-full")...), 0x00)
	var decodedOrder interopmodel.Order
	if err := decodeExact(trailingOrder, &decodedOrder); err == nil {
		h.t.Error("expected trailing byte on Order to fail exact decode")
	}
}

func verifyCSharp122NonZeroPaddingDecodes(h *csharp122Harness, v interopReferenceValues) {
	h.t.Helper()
	// Non-zero padding must decode cleanly into exact values.
	dirtyNet9 := append([]byte(nil), h.fixture("datetimeoffset-native-net9")...)
	if len(dirtyNet9) != 16 {
		h.t.Errorf("datetimeoffset-native-net9 length: got %d, want 16", len(dirtyNet9))
	} else {
		fillSpan(dirtyNet9, 2, 6, 0xA5)
		var net9Decoded memorypack.Net10DateTimeOffset
		if err := decodeExact(dirtyNet9, &net9Decoded); err != nil {
			h.t.Errorf("dirty net9 DateTimeOffset decode: %v", err)
		} else if ticks, offset := net9Decoded.Parts(); ticks != sampleUTCTicksNeg300 || offset != -300 {
			h.t.Errorf("dirty net9 DateTimeOffset parts: got (%d, %d), want (%d, -300)", ticks, offset, sampleUTCTicksNeg300)
		}
	}

	dirtySafeVal := append([]byte(nil), h.fixture("safe-nullable-guid-value")...)
	if len(dirtySafeVal) != 32 {
		h.t.Errorf("safe-nullable-guid-value length: got %d, want 32", len(dirtySafeVal))
	} else {
		fillSpan(dirtySafeVal, 1, 15, 0x5A)
		var safeVal memorypack.SafeNullable[memorypack.Guid]
		if err := decodeExact(dirtySafeVal, &safeVal); err != nil || !safeVal.HasValue || safeVal.Value != v.guidAsymmetric {
			h.t.Errorf("dirty SafeNullable[Guid] value decode: got %+v, err %v", safeVal, err)
		}
	}

	dirtySafeNull := append([]byte(nil), h.fixture("safe-nullable-guid-null")...)
	if len(dirtySafeNull) != 32 {
		h.t.Errorf("safe-nullable-guid-null length: got %d, want 32", len(dirtySafeNull))
	} else {
		fillSpan(dirtySafeNull, 1, 15, 0x5A)
		safeNull := memorypack.SafeNullable[memorypack.Guid]{Value: v.guidSecond, HasValue: true}
		if err := decodeExact(dirtySafeNull, &safeNull); err != nil || safeNull.HasValue || safeNull.Value != (memorypack.Guid{}) {
			h.t.Errorf("dirty SafeNullable[Guid] null decode: got %+v, err %v", safeNull, err)
		}
	}

	dirtyOrder := append([]byte(nil), h.fixture("order-full")...)
	if len(dirtyOrder) < 225 {
		h.t.Errorf("order-full length: got %d, want >= 225", len(dirtyOrder))
	} else {
		fillSpan(dirtyOrder, 86, 3, 0xA5)
		fillSpan(dirtyOrder, 106, 3, 0xA5)
		fillSpan(dirtyOrder, 222, 3, 0xA5)
		var dirtyOrderDecoded interopmodel.Order
		if err := decodeExact(dirtyOrder, &dirtyOrderDecoded); err != nil || !reflect.DeepEqual(dirtyOrderDecoded, v.orderFull) {
			h.t.Errorf("dirty Order decode: got %#v, err %v", dirtyOrderDecoded, err)
		}
	}
}

func fillSpan(dst []byte, offset, length int, value byte) {
	for i := offset; i < offset+length; i++ {
		dst[i] = value
	}
}

func writeGoVerificationFile(t *testing.T, outPath string, payload map[string]string) {
	t.Helper()
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatalf("marshal Go verification payloads: %v", err)
	}
	encoded = append(encoded, '\n')
	if err = os.WriteFile(outPath, encoded, 0o600); err != nil {
		t.Fatalf("write Go verification payloads to %s: %v", outPath, err)
	}
}

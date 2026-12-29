package tests_test

import (
	"bytes"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
	"github.com/arisu-archive/memorypack-go/v2/internal/interopmodel"
)

var (
	interopUnionOnce sync.Once
	errInteropUnion  error
)

func registerInteropUnion() error {
	interopUnionOnce.Do(func() {
		if err := memorypack.RegisterUnion[interopmodel.Union](
			memorypack.UnionMember{Tag: 0, Value: (*interopmodel.BaseExtra)(nil)},
			memorypack.UnionMember{Tag: 1, Value: (*interopmodel.BaseExtraReflection)(nil)},
			memorypack.UnionMember{Tag: 250, Value: (*interopmodel.Order)(nil)},
			memorypack.UnionMember{Tag: 65535, Value: interopmodel.ScalarRecord{}},
		); err != nil {
			errInteropUnion = err
			return
		}
		errInteropUnion = memorypack.RegisterUnion[interopmodel.ReflectionUnion](
			memorypack.UnionMember{Tag: 250, Value: (*interopmodel.ReflectionOrder)(nil)},
			memorypack.UnionMember{Tag: 65535, Value: interopmodel.ReflectionScalarRecord{}},
		)
	})
	return errInteropUnion
}

func TestInteropModelParity(t *testing.T) {
	if err := registerInteropUnion(); err != nil {
		t.Fatal(err)
	}
	ref := buildInteropReferenceValues(t)

	checkBaseExtraFlattening(t)
	checkOrderNullOverwriteAndOptions(t, ref)
	checkWideUnionWithGeneratedAndEmbedded(t, ref)
	checkCustomFormatterAndLimits(t, ref)
	checkScalarAndMixedParity(t, ref)
}

func checkBaseExtraFlattening(t *testing.T) {
	t.Helper()
	wantHex := "020B00000016000000"
	wantBytes, err := hex.DecodeString(wantHex)
	if err != nil {
		t.Fatal(err)
	}

	// Both Base and BaseExtra generated.
	bothGen := interopmodel.BaseExtra{Extra: 22, Base: interopmodel.Base{ID: 11}}
	gotBoth, err := memorypack.Serialize(&bothGen)
	if err != nil || !bytes.Equal(gotBoth, wantBytes) {
		t.Fatalf("BaseExtra bytes: got %X, want %s, err %v", gotBoth, wantHex, err)
	}
	var decBoth interopmodel.BaseExtra
	if err = decodeExact(gotBoth, &decBoth); err != nil || decBoth != bothGen {
		t.Fatalf("BaseExtra decode: got %+v, want %+v, err %v", decBoth, bothGen, err)
	}

	// Only Base generated; outer BaseExtraReflection uses reflection and must not lose Extra.
	onlyBase := interopmodel.BaseExtraReflection{Extra: 22, Base: interopmodel.Base{ID: 11}}
	gotOnlyBase, err := memorypack.Serialize(&onlyBase)
	if err != nil || !bytes.Equal(gotOnlyBase, wantBytes) {
		t.Fatalf("BaseExtraReflection bytes: got %X, want %s, err %v", gotOnlyBase, wantHex, err)
	}
	var decOnlyBase interopmodel.BaseExtraReflection
	if err = decodeExact(gotOnlyBase, &decOnlyBase); err != nil || decOnlyBase != onlyBase {
		t.Fatalf("BaseExtraReflection decode: got %+v, want %+v, err %v", decOnlyBase, onlyBase, err)
	}
}

func checkOrderNullOverwriteAndOptions(t *testing.T, ref interopReferenceValues) {
	t.Helper()

	// Nil pointer encodes as NullObject and clears an existing non-nil pointer.
	var nilGen *interopmodel.Order
	var nilRefl *interopmodel.ReflectionOrder
	genNilBytes, err := memorypack.Serialize(&nilGen)
	if err != nil {
		t.Fatalf("serialize nil *Order: %v", err)
	}
	reflNilBytes, err := memorypack.Serialize(&nilRefl)
	if err != nil {
		t.Fatalf("serialize nil *ReflectionOrder: %v", err)
	}
	if !bytes.Equal(genNilBytes, []byte{memorypack.NullObject}) || !bytes.Equal(genNilBytes, reflNilBytes) {
		t.Fatalf("nil pointer bytes: gen=%X refl=%X", genNilBytes, reflNilBytes)
	}
	existingGen := &interopmodel.Order{Base: interopmodel.Base{ID: 5}, Tail: 9}
	existingRefl := &interopmodel.ReflectionOrder{ReflectionBase: interopmodel.ReflectionBase{ID: 5}, Tail: 9}
	if err = decodeExact(genNilBytes, &existingGen); err != nil || existingGen != nil {
		t.Fatalf("decode nil *Order: got %#v, err %v", existingGen, err)
	}
	if err = decodeExact(reflNilBytes, &existingRefl); err != nil || existingRefl != nil {
		t.Fatalf("decode nil *ReflectionOrder: got %#v, err %v", existingRefl, err)
	}

	// Missing trailing fields retain existing destination values identically.
	partialWire := []byte{0x01, 0xE7, 0x03, 0x00, 0x00} // count=1, Base.ID=999
	genDst := ref.orderFull
	reflDst := ref.reflOrderFull
	if err = decodeExact(partialWire, &genDst); err != nil {
		t.Fatalf("partial decode Order: %v", err)
	}
	if err = decodeExact(partialWire, &reflDst); err != nil {
		t.Fatalf("partial decode ReflectionOrder: %v", err)
	}
	wantGen := ref.orderFull
	wantGen.ID = 999
	wantRefl := ref.reflOrderFull
	wantRefl.ID = 999
	if !reflect.DeepEqual(genDst, wantGen) {
		t.Fatalf("partial Order did not preserve trailing fields:\n got %#v\nwant %#v", genDst, wantGen)
	}
	if !reflect.DeepEqual(reflDst, wantRefl) {
		t.Fatalf("partial ReflectionOrder did not preserve trailing fields:\n got %#v\nwant %#v", reflDst, wantRefl)
	}

	// Encoding options (UTF-16) produce identical bytes on generated and reflection codecs.
	utf16Opts := memorypack.Options{StringEncoding: memorypack.UTF16}
	genUTF16, err := memorypack.SerializeWithOptions(&ref.orderFull, utf16Opts)
	if err != nil {
		t.Fatalf("UTF-16 serialize Order: %v", err)
	}
	reflUTF16, err := memorypack.SerializeWithOptions(&ref.reflOrderFull, utf16Opts)
	if err != nil {
		t.Fatalf("UTF-16 serialize ReflectionOrder: %v", err)
	}
	if !bytes.Equal(genUTF16, reflUTF16) {
		t.Fatalf("UTF-16 Order mismatch:\n gen=%X\nrefl=%X", genUTF16, reflUTF16)
	}
	var decUTF16 interopmodel.Order
	if err = decodeExact(genUTF16, &decUTF16); err != nil || !reflect.DeepEqual(decUTF16, ref.orderFull) {
		t.Fatalf("UTF-16 Order decode: got %#v, err %v", decUTF16, err)
	}
}

type wideUnionCase struct {
	name       string
	value      interopmodel.Union
	wantPrefix []byte
	reflUnion  interopmodel.ReflectionUnion
}

func checkWideUnionWithGeneratedAndEmbedded(t *testing.T, ref interopReferenceValues) {
	t.Helper()
	scalarVal := interopmodel.ScalarRecord{
		A: true, B: -7, C: 200, D: -1234, E: 54321, F: -99, G: 88, H: -100000, I: 999999, J: 3.25, K: -42, L: 77,
	}
	reflScalarVal := interopmodel.ReflectionScalarRecord(scalarVal)
	orderCopy := ref.orderFull
	reflOrderCopy := ref.reflOrderFull

	cases := []wideUnionCase{
		{
			name:       "small-tag-generated-base-extra",
			value:      &interopmodel.BaseExtra{Extra: 22, Base: interopmodel.Base{ID: 11}},
			wantPrefix: []byte{0x00, 0x02, 0x0B, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00},
		},
		{
			name:       "small-tag-embedded-generated-base-only",
			value:      &interopmodel.BaseExtraReflection{Extra: 33, Base: interopmodel.Base{ID: 12}},
			wantPrefix: []byte{0x01, 0x02, 0x0C, 0x00, 0x00, 0x00, 0x21, 0x00, 0x00, 0x00},
		},
		{
			name:       "wide-tag-250-order",
			value:      &orderCopy,
			wantPrefix: []byte{0xFA, 0xFA, 0x00},
			reflUnion:  &reflOrderCopy,
		},
		{
			name:       "wide-tag-65535-scalar-value",
			value:      scalarVal,
			wantPrefix: []byte{0xFA, 0xFF, 0xFF},
			reflUnion:  reflScalarVal,
		},
		{
			name:       "null-union",
			value:      nil,
			wantPrefix: []byte{0xFF},
		},
	}

	for _, tc := range cases {
		checkWideUnionCase(t, tc)
	}
}

func checkWideUnionCase(t *testing.T, tc wideUnionCase) {
	t.Helper()
	const sentinel byte = 0x7F
	u := tc.value
	data, err := memorypack.Serialize(&u)
	if err != nil {
		t.Fatalf("%s serialize: %v", tc.name, err)
	}
	if !bytes.HasPrefix(data, tc.wantPrefix) {
		t.Fatalf("%s header: got %X, want prefix %X", tc.name, data, tc.wantPrefix)
	}
	if tc.reflUnion != nil {
		ru := tc.reflUnion
		wantBytes, reflErr := memorypack.Serialize(&ru)
		if reflErr != nil {
			t.Fatalf("%s reflection union serialize: %v", tc.name, reflErr)
		}
		if !bytes.Equal(data, wantBytes) {
			t.Fatalf("%s union bytes mismatch vs reflection:\n gen=%X\nrefl=%X", tc.name, data, wantBytes)
		}
	}

	var out interopmodel.Union
	if err = decodeExact(data, &out); err != nil {
		t.Fatalf("%s decode: %v", tc.name, err)
	}
	if !reflect.DeepEqual(out, tc.value) {
		t.Fatalf("%s value mismatch:\n got %#v\nwant %#v", tc.name, out, tc.value)
	}

	// Trailing sentinel byte must remain intact after Reader.ReadValue.
	withSentinel := append(append([]byte(nil), data...), sentinel)
	r := memorypack.NewReader(withSentinel)
	var outWithSentinel interopmodel.Union
	if err = r.ReadValue(&outWithSentinel); err != nil {
		t.Fatalf("%s ReadValue with sentinel: %v", tc.name, err)
	}
	if r.Remaining() != 1 {
		t.Fatalf("%s remaining after ReadValue: got %d, want 1", tc.name, r.Remaining())
	}
	gotSentinel, err := r.ReadByte()
	if err != nil || gotSentinel != sentinel {
		t.Fatalf("%s trailing sentinel: got %#x, err %v, want %#x", tc.name, gotSentinel, err, sentinel)
	}
	if !reflect.DeepEqual(outWithSentinel, tc.value) {
		t.Fatalf("%s sentinel value mismatch:\n got %#v\nwant %#v", tc.name, outWithSentinel, tc.value)
	}
}

func checkCustomFormatterAndLimits(t *testing.T, ref interopReferenceValues) {
	t.Helper()

	// Custom formatter field inside generated struct matches reflection and uses custom bytes.
	genCustom := interopmodel.CustomHolder{
		Base: interopmodel.Base{ID: 7},
		Tag:  interopmodel.CustomTag{Value: 0x11223344},
		Tail: 0xAABBCCDD,
	}
	reflCustom := interopmodel.ReflectionCustomHolder{
		ReflectionBase: interopmodel.ReflectionBase{ID: 7},
		Tag:            interopmodel.CustomTag{Value: 0x11223344},
		Tail:           0xAABBCCDD,
	}
	genCustomBytes, err := memorypack.Serialize(&genCustom)
	if err != nil {
		t.Fatalf("serialize CustomHolder: %v", err)
	}
	reflCustomBytes, err := memorypack.Serialize(&reflCustom)
	if err != nil {
		t.Fatalf("serialize ReflectionCustomHolder: %v", err)
	}
	// CustomTag writes ^0x11223344 = 0xEEDDCCBB little-endian: BB CC DD EE.
	wantCustomBytes := []byte{0x03, 0x07, 0x00, 0x00, 0x00, 0xBB, 0xCC, 0xDD, 0xEE, 0xDD, 0xCC, 0xBB, 0xAA}
	if !bytes.Equal(genCustomBytes, wantCustomBytes) || !bytes.Equal(genCustomBytes, reflCustomBytes) {
		t.Fatalf("CustomHolder bytes: gen=%X refl=%X want=%X", genCustomBytes, reflCustomBytes, wantCustomBytes)
	}
	var decCustom interopmodel.CustomHolder
	if err = decodeExact(genCustomBytes, &decCustom); err != nil || decCustom != genCustom {
		t.Fatalf("decode CustomHolder: got %+v, want %+v, err %v", decCustom, genCustom, err)
	}

	// Truncation: every proper prefix of Order must fail on both generated and reflection decoders.
	orderBytes, err := memorypack.Serialize(&ref.orderFull)
	if err != nil {
		t.Fatalf("serialize Order: %v", err)
	}
	for cut := range orderBytes {
		var outGen interopmodel.Order
		if err = memorypack.Deserialize(orderBytes[:cut], &outGen); err == nil {
			t.Fatalf("generated Order accepted truncated input of %d/%d bytes", cut, len(orderBytes))
		}
		var outRefl interopmodel.ReflectionOrder
		if err = memorypack.Deserialize(orderBytes[:cut], &outRefl); err == nil {
			t.Fatalf("reflection Order accepted truncated input of %d/%d bytes", cut, len(orderBytes))
		}
	}

	// Depth limit: MaxDepth must be enforced on generated recursive structs.
	deepWire := buildDepthNodeWire(memorypack.MaxDepth + 2)
	var deepOut interopmodel.DepthNode
	if err = memorypack.Deserialize(deepWire, &deepOut); err == nil {
		t.Fatal("generated DepthNode bypassed MaxDepth limit")
	}
	shallowWire := buildDepthNodeWire(4)
	var shallowOut interopmodel.DepthNode
	if err = decodeExact(shallowWire, &shallowOut); err != nil {
		t.Fatalf("shallow DepthNode failed: %v", err)
	}

	// Collection limit: Reader.CollectionLimit must be enforced inside generated structs.
	mixed := interopmodel.MixedRecord{
		Base:      interopmodel.Base{ID: 1},
		Active:    true,
		Count:     4,
		Score:     2.5,
		Name:      "limited",
		Tags:      []int32{10, 20, 30, 40},
		RequestID: ref.guidAsymmetric,
		Tail:      99,
	}
	mixedBytes, err := memorypack.Serialize(&mixed)
	if err != nil {
		t.Fatalf("serialize MixedRecord: %v", err)
	}
	r := memorypack.NewReader(mixedBytes)
	r.CollectionLimit = 3
	var overLimit interopmodel.MixedRecord
	if err = r.ReadValue(&overLimit); err == nil {
		t.Fatal("generated MixedRecord bypassed Reader.CollectionLimit")
	}
	r = memorypack.NewReader(mixedBytes)
	r.CollectionLimit = 4
	var atLimit interopmodel.MixedRecord
	if err = r.ReadValue(&atLimit); err != nil || r.Remaining() != 0 || !reflect.DeepEqual(atLimit, mixed) {
		t.Fatalf("generated MixedRecord at exact CollectionLimit: got %+v, rem=%d, err=%v", atLimit, r.Remaining(), err)
	}
}

func buildDepthNodeWire(depth int) []byte {
	w := memorypack.NewWriter(depth * 6)
	for i := range depth {
		w.WriteByte(2)
		w.WriteInt32(int32(i))
	}
	w.WriteByte(memorypack.NullObject)
	return w.GetBytes()
}

func checkScalarAndMixedParity(t *testing.T, ref interopReferenceValues) {
	t.Helper()
	genScalar := interopmodel.ScalarRecord{
		A: true, B: -120, C: 250, D: -32000, E: 65000, F: -1000000, G: 4000000000,
		H: -900000000000, I: 18000000000000, J: -123.456, K: -987654, L: 987654,
	}
	reflScalar := interopmodel.ReflectionScalarRecord{
		A: true, B: -120, C: 250, D: -32000, E: 65000, F: -1000000, G: 4000000000,
		H: -900000000000, I: 18000000000000, J: -123.456, K: -987654, L: 987654,
	}
	genScalarBytes, err := memorypack.Serialize(&genScalar)
	if err != nil {
		t.Fatalf("serialize ScalarRecord: %v", err)
	}
	reflScalarBytes, err := memorypack.Serialize(&reflScalar)
	if err != nil {
		t.Fatalf("serialize ReflectionScalarRecord: %v", err)
	}
	if !bytes.Equal(genScalarBytes, reflScalarBytes) {
		t.Fatalf("ScalarRecord bytes mismatch:\n gen=%X\nrefl=%X", genScalarBytes, reflScalarBytes)
	}
	var decScalar interopmodel.ScalarRecord
	if err = decodeExact(genScalarBytes, &decScalar); err != nil || decScalar != genScalar {
		t.Fatalf("decode ScalarRecord: got %+v, err %v", decScalar, err)
	}

	note := "mixed-界"
	genMixed := interopmodel.MixedRecord{
		Base:      interopmodel.Base{ID: 42},
		Active:    true,
		Count:     -7,
		Score:     99.5,
		Name:      "alpha-界",
		Note:      &note,
		Tags:      []int32{1, -2, 3},
		RequestID: ref.guidAsymmetric,
		Tail:      0xDEADBEEF,
	}
	reflMixed := interopmodel.ReflectionMixedRecord{
		ReflectionBase: interopmodel.ReflectionBase{ID: 42},
		Active:         true,
		Count:          -7,
		Score:          99.5,
		Name:           "alpha-界",
		Note:           &note,
		Tags:           []int32{1, -2, 3},
		RequestID:      ref.guidAsymmetric,
		Tail:           0xDEADBEEF,
	}
	genMixedBytes, err := memorypack.Serialize(&genMixed)
	if err != nil {
		t.Fatalf("serialize MixedRecord: %v", err)
	}
	reflMixedBytes, err := memorypack.Serialize(&reflMixed)
	if err != nil {
		t.Fatalf("serialize ReflectionMixedRecord: %v", err)
	}
	if !bytes.Equal(genMixedBytes, reflMixedBytes) {
		t.Fatalf("MixedRecord bytes mismatch:\n gen=%X\nrefl=%X", genMixedBytes, reflMixedBytes)
	}
	utf16Opts := memorypack.Options{StringEncoding: memorypack.UTF16}
	genMixedUTF16, err := memorypack.SerializeWithOptions(&genMixed, utf16Opts)
	if err != nil {
		t.Fatalf("UTF-16 serialize MixedRecord: %v", err)
	}
	reflMixedUTF16, err := memorypack.SerializeWithOptions(&reflMixed, utf16Opts)
	if err != nil {
		t.Fatalf("UTF-16 serialize ReflectionMixedRecord: %v", err)
	}
	if !bytes.Equal(genMixedUTF16, reflMixedUTF16) {
		t.Fatalf("UTF-16 MixedRecord bytes mismatch:\n gen=%X\nrefl=%X", genMixedUTF16, reflMixedUTF16)
	}
	var decMixed interopmodel.MixedRecord
	if err = decodeExact(genMixedUTF16, &decMixed); err != nil || !reflect.DeepEqual(decMixed, genMixed) {
		t.Fatalf("UTF-16 decode MixedRecord: got %+v, err %v", decMixed, err)
	}
}

type rebuildWorkspace struct {
	modDir    string
	pkgDir    string
	binPath   string
	modelPath string
	testPath  string
	genPath   string
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	dir := filepath.Clean(wd)
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", wd)
		}
		dir = parent
	}
}

func TestCodegenRebuildAndErrorRecovery(t *testing.T) {
	repoDir := repoRoot(t)
	modDir := t.TempDir()

	// Pre-build the real memorypackgen binary once for this test so sub-runs
	// exercise the compiled CLI directly without recompiling Cobra per step.
	binPath := filepath.Join(t.TempDir(), "memorypackgen")
	if out, buildErr := runGoCmd(repoDir, "build", "-o", binPath, "./cmd/memorypackgen"); buildErr != nil {
		t.Fatalf("build memorypackgen: %v\n%s", buildErr, out)
	}

	writeTempFile(t, filepath.Join(modDir, "go.mod"), "module example.com/rebuildtest\n\ngo 1.22.5\n\n"+
		"require github.com/arisu-archive/memorypack-go/v2 v2.1.0\n\n"+
		"replace github.com/arisu-archive/memorypack-go/v2 => "+strconv.Quote(repoDir)+"\n")

	initialModel := "package model\n\n" +
		"//go:generate " + strconv.Quote(binPath) + " Base Order\n\n" +
		"type Base struct {\n\tID int32\n}\n\n" +
		"type Order struct {\n\tExtra int32\n\tBase\n}\n"
	initialTest := `package model_test

import (
	"bytes"
	"encoding/hex"
	"testing"

	"example.com/rebuildtest/model"
	"github.com/arisu-archive/memorypack-go/v2"
)

func TestOrderWire(t *testing.T) {
	in := model.Order{Extra: 22, Base: model.Base{ID: 11}}
	got, err := memorypack.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	want, err := hex.DecodeString("020B00000016000000")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %X, want %X", got, want)
	}
	var out model.Order
	if err = memorypack.Deserialize(got, &out); err != nil || out != in {
		t.Fatalf("decode: got %+v, err %v", out, err)
	}
}
`
	pkgDir := filepath.Join(modDir, "model")
	ws := rebuildWorkspace{
		modDir:    modDir,
		pkgDir:    pkgDir,
		binPath:   binPath,
		modelPath: filepath.Join(pkgDir, "model.go"),
		testPath:  filepath.Join(pkgDir, "model_test.go"),
		genPath:   filepath.Join(pkgDir, "zz_memorypack_gen.go"),
	}

	writeTempFile(t, ws.modelPath, initialModel)
	writeTempFile(t, ws.testPath, initialTest)

	checkRebuildFreshAndIdempotent(t, ws)
	checkRebuildDriftAndCompileRecovery(t, ws)
	checkRebuildErrorsPreserveFiles(t, ws)
}

func checkRebuildFreshAndIdempotent(t *testing.T, ws rebuildWorkspace) {
	t.Helper()
	// 1. Generate from scratch (no prior artifact), compile, and run tests.
	if out, runErr := runGoCmd(ws.modDir, "generate", "./model"); runErr != nil {
		t.Fatalf("initial go generate failed: %v\n%s", runErr, out)
	}
	firstGen, err := os.ReadFile(ws.genPath)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	if out, runErr := runGoCmd(ws.modDir, "test", "-count=1", "./model"); runErr != nil {
		t.Fatalf("initial go test failed: %v\n%s", runErr, out)
	}

	// 2. Second generation must be byte-for-byte identical.
	if out, runErr := runGoCmd(ws.modDir, "generate", "./model"); runErr != nil {
		t.Fatalf("second go generate failed: %v\n%s", runErr, out)
	}
	secondGen, err := os.ReadFile(ws.genPath)
	if err != nil {
		t.Fatalf("read second generated file: %v", err)
	}
	if !bytes.Equal(firstGen, secondGen) {
		t.Fatal("second go generate was not byte-for-byte identical")
	}
}

func checkRebuildDriftAndCompileRecovery(t *testing.T, ws rebuildWorkspace) {
	t.Helper()
	// 3. Field addition (still compiles with stale generated file): must fail
	// because RegisterGenerated rejects the stale field paths, not because of an
	// old test fixture. Using a 3-field round-trip test proves that silent
	// fallback to reflection would have passed.
	addedModel := "package model\n\n" +
		"//go:generate " + strconv.Quote(ws.binPath) + " Base Order\n\n" +
		"type Base struct {\n\tID int32\n}\n\n" +
		"type Order struct {\n\tExtra int32\n\tAdded int32\n\tBase\n}\n"
	addedTest := `package model_test

import (
	"testing"

	"example.com/rebuildtest/model"
	"github.com/arisu-archive/memorypack-go/v2"
)

func TestOrderAdded(t *testing.T) {
	in := model.Order{Extra: 22, Added: 33, Base: model.Base{ID: 11}}
	data, err := memorypack.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	var out model.Order
	if err = memorypack.Deserialize(data, &out); err != nil || out != in {
		t.Fatalf("decode: got %+v, err %v", out, err)
	}
}
`
	writeTempFile(t, ws.modelPath, addedModel)
	writeTempFile(t, ws.testPath, addedTest)
	out, runErr := runGoCmd(ws.modDir, "test", "-count=1", "./model")
	if runErr == nil {
		t.Fatalf("expected stale generated codec to fail on schema drift, but test passed:\n%s", out)
	}
	if !bytes.Contains(out, []byte("field paths mismatch")) {
		t.Fatalf("expected schema-drift panic mentioning field paths mismatch, got:\n%s", out)
	}
	if out, runErr = runGoCmd(ws.modDir, "generate", "./model"); runErr != nil {
		t.Fatalf("go generate after field addition failed: %v\n%s", runErr, out)
	}
	if out, runErr = runGoCmd(ws.modDir, "test", "-count=1", "./model"); runErr != nil {
		t.Fatalf("go test after field addition regeneration failed: %v\n%s", runErr, out)
	}

	// 4. Compile-breaking field rename: old generated file does not compile, regeneration must recover.
	renamedModel := "package model\n\n" +
		"//go:generate " + strconv.Quote(ws.binPath) + " Base Order\n\n" +
		"type Base struct {\n\tID int32\n}\n\n" +
		"type Order struct {\n\tExtraV2 int32\n\tAdded int32\n\tBase\n}\n"
	renamedTest := `package model_test

import (
	"testing"

	"example.com/rebuildtest/model"
	"github.com/arisu-archive/memorypack-go/v2"
)

func TestOrderRenamed(t *testing.T) {
	in := model.Order{ExtraV2: 22, Added: 33, Base: model.Base{ID: 11}}
	data, err := memorypack.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	var out model.Order
	if err = memorypack.Deserialize(data, &out); err != nil || out != in {
		t.Fatalf("decode: got %+v, err %v", out, err)
	}
}
`
	writeTempFile(t, ws.modelPath, renamedModel)
	writeTempFile(t, ws.testPath, renamedTest)
	if out, runErr = runGoCmd(ws.modDir, "build", "./model"); runErr == nil {
		t.Fatalf("expected build to fail with broken stale generated artifact, got:\n%s", out)
	}
	if out, runErr = runGoCmd(ws.modDir, "generate", "./model"); runErr != nil {
		t.Fatalf("go generate from non-compiling stale artifact failed: %v\n%s", runErr, out)
	}
	if out, runErr = runGoCmd(ws.modDir, "test", "-count=1", "./model"); runErr != nil {
		t.Fatalf("go test after compile-breaking recovery failed: %v\n%s", runErr, out)
	}
}

func checkRebuildErrorsPreserveFiles(t *testing.T, ws rebuildWorkspace) {
	t.Helper()
	validModel, err := os.ReadFile(ws.modelPath)
	if err != nil {
		t.Fatal(err)
	}
	// 5. Invalid tag must fail and preserve existing generated file verbatim.
	beforeBadTag, err := os.ReadFile(ws.genPath)
	if err != nil {
		t.Fatal(err)
	}
	badTagModel := "package model\n\n" +
		"//go:generate " + strconv.Quote(ws.binPath) + " Base Order\n\n" +
		"type Base struct {\n\tID int32\n}\n\n" +
		"type Order struct {\n\tExtraV2 int32 `memorypack:\"bad\"`\n\tAdded int32\n\tBase\n}\n"
	writeTempFile(t, ws.modelPath, badTagModel)
	if out, runErr := runGoCmd(ws.modDir, "generate", "./model"); runErr == nil {
		t.Fatalf("expected go generate to fail on invalid tag, got:\n%s", out)
	}
	afterBadTag, err := os.ReadFile(ws.genPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBadTag, afterBadTag) {
		t.Fatal("existing generated file was modified after invalid-tag failure")
	}

	// Restore valid model and verify filename collision preserves handwritten file.
	writeTempFile(t, ws.modelPath, string(validModel))
	handwrittenPath := filepath.Join(ws.pkgDir, "handwritten.go")
	handwrittenContent := "package model\n\nconst handwrittenMarker = 1\n"
	writeTempFile(t, handwrittenPath, handwrittenContent)
	cmd := exec.Command(ws.binPath, "--dir", ws.pkgDir, "-o", "handwritten.go", "Base", "Order")
	cmd.Dir = ws.modDir
	if out, runErr := cmd.CombinedOutput(); runErr == nil {
		t.Fatalf("expected filename collision to fail, got:\n%s", out)
	}
	gotHandwritten, err := os.ReadFile(handwrittenPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotHandwritten) != handwrittenContent {
		t.Fatal("handwritten file was modified on filename collision")
	}
}

func writeTempFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runGoCmd(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

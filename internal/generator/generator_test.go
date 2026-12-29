package generator_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/arisu-archive/memorypack-go/v2/internal/generator"
)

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

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
}

func newTempModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(repoRoot(t))
	goMod := strings.Join([]string{
		"module example.com/genfixture",
		"",
		"go 1.22.5",
		"",
		"require github.com/arisu-archive/memorypack-go/v2 v2.1.0",
		"",
		"replace github.com/arisu-archive/memorypack-go/v2 => " + strconv.Quote(root),
		"",
	}, "\n")
	writeFiles(t, dir, map[string]string{"go.mod": goMod})
	writeFiles(t, dir, files)
	return dir
}

func runGoEnv(t *testing.T, dir string, extraEnv []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runGo(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	return runGoEnv(t, dir, nil, args...)
}

func TestGenerateEndToEndParityAndIdempotency(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"sub/sub.go": `package sub

type Status int32

type hiddenBase struct {
	HiddenID int32
}

type ExportedBase struct {
	hiddenBase
}
`,
		"model.go": `package genfixture

import (
	"example.com/genfixture/sub"

	"github.com/arisu-archive/memorypack-go/v2"
)

type LocalCode int16

type Base struct {
	ID int32
}

type LateOrder struct {
	Extra int32
	Base
}

type LateOrderRefl struct {
	Extra int32
	Base
}

type UnmanagedPair struct {
	A int32
	B int64
}

func (UnmanagedPair) MemoryPackUnmanaged() {}

type VTNote struct {
	Tag int32 ` + "`memorypack:\"0\"`" + `
}

func (VTNote) MemoryPackVersionTolerant() {}

type OneWayWrite byte

func (v OneWayWrite) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(byte(v) + 1)
	return nil
}

type OneWayRead byte

func (v *OneWayRead) UnmarshalMemoryPack(r *memorypack.Reader) error {
	b, err := r.ReadByte()
	if err != nil {
		return err
	}
	*v = OneWayRead(b - 1)
	return nil
}

type BothCustom struct {
	X int32
}

func (v BothCustom) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(v.X ^ 0x55)
	return nil
}

func (v *BothCustom) UnmarshalMemoryPack(r *memorypack.Reader) error {
	x, err := r.ReadInt32()
	if err != nil {
		return err
	}
	v.X = x ^ 0x55
	return nil
}

type Shape interface {
	isShape()
}

type Circle struct {
	Radius int32
}

func (*Circle) isShape() {}

type Square struct {
	Side int32
}

func (Square) isShape() {}

type Empty struct{}

type DepthNode struct {
	Next *DepthNode
}

type ShadowBase struct {
	Name string
}

type FloatBox struct {
	F32 float32
	F64 float64
}

type FloatBoxRefl struct {
	F32 float32
	F64 float64
}

type Rich struct {
	ShadowBase
	sub.ExportedBase
	Name       string ` + "`json:\"memorypack\" note:\"memorypack: \\\"-\\\"\"`" + `
	Skip       string ` + "`memorypack:\"-\"`" + `
	unexported int32
	Flag       bool
	I8         int8
	U8         uint8
	I16        int16
	U16        uint16
	I32        int32
	U32        uint32
	I64        int64
	U64        uint64
	F32        float32
	F64        float64
	GoInt      int
	GoUint     uint
	Code       LocalCode
	Status     sub.Status
	OptInt     *int32
	OptStr     *string
	NullNum    memorypack.Nullable[int32]
	Raw        []byte
	Nums       []int32
	Fixed      [2]int16
	Dict       map[string]Base
	Pair       UnmanagedPair
	OptPair    *UnmanagedPair
	VT         VTNote
	EncOnly    OneWayWrite
	DecOnly    OneWayRead
	Custom     BothCustom
	Item       Shape
	WideItem   Shape
	NilItem    Shape
}

type RichRefl struct {
	ShadowBase
	sub.ExportedBase
	Name       string ` + "`json:\"memorypack\" note:\"memorypack: \\\"-\\\"\"`" + `
	Skip       string ` + "`memorypack:\"-\"`" + `
	unexported int32
	Flag       bool
	I8         int8
	U8         uint8
	I16        int16
	U16        uint16
	I32        int32
	U32        uint32
	I64        int64
	U64        uint64
	F32        float32
	F64        float64
	GoInt      int
	GoUint     uint
	Code       LocalCode
	Status     sub.Status
	OptInt     *int32
	OptStr     *string
	NullNum    memorypack.Nullable[int32]
	Raw        []byte
	Nums       []int32
	Fixed      [2]int16
	Dict       map[string]Base
	Pair       UnmanagedPair
	OptPair    *UnmanagedPair
	VT         VTNote
	EncOnly    OneWayWrite
	DecOnly    OneWayRead
	Custom     BothCustom
	Item       Shape
	WideItem   Shape
	NilItem    Shape
}

type Reordered struct {
	Second int32 ` + "`memorypack:\"5\"`" + `
	First  int32 ` + "`memorypack:\"1\"`" + `
}

type ReorderedRefl struct {
	Second int32 ` + "`memorypack:\"5\"`" + `
	First  int32 ` + "`memorypack:\"1\"`" + `
}
`,
		"model_test.go": `package genfixture_test

import (
	"bytes"
	"math"
	"reflect"
	"testing"

	"example.com/genfixture"
	"example.com/genfixture/sub"

	"github.com/arisu-archive/memorypack-go/v2"
)

func TestLateBaseOrderAndNoMethodPromotion(t *testing.T) {
	late := genfixture.LateOrder{Extra: 22, Base: genfixture.Base{ID: 11}}
	want := []byte{0x02, 0x0b, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00}
	got, err := memorypack.Serialize(&late)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("LateOrder bytes: got %X, want %X, err %v", got, want, err)
	}
	var dec genfixture.LateOrder
	if err = memorypack.Deserialize(got, &dec); err != nil || dec != late {
		t.Fatalf("LateOrder decode: got %+v, want %+v, err %v", dec, late, err)
	}

	// LateOrderRefl is NOT generated, only its embedded Base is generated.
	refl := genfixture.LateOrderRefl{Extra: 22, Base: genfixture.Base{ID: 11}}
	gotRefl, err := memorypack.Serialize(&refl)
	if err != nil || !bytes.Equal(gotRefl, want) {
		t.Fatalf("LateOrderRefl with generated Base lost Extra: got %X, want %X, err %v", gotRefl, want, err)
	}
}

func TestFloat32SignalingNaNParity(t *testing.T) {
	// Ordinary float32 must match reflection for normal values, qNaN, and sNaN.
	for _, bits := range []uint32{math.Float32bits(1.5), 0x7fc00001, 0x7f800001} {
		genIn := genfixture.FloatBox{F32: math.Float32frombits(bits), F64: math.Float64frombits(0x7ff0000000000001)}
		reflIn := genfixture.FloatBoxRefl(genIn)

		got, err := memorypack.Serialize(&genIn)
		if err != nil {
			t.Fatalf("generated serialize bits %#x: %v", bits, err)
		}
		want, err := memorypack.Serialize(&reflIn)
		if err != nil {
			t.Fatalf("reflection serialize bits %#x: %v", bits, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("float32 bits %#x wire mismatch: got %x, want %x", bits, got, want)
		}

		// Also verify raw sNaN wire payload decodes identically to reflection.
		rawWire := []byte{
			0x02,
			byte(bits), byte(bits >> 8), byte(bits >> 16), byte(bits >> 24),
			0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0xf0, 0x7f,
		}
		var decGen genfixture.FloatBox
		var decRefl genfixture.FloatBoxRefl
		if err = memorypack.Deserialize(rawWire, &decGen); err != nil {
			t.Fatalf("generated deserialize bits %#x: %v", bits, err)
		}
		if err = memorypack.Deserialize(rawWire, &decRefl); err != nil {
			t.Fatalf("reflection deserialize bits %#x: %v", bits, err)
		}
		if math.Float32bits(decGen.F32) != math.Float32bits(decRefl.F32) {
			t.Fatalf("float32 decode bits %#x mismatch: got %#x, want %#x",
				bits, math.Float32bits(decGen.F32), math.Float32bits(decRefl.F32))
		}
		if math.Float64bits(decGen.F64) != math.Float64bits(decRefl.F64) {
			t.Fatalf("float64 decode bits mismatch: got %#x, want %#x",
				math.Float64bits(decGen.F64), math.Float64bits(decRefl.F64))
		}
	}
}

func TestRichParityAndEdgeCases(t *testing.T) {
	if err := memorypack.RegisterUnion[genfixture.Shape](
		memorypack.UnionMember{Tag: 1, Value: (*genfixture.Circle)(nil)},
		memorypack.UnionMember{Tag: 300, Value: genfixture.Square{}},
	); err != nil {
		t.Fatal(err)
	}
	optInt := int32(-99)
	optStr := "nullable-utf8-漢字"
	optPair := &genfixture.UnmanagedPair{A: 7, B: -8}

	var expBase sub.ExportedBase
	expBase.HiddenID = 777

	rich := genfixture.Rich{
		ShadowBase:   genfixture.ShadowBase{Name: "base-name"},
		ExportedBase: expBase,
		Name:         "outer-name",
		Skip:         "ignored",
		Flag:         true,
		I8:           -12,
		U8:           250,
		I16:          -1234,
		U16:          54321,
		I32:          -987654,
		U32:          3000000000,
		I64:          -1234567890123,
		U64:          12345678901234,
		F32:          1.5,
		F64:          -2.25,
		GoInt:        4242,
		GoUint:       9001,
		Code:         genfixture.LocalCode(-7),
		Status:       sub.Status(3),
		OptInt:       &optInt,
		OptStr:       &optStr,
		NullNum:      memorypack.Nullable[int32]{Value: 123, HasValue: true},
		Raw:          []byte{1, 2, 3},
		Nums:         []int32{10, 20},
		Fixed:        [2]int16{-1, 2},
		Dict:         map[string]genfixture.Base{"k": {ID: 5}},
		Pair:         genfixture.UnmanagedPair{A: 3, B: 4},
		OptPair:      optPair,
		VT:           genfixture.VTNote{Tag: 88},
		EncOnly:      genfixture.OneWayWrite(10),
		DecOnly:      genfixture.OneWayRead(20),
		Custom:       genfixture.BothCustom{X: 1234},
		Item:         &genfixture.Circle{Radius: 9},
		WideItem:     genfixture.Square{Side: 4},
		NilItem:      nil,
	}
	refl := genfixture.RichRefl{
		ShadowBase:   rich.ShadowBase,
		ExportedBase: rich.ExportedBase,
		Name:         rich.Name,
		Skip:         rich.Skip,
		Flag:         rich.Flag,
		I8:           rich.I8,
		U8:           rich.U8,
		I16:          rich.I16,
		U16:          rich.U16,
		I32:          rich.I32,
		U32:          rich.U32,
		I64:          rich.I64,
		U64:          rich.U64,
		F32:          rich.F32,
		F64:          rich.F64,
		GoInt:        rich.GoInt,
		GoUint:       rich.GoUint,
		Code:         rich.Code,
		Status:       rich.Status,
		OptInt:       rich.OptInt,
		OptStr:       rich.OptStr,
		NullNum:      rich.NullNum,
		Raw:          rich.Raw,
		Nums:         rich.Nums,
		Fixed:        rich.Fixed,
		Dict:         rich.Dict,
		Pair:         rich.Pair,
		OptPair:      rich.OptPair,
		VT:           rich.VT,
		EncOnly:      rich.EncOnly,
		DecOnly:      rich.DecOnly,
		Custom:       rich.Custom,
		Item:         rich.Item,
		WideItem:     rich.WideItem,
		NilItem:      rich.NilItem,
	}

	got, err := memorypack.Serialize(&rich)
	if err != nil {
		t.Fatalf("generated serialize: %v", err)
	}
	want, err := memorypack.Serialize(&refl)
	if err != nil {
		t.Fatalf("reflection serialize: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("UTF-8 mismatch:\ngot  %X\nwant %X", got, want)
	}

	opts := memorypack.Options{StringEncoding: memorypack.UTF16}
	got16, err := memorypack.SerializeWithOptions(&rich, opts)
	if err != nil {
		t.Fatalf("generated UTF-16 serialize: %v", err)
	}
	want16, err := memorypack.SerializeWithOptions(&refl, opts)
	if err != nil {
		t.Fatalf("reflection UTF-16 serialize: %v", err)
	}
	if !bytes.Equal(got16, want16) {
		t.Fatalf("UTF-16 mismatch:\ngot  %X\nwant %X", got16, want16)
	}

	var decGen genfixture.Rich
	var decRefl genfixture.RichRefl
	if err = memorypack.Deserialize(got, &decGen); err != nil {
		t.Fatalf("generated deserialize: %v", err)
	}
	if err = memorypack.Deserialize(want, &decRefl); err != nil {
		t.Fatalf("reflection deserialize: %v", err)
	}
	if decGen.ShadowBase != decRefl.ShadowBase ||
		decGen.ExportedBase != decRefl.ExportedBase ||
		decGen.Name != decRefl.Name ||
		decGen.EncOnly != decRefl.EncOnly ||
		decGen.DecOnly != decRefl.DecOnly ||
		decGen.Custom != decRefl.Custom ||
		!reflect.DeepEqual(decGen.Item, decRefl.Item) ||
		!reflect.DeepEqual(decGen.WideItem, decRefl.WideItem) ||
		decGen.NilItem != nil ||
		!reflect.DeepEqual(decGen.Dict, decRefl.Dict) ||
		!reflect.DeepEqual(decGen.OptPair, decRefl.OptPair) {
		t.Fatalf("decoded mismatch:\ngen  %+v\nrefl %+v", decGen, decRefl)
	}

	badUTF8 := genfixture.Rich{Name: "\xff\xfe"}
	if _, err = memorypack.Serialize(&badUTF8); err == nil {
		t.Error("generated codec accepted invalid UTF-8 string")
	}

	ro := genfixture.Reordered{First: 1, Second: 2}
	roRefl := genfixture.ReorderedRefl{First: 1, Second: 2}
	gotRO, err := memorypack.Serialize(&ro)
	if err != nil {
		t.Fatal(err)
	}
	wantRO, err := memorypack.Serialize(&roRefl)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotRO, wantRO) {
		t.Fatalf("reordered mismatch: got %X, want %X", gotRO, wantRO)
	}

	partial := genfixture.Reordered{First: 10, Second: 20}
	if err = memorypack.Deserialize([]byte{0x01, 0x09, 0x00, 0x00, 0x00}, &partial); err != nil {
		t.Fatalf("partial decode: %v", err)
	}
	if partial.First != 9 || partial.Second != 20 {
		t.Fatalf("partial decode did not retain Second: %+v", partial)
	}

	emptyBytes, err := memorypack.Serialize(&genfixture.Empty{})
	if err != nil || !bytes.Equal(emptyBytes, []byte{0}) {
		t.Fatalf("empty serialize: got %X, err %v", emptyBytes, err)
	}
	var emptyOut genfixture.Empty
	if err = memorypack.Deserialize(emptyBytes, &emptyOut); err != nil {
		t.Fatalf("empty deserialize: %v", err)
	}

	var cyclic genfixture.DepthNode
	cyclic.Next = &cyclic
	if _, err = memorypack.Serialize(&cyclic); err == nil {
		t.Error("generated codec bypassed depth limit")
	}

	r := memorypack.NewReader(got)
	r.CollectionLimit = 1
	var limited genfixture.Rich
	if err = r.ReadValue(&limited); err == nil {
		t.Error("generated codec bypassed CollectionLimit")
	}
	var truncated genfixture.LateOrder
	if err = memorypack.Deserialize([]byte{0x02, 0x01, 0x02}, &truncated); err == nil {
		t.Error("generated codec accepted truncated payload")
	}
}
`,
	})

	opts := generator.Options{
		Dir:       dir,
		TypeNames: []string{"Base", "LateOrder", "FloatBox", "Rich", "Reordered", "Empty", "DepthNode", "Circle", "Square"},
	}
	if err := generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("first generate: %v", err)
	}
	outPath := filepath.Join(dir, generator.DefaultOutput)
	firstBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}

	// Built-in scalars must keep fast direct calls; CLI dependencies must never appear.
	src := string(firstBytes)
	if !strings.Contains(src, "w.WriteInt32(v.Base.ID)") || !strings.Contains(src, "r.ReadInt32()") {
		t.Fatalf("expected fast direct built-in calls in generated output:\n%s", src)
	}
	if strings.Contains(src, "spf13/cobra") || strings.Contains(src, "spf13/pflag") {
		t.Fatalf("generated code imported CLI dependencies:\n%s", src)
	}

	if err = generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("second generate: %v", err)
	}
	secondBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read second generated file: %v", err)
	}
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatalf("non-deterministic generation output:\nfirst:\n%s\nsecond:\n%s", firstBytes, secondBytes)
	}

	if out, runErr := runGo(t, dir, "test", "-count=1", "./..."); runErr != nil {
		t.Fatalf("generated package tests failed: %v\n%s", runErr, out)
	}
}

func TestGenerateDefinedTypeEvolutionAndStaleSafety(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"key.go": `package genfixture

type Key int32
type Status byte
`,
		"model.go": `package genfixture

type Base struct {
	ID Key
}

type Order struct {
	Extra int32
	Base
}

type WithStatus struct {
	Code  Status
	Extra byte
}
`,
		"model_test.go": `package genfixture_test

import (
	"bytes"
	"testing"

	"example.com/genfixture"

	"github.com/arisu-archive/memorypack-go/v2"
)

type reflOrder genfixture.Order
type reflStatus genfixture.WithStatus

func TestDefinedTypeMatchesReflection(t *testing.T) {
	o := genfixture.Order{Extra: 22, Base: genfixture.Base{ID: sampleKey}}
	ro := reflOrder(o)
	wantO, err := memorypack.Serialize(&ro)
	if err != nil {
		t.Fatal(err)
	}
	gotO, err := memorypack.Serialize(&o)
	if err != nil || !bytes.Equal(gotO, wantO) {
		t.Fatalf("Order wire mismatch: got %x, want %x, err %v", gotO, wantO, err)
	}
	r := memorypack.NewReader(wantO)
	var decO genfixture.Order
	if err = r.ReadValue(&decO); err != nil || decO != o || r.Remaining() != 0 {
		t.Fatalf("Order decode: got %+v rem=%d err=%v, want %+v", decO, r.Remaining(), err, o)
	}

	s := genfixture.WithStatus{Code: 11, Extra: 22}
	rs := reflStatus(s)
	wantS, err := memorypack.Serialize(&rs)
	if err != nil {
		t.Fatal(err)
	}
	gotS, err := memorypack.Serialize(&s)
	if err != nil || !bytes.Equal(gotS, wantS) {
		t.Fatalf("Status wire mismatch: got %x, want %x, err %v", gotS, wantS, err)
	}
	var decS genfixture.WithStatus
	if err = memorypack.Deserialize(wantS, &decS); err != nil || decS != s {
		t.Fatalf("Status decode: got %+v err=%v, want %+v", decS, err, s)
	}
}
`,
		"sample_test.go": `package genfixture_test

import "example.com/genfixture"

const sampleKey genfixture.Key = 11
`,
	})

	opts := generator.Options{Dir: dir, TypeNames: []string{"Base", "Order", "WithStatus"}}
	if err := generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("initial generate: %v", err)
	}
	if out, err := runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("initial 32-bit test failed: %v\n%s", err, out)
	}

	// Change Key from int32 to int64 AND add custom formatter methods to Status
	// WITHOUT regenerating zz_memorypack_gen.go.
	writeFiles(t, dir, map[string]string{
		"key.go": `package genfixture

import "github.com/arisu-archive/memorypack-go/v2"

type Key int64
type Status byte

func (s Status) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(byte(s) + 1)
	return nil
}

func (s *Status) UnmarshalMemoryPack(r *memorypack.Reader) error {
	b, err := r.ReadByte()
	if err != nil {
		return err
	}
	*s = Status(b - 1)
	return nil
}
`,
		"sample_test.go": `package genfixture_test

import "example.com/genfixture"

const sampleKey genfixture.Key = 1<<32 + 11
`,
	})
	if out, err := runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("stale artifact diverged after Key widened / Status gained formatter: %v\n%s", err, out)
	}
	if err := generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("regenerate after defined-type changes: %v", err)
	}
	if out, err := runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("post-regen test failed: %v\n%s", err, out)
	}
}

func TestGenerateDriftDetectionAndPackageRenameRecovery(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"zzz_model.go": `package oldname

type Item struct {
	ID   int32
	Name string
}
`,
		"zzz_model_test.go": `package oldname_test

import (
	"testing"

	"example.com/genfixture"

	"github.com/arisu-archive/memorypack-go/v2"
)

func TestRoundTrip(t *testing.T) {
	in := oldname.Item{ID: 7, Name: "ok"}
	data, err := memorypack.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	var out oldname.Item
	if err = memorypack.Deserialize(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != in.ID || out.Name != in.Name {
		t.Fatalf("mismatch: got %+v, want %+v", out, in)
	}
}
`,
	})

	opts := generator.Options{Dir: dir, TypeNames: []string{"Item"}}
	if err := generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("initial generate: %v", err)
	}
	if out, err := runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("initial test failed: %v\n%s", err, out)
	}

	// Drift case 1: add a field without regenerating -> init() must panic.
	writeFiles(t, dir, map[string]string{
		"zzz_model.go": `package oldname

type Item struct {
	ID    int32
	Name  string
	Extra int32
}
`,
	})
	out, err := runGo(t, dir, "test", "-count=1", ".")
	if err == nil || !strings.Contains(out, "field paths mismatch") {
		t.Fatalf("expected field paths mismatch panic, got err=%v out:\n%s", err, out)
	}
	if err = generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("regenerate after field addition: %v", err)
	}

	// Drift case 2: remove a field so existing zz_memorypack_gen.go fails to compile.
	writeFiles(t, dir, map[string]string{
		"zzz_model.go": `package oldname

type Item struct {
	ID   int32
	Name string
}
`,
	})
	if out, err = runGo(t, dir, "build", "."); err == nil {
		t.Fatalf("expected stale generated file to fail build:\n%s", out)
	}
	if err = generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("regenerate from non-compiling old artifact failed: %v", err)
	}

	// Drift case 3: rename package oldname -> newname and change field width while
	// zz_memorypack_gen.go sorts alphabetically before zzz_model.go.
	writeFiles(t, dir, map[string]string{
		"zzz_model.go": `package newname

type Item struct {
	ID   uint64
	Name string
}
`,
		"zzz_model_test.go": `package newname_test

import (
	"testing"

	"example.com/genfixture"

	"github.com/arisu-archive/memorypack-go/v2"
)

func TestRoundTrip(t *testing.T) {
	in := newname.Item{ID: 1<<40 + 7, Name: "renamed"}
	data, err := memorypack.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	var out newname.Item
	if err = memorypack.Deserialize(data, &out); err != nil || out != in {
		t.Fatalf("mismatch: got %+v, want %+v, err %v", out, in, err)
	}
}
`,
	})
	if err = generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("regenerate after package rename (zz < zzz) failed: %v", err)
	}
	if out, err = runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("test after package rename failed: %v\n%s", err, out)
	}

	// Drift case 4: corrupted owned artifact with syntax error after header.
	outPath := filepath.Join(dir, generator.DefaultOutput)
	corrupted := "// Code generated by memorypackgen; DO NOT EDIT.\n\npackage newname\nfunc broken( {\n"
	if err = os.WriteFile(outPath, []byte(corrupted), 0o644); err != nil {
		t.Fatal(err)
	}
	if err = generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("regenerate from syntax-broken owned artifact failed: %v", err)
	}

	// Unrelated mixed-package file must still be rejected and preserve zz_memorypack_gen.go.
	saved, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"unrelated_bad.go": "package stray\n\nvar X = 1\n",
	})
	if err = generator.Generate(context.Background(), opts); err == nil {
		t.Fatal("expected error for unrelated mixed-package file, got nil")
	}
	after, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, saved) {
		t.Fatal("failed generation modified zz_memorypack_gen.go")
	}
}

func TestGenerateBuildTagsPreservesDefaultBuildAndSkipsInit(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"base.go": `package genfixture

func init() {
	panic("target package init must not run during generation")
}

type Always struct {
	ID int32
}
`,
		"tagged.go": `//go:build customtag

package genfixture

type TaggedModel struct {
	ID int32
}
`,
	})

	// Control: default build succeeds before generation.
	if out, err := runGo(t, dir, "build", "."); err != nil {
		t.Fatalf("control default build failed: %v\n%s", err, out)
	}

	// Without -tags customtag, TaggedModel does not exist.
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"TaggedModel"},
	}); err == nil {
		t.Fatal("generated TaggedModel without active build tag")
	}

	// With -tags customtag, generated output carries //go:build customtag so
	// BOTH tagged and default builds stay green without running target init().
	opts := generator.Options{
		Dir:       dir,
		Tags:      "customtag",
		TypeNames: []string{"TaggedModel"},
	}
	if err := generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("generate with build tag failed: %v", err)
	}
	genPath := filepath.Join(dir, generator.DefaultOutput)
	first, err := os.ReadFile(genPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "//go:build customtag") {
		t.Fatalf("missing build constraint in tagged output:\n%s", first)
	}
	if out, buildErr := runGo(t, dir, "build", "-tags=customtag", "."); buildErr != nil {
		t.Fatalf("build with customtag failed: %v\n%s", buildErr, out)
	}
	if out, buildErr := runGo(t, dir, "build", "."); buildErr != nil {
		t.Fatalf("default build broke after tagged generation: %v\n%s", buildErr, out)
	}

	// Second run is identical.
	if err = generator.Generate(context.Background(), opts); err != nil {
		t.Fatalf("second tagged generate failed: %v", err)
	}
	second, err := os.ReadFile(genPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("non-deterministic tagged output:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestGenerateCgoActiveAndInactiveControls(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"model.go": `package genfixture

type Status byte

type Row struct {
	Code  Status
	Extra byte
}

type PlainRow struct {
	ID int32
}
`,
		"cgo.go": `//go:build cgo && usecgo

package genfixture

/*
static unsigned char bump(unsigned char v) { return v + 1; }
*/
import "C"

import "github.com/arisu-archive/memorypack-go/v2"

func (s Status) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(byte(C.bump(C.uchar(s))))
	return nil
}

func (s *Status) UnmarshalMemoryPack(r *memorypack.Reader) error {
	b, err := r.ReadByte()
	if err != nil {
		return err
	}
	*s = Status(b - 1)
	return nil
}

func (*PlainRow) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteByte(byte(C.bump(0)))
	return nil
}
`,
		"row_test.go": `package genfixture_test

import (
	"bytes"
	"testing"

	"example.com/genfixture"

	"github.com/arisu-archive/memorypack-go/v2"
)

type reflRow genfixture.Row

func TestRowMatchesReflection(t *testing.T) {
	in := genfixture.Row{Code: 11, Extra: 22}
	ref := reflRow(in)
	want, err := memorypack.Serialize(&ref)
	if err != nil {
		t.Fatal(err)
	}
	got, err := memorypack.Serialize(&in)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("wire mismatch: got %x, want %x, err %v", got, want, err)
	}
	var out genfixture.Row
	if err = memorypack.Deserialize(want, &out); err != nil || out != in {
		t.Fatalf("decode mismatch: got %+v, want %+v, err %v", out, in, err)
	}
}
`,
	})

	// Inactive cgo control (without usecgo tag): both Row and PlainRow generate cleanly.
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row", "PlainRow"},
	}); err != nil {
		t.Fatalf("inactive cgo generate failed: %v", err)
	}
	if out, err := runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("inactive cgo test failed: %v\n%s", err, out)
	}
	untaggedPath := filepath.Join(dir, generator.DefaultOutput)
	untaggedBytes, err := os.ReadFile(untaggedPath)
	if err != nil {
		t.Fatal(err)
	}

	cgoOut, err := runGo(t, dir, "env", "CGO_ENABLED")
	if err != nil {
		t.Fatalf("go env CGO_ENABLED: %v", err)
	}
	if strings.TrimSpace(cgoOut) != "1" {
		t.Skip("CGO_ENABLED is not 1 in this environment")
	}

	// Discriminating active cgo test: PlainRow gains a pointer MarshalMemoryPack
	// ONLY in cgo.go, so generation with usecgo must refuse PlainRow and keep the
	// untagged artifact untouched.
	err = generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		Tags:      "usecgo",
		TypeNames: []string{"PlainRow"},
	})
	if err == nil || !strings.Contains(err.Error(), "custom") {
		t.Fatalf("expected custom formatter rejection from active cgo.go, got %v", err)
	}
	afterReject, readErr := os.ReadFile(untaggedPath)
	if readErr != nil || !bytes.Equal(afterReject, untaggedBytes) {
		t.Fatalf("rejected active cgo generation altered untagged artifact: err=%v", readErr)
	}

	// Active cgo field formatter case: Row succeeds and matches cgo reflection.
	if err = generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		Tags:      "usecgo",
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("active cgo generate failed: %v", err)
	}
	if out, testErr := runGo(t, dir, "test", "-tags=usecgo", "-count=1", "."); testErr != nil {
		t.Fatalf("active cgo test failed: %v\n%s", testErr, out)
	}
}

type targetPlatform struct {
	goos      string
	goarch    string
	otherOS   string
	otherArch string
}

func targetOSArch(t *testing.T) targetPlatform {
	t.Helper()
	goosOut, err := runGo(t, repoRoot(t), "env", "GOOS")
	if err != nil {
		t.Fatal(err)
	}
	goarchOut, err := runGo(t, repoRoot(t), "env", "GOARCH")
	if err != nil {
		t.Fatal(err)
	}
	p := targetPlatform{
		goos:      strings.TrimSpace(goosOut),
		goarch:    strings.TrimSpace(goarchOut),
		otherOS:   "linux",
		otherArch: "amd64",
	}
	if p.goos == "linux" {
		p.otherOS = "darwin"
	}
	if p.goarch == "amd64" {
		p.otherArch = "arm64"
	}
	return p
}

func TestGenerateImplicitSelectionConstraints(t *testing.T) {
	t.Parallel()
	p := targetOSArch(t)
	cases := []struct {
		name     string
		filename string
		altEnv   []string
		wantTag  string
	}{
		{
			name:     "goos",
			filename: "row_" + p.goos + ".go",
			altEnv:   []string{"GOOS=" + p.otherOS, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goos,
		},
		{
			name:     "goos-dotted",
			filename: "row_" + p.goos + ".gen.go",
			altEnv:   []string{"GOOS=" + p.otherOS, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goos,
		},
		{
			name:     "goos-test-dotted",
			filename: "row_" + p.goos + "_test.gen.go",
			altEnv:   []string{"GOOS=" + p.otherOS, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goos,
		},
		{
			name:     "goarch",
			filename: "row_" + p.goarch + ".go",
			altEnv:   []string{"GOARCH=" + p.otherArch, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goarch,
		},
		{
			name:     "goarch-dotted",
			filename: "row_" + p.goarch + ".pb.go",
			altEnv:   []string{"GOARCH=" + p.otherArch, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goarch,
		},
		{
			name:     "goos-goarch",
			filename: "row_" + p.goos + "_" + p.goarch + ".go",
			altEnv:   []string{"GOOS=" + p.otherOS, "GOARCH=" + p.otherArch, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goos + " && " + p.goarch,
		},
		{
			name:     "goos-goarch-dotted",
			filename: "row_" + p.goos + "_" + p.goarch + ".generated.go",
			altEnv:   []string{"GOOS=" + p.otherOS, "GOARCH=" + p.goarch, "CGO_ENABLED=0"},
			wantTag:  "//go:build " + p.goos + " && " + p.goarch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkImplicitPlatformBuild(t, tc.filename, tc.altEnv, tc.wantTag)
		})
	}
	t.Run("portable-filenames-stay-unconditional", func(t *testing.T) {
		t.Parallel()
		checkPortableFilenamesStayUnconditional(t, p)
	})
	t.Run("inherited-os-tags", func(t *testing.T) {
		t.Parallel()
		checkInheritedOSFilenameTags(t)
	})
	t.Run("implicit-cgo-import", func(t *testing.T) {
		t.Parallel()
		checkImplicitCgoBuild(t)
	})
}

func checkPortableFilenamesStayUnconditional(t *testing.T, p targetPlatform) {
	t.Helper()
	altEnv := []string{"GOOS=" + p.otherOS, "GOARCH=" + p.otherArch, "CGO_ENABLED=0"}
	for _, name := range []string{"row.gen_" + p.goos + ".go", p.goos + ".go"} {
		dir := newTempModule(t, map[string]string{
			name: "package genfixture\n\ntype Row struct{ ID int32 }\n",
		})
		if err := generator.Generate(context.Background(), generator.Options{
			Dir:       dir,
			TypeNames: []string{"Row"},
		}); err != nil {
			t.Fatalf("generate portable %s: %v", name, err)
		}
		data, err := os.ReadFile(filepath.Join(dir, generator.DefaultOutput))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "//go:build") {
			t.Fatalf("portable file %s unexpectedly received build constraint:\n%s", name, data)
		}
		out, listErr := runGoEnv(t, dir, altEnv, "list", "-f", "{{.GoFiles}}", ".")
		if listErr != nil || !strings.Contains(out, generator.DefaultOutput) {
			t.Fatalf("portable output for %s not active under %v: out=%q err=%v", name, altEnv, out, listErr)
		}
		if buildOut, buildErr := runGoEnv(t, dir, altEnv, "build", "."); buildErr != nil {
			t.Fatalf("portable build for %s under %v failed: %v\n%s", name, altEnv, buildErr, buildOut)
		}
	}
}

func checkInheritedOSFilenameTags(t *testing.T) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "memorypackgen")
	if out, err := runGo(t, repoRoot(t), "build", "-o", bin, "./cmd/memorypackgen"); err != nil {
		t.Fatalf("build memorypackgen: %v\n%s", err, out)
	}
	cases := []struct {
		name      string
		filename  string
		genEnv    []string
		otherEnv  []string
		wantBuild string
	}{
		{
			name:      "ios-inherits-darwin",
			filename:  "row_darwin.go",
			genEnv:    []string{"GOOS=ios", "GOARCH=arm64", "CGO_ENABLED=0"},
			otherEnv:  []string{"GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0"},
			wantBuild: "//go:build darwin",
		},
		{
			name:      "ios-inherits-darwin-combined",
			filename:  "row_darwin_arm64.go",
			genEnv:    []string{"GOOS=ios", "GOARCH=arm64", "CGO_ENABLED=0"},
			otherEnv:  []string{"GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0"},
			wantBuild: "//go:build darwin && arm64",
		},
		{
			name:      "android-inherits-linux",
			filename:  "row_linux.go",
			genEnv:    []string{"GOOS=android", "GOARCH=arm64", "CGO_ENABLED=0"},
			otherEnv:  []string{"GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0"},
			wantBuild: "//go:build linux",
		},
		{
			name:      "android-inherits-linux-combined",
			filename:  "row_linux_arm64.go",
			genEnv:    []string{"GOOS=android", "GOARCH=arm64", "CGO_ENABLED=0"},
			otherEnv:  []string{"GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0"},
			wantBuild: "//go:build linux && arm64",
		},
		{
			name:      "illumos-inherits-solaris",
			filename:  "row_solaris.go",
			genEnv:    []string{"GOOS=illumos", "GOARCH=amd64", "CGO_ENABLED=0"},
			otherEnv:  []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0"},
			wantBuild: "//go:build solaris",
		},
		{
			name:      "illumos-inherits-solaris-combined",
			filename:  "row_solaris_amd64.go",
			genEnv:    []string{"GOOS=illumos", "GOARCH=amd64", "CGO_ENABLED=0"},
			otherEnv:  []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0"},
			wantBuild: "//go:build solaris && amd64",
		},
	}
	for _, tc := range cases {
		dir := newTempModule(t, map[string]string{
			"base.go":   "package genfixture\n\ntype Always struct{}\n",
			tc.filename: "package genfixture\n\ntype Row struct{ ID int32 }\n",
		})
		cmd := exec.Command(bin, "Row")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), tc.genEnv...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s generate failed: %v\n%s", tc.name, err, out)
		}
		data, err := os.ReadFile(filepath.Join(dir, generator.DefaultOutput))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), tc.wantBuild) {
			t.Fatalf("%s: expected %q in generated output:\n%s", tc.name, tc.wantBuild, data)
		}
		if out, err := runGoEnv(t, dir, tc.genEnv, "build", "."); err != nil {
			t.Fatalf("%s target build failed: %v\n%s", tc.name, err, out)
		}
		if out, err := runGoEnv(t, dir, tc.otherEnv, "build", "."); err != nil {
			t.Fatalf("%s other-OS build failed: %v\n%s", tc.name, err, out)
		}
	}
}

func checkImplicitPlatformBuild(t *testing.T, filename string, altEnv []string, wantTag string) {
	t.Helper()
	dir := newTempModule(t, map[string]string{
		"base.go": "package genfixture\n\ntype Always struct{}\n",
		filename:  "package genfixture\n\ntype Row struct{ ID int32 }\n",
	})
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("generate %s: %v", filename, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, generator.DefaultOutput))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), wantTag) {
		t.Fatalf("expected %q in generated output:\n%s", wantTag, data)
	}
	if out, buildErr := runGo(t, dir, "build", "."); buildErr != nil {
		t.Fatalf("active build failed: %v\n%s", buildErr, out)
	}
	if out, buildErr := runGoEnv(t, dir, altEnv, "build", "."); buildErr != nil {
		t.Fatalf("alternate build %v failed: %v\n%s", altEnv, buildErr, out)
	}
}

func checkImplicitCgoBuild(t *testing.T) {
	t.Helper()
	cgoOut, err := runGo(t, repoRoot(t), "env", "CGO_ENABLED")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(cgoOut) != "1" {
		t.Skip("CGO_ENABLED is not 1 in this environment")
	}
	dir := newTempModule(t, map[string]string{
		"base.go": "package genfixture\n\ntype Always struct{}\n",
		"row.go":  "package genfixture\n\nimport \"C\"\n\nvar _ = C.int(0)\n\ntype Row struct{ ID int32 }\n",
	})
	if err = generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("generate implicit cgo: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, generator.DefaultOutput))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "//go:build cgo") {
		t.Fatalf("expected //go:build cgo in generated output:\n%s", data)
	}
	if out, buildErr := runGo(t, dir, "build", "."); buildErr != nil {
		t.Fatalf("cgo-enabled build failed: %v\n%s", buildErr, out)
	}
	if out, buildErr := runGoEnv(t, dir, []string{"CGO_ENABLED=0"}, "build", "."); buildErr != nil {
		t.Fatalf("CGO_ENABLED=0 build failed: %v\n%s", buildErr, out)
	}
}

func TestGenerateHeaderParsingBOMLineAndBlockComments(t *testing.T) {
	t.Parallel()
	t.Run("utf8-bom-build-tag", func(t *testing.T) {
		t.Parallel()
		checkHeaderPreservesCustomTagBuild(
			t,
			"\xef\xbb\xbf//go:build !customtag\n\npackage genfixture\n\ntype Row struct{ ID int32 }\n",
		)
	})
	t.Run("line-directive-before-type", func(t *testing.T) {
		t.Parallel()
		checkHeaderPreservesCustomTagBuild(
			t,
			"//go:build !customtag\n\npackage genfixture\n\n//line schema.json:30\ntype Row struct{ ID int32 }\n",
		)
	})
	t.Run("block-comment-not-a-build-tag", func(t *testing.T) {
		t.Parallel()
		checkBlockCommentIgnored(t)
	})
}

func checkHeaderPreservesCustomTagBuild(t *testing.T, rowSrc string) {
	t.Helper()
	dir := newTempModule(t, map[string]string{
		"base.go": "package genfixture\n\ntype Always struct{}\n",
		"row.go":  rowSrc,
	})
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("generate header case: %v", err)
	}
	if out, err := runGo(t, dir, "build", "."); err != nil {
		t.Fatalf("default build failed: %v\n%s", err, out)
	}
	if out, err := runGo(t, dir, "build", "-tags=customtag", "."); err != nil {
		t.Fatalf("customtag build broke: %v\n%s", err, out)
	}
}

func checkBlockCommentIgnored(t *testing.T) {
	t.Helper()
	dir := newTempModule(t, map[string]string{
		"row.go": "/*\n//go:build customtag\n*/\n\npackage genfixture\n\ntype Row struct{ ID int32 }\n",
	})
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("generate block-comment file: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, generator.DefaultOutput))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "//go:build customtag") {
		t.Fatalf("copied //go:build from block comment:\n%s", data)
	}
	out, listErr := runGo(t, dir, "list", "-f", "{{.GoFiles}}", ".")
	if listErr != nil || !strings.Contains(out, generator.DefaultOutput) {
		t.Fatalf("generated artifact not active in go list: out=%q err=%v", out, listErr)
	}
}

func TestGenerateLocalTaggedSchemaDependencies(t *testing.T) {
	t.Parallel()
	p := targetOSArch(t)

	t.Run("embedded-base-varies-by-tag", func(t *testing.T) {
		t.Parallel()
		checkTaggedSchemaBuilds(t, map[string]string{
			"row.go":          "package genfixture\n\ntype Row struct {\n\tExtra int32\n\tBase\n}\n",
			"base_default.go": "//go:build !customtag\n\npackage genfixture\n\ntype Base struct{ ID int32 }\n",
			"base_custom.go":  "//go:build customtag\n\npackage genfixture\n\ntype Base struct{ Value int32 }\n",
		}, "")
	})

	t.Run("defined-underlying-varies-by-arch", func(t *testing.T) {
		t.Parallel()
		dir := newTempModule(t, map[string]string{
			"row.go":                   "package genfixture\n\ntype Row Base\n",
			"base_" + p.goarch + ".go": "package genfixture\n\ntype Base struct{ ID int32 }\n",
			"base_other.go":            "//go:build !" + p.goarch + "\n\npackage genfixture\n\ntype Base struct{ Value int32 }\n",
		})
		if err := generator.Generate(context.Background(), generator.Options{
			Dir:       dir,
			TypeNames: []string{"Row"},
		}); err != nil {
			t.Fatalf("generate defined-underlying: %v", err)
		}
		if out, buildErr := runGo(t, dir, "build", "."); buildErr != nil {
			t.Fatalf("active arch build failed: %v\n%s", buildErr, out)
		}
		if out, buildErr := runGoEnv(t, dir, []string{"GOARCH=" + p.otherArch, "CGO_ENABLED=0"}, "build", "."); buildErr != nil {
			t.Fatalf("alternate arch build failed: %v\n%s", buildErr, out)
		}
	})

	t.Run("type-alias-width-varies-by-tag", func(t *testing.T) {
		t.Parallel()
		checkTaggedSchemaBuilds(t, map[string]string{
			"row.go":         "package genfixture\n\ntype Row struct{ ID Key }\n",
			"key_default.go": "//go:build !customtag\n\npackage genfixture\n\ntype Key = int32\n",
			"key_custom.go":  "//go:build customtag\n\npackage genfixture\n\ntype Key = uint64\n",
		}, "w.WriteInt32(v.ID)")
	})
}

func checkTaggedSchemaBuilds(t *testing.T, files map[string]string, wantSub string) {
	t.Helper()
	dir := newTempModule(t, files)
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("generate tagged schema: %v", err)
	}
	if wantSub != "" {
		data, err := os.ReadFile(filepath.Join(dir, generator.DefaultOutput))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), wantSub) {
			t.Fatalf("expected %q in generated output:\n%s", wantSub, data)
		}
	}
	if out, err := runGo(t, dir, "build", "."); err != nil {
		t.Fatalf("default build failed: %v\n%s", err, out)
	}
	if out, err := runGo(t, dir, "build", "-tags=customtag", "."); err != nil {
		t.Fatalf("customtag build broke: %v\n%s", err, out)
	}
}

func TestGenerateOutputFilenamePlatformValidation(t *testing.T) {
	t.Parallel()
	p := targetOSArch(t)

	dir := newTempModule(t, map[string]string{
		"model.go": "package genfixture\n\ntype Row struct{ ID int32 }\n",
	})

	// Inactive OS/arch suffixes and leading '-' must be rejected before creating any file.
	for _, bad := range []string{
		"codec_" + p.otherOS + ".go",
		"x_" + p.otherArch + ".go",
		"x_" + p.otherOS + "_" + p.goarch + ".go",
		"-codec.go",
	} {
		if genErr := generator.Generate(context.Background(), generator.Options{
			Dir:       dir,
			Output:    bad,
			TypeNames: []string{"Row"},
		}); genErr == nil {
			t.Errorf("expected inactive/invalid output %q to fail", bad)
		}
		if _, statErr := os.Stat(filepath.Join(dir, bad)); !os.IsNotExist(statErr) {
			t.Errorf("failed output %q created file on disk", bad)
		}
	}

	// Retrying default output after rejected inactive names must succeed cleanly.
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("retry default output failed: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, generator.DefaultOutput)); err != nil {
		t.Fatal(err)
	}

	// Active controls (plain, matching GOOS, matching GOARCH) must succeed.
	for _, good := range []string{
		"codec.go",
		"x_" + p.goos + ".go",
		"x_" + p.goarch + ".go",
	} {
		if genErr := generator.Generate(context.Background(), generator.Options{
			Dir:       dir,
			Output:    good,
			TypeNames: []string{"Row"},
		}); genErr != nil {
			t.Fatalf("active output control %q failed: %v", good, genErr)
		}
		if out, listErr := runGo(t, dir, "list", "-f", "{{.GoFiles}}", "."); listErr != nil || !strings.Contains(out, good) {
			t.Fatalf("active control %q not in GoFiles: out=%q err=%v", good, out, listErr)
		}
		if rmErr := os.Remove(filepath.Join(dir, good)); rmErr != nil {
			t.Fatal(rmErr)
		}
	}
}

func TestGenerateRejectionsPreserveExistingFile(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"ext/ext.go": `package ext

type Base struct {
	ID int32
}

type hidden struct {
	Base
}

type Pair struct {
	hidden
	Base
}
`,
		"model.go": `package genfixture

import (
	"example.com/genfixture/ext"

	"github.com/arisu-archive/memorypack-go/v2"
)

type Valid struct {
	ID int32
}

type UnmanagedStruct struct {
	X int32
}

func (UnmanagedStruct) MemoryPackUnmanaged() {}

type PromotedUnmanaged struct {
	UnmanagedStruct
	Y int32
}

type VTStruct struct {
	X int32 ` + "`memorypack:\"0\"`" + `
}

func (VTStruct) MemoryPackVersionTolerant() {}

type PromotedVT struct {
	VTStruct
	Y int32 ` + "`memorypack:\"1\"`" + `
}

type CustomMarshalVal struct {
	X int32
}

func (CustomMarshalVal) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(0)
	return nil
}

type CustomMarshalPtr struct {
	X int32
}

func (*CustomMarshalPtr) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(0)
	return nil
}

type CustomUnmarshalPtr struct {
	X int32
}

func (*CustomUnmarshalPtr) UnmarshalMemoryPack(r *memorypack.Reader) error {
	_, err := r.ReadInt32()
	return err
}

type PromotedCustom struct {
	CustomMarshalVal
	Y int32
}

type PromotedCustomPtr struct {
	*CustomUnmarshalPtr
	Y int32
}

type GenericStruct[T any] struct {
	Val T
}

type AliasStruct = Valid

type ScalarType int32

type BadTag struct {
	X int32 ` + "`memorypack:\"nope\"`" + `
}

type MalformedSpaceTag struct {
	ID   int32
	Skip byte ` + "`memorypack: \"-\"`" + `
}

type DuplicateTagKey struct {
	ID   int32
	Skip byte ` + "`memorypack:\"-\" memorypack:\"0\"`" + `
}

type MalformedEmbeddedTag struct {
	Valid ` + "`memorypack: \"-\"`" + `
	Extra int32
}

type NegativeTag struct {
	X int32 ` + "`memorypack:\"-2\"`" + `
}

type DuplicateOrder struct {
	A int32 ` + "`memorypack:\"0\"`" + `
	B int32 ` + "`memorypack:\"0\"`" + `
}

type ImplicitCollision struct {
	A      int32 ` + "`memorypack:\"2\"`" + `
	hidden int32
	B      int32
}

type AmbiguousExternalEmbed struct {
	ext.Pair
}
`,
	})

	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"Valid"},
	}); err != nil {
		t.Fatalf("seed generate: %v", err)
	}
	outPath := filepath.Join(dir, generator.DefaultOutput)
	original, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		targets []string
		wantSub string
	}{
		{name: "unmanaged", targets: []string{"Valid", "UnmanagedStruct"}, wantSub: "Unmanaged"},
		{name: "promoted-unmanaged", targets: []string{"PromotedUnmanaged"}, wantSub: "Unmanaged"},
		{name: "version-tolerant", targets: []string{"VTStruct"}, wantSub: "VersionTolerant"},
		{name: "promoted-vt", targets: []string{"PromotedVT"}, wantSub: "VersionTolerant"},
		{name: "custom-marshal-val", targets: []string{"CustomMarshalVal"}, wantSub: "custom"},
		{name: "custom-marshal-ptr", targets: []string{"CustomMarshalPtr"}, wantSub: "custom"},
		{name: "custom-unmarshal-ptr", targets: []string{"CustomUnmarshalPtr"}, wantSub: "custom"},
		{name: "promoted-custom", targets: []string{"PromotedCustom"}, wantSub: "custom"},
		{name: "promoted-custom-ptr", targets: []string{"PromotedCustomPtr"}, wantSub: "custom"},
		{name: "generic", targets: []string{"GenericStruct"}, wantSub: "generic"},
		{name: "alias", targets: []string{"AliasStruct"}, wantSub: "alias"},
		{name: "non-struct", targets: []string{"ScalarType"}, wantSub: "struct"},
		{name: "missing", targets: []string{"DoesNotExist"}, wantSub: "not found"},
		{name: "duplicate-arg", targets: []string{"Valid", "Valid"}, wantSub: "duplicate"},
		{name: "bad-tag", targets: []string{"Valid", "BadTag"}, wantSub: "invalid memorypack order"},
		{name: "malformed-space-tag", targets: []string{"MalformedSpaceTag"}, wantSub: "malformed memorypack struct tag"},
		{name: "duplicate-tag-key", targets: []string{"DuplicateTagKey"}, wantSub: "duplicate memorypack struct tag"},
		{name: "malformed-embedded-tag", targets: []string{"MalformedEmbeddedTag"}, wantSub: "malformed memorypack struct tag"},
		{name: "negative-tag", targets: []string{"NegativeTag"}, wantSub: "invalid memorypack order"},
		{name: "duplicate-order", targets: []string{"DuplicateOrder"}, wantSub: "duplicate memorypack order"},
		{name: "implicit-collision", targets: []string{"ImplicitCollision"}, wantSub: "duplicate memorypack order"},
		{name: "ambiguous-external-embed", targets: []string{"AmbiguousExternalEmbed"}, wantSub: "inaccessible"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			genErr := generator.Generate(context.Background(), generator.Options{
				Dir:       dir,
				TypeNames: tc.targets,
			})
			if genErr == nil {
				t.Fatalf("expected error for %v, got nil", tc.targets)
			}
			if !strings.Contains(genErr.Error(), tc.wantSub) {
				t.Errorf("error %q does not contain %q", genErr.Error(), tc.wantSub)
			}
			after, readErr := os.ReadFile(outPath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if !bytes.Equal(after, original) {
				t.Fatal("failed generation modified existing output file")
			}
		})
	}
}

func TestGenerateShadowedIdentifiersAndFieldLimit(t *testing.T) {
	t.Parallel()

	var manyFields strings.Builder
	manyFields.WriteString("package genfixture\n\ntype TooMany struct {\n")
	for i := range 250 {
		manyFields.WriteString("\tF")
		manyFields.WriteString(strconv.Itoa(i))
		manyFields.WriteString(" int8\n")
	}
	manyFields.WriteString("}\n")

	dir := newTempModule(t, map[string]string{
		"sub/sub.go": `package sub

type hiddenBase struct {
	ID int32
}

type ShadowingOuter struct {
	hiddenBase
	ID string
}
`,
		"shadow.go": `package genfixture

import "example.com/genfixture/sub"

type r int32
type v string
type f0 uint16

var memorypack = 1

func len(_ string) int {
	panic("model-defined len called")
}

type ShadowParams struct {
	R    r
	V    v
	F    f0
	A    int32
	Text string
}

type UnreachableField struct {
	sub.ShadowingOuter
}
`,
		"toomany.go": manyFields.String(),
		"shadow_test.go": `package genfixture_test

import (
	"testing"

	"example.com/genfixture"

	mp "github.com/arisu-archive/memorypack-go/v2"
)

func TestShadowParamsAndLenRoundTrip(t *testing.T) {
	in := genfixture.ShadowParams{R: 12, V: "hi", F: 34, A: 56, Text: "safe"}
	data, err := mp.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	var out genfixture.ShadowParams
	if err = mp.Deserialize(data, &out); err != nil || out != in {
		t.Fatalf("got %+v, want %+v, err %v", out, in, err)
	}
}
`,
	})

	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"TooMany"},
	}); err == nil || !strings.Contains(err.Error(), "too many fields") {
		t.Fatalf("expected too many fields error, got %v", err)
	}

	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"UnreachableField"},
	}); err == nil || !strings.Contains(err.Error(), "inaccessible") {
		t.Fatalf("expected inaccessible field error, got %v", err)
	}

	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       dir,
		TypeNames: []string{"ShadowParams"},
	}); err != nil {
		t.Fatalf("generate ShadowParams failed: %v", err)
	}
	if out, err := runGo(t, dir, "test", "-count=1", "."); err != nil {
		t.Fatalf("ShadowParams test failed: %v\n%s", err, out)
	}

	// Shadowing required predeclared types (error, string) must fail cleanly without overwriting.
	for _, tc := range []struct {
		name string
		decl string
		want string
	}{
		{name: "shadow-error", decl: "type error string", want: `"error"`},
		{name: "shadow-string", decl: "type string int32", want: `"string"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sdir := newTempModule(t, map[string]string{
				"model.go": "package genfixture\n\n" + tc.decl + "\n\ntype Row struct {\n\tA int32\n}\n",
			})
			err := generator.Generate(context.Background(), generator.Options{
				Dir:       sdir,
				TypeNames: []string{"Row"},
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected diagnostic mentioning %s, got %v", tc.want, err)
			}
			if _, statErr := os.Stat(filepath.Join(sdir, generator.DefaultOutput)); !os.IsNotExist(statErr) {
				t.Fatalf("failed generation created output file: %v", statErr)
			}
		})
	}
}

func TestGenerateOutputBoundariesAndCollisions(t *testing.T) {
	t.Parallel()
	handwritten := "package hand\n\n// hand-written file must never be clobbered\nvar KeepMe = 1\n"
	dir := newTempModule(t, map[string]string{
		"other/child.go": `package other

type Child struct {
	ID int32
}
`,
		"two/row.go": `package two

type Row struct {
	ID int32
}
`,
		"hand/model.go": `package hand

type Sample struct {
	ID int32
}
`,
		"hand/" + generator.DefaultOutput: handwritten,
	})

	checkCrossPackageAndInvalidOutputs(t, dir)
	checkDuplicateAndCollisionOutputs(t, dir, handwritten)
}

func checkCrossPackageAndInvalidOutputs(t *testing.T, dir string) {
	t.Helper()
	otherDir := filepath.Join(dir, "other")
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       otherDir,
		TypeNames: []string{"Child"},
	}); err != nil {
		t.Fatalf("seed other: %v", err)
	}
	otherGen := filepath.Join(otherDir, generator.DefaultOutput)
	otherBytes, err := os.ReadFile(otherGen)
	if err != nil {
		t.Fatal(err)
	}
	if out, buildErr := runGo(t, dir, "build", "./..."); buildErr != nil {
		t.Fatalf("control build failed: %v\n%s", buildErr, out)
	}

	// Cross-package output path targeting other's owned file must fail and preserve other.
	twoDir := filepath.Join(dir, "two")
	if err = generator.Generate(context.Background(), generator.Options{
		Dir:       twoDir,
		Output:    filepath.Join("..", "other", generator.DefaultOutput),
		TypeNames: []string{"Row"},
	}); err == nil {
		t.Fatal("expected cross-package output path to fail")
	}
	gotOther, err := os.ReadFile(otherGen)
	if err != nil || !bytes.Equal(gotOther, otherBytes) {
		t.Fatalf("cross-package attempt altered other's artifact: err=%v", err)
	}
	if out, buildErr := runGo(t, dir, "build", "./..."); buildErr != nil {
		t.Fatalf("build broke after rejected cross-package output: %v\n%s", buildErr, out)
	}

	// Non-.go, _test.go, and ignored filenames must fail with no file created.
	for _, badOut := range []string{"ignored.txt", "row_test.go", "_hidden.go", ".hidden.go"} {
		if err = generator.Generate(context.Background(), generator.Options{
			Dir:       twoDir,
			Output:    badOut,
			TypeNames: []string{"Row"},
		}); err == nil {
			t.Errorf("expected invalid output filename %q to fail", badOut)
		}
		if _, statErr := os.Stat(filepath.Join(twoDir, badOut)); !os.IsNotExist(statErr) {
			t.Errorf("rejected output filename %q created file", badOut)
		}
	}
}

func checkDuplicateAndCollisionOutputs(t *testing.T, dir, handwritten string) {
	t.Helper()
	twoDir := filepath.Join(dir, "two")
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       twoDir,
		TypeNames: []string{"Row"},
	}); err != nil {
		t.Fatalf("generate two default: %v", err)
	}
	twoGen := filepath.Join(twoDir, generator.DefaultOutput)
	twoBytes, err := os.ReadFile(twoGen)
	if err != nil {
		t.Fatal(err)
	}
	if err = generator.Generate(context.Background(), generator.Options{
		Dir:       twoDir,
		Output:    "also.go",
		TypeNames: []string{"Row"},
	}); err == nil {
		t.Fatal("expected second generated artifact in same package to fail")
	}
	if _, statErr := os.Stat(filepath.Join(twoDir, "also.go")); !os.IsNotExist(statErr) {
		t.Fatalf("conflicting second output file was created: %v", statErr)
	}
	gotTwo, err := os.ReadFile(twoGen)
	if err != nil || !bytes.Equal(gotTwo, twoBytes) {
		t.Fatalf("conflicting second output altered original artifact: err=%v", err)
	}

	handDir := filepath.Join(dir, "hand")
	if err = generator.Generate(context.Background(), generator.Options{
		Dir:       handDir,
		TypeNames: []string{"Sample"},
	}); err == nil {
		t.Fatal("expected filename collision error, got nil")
	}
	gotHand, err := os.ReadFile(filepath.Join(handDir, generator.DefaultOutput))
	if err != nil || string(gotHand) != handwritten {
		t.Fatalf("collision overwrote hand-written file: err=%v got=%q", err, gotHand)
	}

	dirCollision := filepath.Join(handDir, "occupied.go")
	if mkErr := os.Mkdir(dirCollision, 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	if err = generator.Generate(context.Background(), generator.Options{
		Dir:       handDir,
		Output:    "occupied.go",
		TypeNames: []string{"Sample"},
	}); err == nil {
		t.Fatal("expected directory collision error, got nil")
	}
	info, statErr := os.Stat(dirCollision)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("directory collision path was altered: info=%v err=%v", info, statErr)
	}
}

type regenFixture struct {
	opts    generator.Options
	outPath string
	past    time.Time
}

type fileSnapshot struct {
	path string
	info os.FileInfo
	data []byte
}

func TestGenerateUnchangedNoOpAndRecovery(t *testing.T) {
	t.Parallel()
	dir := newTempModule(t, map[string]string{
		"model.go": `package genfixture

type Order struct {
	ID   int32
	Name string
}
`,
		"model_test.go": `package genfixture_test

import (
	"testing"

	"example.com/genfixture"

	"github.com/arisu-archive/memorypack-go/v2"
)

func TestOrderRoundTrip(t *testing.T) {
	in := genfixture.Order{ID: 42, Name: "ok"}
	data, err := memorypack.Serialize(&in)
	if err != nil {
		t.Fatal(err)
	}
	var out genfixture.Order
	if err = memorypack.Deserialize(data, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("mismatch: got %+v, want %+v", out, in)
	}
}
`,
	})

	fx := regenFixture{
		opts:    generator.Options{Dir: dir, TypeNames: []string{"Order"}},
		outPath: filepath.Join(dir, generator.DefaultOutput),
		past:    time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC),
	}

	// First creation from scratch.
	if err := generator.Generate(context.Background(), fx.opts); err != nil {
		t.Fatalf("first generate: %v", err)
	}
	firstBytes, err := os.ReadFile(fx.outPath)
	if err != nil {
		t.Fatalf("read first generated file: %v", err)
	}
	if out, runErr := runGo(t, dir, "test", "-count=1", "."); runErr != nil {
		t.Fatalf("initial generated package test failed: %v\n%s", runErr, out)
	}

	checkUnchangedNoOp(t, fx, firstBytes)
	checkDamagedOwnedRecovery(t, fx, firstBytes)
	checkStaleOwnedRecovery(t, fx, firstBytes)
	checkForeignFileRefusal(t, fx)
}

func pinMtimeAndSnapshot(t *testing.T, path string, ts time.Time) fileSnapshot {
	t.Helper()
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	if !info.ModTime().Equal(ts) {
		t.Fatalf("expected pinned mtime %v for %s, got %v", ts, path, info.ModTime())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return fileSnapshot{path: path, info: info, data: data}
}

func checkUnchangedNoOp(t *testing.T, fx regenFixture, wantBytes []byte) {
	t.Helper()
	snap := pinMtimeAndSnapshot(t, fx.outPath, fx.past)
	if !bytes.Equal(snap.data, wantBytes) {
		t.Fatal("initial generated content mismatch before second run")
	}

	if err := generator.Generate(context.Background(), fx.opts); err != nil {
		t.Fatalf("second unchanged generate: %v", err)
	}
	assertFileUntouched(t, snap, "unchanged second generate")

	// Validation error with an existing valid owned output still fails and leaves it untouched.
	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       fx.opts.Dir,
		TypeNames: []string{"Order", "Missing"},
	}); err == nil {
		t.Fatal("expected validation error for missing type, got nil")
	}
	assertFileUntouched(t, snap, "validation error")
}

func assertFileUntouched(t *testing.T, snap fileSnapshot, contextLabel string) {
	t.Helper()
	after, err := os.Lstat(snap.path)
	if err != nil {
		t.Fatalf("lstat after %s: %v", contextLabel, err)
	}
	gotBytes, err := os.ReadFile(snap.path)
	if err != nil {
		t.Fatalf("read after %s: %v", contextLabel, err)
	}
	if !bytes.Equal(gotBytes, snap.data) {
		t.Fatalf("%s changed file content", contextLabel)
	}
	if !os.SameFile(snap.info, after) {
		t.Fatalf("%s replaced file identity", contextLabel)
	}
	if !after.ModTime().Equal(snap.info.ModTime()) {
		t.Fatalf("%s changed mtime: got %v, want %v", contextLabel, after.ModTime(), snap.info.ModTime())
	}
}

func checkDamagedOwnedRecovery(t *testing.T, fx regenFixture, wantBytes []byte) {
	t.Helper()
	corrupted := "// Code generated by memorypackgen; DO NOT EDIT.\n\npackage genfixture\nfunc broken( {\n"
	if err := os.WriteFile(fx.outPath, []byte(corrupted), 0o644); err != nil {
		t.Fatalf("write damaged file: %v", err)
	}
	damaged := pinMtimeAndSnapshot(t, fx.outPath, fx.past)

	if err := generator.Generate(context.Background(), fx.opts); err != nil {
		t.Fatalf("recover damaged owned file: %v", err)
	}
	recoveredBytes := assertFileAtomicallyReplaced(t, damaged, "damaged file recovery")
	if !bytes.Equal(recoveredBytes, wantBytes) {
		t.Fatal("recovered file content does not match original generated output")
	}
	if out, runErr := runGo(t, fx.opts.Dir, "test", "-count=1", "."); runErr != nil {
		t.Fatalf("recovered package test failed: %v\n%s", runErr, out)
	}
}

func checkStaleOwnedRecovery(t *testing.T, fx regenFixture, oldBytes []byte) {
	t.Helper()
	stale := pinMtimeAndSnapshot(t, fx.outPath, fx.past)
	writeFiles(t, fx.opts.Dir, map[string]string{
		"model.go": `package genfixture

type Order struct {
	ID    int32
	Name  string
	Extra int64
}
`,
	})
	if err := generator.Generate(context.Background(), fx.opts); err != nil {
		t.Fatalf("regenerate stale owned file: %v", err)
	}
	updatedBytes := assertFileAtomicallyReplaced(t, stale, "stale regeneration")
	if bytes.Equal(updatedBytes, oldBytes) {
		t.Fatal("stale regeneration did not update content")
	}
	if out, runErr := runGo(t, fx.opts.Dir, "test", "-count=1", "."); runErr != nil {
		t.Fatalf("updated package test failed: %v\n%s", runErr, out)
	}
}

func assertFileAtomicallyReplaced(t *testing.T, snap fileSnapshot, contextLabel string) []byte {
	t.Helper()
	after, err := os.Lstat(snap.path)
	if err != nil {
		t.Fatalf("lstat after %s: %v", contextLabel, err)
	}
	data, err := os.ReadFile(snap.path)
	if err != nil {
		t.Fatalf("read after %s: %v", contextLabel, err)
	}
	if os.SameFile(snap.info, after) {
		t.Fatalf("%s did not atomically replace file identity", contextLabel)
	}
	if after.ModTime().Equal(snap.info.ModTime()) {
		t.Fatalf("%s kept stale mtime %v", contextLabel, after.ModTime())
	}
	return data
}

func checkForeignFileRefusal(t *testing.T, fx regenFixture) {
	t.Helper()
	foreignPath := filepath.Join(fx.opts.Dir, "foreign.go")
	foreignContent := []byte("package genfixture\n\nvar Foreign = 1\n")
	if err := os.WriteFile(foreignPath, foreignContent, 0o644); err != nil {
		t.Fatalf("write foreign file: %v", err)
	}
	foreign := pinMtimeAndSnapshot(t, foreignPath, fx.past)

	if err := generator.Generate(context.Background(), generator.Options{
		Dir:       fx.opts.Dir,
		Output:    "foreign.go",
		TypeNames: []string{"Order"},
	}); err == nil || !strings.Contains(err.Error(), "not generated by memorypackgen") {
		t.Fatalf("expected foreign-file refusal error, got %v", err)
	}
	assertFileUntouched(t, foreign, "foreign-file refusal")
}

func TestGenerateRespectsContextCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := generator.Generate(ctx, generator.Options{
		Dir:       t.TempDir(),
		TypeNames: []string{"Sample"},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

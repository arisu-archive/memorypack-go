package memorypack_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

const subprocessTestEnv = "MEMORYPACK_SUBPROCESS_TEST"

var (
	validationTestRan atomic.Bool
	preWarmedTestRan  atomic.Bool

	dispatchSetupOnce   sync.Once
	errDispatchSetup    error
	dispatchRecCounts   codecCounters
	dispatchKeyCounts   codecCounters
	dispatchEmptyCounts codecCounters
	errDispatchWrite    = errors.New("generated write failed")
	errDispatchRead     = errors.New("generated read failed")

	depthBoundarySetupOnce sync.Once
	errDepthBoundarySetup  error
)

func runIsolatedIfRepeated(t *testing.T, ran *atomic.Bool) bool {
	t.Helper()
	if os.Getenv(subprocessTestEnv) == "1" || ran.CompareAndSwap(false, true) {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	cmd := exec.Command(exe, "-test.run=^"+t.Name()+"$", "-test.count=1")
	cmd.Env = append(os.Environ(), subprocessTestEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated repeat run of %s failed: %v\n%s", t.Name(), err, out)
	}
	return true
}

type genUnmanaged struct {
	X int32
}

func (genUnmanaged) MemoryPackUnmanaged() {}

type genEmbeddedUnmanaged struct {
	genUnmanaged
	Y int32
}

type genVersionTolerant struct {
	X int32 `memorypack:"0"`
}

func (genVersionTolerant) MemoryPackVersionTolerant() {}

type genEmbeddedVT struct {
	genVersionTolerant
	Y int32 `memorypack:"1"`
}

type genCustomBoth struct {
	X int32
}

func (genCustomBoth) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(0)
	return nil
}

func (*genCustomBoth) UnmarshalMemoryPack(r *memorypack.Reader) error {
	_, err := r.ReadInt32()
	return err
}

type genCustomMarshalVal struct {
	X int32
}

func (genCustomMarshalVal) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(0)
	return nil
}

type genCustomMarshalPtr struct {
	X int32
}

func (*genCustomMarshalPtr) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(0)
	return nil
}

type genCustomUnmarshalPtr struct {
	X int32
}

func (*genCustomUnmarshalPtr) UnmarshalMemoryPack(r *memorypack.Reader) error {
	_, err := r.ReadInt32()
	return err
}

type genPromotedMarshal struct {
	genCustomMarshalVal
	Y int32
}

type genPromotedUnmarshalPtr struct {
	*genCustomUnmarshalPtr
	Y int32
}

type GenCustomMarshalVal struct {
	X int32
}

func (GenCustomMarshalVal) MarshalMemoryPack(w *memorypack.Writer) error {
	w.WriteInt32(0)
	return nil
}

type genPromotedExportedMarshal struct {
	GenCustomMarshalVal
	Y int32
}

type genPromotedExportedBoth struct {
	CustomFormat
	Y int32
}

type genInvalidTag struct {
	X int32 `memorypack:"bad"`
}

type genDuplicateOrder struct {
	A int32 `memorypack:"0"`
	B int32 `memorypack:"0"`
}

type genEmbeddedBase struct {
	ID int32
}

type genValidationTarget struct {
	genEmbeddedBase
	Name string
}

func writeGenValidationTarget(w *memorypack.Writer, v *genValidationTarget) error {
	w.WriteInt32(v.ID)
	return w.WriteValue(&v.Name)
}

func readGenValidationTarget(r *memorypack.Reader, v *genValidationTarget, count int) error {
	if count > 0 {
		id, err := r.ReadInt32()
		if err != nil {
			return err
		}
		v.ID = id
	}
	if count > 1 {
		name, err := r.ReadString()
		if err != nil {
			return err
		}
		v.Name = name
	}
	return nil
}

func noopWrite[T any](*memorypack.Writer, *T) error { return nil }

func noopRead[T any](*memorypack.Reader, *T, int) error { return nil }

func TestRegisterGeneratedValidation(t *testing.T) {
	if runIsolatedIfRepeated(t, &validationTestRan) {
		return
	}
	if err := memorypack.RegisterGenerated[int32](nil, noopWrite[int32], noopRead[int32]); err == nil {
		t.Error("accepted scalar target")
	}
	if err := memorypack.RegisterGenerated[*genValidationTarget](nil, noopWrite[*genValidationTarget], noopRead[*genValidationTarget]); err == nil {
		t.Error("accepted pointer target")
	}
	if err := memorypack.RegisterGenerated[any](nil, noopWrite[any], noopRead[any]); err == nil {
		t.Error("accepted interface target")
	}
	if err := memorypack.RegisterGenerated[[]int32](nil, noopWrite[[]int32], noopRead[[]int32]); err == nil {
		t.Error("accepted slice target")
	}
	if err := memorypack.RegisterGenerated[map[string]int32](nil, noopWrite[map[string]int32], noopRead[map[string]int32]); err == nil {
		t.Error("accepted map target")
	}

	validPaths := []string{"genEmbeddedBase.ID", "Name"}
	if err := memorypack.RegisterGenerated[genValidationTarget](validPaths, nil, readGenValidationTarget); err == nil {
		t.Error("accepted nil write callback")
	}
	if err := memorypack.RegisterGenerated[genValidationTarget](validPaths, writeGenValidationTarget, nil); err == nil {
		t.Error("accepted nil read callback")
	}

	checkSpecialRejected(t)
	checkSchemaAndPathsRejected(t)
	checkDuplicateRejectedAndUnpoisoned(t, validPaths)
}

func checkSpecialRejected(t *testing.T) {
	t.Helper()
	if err := memorypack.RegisterGenerated[genUnmanaged]([]string{"X"}, noopWrite[genUnmanaged], noopRead[genUnmanaged]); err == nil {
		t.Error("accepted Unmanaged struct")
	}
	if err := memorypack.RegisterGenerated[genEmbeddedUnmanaged]([]string{"genUnmanaged.X", "Y"}, noopWrite[genEmbeddedUnmanaged], noopRead[genEmbeddedUnmanaged]); err == nil {
		t.Error("accepted struct with promoted Unmanaged")
	}
	if err := memorypack.RegisterGenerated[genVersionTolerant]([]string{"X"}, noopWrite[genVersionTolerant], noopRead[genVersionTolerant]); err == nil {
		t.Error("accepted VersionTolerant struct")
	}
	if err := memorypack.RegisterGenerated[genEmbeddedVT]([]string{"genVersionTolerant.X", "Y"}, noopWrite[genEmbeddedVT], noopRead[genEmbeddedVT]); err == nil {
		t.Error("accepted struct with promoted VersionTolerant")
	}
	if err := memorypack.RegisterGenerated[genCustomBoth](nil, noopWrite[genCustomBoth], noopRead[genCustomBoth]); err == nil {
		t.Error("accepted Formatter struct with nil paths")
	}
	if err := memorypack.RegisterGenerated[genCustomBoth]([]string{"X"}, noopWrite[genCustomBoth], noopRead[genCustomBoth]); err == nil {
		t.Error("accepted Formatter struct with declared paths")
	}
	if err := memorypack.RegisterGenerated[genCustomMarshalVal]([]string{"X"}, noopWrite[genCustomMarshalVal], noopRead[genCustomMarshalVal]); err == nil {
		t.Error("accepted one-way value Marshaler struct")
	}
	if err := memorypack.RegisterGenerated[genCustomMarshalPtr]([]string{"X"}, noopWrite[genCustomMarshalPtr], noopRead[genCustomMarshalPtr]); err == nil {
		t.Error("accepted one-way pointer Marshaler struct")
	}
	if err := memorypack.RegisterGenerated[genCustomUnmarshalPtr]([]string{"X"}, noopWrite[genCustomUnmarshalPtr], noopRead[genCustomUnmarshalPtr]); err == nil {
		t.Error("accepted one-way pointer Unmarshaler struct")
	}
	if err := memorypack.RegisterGenerated[genPromotedMarshal]([]string{"Y"}, noopWrite[genPromotedMarshal], noopRead[genPromotedMarshal]); err == nil {
		t.Error("accepted struct with promoted unexported Marshaler")
	}
	if err := memorypack.RegisterGenerated[genPromotedUnmarshalPtr]([]string{"Y"}, noopWrite[genPromotedUnmarshalPtr], noopRead[genPromotedUnmarshalPtr]); err == nil {
		t.Error("accepted struct with promoted unexported pointer Unmarshaler")
	}
	if err := memorypack.RegisterGenerated[genPromotedExportedMarshal]([]string{"GenCustomMarshalVal", "Y"}, noopWrite[genPromotedExportedMarshal], noopRead[genPromotedExportedMarshal]); err == nil {
		t.Error("accepted struct with promoted exported Marshaler")
	}
	if err := memorypack.RegisterGenerated[genPromotedExportedBoth](nil, noopWrite[genPromotedExportedBoth], noopRead[genPromotedExportedBoth]); err == nil {
		t.Error("accepted struct with promoted exported Formatter and nil paths")
	}
	if err := memorypack.RegisterGenerated[genPromotedExportedBoth]([]string{"CustomFormat", "Y"}, noopWrite[genPromotedExportedBoth], noopRead[genPromotedExportedBoth]); err == nil {
		t.Error("accepted struct with promoted exported Formatter and field paths")
	}
}

func checkSchemaAndPathsRejected(t *testing.T) {
	t.Helper()
	if err := memorypack.RegisterGenerated[genInvalidTag](nil, noopWrite[genInvalidTag], noopRead[genInvalidTag]); err == nil {
		t.Error("accepted invalid tag struct with nil paths")
	}
	if err := memorypack.RegisterGenerated[genInvalidTag]([]string{"X"}, noopWrite[genInvalidTag], noopRead[genInvalidTag]); err == nil {
		t.Error("accepted invalid tag struct")
	}
	if err := memorypack.RegisterGenerated[genDuplicateOrder]([]string{"A", "B"}, noopWrite[genDuplicateOrder], noopRead[genDuplicateOrder]); err == nil {
		t.Error("accepted duplicate order struct")
	}

	badPaths := [][]string{
		nil,
		{"genEmbeddedBase.ID"},
		{"genEmbeddedBase.ID", "Name", "Extra"},
		{"Name", "genEmbeddedBase.ID"},
		{"ID", "Name"},
		{"genEmbeddedBase", "Name"},
	}
	for _, paths := range badPaths {
		if err := memorypack.RegisterGenerated[genValidationTarget](paths, writeGenValidationTarget, readGenValidationTarget); err == nil {
			t.Errorf("accepted mismatched paths %v", paths)
		}
	}
}

func checkDuplicateRejectedAndUnpoisoned(t *testing.T, validPaths []string) {
	t.Helper()
	// Failed attempts above must not poison reflection or block valid registration.
	sample := genValidationTarget{genEmbeddedBase: genEmbeddedBase{ID: 7}, Name: "ok"}
	beforeBytes, err := memorypack.Serialize(&sample)
	if err != nil {
		t.Fatalf("reflection serialize after failed registrations: %v", err)
	}

	var firstWrites, firstReads, secondWrites, secondReads atomic.Int64
	err = memorypack.RegisterGenerated[genValidationTarget](
		validPaths,
		func(w *memorypack.Writer, v *genValidationTarget) error {
			firstWrites.Add(1)
			return writeGenValidationTarget(w, v)
		},
		func(r *memorypack.Reader, v *genValidationTarget, count int) error {
			firstReads.Add(1)
			return readGenValidationTarget(r, v, count)
		},
	)
	if err != nil {
		t.Fatalf("valid registration after failures: %v", err)
	}

	// Duplicate registration must fail and leave the first codec active.
	err = memorypack.RegisterGenerated[genValidationTarget](
		validPaths,
		func(w *memorypack.Writer, v *genValidationTarget) error {
			secondWrites.Add(1)
			return writeGenValidationTarget(w, v)
		},
		func(r *memorypack.Reader, v *genValidationTarget, count int) error {
			secondReads.Add(1)
			return readGenValidationTarget(r, v, count)
		},
	)
	if err == nil {
		t.Fatal("accepted duplicate registration")
	}

	afterBytes, err := memorypack.Serialize(&sample)
	if err != nil || !bytes.Equal(afterBytes, beforeBytes) {
		t.Fatalf("generated serialize mismatch: got %X, want %X, err %v", afterBytes, beforeBytes, err)
	}
	var decoded genValidationTarget
	if err = memorypack.Deserialize(afterBytes, &decoded); err != nil || decoded != sample {
		t.Fatalf("generated deserialize mismatch: got %+v, want %+v, err %v", decoded, sample, err)
	}
	if firstWrites.Load() != 1 || firstReads.Load() != 1 || secondWrites.Load() != 0 || secondReads.Load() != 0 {
		t.Fatalf("unexpected codec counts: first=(%d,%d) second=(%d,%d)",
			firstWrites.Load(), firstReads.Load(), secondWrites.Load(), secondReads.Load())
	}
}

type genRecord struct {
	ID   int32
	Name string
	Note *string
	Tags []int32
}

type reflRecord struct {
	ID   int32
	Name string
	Note *string
	Tags []int32
}

type genKey struct {
	Group int16
	Code  int32
}

type reflKey struct {
	Group int16
	Code  int32
}

type genUnion interface{ isGenUnion() }

func (*genRecord) isGenUnion() {}
func (genKey) isGenUnion()     {}

type genEmpty struct{}

type genDepthNode struct {
	Next *genDepthNode
}

type genErrorStruct struct {
	Value int32
}

func writeGenRecord(w *memorypack.Writer, v *genRecord) error {
	w.WriteInt32(v.ID)
	if err := w.WriteValue(&v.Name); err != nil {
		return err
	}
	if err := w.WriteValue(&v.Note); err != nil {
		return err
	}
	return w.WriteValue(&v.Tags)
}

func readGenRecord(r *memorypack.Reader, v *genRecord, count int) error {
	if count > 0 {
		id, err := r.ReadInt32()
		if err != nil {
			return err
		}
		v.ID = id
	}
	if count > 1 {
		name, err := r.ReadString()
		if err != nil {
			return err
		}
		v.Name = name
	}
	if count > 2 {
		if err := r.ReadValue(&v.Note); err != nil {
			return err
		}
	}
	if count > 3 {
		return r.ReadValue(&v.Tags)
	}
	return nil
}

type codecCounters struct {
	writes atomic.Int64
	reads  atomic.Int64
}

func registerGenRecord(counters *codecCounters) error {
	return memorypack.RegisterGenerated[genRecord](
		[]string{"ID", "Name", "Note", "Tags"},
		func(w *memorypack.Writer, v *genRecord) error {
			counters.writes.Add(1)
			return writeGenRecord(w, v)
		},
		func(r *memorypack.Reader, v *genRecord, count int) error {
			counters.reads.Add(1)
			return readGenRecord(r, v, count)
		},
	)
}

func registerGenKey(counters *codecCounters) error {
	return memorypack.RegisterGenerated[genKey](
		[]string{"Group", "Code"},
		func(w *memorypack.Writer, v *genKey) error {
			counters.writes.Add(1)
			w.WriteInt16(v.Group)
			w.WriteInt32(v.Code)
			return nil
		},
		func(r *memorypack.Reader, v *genKey, count int) error {
			counters.reads.Add(1)
			if count > 0 {
				g, err := r.ReadInt16()
				if err != nil {
					return err
				}
				v.Group = g
			}
			if count > 1 {
				c, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.Code = c
			}
			return nil
		},
	)
}

func ensureDispatchFixtures() error {
	dispatchSetupOnce.Do(func() {
		if err := registerGenRecord(&dispatchRecCounts); err != nil {
			errDispatchSetup = fmt.Errorf("register genRecord: %w", err)
			return
		}
		if err := registerGenKey(&dispatchKeyCounts); err != nil {
			errDispatchSetup = fmt.Errorf("register genKey: %w", err)
			return
		}
		if err := memorypack.RegisterUnion[genUnion](
			memorypack.UnionMember{Tag: 0, Value: (*genRecord)(nil)},
			memorypack.UnionMember{Tag: 65535, Value: genKey{}},
		); err != nil {
			errDispatchSetup = fmt.Errorf("register genUnion: %w", err)
			return
		}
		if err := memorypack.RegisterGenerated[genEmpty](
			nil,
			func(*memorypack.Writer, *genEmpty) error {
				dispatchEmptyCounts.writes.Add(1)
				return nil
			},
			func(*memorypack.Reader, *genEmpty, int) error {
				dispatchEmptyCounts.reads.Add(1)
				return nil
			},
		); err != nil {
			errDispatchSetup = fmt.Errorf("register genEmpty: %w", err)
			return
		}
		if err := memorypack.RegisterGenerated[genDepthNode](
			[]string{"Next"},
			func(w *memorypack.Writer, v *genDepthNode) error { return w.WriteValue(&v.Next) },
			func(r *memorypack.Reader, v *genDepthNode, count int) error {
				if count > 0 {
					return r.ReadValue(&v.Next)
				}
				return nil
			},
		); err != nil {
			errDispatchSetup = fmt.Errorf("register genDepthNode: %w", err)
			return
		}
		if err := memorypack.RegisterGenerated[genErrorStruct](
			[]string{"Value"},
			func(*memorypack.Writer, *genErrorStruct) error { return errDispatchWrite },
			func(*memorypack.Reader, *genErrorStruct, int) error { return errDispatchRead },
		); err != nil {
			errDispatchSetup = fmt.Errorf("register genErrorStruct: %w", err)
		}
	})
	return errDispatchSetup
}

func TestGeneratedDispatchContracts(t *testing.T) {
	if err := ensureDispatchFixtures(); err != nil {
		t.Fatal(err)
	}

	checkGeneratedParityAndOptions(t, &dispatchRecCounts)
	checkGeneratedNullAndOverwrite(t, &dispatchRecCounts)
	checkGeneratedBoundsAndHeaders(t, &dispatchRecCounts)
	checkGeneratedCollections(t, &dispatchRecCounts, &dispatchKeyCounts)
	checkGeneratedUnion(t)
	checkGeneratedZeroFieldDepthAndErrors(t, &dispatchEmptyCounts)
}

func checkGeneratedParityAndOptions(t *testing.T, recCounts *codecCounters) {
	t.Helper()
	writesBefore, readsBefore := recCounts.writes.Load(), recCounts.reads.Load()
	note := "hi-世界"
	genVal := genRecord{ID: 42, Name: "order-1", Note: &note, Tags: []int32{1, 2, 3}}
	reflVal := reflRecord{ID: 42, Name: "order-1", Note: &note, Tags: []int32{1, 2, 3}}

	wantUTF8, err := memorypack.Serialize(&reflVal)
	if err != nil {
		t.Fatalf("reflection UTF-8 serialize: %v", err)
	}
	gotUTF8, err := memorypack.Serialize(&genVal)
	if err != nil || !bytes.Equal(gotUTF8, wantUTF8) {
		t.Fatalf("generated UTF-8 serialize: got %X, want %X, err %v", gotUTF8, wantUTF8, err)
	}
	// Non-addressable value passed directly to Serialize.
	gotByVal, err := memorypack.Serialize(genVal)
	if err != nil || !bytes.Equal(gotByVal, wantUTF8) {
		t.Fatalf("generated value serialize: got %X, want %X, err %v", gotByVal, wantUTF8, err)
	}

	var decoded genRecord
	if err = memorypack.Deserialize(gotUTF8, &decoded); err != nil || !reflect.DeepEqual(decoded, genVal) {
		t.Fatalf("generated deserialize: got %+v, want %+v, err %v", decoded, genVal, err)
	}

	// UTF-16 encoding option must flow through generated codec identically to reflection.
	utf16Opts := memorypack.Options{StringEncoding: memorypack.UTF16}
	wantUTF16, err := memorypack.SerializeWithOptions(&reflVal, utf16Opts)
	if err != nil {
		t.Fatalf("reflection UTF-16 serialize: %v", err)
	}
	gotUTF16, err := memorypack.SerializeWithOptions(&genVal, utf16Opts)
	if err != nil || !bytes.Equal(gotUTF16, wantUTF16) {
		t.Fatalf("generated UTF-16 serialize: got %X, want %X, err %v", gotUTF16, wantUTF16, err)
	}
	var decodedUTF16 genRecord
	if err = memorypack.Deserialize(gotUTF16, &decodedUTF16); err != nil || !reflect.DeepEqual(decodedUTF16, genVal) {
		t.Fatalf("generated UTF-16 deserialize: got %+v, want %+v, err %v", decodedUTF16, genVal, err)
	}

	// Consecutive Writer.WriteValue / Reader.ReadValue consumes exact bytes.
	w := memorypack.NewWriter(32)
	if err = w.WriteValue(&genVal); err != nil {
		t.Fatalf("WriteValue 1: %v", err)
	}
	if err = w.WriteValue(genKey{Group: 9, Code: 100}); err != nil {
		t.Fatalf("WriteValue 2: %v", err)
	}
	r := memorypack.NewReader(w.GetBytes())
	var outRec genRecord
	var outKey genKey
	if err = r.ReadValue(&outRec); err != nil {
		t.Fatalf("ReadValue 1: %v", err)
	}
	if err = r.ReadValue(&outKey); err != nil {
		t.Fatalf("ReadValue 2: %v", err)
	}
	if r.Remaining() != 0 || !reflect.DeepEqual(outRec, genVal) || outKey != (genKey{Group: 9, Code: 100}) {
		t.Fatalf("consecutive ReadValue: rem=%d rec=%+v key=%+v", r.Remaining(), outRec, outKey)
	}
	if recCounts.writes.Load()-writesBefore != 4 || recCounts.reads.Load()-readsBefore != 3 {
		t.Fatalf("expected generated codec invocations, got writes=%d reads=%d",
			recCounts.writes.Load()-writesBefore, recCounts.reads.Load()-readsBefore)
	}
}

func checkGeneratedNullAndOverwrite(t *testing.T, recCounts *codecCounters) {
	t.Helper()
	// Nil pointer encodes as NullObject and clears an existing pointer on decode.
	var nilPtr *genRecord
	nilBytes, err := memorypack.Serialize(&nilPtr)
	if err != nil || !bytes.Equal(nilBytes, []byte{memorypack.NullObject}) {
		t.Fatalf("nil pointer bytes: got %X, err %v", nilBytes, err)
	}
	existingPtr := &genRecord{ID: 99, Name: "keep?"}
	readsBefore := recCounts.reads.Load()
	if err = memorypack.Deserialize(nilBytes, &existingPtr); err != nil || existingPtr != nil {
		t.Fatalf("null pointer decode: got %+v, err %v", existingPtr, err)
	}
	if recCounts.reads.Load() != readsBefore {
		t.Fatal("null pointer decode invoked generated reader")
	}

	// Null object header zeros an existing struct value without calling generated reader.
	existingVal := genRecord{ID: 99, Name: "old", Tags: []int32{1}}
	if err = memorypack.Deserialize([]byte{memorypack.NullObject}, &existingVal); err != nil {
		t.Fatalf("null object decode: %v", err)
	}
	if existingVal.ID != 0 || existingVal.Name != "" || existingVal.Tags != nil {
		t.Fatalf("null object did not zero struct: %+v", existingVal)
	}
	if recCounts.reads.Load() != readsBefore {
		t.Fatal("null object decode invoked generated reader")
	}

	// Missing fields retain existing values (count == 0 and count == 1).
	note := "stay"
	partial := genRecord{ID: 1, Name: "stay-name", Note: &note, Tags: []int32{5, 6}}
	if err = memorypack.Deserialize([]byte{0x00}, &partial); err != nil {
		t.Fatalf("zero-field overwrite: %v", err)
	}
	if partial.ID != 1 || partial.Name != "stay-name" || partial.Note != &note || !reflect.DeepEqual(partial.Tags, []int32{5, 6}) {
		t.Fatalf("count=0 modified existing fields: %+v", partial)
	}
	if err = memorypack.Deserialize([]byte{0x01, 0x0b, 0x00, 0x00, 0x00}, &partial); err != nil {
		t.Fatalf("one-field overwrite: %v", err)
	}
	if partial.ID != 11 || partial.Name != "stay-name" || partial.Note != &note || !reflect.DeepEqual(partial.Tags, []int32{5, 6}) {
		t.Fatalf("count=1 did not preserve remaining fields: %+v", partial)
	}
}

func checkGeneratedBoundsAndHeaders(t *testing.T, recCounts *codecCounters) {
	t.Helper()
	// Excess field count and reserved headers must fail before invoking generated reader.
	readsBefore := recCounts.reads.Load()
	for _, bad := range [][]byte{{}, {5}, {250}, {254}} {
		var out genRecord
		if err := memorypack.Deserialize(bad, &out); err == nil {
			t.Errorf("accepted invalid header %X", bad)
		}
	}
	if recCounts.reads.Load() != readsBefore {
		t.Fatal("invalid object header invoked generated reader")
	}

	// Truncated payload and CollectionLimit must fail.
	var truncated genRecord
	if err := memorypack.Deserialize([]byte{0x01, 0x01, 0x02}, &truncated); err == nil {
		t.Error("accepted truncated generated struct payload")
	}
	overLimit, err := memorypack.Serialize(&genRecord{ID: 1, Tags: []int32{1, 2, 3}})
	if err != nil {
		t.Fatalf("serialize overLimit: %v", err)
	}
	limited := memorypack.NewReader(overLimit)
	limited.CollectionLimit = 2
	var outLimited genRecord
	if err = limited.ReadValue(&outLimited); err == nil {
		t.Error("generated reader bypassed CollectionLimit")
	}
}

func checkGeneratedCollections(t *testing.T, recCounts, keyCounts *codecCounters) {
	t.Helper()
	// Non-addressable values inside maps, arrays by value, and slices.
	recMap := map[string]genRecord{
		"a": {ID: 10, Name: "alpha"},
	}
	reflMap := map[string]reflRecord{
		"a": {ID: 10, Name: "alpha"},
	}
	wantMap, err := memorypack.Serialize(reflMap)
	if err != nil {
		t.Fatalf("reflection map serialize: %v", err)
	}
	wBefore := recCounts.writes.Load()
	gotMap, err := memorypack.Serialize(recMap)
	if err != nil || !bytes.Equal(gotMap, wantMap) {
		t.Fatalf("generated map value serialize: got %X, want %X, err %v", gotMap, wantMap, err)
	}
	if recCounts.writes.Load() != wBefore+1 {
		t.Fatalf("map value did not use generated writer: before=%d after=%d", wBefore, recCounts.writes.Load())
	}
	rBefore := recCounts.reads.Load()
	var decodedMap map[string]genRecord
	if err = memorypack.Deserialize(gotMap, &decodedMap); err != nil || !reflect.DeepEqual(decodedMap, recMap) {
		t.Fatalf("generated map value deserialize: got %+v, err %v", decodedMap, err)
	}
	if recCounts.reads.Load() != rBefore+1 {
		t.Fatalf("map value did not use generated reader: before=%d after=%d", rBefore, recCounts.reads.Load())
	}

	// Non-addressable map keys and non-addressable array values.
	keyMap := map[genKey]int32{{Group: 3, Code: 4}: 77}
	reflKeyMap := map[reflKey]int32{{Group: 3, Code: 4}: 77}
	wantKeyMap, err := memorypack.Serialize(reflKeyMap)
	if err != nil {
		t.Fatalf("reflection map key serialize: %v", err)
	}
	kwBefore, krBefore := keyCounts.writes.Load(), keyCounts.reads.Load()
	gotKeyMap, err := memorypack.Serialize(keyMap)
	if err != nil || !bytes.Equal(gotKeyMap, wantKeyMap) {
		t.Fatalf("generated map key serialize: got %X, want %X, err %v", gotKeyMap, wantKeyMap, err)
	}
	var decodedKeyMap map[genKey]int32
	if err = memorypack.Deserialize(gotKeyMap, &decodedKeyMap); err != nil || !reflect.DeepEqual(decodedKeyMap, keyMap) {
		t.Fatalf("generated map key deserialize: got %+v, err %v", decodedKeyMap, err)
	}
	if keyCounts.writes.Load() != kwBefore+1 || keyCounts.reads.Load() != krBefore+1 {
		t.Fatalf("map key did not use generated codec: writes=%d reads=%d", keyCounts.writes.Load()-kwBefore, keyCounts.reads.Load()-krBefore)
	}

	arr := [2]genKey{{Group: 1, Code: 2}, {Group: 3, Code: 4}}
	arrBytes, err := memorypack.Serialize(arr)
	if err != nil {
		t.Fatalf("array by value serialize: %v", err)
	}
	var decodedArr [2]genKey
	if err = memorypack.Deserialize(arrBytes, &decodedArr); err != nil || decodedArr != arr {
		t.Fatalf("array deserialize: got %+v, want %+v, err %v", decodedArr, arr, err)
	}
}

func checkGeneratedUnion(t *testing.T) {
	t.Helper()
	// Union with pointer member (small tag 0) and non-addressable value member (wide tag 65535).
	var uPtr genUnion = &genRecord{ID: 55, Name: "u"}
	uPtrBytes, err := memorypack.Serialize(&uPtr)
	if err != nil || len(uPtrBytes) < 2 || uPtrBytes[0] != 0 || uPtrBytes[1] != 4 {
		t.Fatalf("pointer union serialize: got %X, err %v", uPtrBytes, err)
	}
	var decodedUPtr genUnion
	if err = memorypack.Deserialize(uPtrBytes, &decodedUPtr); err != nil {
		t.Fatalf("pointer union deserialize: %v", err)
	}
	if got, ok := decodedUPtr.(*genRecord); !ok || got.ID != 55 || got.Name != "u" {
		t.Fatalf("pointer union value: %#v", decodedUPtr)
	}

	var uVal genUnion = genKey{Group: 8, Code: 9}
	uValBytes, err := memorypack.Serialize(&uVal)
	if err != nil || len(uValBytes) < 4 || !bytes.Equal(uValBytes[:4], []byte{250, 255, 255, 2}) {
		t.Fatalf("wide value union serialize: got %X, err %v", uValBytes, err)
	}
	var decodedUVal genUnion
	if err = memorypack.Deserialize(uValBytes, &decodedUVal); err != nil {
		t.Fatalf("wide value union deserialize: %v", err)
	}
	if got, ok := decodedUVal.(genKey); !ok || got != (genKey{Group: 8, Code: 9}) {
		t.Fatalf("wide value union value: %#v", decodedUVal)
	}
}

func checkGeneratedZeroFieldDepthAndErrors(t *testing.T, emptyCounts *codecCounters) {
	t.Helper()
	emptyWritesBefore, emptyReadsBefore := emptyCounts.writes.Load(), emptyCounts.reads.Load()
	data, err := memorypack.Serialize(&genEmpty{})
	if err != nil || !bytes.Equal(data, []byte{0}) {
		t.Fatalf("empty generated serialize: got %X, err %v", data, err)
	}
	var emptyOut genEmpty
	if err = memorypack.Deserialize([]byte{0}, &emptyOut); err != nil {
		t.Fatalf("empty generated deserialize: %v", err)
	}
	if err = memorypack.Deserialize([]byte{memorypack.NullObject}, &emptyOut); err != nil {
		t.Fatalf("empty null deserialize: %v", err)
	}
	if err = memorypack.Deserialize([]byte{1}, &emptyOut); err == nil {
		t.Error("empty generated accepted field count 1")
	}
	if emptyCounts.writes.Load()-emptyWritesBefore != 1 || emptyCounts.reads.Load()-emptyReadsBefore != 1 {
		t.Fatalf("empty codec counts: writes=%d reads=%d",
			emptyCounts.writes.Load()-emptyWritesBefore, emptyCounts.reads.Load()-emptyReadsBefore)
	}

	// Recursive generated struct enforces MaxDepth and recovers writer/reader depth.
	cyclic := &genDepthNode{}
	cyclic.Next = cyclic
	w := memorypack.NewWriter(64)
	if err = w.WriteValue(cyclic); err == nil {
		t.Fatal("recursive generated writer bypassed MaxDepth")
	}
	if err = w.WriteValue(int32(7)); err != nil {
		t.Fatalf("writer did not recover depth after error: %v", err)
	}
	deepWire := bytes.Repeat([]byte{0x01}, memorypack.MaxDepth+2)
	deepWire = append(deepWire, memorypack.NullObject)
	r := memorypack.NewReader(deepWire)
	var deepOut genDepthNode
	if err = r.ReadValue(&deepOut); err == nil {
		t.Fatal("recursive generated reader bypassed MaxDepth")
	}

	// Error propagation preserves sentinel via errors.Is.
	if _, err = memorypack.Serialize(&genErrorStruct{Value: 1}); !errors.Is(err, errDispatchWrite) {
		t.Fatalf("lost generated write error: %v", err)
	}
	var errOut genErrorStruct
	if err = memorypack.Deserialize([]byte{0x01, 0x00, 0x00, 0x00, 0x00}, &errOut); !errors.Is(err, errDispatchRead) {
		t.Fatalf("lost generated read error: %v", err)
	}
}

type reflDepthLeaf struct{ ID int32 }

type reflDepthNode struct {
	Next *reflDepthNode
	Last reflDepthLeaf
}

type genDepthLeaf struct{ ID int32 }

type genDepthLeafNode struct {
	Next *genDepthLeafNode
	Last genDepthLeaf
}

type genDepthBothNode struct {
	Next *genDepthBothNode
	Last genDepthLeaf
}

type reflDepthEmptyLeaf struct{}

type reflDepthEmptyNode struct {
	Next *reflDepthEmptyNode
	Last reflDepthEmptyLeaf
}

type genDepthEmptyLeaf struct{}

type genDepthEmptyNode struct {
	Next *genDepthEmptyNode
	Last genDepthEmptyLeaf
}

func registerGenDepthLeaf() error {
	return memorypack.RegisterGenerated[genDepthLeaf](
		[]string{"ID"},
		func(w *memorypack.Writer, v *genDepthLeaf) error {
			w.WriteInt32(v.ID)
			return nil
		},
		func(r *memorypack.Reader, v *genDepthLeaf, count int) error {
			if count == 0 {
				return nil
			}
			id, err := r.ReadInt32()
			if err == nil {
				v.ID = id
			}
			return err
		},
	)
}

func registerGenDepthBothNode() error {
	return memorypack.RegisterGenerated[genDepthBothNode](
		[]string{"Next", "Last"},
		func(w *memorypack.Writer, v *genDepthBothNode) error {
			if err := w.WriteValue(&v.Next); err != nil {
				return err
			}
			return w.WriteValue(&v.Last)
		},
		func(r *memorypack.Reader, v *genDepthBothNode, count int) error {
			if count > 0 {
				if err := r.ReadValue(&v.Next); err != nil {
					return err
				}
			}
			if count > 1 {
				return r.ReadValue(&v.Last)
			}
			return nil
		},
	)
}

func ensureDepthBoundaryFixtures() error {
	depthBoundarySetupOnce.Do(func() {
		if err := registerGenDepthLeaf(); err != nil {
			errDepthBoundarySetup = fmt.Errorf("register genDepthLeaf: %w", err)
			return
		}
		if err := registerGenDepthBothNode(); err != nil {
			errDepthBoundarySetup = fmt.Errorf("register genDepthBothNode: %w", err)
			return
		}
		if err := memorypack.RegisterGenerated[genDepthEmptyLeaf](
			nil,
			noopWrite[genDepthEmptyLeaf],
			noopRead[genDepthEmptyLeaf],
		); err != nil {
			errDepthBoundarySetup = fmt.Errorf("register genDepthEmptyLeaf: %w", err)
		}
	})
	return errDepthBoundarySetup
}

func buildDepthChainWire(nodes int) []byte {
	wire := append(bytes.Repeat([]byte{2}, nodes), memorypack.NullObject)
	return append(wire, bytes.Repeat([]byte{1, 7, 0, 0, 0}, nodes)...)
}

func omitInnermostLeafField(wire []byte, nodes int) []byte {
	short := append([]byte(nil), wire[:nodes+1]...)
	short = append(short, 0)
	return append(short, wire[nodes+6:]...)
}

func checkDepthChain[T any](t *testing.T, label string, build func(int) *T) {
	t.Helper()
	half := memorypack.MaxDepth / 2
	for _, n := range []int{half - 1, half, half + 1} {
		in := build(n)
		wire := buildDepthChainWire(n)
		encoded, writeErr := memorypack.Serialize(in)
		r := memorypack.NewReader(wire)
		var out T
		readErr := r.ReadValue(&out)

		if 2*n+1 <= memorypack.MaxDepth {
			if writeErr != nil || readErr != nil || !bytes.Equal(encoded, wire) || !reflect.DeepEqual(*in, out) || r.Remaining() != 0 {
				t.Fatalf("%s nodes=%d: writeErr=%v readErr=%v rem=%d", label, n, writeErr, readErr, r.Remaining())
			}
			continue
		}
		if writeErr == nil {
			t.Fatalf("%s nodes=%d: expected write MaxDepth error, wrote %d bytes", label, n, len(encoded))
		}
		if readErr == nil {
			t.Fatalf("%s nodes=%d: expected read MaxDepth error", label, n)
		}
		if 2*n == memorypack.MaxDepth {
			wantRemaining := len(wire) - (n + 2)
			if r.Remaining() != wantRemaining {
				t.Fatalf("%s nodes=%d: read remaining=%d, want %d", label, n, r.Remaining(), wantRemaining)
			}
			short := omitInnermostLeafField(wire, n)
			shortReader := memorypack.NewReader(short)
			var partial T
			if err := shortReader.ReadValue(&partial); err != nil || shortReader.Remaining() != 0 {
				t.Fatalf("%s omitted innermost field: err=%v rem=%d", label, err, shortReader.Remaining())
			}
		}
	}
}

func checkEmptyLeafAtMaxDepth[T any](t *testing.T, label string, in *T) {
	t.Helper()
	half := memorypack.MaxDepth / 2
	want := append(bytes.Repeat([]byte{2}, half), memorypack.NullObject)
	want = append(want, bytes.Repeat([]byte{0}, half)...)
	got, err := memorypack.Serialize(in)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s serialize: len=%d err=%v", label, len(got), err)
	}
	r := memorypack.NewReader(want)
	var out T
	if err = r.ReadValue(&out); err != nil || r.Remaining() != 0 || !reflect.DeepEqual(*in, out) {
		t.Fatalf("%s deserialize: err=%v rem=%d", label, err, r.Remaining())
	}
}

func TestGeneratedMaxDepthBoundary(t *testing.T) {
	if err := ensureDepthBoundaryFixtures(); err != nil {
		t.Fatal(err)
	}

	checkDepthChain(t, "reflection", func(n int) *reflDepthNode {
		var head *reflDepthNode
		for range n {
			head = &reflDepthNode{Next: head, Last: reflDepthLeaf{ID: 7}}
		}
		return head
	})
	checkDepthChain(t, "generated-leaf", func(n int) *genDepthLeafNode {
		var head *genDepthLeafNode
		for range n {
			head = &genDepthLeafNode{Next: head, Last: genDepthLeaf{ID: 7}}
		}
		return head
	})
	checkDepthChain(t, "generated-both", func(n int) *genDepthBothNode {
		var head *genDepthBothNode
		for range n {
			head = &genDepthBothNode{Next: head, Last: genDepthLeaf{ID: 7}}
		}
		return head
	})

	half := memorypack.MaxDepth / 2
	var reflEmpty *reflDepthEmptyNode
	var genEmptyHead *genDepthEmptyNode
	for range half {
		reflEmpty = &reflDepthEmptyNode{Next: reflEmpty}
		genEmptyHead = &genDepthEmptyNode{Next: genEmptyHead}
	}
	checkEmptyLeafAtMaxDepth(t, "reflection-empty-leaf", reflEmpty)
	checkEmptyLeafAtMaxDepth(t, "generated-empty-leaf", genEmptyHead)
}

type genPreWarmed struct {
	A int32
	B string
}

type genConcurrent struct {
	ID   int32
	Text string
}

func registerGenPreWarmed(paths []string, counts *codecCounters) error {
	return memorypack.RegisterGenerated[genPreWarmed](
		paths,
		func(w *memorypack.Writer, v *genPreWarmed) error {
			counts.writes.Add(1)
			w.WriteInt32(v.A)
			return w.WriteValue(&v.B)
		},
		func(r *memorypack.Reader, v *genPreWarmed, count int) error {
			counts.reads.Add(1)
			if count > 0 {
				a, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.A = a
			}
			if count > 1 {
				b, err := r.ReadString()
				if err != nil {
					return err
				}
				v.B = b
			}
			return nil
		},
	)
}

func TestGeneratedPreWarmedCacheAndConcurrency(t *testing.T) {
	if runIsolatedIfRepeated(t, &preWarmedTestRan) {
		return
	}
	// Pre-warm reflection cache before RegisterGenerated.
	warmSample := genPreWarmed{A: 123, B: "warm"}
	wantWarm, err := memorypack.Serialize(&warmSample)
	if err != nil {
		t.Fatalf("pre-warm serialize: %v", err)
	}
	var warmDecoded genPreWarmed
	if err = memorypack.Deserialize(wantWarm, &warmDecoded); err != nil || warmDecoded != warmSample {
		t.Fatalf("pre-warm deserialize: got %+v, err %v", warmDecoded, err)
	}

	var warmCounts codecCounters
	paths := []string{"A", "B"}
	if err = registerGenPreWarmed(paths, &warmCounts); err != nil {
		t.Fatalf("register pre-warmed struct: %v", err)
	}
	// Mutating caller's paths slice after registration must have no effect.
	paths[0] = "MUTATED"

	gotWarm, err := memorypack.Serialize(&warmSample)
	if err != nil || !bytes.Equal(gotWarm, wantWarm) {
		t.Fatalf("post-register serialize: got %X, want %X, err %v", gotWarm, wantWarm, err)
	}
	var postDecoded genPreWarmed
	if err = memorypack.Deserialize(gotWarm, &postDecoded); err != nil || postDecoded != warmSample {
		t.Fatalf("post-register deserialize: got %+v, err %v", postDecoded, err)
	}
	if warmCounts.writes.Load() != 1 || warmCounts.reads.Load() != 1 {
		t.Fatalf("pre-warmed cache did not switch to generated codec: writes=%d reads=%d",
			warmCounts.writes.Load(), warmCounts.reads.Load())
	}

	runConcurrentRegistrationRace(t)
}

func registerGenConcurrent(writes, reads *atomic.Int64) error {
	return memorypack.RegisterGenerated[genConcurrent](
		[]string{"ID", "Text"},
		func(w *memorypack.Writer, v *genConcurrent) error {
			writes.Add(1)
			w.WriteInt32(v.ID)
			return w.WriteValue(&v.Text)
		},
		func(r *memorypack.Reader, v *genConcurrent, count int) error {
			reads.Add(1)
			if count > 0 {
				id, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.ID = id
			}
			if count > 1 {
				text, err := r.ReadString()
				if err != nil {
					return err
				}
				v.Text = text
			}
			return nil
		},
	)
}

func runConcurrentRoundTrips(sample genConcurrent, wantBytes []byte, iterations int) error {
	for range iterations {
		encoded, err := memorypack.Serialize(&sample)
		if err != nil {
			return fmt.Errorf("concurrent serialize: %w", err)
		}
		if !bytes.Equal(encoded, wantBytes) {
			return fmt.Errorf("concurrent bytes %X, want %X", encoded, wantBytes)
		}
		var decoded genConcurrent
		if err = memorypack.Deserialize(encoded, &decoded); err != nil {
			return fmt.Errorf("concurrent deserialize: %w", err)
		}
		if decoded != sample {
			return fmt.Errorf("concurrent decoded %+v, want %+v", decoded, sample)
		}
	}
	return nil
}

func runConcurrentRegistrationRace(t *testing.T) {
	t.Helper()
	sample := genConcurrent{ID: 77, Text: "race-check"}
	wantBytes, err := memorypack.Serialize(&sample)
	if err != nil {
		t.Fatalf("pre-warm concurrent struct: %v", err)
	}

	const (
		registrars = 8
		workers    = 8
		iterations = 50
	)
	var genWrites, genReads, regSuccess, regFail atomic.Int64
	start := make(chan struct{})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup

	for range registrars {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if registerGenConcurrent(&genWrites, &genReads) == nil {
				regSuccess.Add(1)
			} else {
				regFail.Add(1)
			}
		}()
	}

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if workerErr := runConcurrentRoundTrips(sample, wantBytes, iterations); workerErr != nil {
				errCh <- workerErr
			}
		}()
	}

	close(start)
	wg.Wait()
	close(errCh)
	for workerErr := range errCh {
		t.Error(workerErr)
	}
	if regSuccess.Load() != 1 || regFail.Load() != registrars-1 {
		t.Fatalf("concurrent registration results: success=%d fail=%d", regSuccess.Load(), regFail.Load())
	}

	// Subsequent calls must execute the registered generated codec.
	writesBefore, readsBefore := genWrites.Load(), genReads.Load()
	afterBytes, err := memorypack.Serialize(&sample)
	if err != nil || !bytes.Equal(afterBytes, wantBytes) {
		t.Fatalf("post-race serialize: got %X, want %X, err %v", afterBytes, wantBytes, err)
	}
	var afterDecoded genConcurrent
	if err = memorypack.Deserialize(afterBytes, &afterDecoded); err != nil || afterDecoded != sample {
		t.Fatalf("post-race deserialize: got %+v, err %v", afterDecoded, err)
	}
	if genWrites.Load() != writesBefore+1 || genReads.Load() != readsBefore+1 {
		t.Fatalf("post-race calls did not use generated codec: writes=%d reads=%d",
			genWrites.Load()-writesBefore, genReads.Load()-readsBefore)
	}
}

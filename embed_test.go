package memorypack_test

import (
	"bytes"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
)

type GrandBase struct {
	ID    int64
	Label string
}

type Base struct {
	GrandBase
	Weight float32
}

type Derived struct {
	Base
	Active bool
}

type embedUnexportedGrandBase struct {
	ID int32
}

type embedUnexportedDerived struct {
	embedUnexportedGrandBase
	Name string
}

type embedFlatEquivalent struct {
	ID     int64
	Label  string
	Weight float32
	Active bool
}

type embedUnion interface{ isEmbedUnion() }

func (*Derived) isEmbedUnion() {}

type embedIgnoredBase struct {
	Base `memorypack:"-"`
	Code int32
}

type embedExplicitTagBase struct {
	GrandBase `memorypack:"1"`
	Code      int32 `memorypack:"0"`
}

type embedPointerBase struct {
	*IDBase
	Extra int32
}

type embedHiddenState struct {
	Secret int32
}

type embedPrivatePointerBase struct {
	*embedHiddenState
	Extra int32
}

type embedIgnoredPointerBase struct {
	*Base `memorypack:"-"`
	Code  int32
}

type IDBase struct {
	ID int32
}

type embedLate struct {
	Extra int32
	IDBase
}

type embedLateMid struct {
	Mid int32
	IDBase
}

type embedLateTop struct {
	Top int32
	embedLateMid
}

type embedLateUnion interface{ isEmbedLateUnion() }

func (*embedLate) isEmbedLateUnion() {}

type embedMixedImplicitOrder struct {
	First  int32  `memorypack:"2"`
	Skip   string `memorypack:"-"`
	cached int
	Last   int32
}

type embedMixedDuplicateImplicit struct {
	First  int32  `memorypack:"3"`
	Skip   string `memorypack:"-"`
	cached int
	Last   int32
}

type embedMixedVT struct {
	First  int32  `memorypack:"2"`
	Skip   string `memorypack:"-"`
	cached int
	Last   int32
}

func (embedMixedVT) MemoryPackVersionTolerant() {}

type embedDuplicateTagBase struct {
	First int32 `memorypack:"0"`
}

type embedDuplicateTagDerived struct {
	embedDuplicateTagBase
	Second int32 `memorypack:"0"`
}

type embedVTBase struct {
	ID   int32  `memorypack:"0"`
	Name string `memorypack:"1"`
}

type embedVTDerived struct {
	embedVTBase
	Extra int16 `memorypack:"2"`
}

func (embedVTDerived) MemoryPackVersionTolerant() {}

func TestEmbedThreeLevelFlattening(t *testing.T) {
	derived := Derived{
		Base: Base{
			GrandBase: GrandBase{
				ID:    123456789,
				Label: "skill-node",
			},
			Weight: 2.5,
		},
		Active: true,
	}
	flat := embedFlatEquivalent{
		ID:     123456789,
		Label:  "skill-node",
		Weight: 2.5,
		Active: true,
	}

	derivedBytes, err := memorypack.Serialize(&derived)
	if err != nil {
		t.Fatalf("serialize derived: %v", err)
	}
	flatBytes, err := memorypack.Serialize(&flat)
	if err != nil {
		t.Fatalf("serialize flat: %v", err)
	}
	if !bytes.Equal(derivedBytes, flatBytes) {
		t.Fatalf("embedded wire bytes differ from flat equivalent:\ngot  %X\nwant %X", derivedBytes, flatBytes)
	}
	// Single object header with member count 4 (ID, Label, Weight, Active).
	if len(derivedBytes) == 0 || derivedBytes[0] != 4 {
		t.Fatalf("expected single object header count 4, got %X", derivedBytes)
	}

	var decoded Derived
	if err = memorypack.Deserialize(flatBytes, &decoded); err != nil {
		t.Fatalf("deserialize derived: %v", err)
	}
	if !reflect.DeepEqual(decoded, derived) {
		t.Fatalf("round-trip mismatch:\ngot  %+v\nwant %+v", decoded, derived)
	}

	// Unexported anonymous embedded structs with exported fields also flatten.
	unexported := embedUnexportedDerived{
		embedUnexportedGrandBase: embedUnexportedGrandBase{ID: 7},
		Name:                     "ok",
	}
	unexportedBytes, err := memorypack.Serialize(&unexported)
	if err != nil {
		t.Fatalf("serialize unexported embedded: %v", err)
	}
	if len(unexportedBytes) == 0 || unexportedBytes[0] != 2 {
		t.Fatalf("expected single object header count 2, got %X", unexportedBytes)
	}
	var decodedUnexported embedUnexportedDerived
	if err = memorypack.Deserialize(unexportedBytes, &decodedUnexported); err != nil {
		t.Fatalf("deserialize unexported embedded: %v", err)
	}
	if decodedUnexported != unexported {
		t.Fatalf("unexported embedded mismatch: got %+v, want %+v", decodedUnexported, unexported)
	}
}

func TestEmbedInsideUnion(t *testing.T) {
	err := memorypack.RegisterUnion[embedUnion](
		memorypack.UnionMember{Tag: 7, Value: (*Derived)(nil)},
	)
	if err != nil {
		t.Fatal(err)
	}

	original := &Derived{
		Base: Base{
			GrandBase: GrandBase{ID: 42, Label: "union-embed"},
			Weight:    1.25,
		},
		Active: true,
	}
	var unionVal embedUnion = original
	data, err := memorypack.Serialize(&unionVal)
	if err != nil {
		t.Fatalf("serialize union: %v", err)
	}
	if len(data) < 2 || data[0] != 7 || data[1] != 4 {
		t.Fatalf("expected union tag 7 + single object header 4, got %X", data)
	}

	var decoded embedUnion
	if err = memorypack.Deserialize(data, &decoded); err != nil {
		t.Fatalf("deserialize union: %v", err)
	}
	got, ok := decoded.(*Derived)
	if !ok {
		t.Fatalf("unexpected decoded union type %T", decoded)
	}
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("union embedded mismatch:\ngot  %+v\nwant %+v", got, original)
	}
}

func TestEmbedTagsAndVersionTolerant(t *testing.T) {
	ignored := embedIgnoredBase{
		Base: Base{
			GrandBase: GrandBase{ID: 99, Label: "secret"},
			Weight:    3.5,
		},
		Code: 77,
	}
	data, err := memorypack.Serialize(&ignored)
	if err != nil {
		t.Fatalf("serialize ignored embedded: %v", err)
	}
	wantIgnored := []byte{1, 77, 0, 0, 0}
	if !bytes.Equal(data, wantIgnored) {
		t.Fatalf("ignored embedded bytes: got %X, want %X", data, wantIgnored)
	}
	var decodedIgnored embedIgnoredBase
	if err = memorypack.Deserialize(data, &decodedIgnored); err != nil {
		t.Fatalf("deserialize ignored embedded: %v", err)
	}
	if decodedIgnored != (embedIgnoredBase{Code: 77}) {
		t.Fatalf("ignored embedded should stay zero: %+v", decodedIgnored)
	}

	// Explicit numeric tag on an exported embedded struct keeps it as a nested object, not flattened.
	explicit := embedExplicitTagBase{
		GrandBase: GrandBase{ID: 5, Label: "nested"},
		Code:      11,
	}
	explicitBytes, err := memorypack.Serialize(&explicit)
	if err != nil {
		t.Fatalf("serialize explicit tagged embedded: %v", err)
	}
	// Outer header = 2 (Code, GrandBase); Code = 11 (4B); inner object header = 2.
	if len(explicitBytes) < 6 || explicitBytes[0] != 2 || explicitBytes[5] != 2 {
		t.Fatalf("expected outer count 2 and nested inner count 2, got %X", explicitBytes)
	}
	var decodedExplicit embedExplicitTagBase
	if err = memorypack.Deserialize(explicitBytes, &decodedExplicit); err != nil {
		t.Fatalf("deserialize explicit tagged embedded: %v", err)
	}
	if !reflect.DeepEqual(decodedExplicit, explicit) {
		t.Fatalf("explicit tagged embedded mismatch: got %+v, want %+v", decodedExplicit, explicit)
	}

	// VersionTolerant struct with embedded base fields uses FieldByIndex cleanly.
	vt := embedVTDerived{
		embedVTBase: embedVTBase{ID: 12, Name: "vt"},
		Extra:       34,
	}
	vtBytes, err := memorypack.Serialize(&vt)
	if err != nil {
		t.Fatalf("serialize version-tolerant embedded: %v", err)
	}
	var decodedVT embedVTDerived
	if err = memorypack.Deserialize(vtBytes, &decodedVT); err != nil {
		t.Fatalf("deserialize version-tolerant embedded: %v", err)
	}
	if decodedVT != vt {
		t.Fatalf("version-tolerant embedded mismatch: got %+v, want %+v", decodedVT, vt)
	}
}

func TestEmbedPointerFieldsAndDuplicateOrder(t *testing.T) {
	// Exported anonymous *Struct serializes as a normal nullable pointer field (baseline behavior).
	present := embedPointerBase{IDBase: &IDBase{ID: 11}, Extra: 22}
	wantPresent := []byte{0x02, 0x01, 0x0b, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00}
	gotPresent, err := memorypack.Serialize(&present)
	if err != nil || !bytes.Equal(gotPresent, wantPresent) {
		t.Fatalf("present anonymous pointer: got %X, want %X, err %v", gotPresent, wantPresent, err)
	}
	var decodedPresent embedPointerBase
	if err = memorypack.Deserialize(wantPresent, &decodedPresent); err != nil {
		t.Fatalf("deserialize present anonymous pointer: %v", err)
	}
	if !reflect.DeepEqual(decodedPresent, present) {
		t.Fatalf("present anonymous pointer mismatch: got %+v, want %+v", decodedPresent, present)
	}

	nilPtr := embedPointerBase{IDBase: nil, Extra: 22}
	wantNil := []byte{0x02, 0xff, 0x16, 0x00, 0x00, 0x00}
	gotNil, err := memorypack.Serialize(&nilPtr)
	if err != nil || !bytes.Equal(gotNil, wantNil) {
		t.Fatalf("nil anonymous pointer: got %X, want %X, err %v", gotNil, wantNil, err)
	}
	decodedNil := embedPointerBase{IDBase: &IDBase{ID: 99}}
	if err = memorypack.Deserialize(wantNil, &decodedNil); err != nil {
		t.Fatalf("deserialize nil anonymous pointer: %v", err)
	}
	if decodedNil.IDBase != nil || decodedNil.Extra != 22 {
		t.Fatalf("nil anonymous pointer mismatch: got %+v", decodedNil)
	}

	// Unexported anonymous *struct is skipped (baseline behavior).
	privatePtr := embedPrivatePointerBase{embedHiddenState: &embedHiddenState{Secret: 99}, Extra: 22}
	wantPrivate := []byte{0x01, 0x16, 0x00, 0x00, 0x00}
	gotPrivate, err := memorypack.Serialize(&privatePtr)
	if err != nil || !bytes.Equal(gotPrivate, wantPrivate) {
		t.Fatalf("private anonymous pointer: got %X, want %X, err %v", gotPrivate, wantPrivate, err)
	}
	var decodedPrivate embedPrivatePointerBase
	if err = memorypack.Deserialize(wantPrivate, &decodedPrivate); err != nil {
		t.Fatalf("deserialize private anonymous pointer: %v", err)
	}
	if decodedPrivate.embedHiddenState != nil || decodedPrivate.Extra != 22 {
		t.Fatalf("private anonymous pointer mismatch: got %+v", decodedPrivate)
	}

	// Ignored pointer embedded struct is skipped.
	ignoredPtr := embedIgnoredPointerBase{Base: nil, Code: 9}
	data, err := memorypack.Serialize(&ignoredPtr)
	if err != nil {
		t.Fatalf("ignored pointer embedded serialize: %v", err)
	}
	var decodedIgnoredPtr embedIgnoredPointerBase
	if err = memorypack.Deserialize(data, &decodedIgnoredPtr); err != nil {
		t.Fatalf("ignored pointer embedded deserialize: %v", err)
	}
	if decodedIgnoredPtr.Code != 9 || decodedIgnoredPtr.Base != nil {
		t.Fatalf("ignored pointer embedded mismatch: %+v", decodedIgnoredPtr)
	}

	// Duplicate order across embedded base and derived struct must be rejected.
	if _, err = memorypack.Serialize(&embedDuplicateTagDerived{}); err == nil {
		t.Fatal("Serialize accepted duplicate memorypack order across embedded struct")
	}
}

func TestEmbedLateBaseFirstOrder(t *testing.T) {
	// Base declared after derived fields must still serialize base-first.
	late := embedLate{Extra: 22, IDBase: IDBase{ID: 11}}
	wantLate := []byte{0x02, 0x0b, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00}
	gotLate, err := memorypack.Serialize(&late)
	if err != nil || !bytes.Equal(gotLate, wantLate) {
		t.Fatalf("late base struct bytes: got %X, want %X, err %v", gotLate, wantLate, err)
	}
	var decodedLate embedLate
	if err = memorypack.Deserialize(wantLate, &decodedLate); err != nil {
		t.Fatalf("deserialize late base struct: %v", err)
	}
	if decodedLate != late {
		t.Fatalf("late base round-trip mismatch: got %+v, want %+v", decodedLate, late)
	}

	// Multi-level late base embedding must flatten base-first at every level.
	top := embedLateTop{
		Top: 33,
		embedLateMid: embedLateMid{
			Mid:    22,
			IDBase: IDBase{ID: 11},
		},
	}
	wantTop := []byte{
		0x03,
		0x0b, 0x00, 0x00, 0x00,
		0x16, 0x00, 0x00, 0x00,
		0x21, 0x00, 0x00, 0x00,
	}
	gotTop, err := memorypack.Serialize(&top)
	if err != nil || !bytes.Equal(gotTop, wantTop) {
		t.Fatalf("multi-level late base bytes: got %X, want %X, err %v", gotTop, wantTop, err)
	}
	var decodedTop embedLateTop
	if err = memorypack.Deserialize(wantTop, &decodedTop); err != nil {
		t.Fatalf("deserialize multi-level late base: %v", err)
	}
	if decodedTop != top {
		t.Fatalf("multi-level late base mismatch: got %+v, want %+v", decodedTop, top)
	}

	// Late base inside a registered union (tag 7) must also encode base-first.
	err = memorypack.RegisterUnion[embedLateUnion](
		memorypack.UnionMember{Tag: 7, Value: (*embedLate)(nil)},
	)
	if err != nil {
		t.Fatal(err)
	}
	var unionVal embedLateUnion = &embedLate{Extra: 22, IDBase: IDBase{ID: 11}}
	wantUnion := []byte{0x07, 0x02, 0x0b, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00}
	gotUnion, err := memorypack.Serialize(&unionVal)
	if err != nil || !bytes.Equal(gotUnion, wantUnion) {
		t.Fatalf("late base union bytes: got %X, want %X, err %v", gotUnion, wantUnion, err)
	}
	var decodedUnion embedLateUnion
	if err = memorypack.Deserialize(wantUnion, &decodedUnion); err != nil {
		t.Fatalf("deserialize late base union: %v", err)
	}
	gotMember, ok := decodedUnion.(*embedLate)
	if !ok || *gotMember != late {
		t.Fatalf("late base union decode: got %#v, want %#v", decodedUnion, &late)
	}
}

func TestEmbedPreservesMixedImplicitFieldOrdering(t *testing.T) {
	// Baseline declaration-slot implicit ordering: First=order 2, Skip=slot 1, cached=slot 2, Last=slot 3.
	mixed := embedMixedImplicitOrder{First: 11, Skip: "ignored", cached: 99, Last: 22}
	want := []byte{0x02, 0x0b, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00}
	got, err := memorypack.Serialize(&mixed)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("mixed implicit ordering bytes: got %X, want %X, err %v", got, want, err)
	}
	var decoded embedMixedImplicitOrder
	if err = memorypack.Deserialize(want, &decoded); err != nil {
		t.Fatalf("mixed implicit ordering decode: %v", err)
	}
	if decoded != (embedMixedImplicitOrder{First: 11, Last: 22}) {
		t.Fatalf("mixed implicit ordering mismatch: got %+v", decoded)
	}

	// Explicit order 3 collides with Last's implicit declaration slot 3.
	if _, err = memorypack.Serialize(&embedMixedDuplicateImplicit{cached: 1}); err == nil {
		t.Fatal("accepted explicit order colliding with implicit declaration slot")
	}

	// VersionTolerant still requires explicit order on untagged Last.
	if _, err = memorypack.Serialize(&embedMixedVT{cached: 1}); err == nil {
		t.Fatal("accepted VersionTolerant struct with untagged field")
	}
}

type genEmbedBaseOnly struct {
	ID int32
}

type genEmbedOuterUnregistered struct {
	Extra int32
	genEmbedBaseOnly
}

type genEmbedBothBase struct {
	ID int32
}

type genEmbedBothOuter struct {
	Extra int32
	genEmbedBothBase
}

type GenEmbedTaggedBase struct {
	ID int32
}

type genEmbedTaggedOuter struct {
	GenEmbedTaggedBase `memorypack:"1"`
	Code               int32 `memorypack:"0"`
}

type genEmbedUnion interface{ isGenEmbedUnion() }

func (*genEmbedOuterUnregistered) isGenEmbedUnion() {}
func (*genEmbedBothOuter) isGenEmbedUnion()         {}

var (
	embedGenSetupOnce      sync.Once
	errEmbedGenSetup       error
	embedBaseOnlyWrites    atomic.Int64
	embedBaseOnlyReads     atomic.Int64
	embedBothBaseWrites    atomic.Int64
	embedBothBaseReads     atomic.Int64
	embedBothOuterWrites   atomic.Int64
	embedBothOuterReads    atomic.Int64
	embedTaggedInnerWrites atomic.Int64
	embedTaggedInnerReads  atomic.Int64
	embedTaggedOuterWrites atomic.Int64
	embedTaggedOuterReads  atomic.Int64
)

func ensureEmbedGeneratedSetup() error {
	embedGenSetupOnce.Do(func() {
		if err := memorypack.RegisterUnion[genEmbedUnion](
			memorypack.UnionMember{Tag: 300, Value: (*genEmbedOuterUnregistered)(nil)},
			memorypack.UnionMember{Tag: 301, Value: (*genEmbedBothOuter)(nil)},
		); err != nil {
			errEmbedGenSetup = fmt.Errorf("register genEmbedUnion: %w", err)
			return
		}
		if err := registerGenEmbedBaseOnly(&embedBaseOnlyWrites, &embedBaseOnlyReads); err != nil {
			errEmbedGenSetup = fmt.Errorf("register base-only: %w", err)
			return
		}
		if err := registerGenEmbedBothBase(&embedBothBaseWrites, &embedBothBaseReads); err != nil {
			errEmbedGenSetup = fmt.Errorf("register both-base: %w", err)
			return
		}
		if err := registerGenEmbedBothOuter(&embedBothOuterWrites, &embedBothOuterReads); err != nil {
			errEmbedGenSetup = fmt.Errorf("register both-outer: %w", err)
			return
		}
		if err := registerGenEmbedTagged(&embedTaggedInnerWrites, &embedTaggedInnerReads, &embedTaggedOuterWrites, &embedTaggedOuterReads); err != nil {
			errEmbedGenSetup = err
		}
	})
	return errEmbedGenSetup
}

func TestEmbedGeneratedExactTypeDispatch(t *testing.T) {
	if err := ensureEmbedGeneratedSetup(); err != nil {
		t.Fatal(err)
	}

	wantWire := []byte{0x02, 0x0b, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00}
	checkBaseOnlyEmbeddedGenerated(t, wantWire)
	checkBothEmbeddedGenerated(t, wantWire)
	checkTaggedEmbeddedGenerated(t)
}

func registerGenEmbedBaseOnly(writes, reads *atomic.Int64) error {
	return memorypack.RegisterGenerated[genEmbedBaseOnly](
		[]string{"ID"},
		func(w *memorypack.Writer, v *genEmbedBaseOnly) error {
			writes.Add(1)
			w.WriteInt32(v.ID)
			return nil
		},
		func(r *memorypack.Reader, v *genEmbedBaseOnly, count int) error {
			reads.Add(1)
			if count > 0 {
				id, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.ID = id
			}
			return nil
		},
	)
}

func checkBaseOnlyEmbeddedGenerated(t *testing.T, wantWire []byte) {
	t.Helper()
	baseWritesBefore, baseReadsBefore := embedBaseOnlyWrites.Load(), embedBaseOnlyReads.Load()

	// Only Base is generated; outer embeds Base after Extra and must not lose Extra.
	outerOnly := genEmbedOuterUnregistered{Extra: 22, genEmbedBaseOnly: genEmbedBaseOnly{ID: 11}}
	gotOnly, err := memorypack.Serialize(&outerOnly)
	if err != nil || !bytes.Equal(gotOnly, wantWire) {
		t.Fatalf("base-only outer bytes: got %X, want %X, err %v", gotOnly, wantWire, err)
	}
	var decOnly genEmbedOuterUnregistered
	if err = memorypack.Deserialize(wantWire, &decOnly); err != nil || decOnly != outerOnly {
		t.Fatalf("base-only outer decode: got %+v, want %+v, err %v", decOnly, outerOnly, err)
	}
	var uOnly genEmbedUnion = &outerOnly
	wantUOnly := append([]byte{250, 44, 1}, wantWire...)
	gotUOnly, err := memorypack.Serialize(&uOnly)
	if err != nil || !bytes.Equal(gotUOnly, wantUOnly) {
		t.Fatalf("base-only union bytes: got %X, want %X, err %v", gotUOnly, wantUOnly, err)
	}
	var decUOnly genEmbedUnion
	if err = memorypack.Deserialize(wantUOnly, &decUOnly); err != nil {
		t.Fatalf("base-only union decode: %v", err)
	}
	if member, ok := decUOnly.(*genEmbedOuterUnregistered); !ok || *member != outerOnly {
		t.Fatalf("base-only union member: %#v", decUOnly)
	}
	if embedBaseOnlyWrites.Load() != baseWritesBefore || embedBaseOnlyReads.Load() != baseReadsBefore {
		t.Fatalf("outer dispatch must not invoke Base codec: writes=%d reads=%d",
			embedBaseOnlyWrites.Load()-baseWritesBefore, embedBaseOnlyReads.Load()-baseReadsBefore)
	}

	// Direct Base calls must still use Base's generated codec.
	baseVal := genEmbedBaseOnly{ID: 11}
	baseBytes, err := memorypack.Serialize(&baseVal)
	if err != nil || !bytes.Equal(baseBytes, []byte{0x01, 0x0b, 0x00, 0x00, 0x00}) {
		t.Fatalf("direct base bytes: got %X, err %v", baseBytes, err)
	}
	var decBase genEmbedBaseOnly
	if err = memorypack.Deserialize(baseBytes, &decBase); err != nil || decBase != baseVal {
		t.Fatalf("direct base decode: got %+v, err %v", decBase, err)
	}
	if embedBaseOnlyWrites.Load()-baseWritesBefore != 1 || embedBaseOnlyReads.Load()-baseReadsBefore != 1 {
		t.Fatalf("direct base did not use Base codec: writes=%d reads=%d",
			embedBaseOnlyWrites.Load()-baseWritesBefore, embedBaseOnlyReads.Load()-baseReadsBefore)
	}
}

func registerGenEmbedBothBase(writes, reads *atomic.Int64) error {
	return memorypack.RegisterGenerated[genEmbedBothBase](
		[]string{"ID"},
		func(w *memorypack.Writer, v *genEmbedBothBase) error {
			writes.Add(1)
			w.WriteInt32(v.ID)
			return nil
		},
		func(r *memorypack.Reader, v *genEmbedBothBase, count int) error {
			reads.Add(1)
			if count > 0 {
				id, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.ID = id
			}
			return nil
		},
	)
}

func registerGenEmbedBothOuter(writes, reads *atomic.Int64) error {
	return memorypack.RegisterGenerated[genEmbedBothOuter](
		[]string{"genEmbedBothBase.ID", "Extra"},
		func(w *memorypack.Writer, v *genEmbedBothOuter) error {
			writes.Add(1)
			w.WriteInt32(v.ID)
			w.WriteInt32(v.Extra)
			return nil
		},
		func(r *memorypack.Reader, v *genEmbedBothOuter, count int) error {
			reads.Add(1)
			if count > 0 {
				id, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.ID = id
			}
			if count > 1 {
				extra, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.Extra = extra
			}
			return nil
		},
	)
}

func checkBothEmbeddedGenerated(t *testing.T, wantWire []byte) {
	t.Helper()
	baseWritesBefore, baseReadsBefore := embedBothBaseWrites.Load(), embedBothBaseReads.Load()
	outerWritesBefore, outerReadsBefore := embedBothOuterWrites.Load(), embedBothOuterReads.Load()

	outerBoth := genEmbedBothOuter{Extra: 22, genEmbedBothBase: genEmbedBothBase{ID: 11}}
	gotBoth, err := memorypack.Serialize(&outerBoth)
	if err != nil || !bytes.Equal(gotBoth, wantWire) {
		t.Fatalf("both-generated outer bytes: got %X, want %X, err %v", gotBoth, wantWire, err)
	}
	var decBoth genEmbedBothOuter
	if err = memorypack.Deserialize(wantWire, &decBoth); err != nil || decBoth != outerBoth {
		t.Fatalf("both-generated outer decode: got %+v, want %+v, err %v", decBoth, outerBoth, err)
	}
	var uBoth genEmbedUnion = &outerBoth
	wantUBoth := append([]byte{250, 45, 1}, wantWire...)
	gotUBoth, err := memorypack.Serialize(&uBoth)
	if err != nil || !bytes.Equal(gotUBoth, wantUBoth) {
		t.Fatalf("both-generated union bytes: got %X, want %X, err %v", gotUBoth, wantUBoth, err)
	}
	var decUBoth genEmbedUnion
	if err = memorypack.Deserialize(wantUBoth, &decUBoth); err != nil {
		t.Fatalf("both-generated union decode: %v", err)
	}
	if member, ok := decUBoth.(*genEmbedBothOuter); !ok || *member != outerBoth {
		t.Fatalf("both-generated union member: %#v", decUBoth)
	}
	partial := genEmbedBothOuter{Extra: 99, genEmbedBothBase: genEmbedBothBase{ID: 1}}
	if err = memorypack.Deserialize([]byte{0x01, 0x0b, 0x00, 0x00, 0x00}, &partial); err != nil {
		t.Fatalf("both-generated partial decode: %v", err)
	}
	if partial.ID != 11 || partial.Extra != 99 {
		t.Fatalf("both-generated partial mismatch: %+v", partial)
	}
	if embedBothBaseWrites.Load() != baseWritesBefore || embedBothBaseReads.Load() != baseReadsBefore ||
		embedBothOuterWrites.Load()-outerWritesBefore != 2 || embedBothOuterReads.Load()-outerReadsBefore != 3 {
		t.Fatalf("unexpected both counts: base=(%d,%d) outer=(%d,%d)",
			embedBothBaseWrites.Load()-baseWritesBefore, embedBothBaseReads.Load()-baseReadsBefore,
			embedBothOuterWrites.Load()-outerWritesBefore, embedBothOuterReads.Load()-outerReadsBefore)
	}
}

func registerGenEmbedTagged(innerWrites, innerReads, outerWrites, outerReads *atomic.Int64) error {
	if err := memorypack.RegisterGenerated[GenEmbedTaggedBase](
		[]string{"ID"},
		func(w *memorypack.Writer, v *GenEmbedTaggedBase) error {
			innerWrites.Add(1)
			w.WriteInt32(v.ID)
			return nil
		},
		func(r *memorypack.Reader, v *GenEmbedTaggedBase, count int) error {
			innerReads.Add(1)
			if count > 0 {
				id, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.ID = id
			}
			return nil
		},
	); err != nil {
		return fmt.Errorf("register tagged inner: %w", err)
	}
	if err := memorypack.RegisterGenerated[genEmbedTaggedOuter](
		[]string{"Code", "GenEmbedTaggedBase"},
		func(w *memorypack.Writer, v *genEmbedTaggedOuter) error {
			outerWrites.Add(1)
			w.WriteInt32(v.Code)
			return w.WriteValue(&v.GenEmbedTaggedBase)
		},
		func(r *memorypack.Reader, v *genEmbedTaggedOuter, count int) error {
			outerReads.Add(1)
			if count > 0 {
				code, err := r.ReadInt32()
				if err != nil {
					return err
				}
				v.Code = code
			}
			if count > 1 {
				return r.ReadValue(&v.GenEmbedTaggedBase)
			}
			return nil
		},
	); err != nil {
		return fmt.Errorf("register tagged outer: %w", err)
	}
	return nil
}

func checkTaggedEmbeddedGenerated(t *testing.T) {
	t.Helper()
	innerWritesBefore, innerReadsBefore := embedTaggedInnerWrites.Load(), embedTaggedInnerReads.Load()
	outerWritesBefore, outerReadsBefore := embedTaggedOuterWrites.Load(), embedTaggedOuterReads.Load()

	val := genEmbedTaggedOuter{Code: 11, GenEmbedTaggedBase: GenEmbedTaggedBase{ID: 22}}
	want := []byte{0x02, 0x0b, 0x00, 0x00, 0x00, 0x01, 0x16, 0x00, 0x00, 0x00}
	got, err := memorypack.Serialize(&val)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("tagged embedded bytes: got %X, want %X, err %v", got, want, err)
	}
	var dec genEmbedTaggedOuter
	if err = memorypack.Deserialize(want, &dec); err != nil || dec != val {
		t.Fatalf("tagged embedded decode: got %+v, want %+v, err %v", dec, val, err)
	}
	if embedTaggedOuterWrites.Load()-outerWritesBefore != 1 || embedTaggedOuterReads.Load()-outerReadsBefore != 1 ||
		embedTaggedInnerWrites.Load()-innerWritesBefore != 1 || embedTaggedInnerReads.Load()-innerReadsBefore != 1 {
		t.Fatalf("tagged embedded codec counts: outer=(%d,%d) inner=(%d,%d)",
			embedTaggedOuterWrites.Load()-outerWritesBefore, embedTaggedOuterReads.Load()-outerReadsBefore,
			embedTaggedInnerWrites.Load()-innerWritesBefore, embedTaggedInnerReads.Load()-innerReadsBefore)
	}
}

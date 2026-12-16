package memorypack_test

import (
	"bytes"
	"reflect"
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

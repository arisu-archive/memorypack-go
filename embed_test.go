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
	*Base
	Code int32
}

type embedIgnoredPointerBase struct {
	*Base `memorypack:"-"`
	Code  int32
}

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

func TestEmbedRejectsPointerEmbeddedAndDuplicateOrder(t *testing.T) {
	nilPtr := embedPointerBase{Base: nil, Code: 1}
	if _, err := memorypack.Serialize(&nilPtr); err == nil {
		t.Fatal("Serialize accepted nil pointer embedded struct")
	}
	var decodedNil embedPointerBase
	if err := memorypack.Deserialize([]byte{1, 1, 0, 0, 0}, &decodedNil); err == nil {
		t.Fatal("Deserialize accepted pointer embedded struct")
	}

	nonNilPtr := embedPointerBase{
		Base: &Base{Weight: 1.0},
		Code: 2,
	}
	if _, err := memorypack.Serialize(&nonNilPtr); err == nil {
		t.Fatal("Serialize accepted non-nil pointer embedded struct")
	}

	// Ignored pointer embedded struct is allowed.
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

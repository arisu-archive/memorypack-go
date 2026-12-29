package generator

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	memorypackImportPath = "github.com/arisu-archive/memorypack-go/v2"
	maxObjectFields      = 249
)

type codecKind int

const (
	codecValue codecKind = iota
	codecBool
	codecInt8
	codecUint8
	codecInt16
	codecUint16
	codecInt32
	codecUint32
	codecInt64
	codecUint64
	codecFloat64
	codecInt
	codecUint
	codecString
)

type targetSchema struct {
	name   string
	fields []fieldSchema
}

type fieldSchema struct {
	path     string
	selector string
	order    int
	codec    codecKind
	pos      token.Pos
}

type selectorStep struct {
	field    *types.Var
	fieldIdx int
}

type parsedField struct {
	field    *types.Var
	fieldIdx int
	tagVal   string
	flatten  bool
}

type structTagEntry struct {
	key    string
	qvalue string
	rest   string
}

type schemaCollector struct {
	targetPkg *types.Package
	rootName  string
	rootType  types.Type
	nextSlot  int
	fields    []fieldSchema
	fieldPos  []token.Pos
	err       error
}

type constraintCollector struct {
	loaded  *loadedPackage
	visited map[*types.TypeName]bool
	expr    constraint.Expr
}

func analyzeTargets(
	loaded *loadedPackage,
	typeNames []string,
	tagExpr constraint.Expr,
) ([]targetSchema, constraint.Expr, error) {
	targets := make([]targetSchema, 0, len(typeNames))
	cc := constraintCollector{
		loaded:  loaded,
		visited: make(map[*types.TypeName]bool),
		expr:    tagExpr,
	}
	for _, name := range typeNames {
		res, err := inspectTarget(loaded.pkg, name)
		if err != nil {
			return nil, nil, err
		}
		targets = append(targets, res.schema)
		cc.visitTypeName(res.typeName)
		for _, pos := range res.fieldPos {
			cc.addPos(pos)
		}
	}
	if err := checkShadowedPredeclared(loaded.pkg, targets); err != nil {
		return nil, nil, err
	}
	return targets, cc.expr, nil
}

func (cc *constraintCollector) visitTypeName(tn *types.TypeName) {
	if tn == nil || tn.Pkg() != cc.loaded.pkg || cc.visited[tn] {
		return
	}
	cc.visited[tn] = true
	cc.addPos(tn.Pos())
	ts, ok := cc.loaded.typeSpecs[tn]
	if !ok {
		return
	}
	ast.Inspect(ts.Type, func(n ast.Node) bool {
		ident, isIdent := n.(*ast.Ident)
		if !isIdent {
			return true
		}
		if used, isTN := cc.loaded.info.Uses[ident].(*types.TypeName); isTN && used.Pkg() == cc.loaded.pkg {
			cc.visitTypeName(used)
		}
		return true
	})
}

func (cc *constraintCollector) addPos(pos token.Pos) {
	if !pos.IsValid() || cc.loaded.fset == nil {
		return
	}
	if expr := constraintForPos(cc.loaded, pos); expr != nil {
		cc.expr = mergeConstraints(cc.expr, expr)
	}
}

func constraintForPos(loaded *loadedPackage, pos token.Pos) constraint.Expr {
	if expr, resolved := lookupFileConstraint(loaded, loaded.fset.PositionFor(pos, false).Filename); resolved {
		return expr
	}
	adjusted := loaded.fset.PositionFor(pos, true).Filename
	if adjusted == "" {
		return nil
	}
	clean := filepath.Clean(adjusted)
	if expr, ok := loaded.fileConstraints[clean]; ok {
		return expr
	}
	return loaded.fileConstraints[filepath.Base(clean)]
}

func lookupFileConstraint(loaded *loadedPackage, filename string) (constraint.Expr, bool) {
	if filename == "" {
		return nil, false
	}
	clean := filepath.Clean(filename)
	if expr, ok := loaded.fileConstraints[clean]; ok {
		return expr, true
	}
	if orig, ok := loaded.compiledToOrig[clean]; ok {
		return loaded.fileConstraints[orig], true
	}
	if sameDirectory(filepath.Dir(clean), loaded.pkgDir) {
		return loaded.fileConstraints[filepath.Base(clean)], true
	}
	return nil, false
}

func mergeConstraints(a, b constraint.Expr) constraint.Expr {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	var terms []constraint.Expr
	seen := make(map[string]struct{})
	appendAndTerms(a, &terms, seen)
	appendAndTerms(b, &terms, seen)
	if len(terms) == 0 {
		return nil
	}
	out := terms[0]
	for _, term := range terms[1:] {
		out = &constraint.AndExpr{X: out, Y: term}
	}
	return out
}

func appendAndTerms(expr constraint.Expr, out *[]constraint.Expr, seen map[string]struct{}) {
	if andExpr, ok := expr.(*constraint.AndExpr); ok {
		appendAndTerms(andExpr.X, out, seen)
		appendAndTerms(andExpr.Y, out, seen)
		return
	}
	key := expr.String()
	if _, dup := seen[key]; dup {
		return
	}
	seen[key] = struct{}{}
	*out = append(*out, expr)
}

func checkShadowedPredeclared(pkg *types.Package, targets []targetSchema) error {
	required := []string{"error", "int", "nil", "panic"}
	for _, target := range targets {
		if len(target.fields) > 0 {
			required = append(required, "string")
			break
		}
	}
	for _, ident := range required {
		if pkg.Scope().Lookup(ident) != nil {
			return fmt.Errorf(
				"package %s shadows predeclared identifier %q required by generated code",
				pkg.Name(),
				ident,
			)
		}
	}
	return nil
}

type analyzedTarget struct {
	schema   targetSchema
	typeName *types.TypeName
	fieldPos []token.Pos
}

func inspectTarget(pkg *types.Package, name string) (analyzedTarget, error) {
	obj := pkg.Scope().Lookup(name)
	if obj == nil {
		return analyzedTarget{}, fmt.Errorf("type %s not found in package %s", name, pkg.Name())
	}
	typeName, ok := obj.(*types.TypeName)
	if !ok {
		return analyzedTarget{}, fmt.Errorf("%s in package %s is not a type", name, pkg.Name())
	}
	if typeName.IsAlias() {
		return analyzedTarget{}, fmt.Errorf("type %s is a type alias; only defined ordinary structs are supported", name)
	}
	named, ok := typeName.Type().(*types.Named)
	if !ok {
		return analyzedTarget{}, fmt.Errorf("type %s is not a named struct type", name)
	}
	if named.TypeParams().Len() > 0 {
		return analyzedTarget{}, fmt.Errorf("generic type %s is not supported", name)
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return analyzedTarget{}, fmt.Errorf("type %s must be a struct", name)
	}
	if err := checkOrdinaryStruct(name, named); err != nil {
		return analyzedTarget{}, err
	}
	collector := schemaCollector{
		targetPkg: pkg,
		rootName:  name,
		rootType:  named,
	}
	collector.collect(st, nil, "")
	if collector.err != nil {
		return analyzedTarget{}, collector.err
	}
	slices.SortFunc(collector.fields, func(a, b fieldSchema) int {
		return cmp.Compare(a.order, b.order)
	})
	for i, field := range collector.fields {
		if i > 0 && collector.fields[i-1].order == field.order {
			return analyzedTarget{}, fmt.Errorf("duplicate memorypack order %d on %s", field.order, name)
		}
	}
	if len(collector.fields) > maxObjectFields {
		return analyzedTarget{}, fmt.Errorf("too many fields in %s: %d (max %d)", name, len(collector.fields), maxObjectFields)
	}
	return analyzedTarget{
		schema: targetSchema{
			name:   name,
			fields: collector.fields,
		},
		typeName: typeName,
		fieldPos: collector.fieldPos,
	}, nil
}

func checkOrdinaryStruct(name string, named *types.Named) error {
	if isUnmanaged(named) {
		return fmt.Errorf("type %s implements Unmanaged and already uses a dedicated wire format", name)
	}
	if isVersionTolerant(named) {
		return fmt.Errorf("type %s implements VersionTolerant and already uses a dedicated wire format", name)
	}
	if implementsMarshaler(named) || implementsUnmarshaler(named) {
		return fmt.Errorf("type %s implements a custom MemoryPack formatter and already uses a dedicated wire format", name)
	}
	return nil
}

func (c *schemaCollector) collect(st *types.Struct, steps []selectorStep, namePrefix string) {
	parsed := make([]parsedField, 0, st.NumFields())
	for i := range st.NumFields() {
		field := st.Field(i)
		fullPath := joinFieldPath(namePrefix, field.Name())
		tagVal, err := parseMemoryPackTag(st.Tag(i))
		if err != nil {
			c.err = fmt.Errorf("%s.%s: %w", c.rootName, fullPath, err)
			return
		}
		parsed = append(parsed, parsedField{
			field:    field,
			fieldIdx: i,
			tagVal:   tagVal,
			flatten:  shouldFlatten(field, tagVal),
		})
	}
	// Pass 1: recursively flatten anonymous base structs in base-first order.
	for _, pf := range parsed {
		if c.err != nil {
			return
		}
		if !pf.flatten {
			continue
		}
		embeddedStruct, ok := pf.field.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		c.fieldPos = append(c.fieldPos, pf.field.Pos())
		nextSteps := appendStep(steps, selectorStep{field: pf.field, fieldIdx: pf.fieldIdx})
		c.collect(embeddedStruct, nextSteps, joinFieldPath(namePrefix, pf.field.Name()))
	}
	// Pass 2: visit non-flattened fields in declaration order.
	for _, pf := range parsed {
		if c.err != nil {
			return
		}
		if pf.flatten {
			continue
		}
		nextSteps := appendStep(steps, selectorStep{field: pf.field, fieldIdx: pf.fieldIdx})
		c.visitOwnField(pf, nextSteps, joinFieldPath(namePrefix, pf.field.Name()))
	}
}

func (c *schemaCollector) visitOwnField(pf parsedField, steps []selectorStep, fullPath string) {
	slot := c.nextSlot
	c.nextSlot++
	if pf.tagVal == "-" || !pf.field.Exported() {
		return
	}
	order := slot
	if pf.tagVal != "" {
		parsed, err := strconv.Atoi(pf.tagVal)
		if err != nil || parsed < 0 {
			c.err = fmt.Errorf("invalid memorypack order %q on %s.%s", pf.tagVal, c.rootName, fullPath)
			return
		}
		order = parsed
	}
	selector, err := buildSelector(c.targetPkg, c.rootType, steps, fullPath)
	if err != nil {
		c.err = fmt.Errorf("%s.%s: %w", c.rootName, fullPath, err)
		return
	}
	c.fieldPos = append(c.fieldPos, pf.field.Pos())
	c.fields = append(c.fields, fieldSchema{
		path:     fullPath,
		selector: selector,
		order:    order,
		codec:    classifyField(c.targetPkg, pf.field.Type()),
		pos:      pf.field.Pos(),
	})
}

func parseMemoryPackTag(rawTag string) (string, error) {
	tag := rawTag
	seen := false
	value := ""
	for {
		tag = strings.TrimLeft(tag, " ")
		if tag == "" {
			return value, nil
		}
		entry, err := scanStructTagEntry(tag)
		if err != nil {
			if strings.Contains(tag, "memorypack") {
				return "", fmt.Errorf("malformed memorypack struct tag %q: %w", rawTag, err)
			}
			return value, nil
		}
		if entry.key == "memorypack" {
			val, valErr := unquoteMemoryPackTag(rawTag, entry.qvalue, seen)
			if valErr != nil {
				return "", valErr
			}
			seen = true
			value = val
		}
		if entry.rest != "" && entry.rest[0] != ' ' {
			if entry.key == "memorypack" || strings.Contains(entry.rest, "memorypack") {
				return "", fmt.Errorf("malformed memorypack struct tag %q: missing space separator", rawTag)
			}
			return value, nil
		}
		tag = entry.rest
	}
}

func unquoteMemoryPackTag(rawTag, qvalue string, seen bool) (string, error) {
	if seen {
		return "", fmt.Errorf("duplicate memorypack struct tag in %q", rawTag)
	}
	unquoted, err := strconv.Unquote(qvalue)
	if err != nil {
		return "", fmt.Errorf("malformed memorypack struct tag %q: %w", rawTag, err)
	}
	return unquoted, nil
}

func scanStructTagEntry(tag string) (structTagEntry, error) {
	i := 0
	for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
		i++
	}
	if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
		return structTagEntry{}, errors.New("expected key:\"value\" syntax")
	}
	valStart := i + 1
	j := valStart + 1
	for j < len(tag) && tag[j] != '"' {
		if tag[j] == '\\' {
			j++
		}
		j++
	}
	if j >= len(tag) {
		return structTagEntry{}, errors.New("unterminated quoted tag value")
	}
	return structTagEntry{
		key:    tag[:i],
		qvalue: tag[valStart : j+1],
		rest:   tag[j+1:],
	}, nil
}

func buildSelector(targetPkg *types.Package, rootType types.Type, steps []selectorStep, fullPath string) (string, error) {
	parts := make([]string, 0, len(steps))
	curType := rootType
	for i := 0; i < len(steps); {
		step := steps[i]
		if step.field.Exported() || step.field.Pkg() == targetPkg {
			parts = append(parts, step.field.Name())
			curType = step.field.Type()
			i++
			continue
		}
		// Skip inaccessible unexported embedded structs from other packages only
		// when Go field promotion resolves to the exact same full index chain.
		nextIdx := findPromotedStep(targetPkg, curType, steps, i)
		if nextIdx < 0 {
			return "", fmt.Errorf("field %s is inaccessible behind an unexported embedded struct from another package", fullPath)
		}
		parts = append(parts, steps[nextIdx].field.Name())
		curType = steps[nextIdx].field.Type()
		i = nextIdx + 1
	}
	return strings.Join(parts, "."), nil
}

func findPromotedStep(targetPkg *types.Package, curType types.Type, steps []selectorStep, start int) int {
	wantIndex := make([]int, 0, len(steps)-start)
	for j := start; j < len(steps); j++ {
		cand := steps[j].field
		wantIndex = append(wantIndex, steps[j].fieldIdx)
		if j == start || (!cand.Exported() && cand.Pkg() != targetPkg) {
			continue
		}
		obj, gotIndex, indirect := types.LookupFieldOrMethod(curType, false, targetPkg, cand.Name())
		if obj == cand && !indirect && slices.Equal(gotIndex, wantIndex) {
			return j
		}
	}
	return -1
}

// classifyField specializes only exact predeclared built-in scalar types whose
// wire behavior is bit-identical to reflection and cannot gain custom methods
// or change width without a compile error. Defined types (e.g. type Key int32)
// and float32 (whose reflection path passes through float64, quieting sNaN)
// delegate to WriteValue/ReadValue.
func classifyField(targetPkg *types.Package, fieldType types.Type) codecKind {
	basic, ok := types.Unalias(fieldType).(*types.Basic)
	if !ok {
		return codecValue
	}
	codec, ok := basicCodecKind(basic.Kind())
	if !ok {
		return codecValue
	}
	if codecShadowedByPackage(targetPkg, codec) {
		return codecValue
	}
	return codec
}

func codecShadowedByPackage(pkg *types.Package, codec codecKind) bool {
	scope := pkg.Scope()
	switch codec {
	case codecInt8:
		return scope.Lookup("int8") != nil || scope.Lookup("byte") != nil
	case codecInt:
		return scope.Lookup("int") != nil || scope.Lookup("int64") != nil
	case codecUint:
		return scope.Lookup("uint") != nil || scope.Lookup("uint64") != nil
	case codecString:
		return scope.Lookup("len") != nil
	default:
		return false
	}
}

func basicCodecKind(kind types.BasicKind) (codecKind, bool) {
	switch kind {
	case types.Bool:
		return codecBool, true
	case types.Int8:
		return codecInt8, true
	case types.Uint8:
		return codecUint8, true
	case types.Int16:
		return codecInt16, true
	case types.Uint16:
		return codecUint16, true
	case types.Int32:
		return codecInt32, true
	case types.Uint32:
		return codecUint32, true
	case types.Int64:
		return codecInt64, true
	case types.Uint64:
		return codecUint64, true
	case types.Float64:
		return codecFloat64, true
	case types.Int:
		return codecInt, true
	case types.Uint:
		return codecUint, true
	case types.String:
		return codecString, true
	default:
		return codecValue, false
	}
}

func shouldFlatten(field *types.Var, tagVal string) bool {
	if !field.Embedded() || tagVal != "" {
		return false
	}
	if _, ok := field.Type().Underlying().(*types.Struct); !ok {
		return false
	}
	if implementsCustomFormatter(field.Type()) {
		return false
	}
	return !isUnmanaged(field.Type())
}

func isUnmanaged(t types.Type) bool {
	return hasPointerMethod(t, "MemoryPackUnmanaged", func(sig *types.Signature) bool {
		return !sig.Variadic() && sig.Params().Len() == 0 && sig.Results().Len() == 0
	})
}

func isVersionTolerant(t types.Type) bool {
	return hasPointerMethod(t, "MemoryPackVersionTolerant", func(sig *types.Signature) bool {
		return !sig.Variadic() && sig.Params().Len() == 0 && sig.Results().Len() == 0
	})
}

func implementsCustomFormatter(t types.Type) bool {
	return implementsMarshaler(t) || implementsUnmarshaler(t)
}

func implementsMarshaler(t types.Type) bool {
	return hasPointerMethod(t, "MarshalMemoryPack", func(sig *types.Signature) bool {
		return !sig.Variadic() &&
			sig.Params().Len() == 1 &&
			sig.Results().Len() == 1 &&
			isMemoryPackPtr(sig.Params().At(0).Type(), "Writer") &&
			isErrorType(sig.Results().At(0).Type())
	})
}

func implementsUnmarshaler(t types.Type) bool {
	return hasPointerMethod(t, "UnmarshalMemoryPack", func(sig *types.Signature) bool {
		return !sig.Variadic() &&
			sig.Params().Len() == 1 &&
			sig.Results().Len() == 1 &&
			isMemoryPackPtr(sig.Params().At(0).Type(), "Reader") &&
			isErrorType(sig.Results().At(0).Type())
	})
}

func hasPointerMethod(t types.Type, methodName string, match func(*types.Signature) bool) bool {
	if _, isPtr := types.Unalias(t).(*types.Pointer); isPtr {
		return false
	}
	ms := types.NewMethodSet(types.NewPointer(t))
	sel := ms.Lookup(nil, methodName)
	if sel == nil {
		return false
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	return match(sig)
}

func isMemoryPackPtr(t types.Type, typeName string) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == memorypackImportPath && obj.Name() == typeName
}

func isErrorType(t types.Type) bool {
	return types.Identical(types.Unalias(t), types.Universe.Lookup("error").Type())
}

func appendStep(prefix []selectorStep, step selectorStep) []selectorStep {
	out := make([]selectorStep, len(prefix)+1)
	copy(out, prefix)
	out[len(prefix)] = step
	return out
}

func joinFieldPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

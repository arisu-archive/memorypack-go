package generator

import (
	"bytes"
	"fmt"
	"go/build/constraint"
	"go/format"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

type importEntry struct {
	path        string
	defaultName string
	alias       string
}

type renderContext struct {
	pkg          *types.Package
	isSelfPkg    bool
	usedNames    map[string]bool
	imports      map[string]*importEntry
	mpPrefix     string
	errorsAlias  string
	mathAlias    string
	utf8Alias    string
	wParam       string
	rParam       string
	vParam       string
	countParam   string
	errVar       string
	writeFnNames map[string]string
	readFnNames  map[string]string
}

func renderFile(pkg *types.Package, targets []targetSchema, buildExpr constraint.Expr) ([]byte, error) {
	rc := newRenderContext(pkg, targets)
	var buf bytes.Buffer
	buf.WriteString(generatedHeader + "\n\n")
	if buildExpr != nil {
		fmt.Fprintf(&buf, "//go:build %s\n\n", buildExpr.String())
	}
	fmt.Fprintf(&buf, "package %s\n\n", pkg.Name())
	rc.writeImports(&buf)
	rc.writeInit(&buf, targets)
	for _, target := range targets {
		rc.writeEncoder(&buf, target)
		rc.writeDecoder(&buf, target)
	}
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w", err)
	}
	return formatted, nil
}

func newRenderContext(pkg *types.Package, targets []targetSchema) *renderContext {
	used := make(map[string]bool)
	for _, name := range pkg.Scope().Names() {
		used[name] = true
	}
	rc := &renderContext{
		pkg:          pkg,
		isSelfPkg:    pkg.Path() == memorypackImportPath,
		usedNames:    used,
		imports:      make(map[string]*importEntry),
		writeFnNames: make(map[string]string, len(targets)),
		readFnNames:  make(map[string]string, len(targets)),
	}
	rc.wParam = rc.reserveName("w")
	rc.rParam = rc.reserveName("r")
	rc.vParam = rc.reserveName("v")
	rc.countParam = rc.reserveName("count")
	rc.errVar = rc.reserveName("err")
	if !rc.isSelfPkg {
		alias := rc.addImport(memorypackImportPath, "memorypack")
		rc.mpPrefix = alias + "."
	}
	for _, target := range targets {
		rc.writeFnNames[target.name] = rc.reserveName("_memorypackWrite_" + target.name)
		rc.readFnNames[target.name] = rc.reserveName("_memorypackRead_" + target.name)
		for _, field := range target.fields {
			rc.collectFieldImports(field)
		}
	}
	return rc
}

func (rc *renderContext) collectFieldImports(field fieldSchema) {
	switch field.codec {
	case codecString:
		rc.errorsAlias = rc.addImport("errors", "errors")
		rc.mathAlias = rc.addImport("math", "math")
		rc.utf8Alias = rc.addImport("unicode/utf8", "utf8")
	case codecInt, codecUint:
		rc.errorsAlias = rc.addImport("errors", "errors")
	default:
	}
}

func (rc *renderContext) addImport(path, defaultName string) string {
	if existing, ok := rc.imports[path]; ok {
		return existing.alias
	}
	alias := rc.reserveName(defaultName)
	rc.imports[path] = &importEntry{
		path:        path,
		defaultName: defaultName,
		alias:       alias,
	}
	return alias
}

func (rc *renderContext) reserveName(base string) string {
	name := base
	for i := 1; rc.usedNames[name]; i++ {
		name = base + strconv.Itoa(i)
	}
	rc.usedNames[name] = true
	return name
}

func (rc *renderContext) writeImports(buf *bytes.Buffer) {
	if len(rc.imports) == 0 {
		return
	}
	var stdlib, thirdParty, local []*importEntry
	for _, entry := range rc.imports {
		switch {
		case entry.path == memorypackImportPath || strings.HasPrefix(entry.path, memorypackImportPath+"/"):
			local = append(local, entry)
		case !strings.Contains(entry.path, "."):
			stdlib = append(stdlib, entry)
		default:
			thirdParty = append(thirdParty, entry)
		}
	}
	sortEntries := func(entries []*importEntry) {
		slices.SortFunc(entries, func(a, b *importEntry) int {
			return strings.Compare(a.path, b.path)
		})
	}
	sortEntries(stdlib)
	sortEntries(thirdParty)
	sortEntries(local)

	buf.WriteString("import (\n")
	groups := [][]*importEntry{stdlib, thirdParty, local}
	wroteGroup := false
	for _, group := range groups {
		if len(group) == 0 {
			continue
		}
		if wroteGroup {
			buf.WriteByte('\n')
		}
		for _, entry := range group {
			if entry.alias != entry.defaultName {
				fmt.Fprintf(buf, "\t%s %q\n", entry.alias, entry.path)
			} else {
				fmt.Fprintf(buf, "\t%q\n", entry.path)
			}
		}
		wroteGroup = true
	}
	buf.WriteString(")\n\n")
}

func (rc *renderContext) writeInit(buf *bytes.Buffer, targets []targetSchema) {
	buf.WriteString("func init() {\n")
	for _, target := range targets {
		pathsExpr := "nil"
		if len(target.fields) > 0 {
			quoted := make([]string, len(target.fields))
			for i, field := range target.fields {
				quoted[i] = strconv.Quote(field.path)
			}
			pathsExpr = "[]string{" + strings.Join(quoted, ", ") + "}"
		}
		fmt.Fprintf(
			buf,
			"\tif %s := %sRegisterGenerated[%s](%s, %s, %s); %s != nil {\n\t\tpanic(%s)\n\t}\n",
			rc.errVar,
			rc.mpPrefix,
			target.name,
			pathsExpr,
			rc.writeFnNames[target.name],
			rc.readFnNames[target.name],
			rc.errVar,
			rc.errVar,
		)
	}
	buf.WriteString("}\n\n")
}

func (rc *renderContext) writeEncoder(buf *bytes.Buffer, target targetSchema) {
	fnName := rc.writeFnNames[target.name]
	if len(target.fields) == 0 {
		fmt.Fprintf(buf, "func %s(_ *%sWriter, _ *%s) error {\n\treturn nil\n}\n\n", fnName, rc.mpPrefix, target.name)
		return
	}
	fmt.Fprintf(buf, "func %s(%s *%sWriter, %s *%s) error {\n", fnName, rc.wParam, rc.mpPrefix, rc.vParam, target.name)
	for i, field := range target.fields {
		rc.writeEncodeField(buf, i, field)
	}
	buf.WriteString("\treturn nil\n}\n\n")
}

func (rc *renderContext) writeEncodeField(buf *bytes.Buffer, idx int, field fieldSchema) {
	sel := rc.vParam + "." + field.selector
	w := rc.wParam
	switch field.codec {
	case codecBool:
		fmt.Fprintf(buf, "\t%s.WriteBool(%s)\n", w, sel)
	case codecInt8:
		tmp := rc.localVarName(idx)
		fmt.Fprintf(buf, "\tvar %s int8 = %s\n\t%s.WriteByte(byte(%s))\n", tmp, sel, w, tmp)
	case codecUint8:
		fmt.Fprintf(buf, "\t%s.WriteByte(%s)\n", w, sel)
	case codecInt16:
		fmt.Fprintf(buf, "\t%s.WriteInt16(%s)\n", w, sel)
	case codecUint16:
		fmt.Fprintf(buf, "\t%s.WriteUint16(%s)\n", w, sel)
	case codecInt32:
		fmt.Fprintf(buf, "\t%s.WriteInt32(%s)\n", w, sel)
	case codecUint32:
		fmt.Fprintf(buf, "\t%s.WriteUint32(%s)\n", w, sel)
	case codecInt64:
		fmt.Fprintf(buf, "\t%s.WriteInt64(%s)\n", w, sel)
	case codecUint64:
		fmt.Fprintf(buf, "\t%s.WriteUint64(%s)\n", w, sel)
	case codecFloat64:
		fmt.Fprintf(buf, "\t%s.WriteFloat64(%s)\n", w, sel)
	case codecInt:
		tmp := rc.localVarName(idx)
		fmt.Fprintf(buf, "\tvar %s int = %s\n\t%s.WriteInt64(int64(%s))\n", tmp, sel, w, tmp)
	case codecUint:
		tmp := rc.localVarName(idx)
		fmt.Fprintf(buf, "\tvar %s uint = %s\n\t%s.WriteUint64(uint64(%s))\n", tmp, sel, w, tmp)
	case codecString:
		fmt.Fprintf(
			buf,
			"\tif !%s.ValidString(%s) || len(%s) > %s.MaxInt32 {\n\t\treturn %s.New(\"invalid or oversized UTF-8 string\")\n\t}\n\t%s.WriteString(%s)\n",
			rc.utf8Alias,
			sel,
			sel,
			rc.mathAlias,
			rc.errorsAlias,
			w,
			sel,
		)
	default:
		fmt.Fprintf(buf, "\tif %s := %s.WriteValue(&%s); %s != nil {\n\t\treturn %s\n\t}\n", rc.errVar, w, sel, rc.errVar, rc.errVar)
	}
}

func (rc *renderContext) writeDecoder(buf *bytes.Buffer, target targetSchema) {
	fnName := rc.readFnNames[target.name]
	if len(target.fields) == 0 {
		fmt.Fprintf(buf, "func %s(_ *%sReader, _ *%s, _ int) error {\n\treturn nil\n}\n\n", fnName, rc.mpPrefix, target.name)
		return
	}
	fmt.Fprintf(buf, "func %s(%s *%sReader, %s *%s, %s int) error {\n\tvar %s error\n", fnName, rc.rParam, rc.mpPrefix, rc.vParam, target.name, rc.countParam, rc.errVar)
	for i, field := range target.fields {
		fmt.Fprintf(buf, "\tif %s <= %d {\n\t\treturn nil\n\t}\n", rc.countParam, i)
		rc.writeDecodeField(buf, i, field)
	}
	buf.WriteString("\treturn nil\n}\n\n")
}

func (rc *renderContext) writeDecodeField(buf *bytes.Buffer, idx int, field fieldSchema) {
	sel := rc.vParam + "." + field.selector
	if field.codec == codecValue {
		fmt.Fprintf(buf, "\tif %s = %s.ReadValue(&%s); %s != nil {\n\t\treturn %s\n\t}\n", rc.errVar, rc.rParam, sel, rc.errVar, rc.errVar)
		return
	}
	tmp := rc.localVarName(idx)
	readCall := readMethodForCodec(field.codec)
	fmt.Fprintf(buf, "\t%s, %s := %s.%s()\n\tif %s != nil {\n\t\treturn %s\n\t}\n", tmp, rc.errVar, rc.rParam, readCall, rc.errVar, rc.errVar)
	switch field.codec {
	case codecInt:
		fmt.Fprintf(
			buf,
			"\tif int64(int(%s)) != %s {\n\t\treturn %s.New(\"integer overflows int\")\n\t}\n",
			tmp,
			tmp,
			rc.errorsAlias,
		)
	case codecUint:
		fmt.Fprintf(
			buf,
			"\tif uint64(uint(%s)) != %s {\n\t\treturn %s.New(\"integer overflows uint\")\n\t}\n",
			tmp,
			tmp,
			rc.errorsAlias,
		)
	default:
	}
	fmt.Fprintf(buf, "\t%s = %s\n", sel, assignExpr(tmp, field.codec))
}

func (rc *renderContext) localVarName(idx int) string {
	name := "f" + strconv.Itoa(idx)
	for rc.usedNames[name] {
		name += "_"
	}
	return name
}

func assignExpr(tmp string, codec codecKind) string {
	switch codec {
	case codecInt8:
		return fmt.Sprintf("int8(%s)", tmp)
	case codecInt:
		return fmt.Sprintf("int(%s)", tmp)
	case codecUint:
		return fmt.Sprintf("uint(%s)", tmp)
	default:
		return tmp
	}
}

func readMethodForCodec(codec codecKind) string {
	switch codec {
	case codecBool:
		return "ReadBool"
	case codecInt8, codecUint8:
		return "ReadByte"
	case codecInt16:
		return "ReadInt16"
	case codecUint16:
		return "ReadUint16"
	case codecInt32:
		return "ReadInt32"
	case codecUint32:
		return "ReadUint32"
	case codecInt64, codecInt:
		return "ReadInt64"
	case codecUint64, codecUint:
		return "ReadUint64"
	case codecFloat64:
		return "ReadFloat64"
	case codecString:
		return "ReadString"
	default:
		return ""
	}
}

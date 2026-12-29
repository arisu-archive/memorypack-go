package generator

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const goFlagJSON = "-json"

type loadOptions struct {
	dir         string
	tags        string
	outPath     string
	outputOwned bool
}

type loadedPackage struct {
	pkg             *types.Package
	fset            *token.FileSet
	info            *types.Info
	typeSpecs       map[*types.TypeName]*ast.TypeSpec
	pkgDir          string
	fileConstraints map[string]constraint.Expr
	compiledToOrig  map[string]string
}

type goListPackage struct {
	Dir             string            `json:"Dir"`
	ImportPath      string            `json:"ImportPath"`
	Name            string            `json:"Name"`
	GoFiles         []string          `json:"GoFiles"`
	CgoFiles        []string          `json:"CgoFiles"`
	CompiledGoFiles []string          `json:"CompiledGoFiles"`
	IgnoredGoFiles  []string          `json:"IgnoredGoFiles"`
	ImportMap       map[string]string `json:"ImportMap"`
	Export          string            `json:"Export"`
	Error           *goListError      `json:"Error"`
}

type goListError struct {
	Pos string `json:"Pos"`
	Err string `json:"Err"`
}

type listRequest struct {
	dir         string
	tags        string
	overlayPath string
	compiled    bool
}

type importerInput struct {
	meta       *goListPackage
	rawImports []string
	tags       string
}

type goTargetEnv struct {
	goos   string
	goarch string
}

type exportImporter struct {
	gc        types.Importer
	importMap map[string]string
}

func (e *exportImporter) Import(path string) (*types.Package, error) {
	return e.ImportFrom(path, "", 0)
}

func (e *exportImporter) ImportFrom(path, _ string, _ types.ImportMode) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	canonical := path
	if mapped, ok := e.importMap[path]; ok {
		canonical = mapped
	}
	pkg, err := e.gc.Import(canonical)
	if err != nil {
		return nil, fmt.Errorf("import %q: %w", path, err)
	}
	return pkg, nil
}

func loadPackage(ctx context.Context, opts loadOptions) (*loadedPackage, error) {
	overlayPath, cleanup, err := createOverlay(opts.outPath, "", opts.outputOwned)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	meta, err := runPackageList(ctx, listRequest{
		dir:         opts.dir,
		tags:        opts.tags,
		overlayPath: overlayPath,
	})
	if err != nil {
		return nil, err
	}
	if err = validateListMetadata(meta, opts.dir); err != nil {
		return nil, err
	}
	targetEnv, err := readGoTargetEnv(ctx, meta.Dir)
	if err != nil {
		return nil, err
	}
	sourceFiles, err := selectSourceFiles(ctx, meta, opts.tags, overlayPath)
	if err != nil {
		return nil, err
	}
	fileConstraints, err := readSourceConstraints(meta, targetEnv)
	if err != nil {
		return nil, err
	}
	compiledToOrig := mapCompiledCgoFiles(meta, sourceFiles)

	fset := token.NewFileSet()
	astFiles, rawImports, err := parsePackageFiles(fset, meta.Dir, sourceFiles)
	if err != nil {
		return nil, err
	}
	imp, err := buildImporter(ctx, fset, importerInput{
		meta:       meta,
		rawImports: rawImports,
		tags:       opts.tags,
	})
	if err != nil {
		return nil, err
	}
	info := &types.Info{
		Defs: make(map[*ast.Ident]types.Object),
		Uses: make(map[*ast.Ident]types.Object),
	}
	conf := types.Config{
		Importer: imp,
		Sizes:    types.SizesFor("gc", targetEnv.goarch),
	}
	pkg, err := conf.Check(meta.ImportPath, fset, astFiles, info)
	if err != nil {
		return nil, fmt.Errorf("type-check %s: %w", meta.ImportPath, err)
	}
	return &loadedPackage{
		pkg:             pkg,
		fset:            fset,
		info:            info,
		typeSpecs:       indexTypeSpecs(astFiles, info),
		pkgDir:          meta.Dir,
		fileConstraints: fileConstraints,
		compiledToOrig:  compiledToOrig,
	}, nil
}

func validateActiveOutput(ctx context.Context, norm normalizedOptions, content []byte) error {
	contentTmp, err := os.CreateTemp("", "memorypackgen-probe-*.go")
	if err != nil {
		return fmt.Errorf("create output probe file: %w", err)
	}
	contentPath := contentTmp.Name()
	defer func() { _ = os.Remove(contentPath) }()
	if _, err = contentTmp.Write(content); err != nil {
		_ = contentTmp.Close()
		return fmt.Errorf("write output probe file: %w", err)
	}
	if err = contentTmp.Close(); err != nil {
		return fmt.Errorf("close output probe file: %w", err)
	}

	overlayPath, cleanup, err := createOverlay(norm.outPath, contentPath, true)
	if err != nil {
		return err
	}
	defer cleanup()

	probeMeta, err := runPackageList(ctx, listRequest{
		dir:         norm.dir,
		tags:        norm.tags,
		overlayPath: overlayPath,
	})
	if err != nil {
		return fmt.Errorf("validate output file %s: %w", filepath.Base(norm.outPath), err)
	}
	if probeMeta.Error != nil {
		return fmt.Errorf("output file %s is invalid in target package: %s", filepath.Base(norm.outPath), probeMeta.Error.Err)
	}
	base := filepath.Base(norm.outPath)
	if !slices.Contains(probeMeta.GoFiles, base) {
		return fmt.Errorf(
			"output file %s is not an active Go source file under the current build configuration",
			base,
		)
	}
	return nil
}

func createOverlay(outPath, replacement string, enabled bool) (string, func(), error) {
	noop := func() {}
	if !enabled {
		return "", noop, nil
	}
	replacements := map[string]string{
		filepath.Clean(outPath): replacement,
	}
	if realDir, err := filepath.EvalSymlinks(filepath.Dir(outPath)); err == nil {
		replacements[filepath.Join(realDir, filepath.Base(outPath))] = replacement
	}
	payload, err := json.Marshal(struct {
		Replace map[string]string `json:"Replace"`
	}{Replace: replacements})
	if err != nil {
		return "", noop, fmt.Errorf("encode go list overlay: %w", err)
	}
	tmp, err := os.CreateTemp("", "memorypackgen-overlay-*.json")
	if err != nil {
		return "", noop, fmt.Errorf("create go list overlay: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err = tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", noop, fmt.Errorf("write go list overlay: %w", err)
	}
	if err = tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", noop, fmt.Errorf("close go list overlay: %w", err)
	}
	return tmpPath, func() { _ = os.Remove(tmpPath) }, nil
}

func readGoTargetEnv(ctx context.Context, dir string) (goTargetEnv, error) {
	out, err := runGoCmd(ctx, dir, []string{"env", goFlagJSON, "GOOS", "GOARCH"})
	if err != nil {
		return goTargetEnv{}, fmt.Errorf("read target go env: %w", err)
	}
	var env struct {
		GOOS   string `json:"GOOS"`
		GOARCH string `json:"GOARCH"`
	}
	if err = json.Unmarshal(out, &env); err != nil {
		return goTargetEnv{}, fmt.Errorf("decode go env output: %w", err)
	}
	if env.GOOS == "" || env.GOARCH == "" {
		return goTargetEnv{}, errors.New("go env returned empty GOOS or GOARCH")
	}
	return goTargetEnv{goos: env.GOOS, goarch: env.GOARCH}, nil
}

func runPackageList(ctx context.Context, req listRequest) (*goListPackage, error) {
	args := []string{"list", "-e", goFlagJSON}
	if req.compiled {
		args = append(args, "-compiled")
	}
	if req.overlayPath != "" {
		args = append(args, "-overlay="+req.overlayPath)
	}
	if req.tags != "" {
		args = append(args, "-tags="+req.tags)
	}
	args = append(args, ".")
	out, err := runGoCmd(ctx, req.dir, args)
	if err != nil {
		return nil, err
	}
	var pkg goListPackage
	if err = json.Unmarshal(out, &pkg); err != nil {
		return nil, fmt.Errorf("decode go list output: %w", err)
	}
	return &pkg, nil
}

func validateListMetadata(meta *goListPackage, dir string) error {
	if meta.Error != nil {
		return fmt.Errorf("load package in %s: %s", dir, meta.Error.Err)
	}
	if meta.Name == "" || meta.ImportPath == "" {
		return fmt.Errorf("no Go package found in %s", dir)
	}
	if len(meta.GoFiles) == 0 && len(meta.CgoFiles) == 0 {
		return fmt.Errorf("no non-generated Go source files found in %s", dir)
	}
	return nil
}

func selectSourceFiles(ctx context.Context, meta *goListPackage, tags, overlayPath string) ([]string, error) {
	if len(meta.CgoFiles) == 0 {
		return meta.GoFiles, nil
	}
	compiled, err := runPackageList(ctx, listRequest{
		dir:         meta.Dir,
		tags:        tags,
		overlayPath: overlayPath,
		compiled:    true,
	})
	if err != nil {
		return nil, fmt.Errorf("preprocess cgo package %s: %w", meta.ImportPath, err)
	}
	if compiled.Error != nil {
		return nil, fmt.Errorf("preprocess cgo package %s: %s", meta.ImportPath, compiled.Error.Err)
	}
	if len(compiled.CompiledGoFiles) == 0 {
		return nil, fmt.Errorf("cgo package %s produced no compiled Go files for analysis", meta.ImportPath)
	}
	for k, v := range compiled.ImportMap {
		if meta.ImportMap == nil {
			meta.ImportMap = make(map[string]string)
		}
		meta.ImportMap[k] = v
	}
	return compiled.CompiledGoFiles, nil
}

func readSourceConstraints(meta *goListPackage, env goTargetEnv) (map[string]constraint.Expr, error) {
	result := make(map[string]constraint.Expr, len(meta.GoFiles)+len(meta.CgoFiles))
	add := func(name string, isCgo bool) error {
		full := filepath.Clean(filepath.Join(meta.Dir, name))
		expr, err := parseExplicitBuildConstraint(full)
		if err != nil {
			return err
		}
		expr = mergeConstraints(expr, implicitFilenameConstraint(name, env))
		if isCgo {
			expr = mergeConstraints(expr, &constraint.TagExpr{Tag: "cgo"})
		}
		if expr != nil {
			result[full] = expr
			result[name] = expr
		}
		return nil
	}
	for _, name := range meta.GoFiles {
		if err := add(name, false); err != nil {
			return nil, err
		}
	}
	for _, name := range meta.CgoFiles {
		if err := add(name, true); err != nil {
			return nil, err
		}
	}
	return result, nil
}

type headerConstraints struct {
	goBuild   constraint.Expr
	plusBuild constraint.Expr
}

func parseExplicitBuildConstraint(path string) (constraint.Expr, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse build constraints in %s: %w", path, err)
	}
	pkgLine := fset.PositionFor(file.Package, false).Line
	var combined headerConstraints
	for _, cg := range file.Comments {
		if cg.End() >= file.Package {
			break
		}
		attachedToPkg := fset.PositionFor(cg.End(), false).Line+1 >= pkgLine
		group, cgErr := parseHeaderCommentGroup(path, cg, attachedToPkg)
		if cgErr != nil {
			return nil, cgErr
		}
		if group.goBuild != nil {
			combined.goBuild = group.goBuild
		}
		combined.plusBuild = mergeConstraints(combined.plusBuild, group.plusBuild)
	}
	if combined.goBuild != nil {
		return combined.goBuild, nil
	}
	return combined.plusBuild, nil
}

func parseHeaderCommentGroup(path string, cg *ast.CommentGroup, attachedToPkg bool) (headerConstraints, error) {
	var out headerConstraints
	for _, c := range cg.List {
		if !strings.HasPrefix(c.Text, "//") {
			continue
		}
		if constraint.IsGoBuild(c.Text) {
			parsed, err := constraint.Parse(c.Text)
			if err != nil {
				return headerConstraints{}, fmt.Errorf("parse build constraint in %s: %w", path, err)
			}
			out.goBuild = parsed
			continue
		}
		if !attachedToPkg && constraint.IsPlusBuild(c.Text) {
			parsed, err := constraint.Parse(c.Text)
			if err != nil {
				return headerConstraints{}, fmt.Errorf("parse legacy build constraint in %s: %w", path, err)
			}
			out.plusBuild = mergeConstraints(out.plusBuild, parsed)
		}
	}
	return out, nil
}

func implicitFilenameConstraint(name string, env goTargetEnv) constraint.Expr {
	stem, _, _ := strings.Cut(filepath.Base(name), ".")
	i := strings.Index(stem, "_")
	if i <= 0 {
		return nil
	}
	parts := strings.Split(stem[i:], "_")
	if n := len(parts); n > 0 && parts[n-1] == "test" {
		parts = parts[:n-1]
	}
	n := len(parts)
	if n >= 2 && matchesTargetOS(parts[n-2], env.goos) && parts[n-1] == env.goarch {
		return mergeConstraints(&constraint.TagExpr{Tag: parts[n-2]}, &constraint.TagExpr{Tag: parts[n-1]})
	}
	if n >= 1 && (matchesTargetOS(parts[n-1], env.goos) || parts[n-1] == env.goarch) {
		return &constraint.TagExpr{Tag: parts[n-1]}
	}
	return nil
}

func matchesTargetOS(tag, goos string) bool {
	if tag == "" {
		return false
	}
	if tag == goos {
		return true
	}
	switch goos {
	case "android":
		return tag == "linux"
	case "illumos":
		return tag == "solaris"
	case "ios":
		return tag == "darwin"
	default:
		return false
	}
}

func mapCompiledCgoFiles(meta *goListPackage, sourceFiles []string) map[string]string {
	if len(meta.CgoFiles) == 0 {
		return nil
	}
	cgoSet := make(map[string]string, len(meta.CgoFiles))
	for _, name := range meta.CgoFiles {
		full := filepath.Clean(filepath.Join(meta.Dir, name))
		cgoSet[full] = full
		cgoSet[name] = full
	}
	mapping := make(map[string]string)
	for _, name := range sourceFiles {
		if !filepath.IsAbs(name) {
			continue
		}
		clean := filepath.Clean(name)
		if _, ok := cgoSet[clean]; ok {
			continue
		}
		if orig := firstCgoLineTarget(clean, meta.Dir, cgoSet); orig != "" {
			mapping[clean] = orig
		}
	}
	return mapping
}

func firstCgoLineTarget(path, pkgDir string, cgoSet map[string]string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for i := 0; i < 8 && scanner.Scan(); i++ {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "//line ") {
			continue
		}
		target := strings.TrimPrefix(line, "//line ")
		if colon := strings.LastIndex(target, ":"); colon > 0 {
			target = target[:colon]
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(pkgDir, target)
		}
		target = filepath.Clean(target)
		if orig, ok := cgoSet[target]; ok {
			return orig
		}
		if orig, ok := cgoSet[filepath.Base(target)]; ok {
			return orig
		}
	}
	return ""
}

func indexTypeSpecs(astFiles []*ast.File, info *types.Info) map[*types.TypeName]*ast.TypeSpec {
	specs := make(map[*types.TypeName]*ast.TypeSpec)
	for _, file := range astFiles {
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}
			for _, spec := range genDecl.Specs {
				ts, isTypeSpec := spec.(*ast.TypeSpec)
				if !isTypeSpec {
					continue
				}
				if tn, isTN := info.Defs[ts.Name].(*types.TypeName); isTN {
					specs[tn] = ts
				}
			}
		}
	}
	return specs
}

func parsePackageFiles(fset *token.FileSet, pkgDir string, sourceFiles []string) ([]*ast.File, []string, error) {
	astFiles := make([]*ast.File, 0, len(sourceFiles))
	importSet := make(map[string]struct{})
	for _, name := range sourceFiles {
		full := name
		if !filepath.IsAbs(full) {
			full = filepath.Join(pkgDir, name)
		}
		file, err := parser.ParseFile(fset, full, nil, parser.ParseComments)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %s: %w", full, err)
		}
		astFiles = append(astFiles, file)
		for _, spec := range file.Imports {
			path, unquoteErr := strconv.Unquote(spec.Path.Value)
			if unquoteErr != nil {
				return nil, nil, fmt.Errorf("parse import %s in %s: %w", spec.Path.Value, full, unquoteErr)
			}
			if path == "unsafe" || path == "C" {
				continue
			}
			importSet[path] = struct{}{}
		}
	}
	imports := make([]string, 0, len(importSet))
	for path := range importSet {
		imports = append(imports, path)
	}
	slices.Sort(imports)
	return astFiles, imports, nil
}

func buildImporter(
	ctx context.Context,
	fset *token.FileSet,
	in importerInput,
) (types.ImporterFrom, error) {
	importMap := make(map[string]string, len(in.meta.ImportMap))
	for k, v := range in.meta.ImportMap {
		importMap[k] = v
	}
	exports := make(map[string]string)
	if len(in.rawImports) > 0 {
		depExports, err := listDependencyExports(ctx, in.meta.Dir, in.tags, in.rawImports)
		if err != nil {
			return nil, err
		}
		exports = depExports
	}
	lookup := func(path string) (io.ReadCloser, error) {
		exportFile, ok := exports[path]
		if !ok {
			if mapped, hasMap := importMap[path]; hasMap {
				exportFile, ok = exports[mapped]
			}
		}
		if !ok || exportFile == "" {
			return nil, fmt.Errorf("missing export data for package %q", path)
		}
		f, err := os.Open(exportFile)
		if err != nil {
			return nil, fmt.Errorf("open export data for %q: %w", path, err)
		}
		return f, nil
	}
	return &exportImporter{
		gc:        importer.ForCompiler(fset, "gc", lookup),
		importMap: importMap,
	}, nil
}

func listDependencyExports(ctx context.Context, dir, tags string, rawImports []string) (map[string]string, error) {
	args := []string{"list", "-export", "-deps", goFlagJSON}
	if tags != "" {
		args = append(args, "-tags="+tags)
	}
	args = append(args, "--")
	args = append(args, rawImports...)
	out, err := runGoCmd(ctx, dir, args)
	if err != nil {
		return nil, err
	}
	exports := make(map[string]string)
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var dep goListPackage
		err = dec.Decode(&dep)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode go list dependency output: %w", err)
		}
		if dep.Error != nil {
			return nil, fmt.Errorf("load dependency %s: %s", dep.ImportPath, dep.Error.Err)
		}
		if dep.Export != "" {
			exports[dep.ImportPath] = dep.Export
		}
	}
	return exports, nil
}

func runGoCmd(ctx context.Context, dir string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("go command interrupted: %w", ctxErr)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return nil, fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
		}
		return nil, fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, msg)
	}
	return stdout.Bytes(), nil
}

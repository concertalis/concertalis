// Package source reads marked service lists from Go source without running the
// application.
package source

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/concertalis/concertalis/internal/diag"
	"github.com/concertalis/container"
	"github.com/concertalis/contracts"
)

const outputName = "container_gen.go"

// Module is a Go module found above an analysis directory.
type Module struct {
	Root string
	Path string
}

// Descriptor is one readable service descriptor and where it was declared.
//
//nolint:govet // fieldalignment: fields mirror the descriptor value
type Descriptor struct {
	Package  string
	Provider string
	Accessor string
	Provides container.Key
	Requires []container.Key
	Lifetime container.Lifetime
	Location contracts.Location
}

// Package is one loaded package selected by the reader's pattern.
//
//nolint:govet // fieldalignment: fields mirror the package's reading result
type Package struct {
	ImportPath     string
	Name           string
	Dir            string
	DirRel         string
	TypeName       string
	HasMarker      bool
	HasList        bool
	MarkerLocation contracts.Location
	ListLocation   contracts.Location
	ListElements   int
	Descriptors    []Descriptor
	// Unread holds the keys of descriptors that were refused for another
	// reason. UnreadUnknown is true when a refused descriptor has no readable
	// key. Neither key can be called missing.
	Unread        []container.Key
	UnreadUnknown bool
	Problems      []diag.Problem
	Fset          *token.FileSet
	Types         *types.Package
}

// Project is the result of reading one analysis directory and package pattern.
//
//nolint:govet // fieldalignment: fields mirror the project's reading result
type Project struct {
	Module   Module
	Dir      string
	Pattern  string
	Packages []Package
	Problems []diag.Problem
	Revision string
	// Overlay stands in for the generated file of every marked package.
	Overlay map[string][]byte
	cleaner *cleaner
}

// Clean removes this machine's folders from a message of the Go tools.
func (p *Project) Clean(message string) string {
	return p.cleaner.clean(message)
}

// FindModule walks up from dir to the nearest go.mod and returns its folder and
// module path.
func FindModule(dir string) (Module, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Module{}, fmt.Errorf("dir %q: %w", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Module{}, fmt.Errorf("dir %q: %w", dir, err)
	}
	if !info.IsDir() {
		return Module{}, fmt.Errorf("dir %q: not a directory", dir)
	}
	current := filepath.Clean(abs)
	for {
		modFile := filepath.Join(current, "go.mod")
		if info, statErr := os.Stat(modFile); statErr == nil && !info.IsDir() {
			data, readErr := os.ReadFile(modFile)
			if readErr != nil {
				return Module{}, fmt.Errorf("read %s: %w", modFile, readErr)
			}
			path, parseErr := parseModulePath(data)
			if parseErr != nil {
				return Module{}, fmt.Errorf("%s: %w", modFile, parseErr)
			}
			return Module{Root: current, Path: path}, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return Module{}, fmt.Errorf("dir %q: no go.mod found", dir)
		}
		current = parent
	}
}

func parseModulePath(data []byte) (string, error) {
	for line := range strings.SplitSeq(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "module") {
			continue
		}
		rest := strings.TrimPrefix(trimmed, "module")
		if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		rest = strings.TrimSpace(rest)
		if before, _, ok := strings.Cut(rest, "//"); ok {
			rest = strings.TrimSpace(before)
		}
		if rest == "" {
			break
		}
		if unquoted, err := strconv.Unquote(rest); err == nil {
			return unquoted, nil
		}
		return rest, nil
	}
	return "", errors.New("go.mod has no module path")
}

// Read loads pattern relative to dir and reads every marked list. A package
// compile error is reported as a diagnostic and does not stop reading.
func Read(module Module, dir, pattern string) (*Project, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("dir %q: %w", dir, err)
	}
	if pattern == "" {
		pattern = "./..."
	}
	project := &Project{Module: module, Dir: filepath.Clean(absDir), Pattern: pattern}
	project.cleaner = newCleaner(module.Root, project.Dir)
	mapper := pathMapper{root: module.Root}

	overlay, err := discoverOverlay(absDir, pattern, mapper)
	if err != nil {
		return nil, err
	}
	project.Overlay = overlay
	loadedPackages, anyMarker, err := loadProject(project, overlay, mapper)
	if err != nil {
		return nil, err
	}
	if withAccessors := accessorOverlay(overlay, loadedPackages); withAccessors != nil {
		project.Overlay = withAccessors
		loadedPackages, anyMarker, err = loadProject(project, withAccessors, mapper)
		if err != nil {
			return nil, err
		}
	}
	project.Packages = loadedPackages
	if !anyMarker {
		project.Problems = append(project.Problems, diag.Error(
			diag.CodeNoMarkedList,
			contracts.Location{File: "go.mod", Line: 1, Column: 1},
			module.Path,
			"no //concertalis:container marker found in the selected packages",
		))
	}
	for i := range project.Packages {
		diag.Sort(project.Packages[i].Problems)
		project.Problems = append(project.Problems, project.Packages[i].Problems...)
	}
	diag.Sort(project.Problems)
	project.Problems = diag.Dedupe(project.Problems)
	project.Revision = revision(project.Module, project.Packages)
	return project, nil
}

func loadProject(project *Project, overlay map[string][]byte, mapper pathMapper) ([]Package, bool, error) {
	cfg := &packages.Config{
		Dir:     project.Dir,
		Mode:    packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Overlay: overlay,
	}
	loaded, err := packages.Load(cfg, project.Pattern)
	if err != nil {
		return nil, false, fmt.Errorf("load %s: %w", project.Pattern, err)
	}
	sort.SliceStable(loaded, func(i, j int) bool {
		if loaded[i].PkgPath != loaded[j].PkgPath {
			return loaded[i].PkgPath < loaded[j].PkgPath
		}
		return packagesDir(loaded[i]) < packagesDir(loaded[j])
	})
	var resultPackages []Package
	anyMarker := false
	for _, pkg := range loaded {
		result, hasMarker := readPackage(pkg, project.cleaner, mapper)
		if hasMarker {
			anyMarker = true
		}
		resultPackages = append(resultPackages, result)
	}
	sort.SliceStable(resultPackages, func(i, j int) bool {
		if resultPackages[i].ImportPath != resultPackages[j].ImportPath {
			return resultPackages[i].ImportPath < resultPackages[j].ImportPath
		}
		return resultPackages[i].DirRel < resultPackages[j].DirRel
	})
	return resultPackages, anyMarker, nil
}

func discoverOverlay(dir, pattern string, mapper pathMapper) (map[string][]byte, error) {
	cfg := &packages.Config{
		Dir:  dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax,
	}
	loaded, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", pattern, err)
	}
	overlay := make(map[string][]byte)
	for _, pkg := range loaded {
		if pkg.Name == "" {
			continue
		}
		markers := scanPackageMarkers(pkg, mapper)
		if len(markers) == 0 {
			continue
		}
		primary := markers[0]
		if primary.state != markerNameOK || primary.target == nil || len(primary.target.Values) != 1 {
			continue
		}
		pkgDir := packagesDir(pkg)
		if pkgDir == "" {
			continue
		}
		outputPath := filepath.Join(pkgDir, outputName)
		if abs, absErr := filepath.Abs(outputPath); absErr == nil {
			outputPath = abs
		}
		overlay[filepath.Clean(outputPath)] = packageStub(pkg.Name, primary.name)
	}
	if len(overlay) == 0 {
		return map[string][]byte{}, nil
	}
	return overlay, nil
}

func packageStub(pkgName, typeName string) []byte {
	return []byte(fmt.Sprintf(`package %s

import (
	"context"

	"github.com/concertalis/container"
)

type %s struct{}

func New%s() *%s { return &%s{} }

func (*%s) Start(context.Context) error { return nil }
func (*%s) Stop(context.Context) error  { return nil }
func (*%s) Runtime() *container.Runtime { return nil }
`, pkgName, typeName, typeName, typeName, typeName, typeName, typeName, typeName))
}

type stubAccessor struct {
	result types.Type
	name   string
}

// accessorOverlay replaces the generated-file stub of every marked package
// that declares valid, non-colliding accessors with one that also declares the
// accessor methods with their real result types. A project without such
// accessors returns nil and is loaded only once.
func accessorOverlay(base map[string][]byte, packages []Package) map[string][]byte {
	var enhanced map[string][]byte
	for i := range packages {
		pkg := &packages[i]
		if !pkg.HasList || pkg.TypeName == "" || pkg.Types == nil || pkg.Dir == "" {
			continue
		}
		methods := stubAccessors(pkg)
		if len(methods) == 0 {
			continue
		}
		outputPath := filepath.Join(pkg.Dir, outputName)
		if abs, absErr := filepath.Abs(outputPath); absErr == nil {
			outputPath = abs
		}
		outputPath = filepath.Clean(outputPath)
		if _, exists := base[outputPath]; !exists {
			continue
		}
		content := packageStubWithAccessors(pkg.Name, pkg.TypeName, pkg.ImportPath, methods)
		if enhanced == nil {
			enhanced = make(map[string][]byte, len(base))
			maps.Copy(enhanced, base)
		}
		enhanced[outputPath] = content
	}
	return enhanced
}

func stubAccessors(pkg *Package) []stubAccessor {
	declared := map[string]bool{
		"Start":   true,
		"Stop":    true,
		"Runtime": true,
	}
	if pkg.Types != nil && pkg.Types.Scope() != nil {
		if obj := pkg.Types.Scope().Lookup(pkg.TypeName); obj != nil {
			if named, ok := types.Unalias(obj.Type()).(*types.Named); ok {
				for method := range types.NewMethodSet(types.NewPointer(named)).Methods() {
					if pkg.Fset != nil {
						pos := pkg.Fset.Position(method.Obj().Pos())
						if filepath.Base(pos.Filename) == outputName {
							continue
						}
					}
					declared[method.Obj().Name()] = true
				}
			}
		}
	}
	seen := make(map[string]bool)
	var methods []stubAccessor
	for _, descriptor := range pkg.Descriptors {
		accessor := descriptor.Accessor
		if accessor == "" || declared[accessor] || seen[accessor] {
			continue
		}
		value := container.Descriptor{
			Provider: descriptor.Provider,
			Accessor: descriptor.Accessor,
			Provides: descriptor.Provides,
			Requires: descriptor.Requires,
			Lifetime: descriptor.Lifetime,
		}
		if value.Validate() != nil {
			continue
		}
		result, ok := constructorResult(pkg.Types, value)
		if !ok {
			continue
		}
		methods = append(methods, stubAccessor{name: accessor, result: result})
		seen[accessor] = true
	}
	return methods
}

func constructorResult(pkg *types.Package, descriptor container.Descriptor) (types.Type, bool) {
	if pkg == nil || pkg.Scope() == nil {
		return nil, false
	}
	obj := pkg.Scope().Lookup(descriptor.Provider)
	if obj == nil || !obj.Exported() {
		return nil, false
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return nil, false
	}
	params := sig.Params()
	if params.Len() != len(descriptor.Requires) {
		return nil, false
	}
	for i := 0; i < params.Len(); i++ {
		if canonicalType(params.At(i).Type()) != descriptor.Requires[i].String() {
			return nil, false
		}
	}
	value, ok := constructorValue(sig.Results())
	if !ok {
		return nil, false
	}
	if canonicalType(value) != descriptor.Provides.Type {
		return nil, false
	}
	return value, true
}

func constructorValue(results *types.Tuple) (types.Type, bool) {
	errorType := types.Universe.Lookup("error").Type()
	switch results.Len() {
	case 1:
		return results.At(0).Type(), true
	case 2:
		if !types.Identical(results.At(1).Type(), errorType) {
			return nil, false
		}
		return results.At(0).Type(), true
	case 3:
		sig, ok := results.At(1).Type().(*types.Signature)
		if !ok || sig.Variadic() || sig.Params().Len() != 0 {
			return nil, false
		}
		switch sig.Results().Len() {
		case 0:
		case 1:
			if !types.Identical(sig.Results().At(0).Type(), errorType) {
				return nil, false
			}
		default:
			return nil, false
		}
		if !types.Identical(results.At(2).Type(), errorType) {
			return nil, false
		}
		return results.At(0).Type(), true
	default:
		return nil, false
	}
}

func canonicalType(t types.Type) string {
	return types.TypeString(t, func(pkg *types.Package) string {
		if pkg == nil {
			return ""
		}
		return pkg.Name()
	})
}

type stubImports struct {
	byPath map[string]string
	byName map[string]string
	local  string
}

func newStubImports(local string) *stubImports {
	im := &stubImports{
		local:  local,
		byPath: make(map[string]string),
		byName: make(map[string]string),
	}
	im.add("context", "context")
	im.add("github.com/concertalis/container", "container")
	return im
}

func (im *stubImports) add(path, alias string) {
	im.byPath[path] = alias
	im.byName[alias] = path
}

func (im *stubImports) qualifier(pkg *types.Package) string {
	if pkg == nil || pkg.Path() == im.local {
		return ""
	}
	if alias, ok := im.byPath[pkg.Path()]; ok {
		return alias
	}
	name := pkg.Name()
	if _, used := im.byName[name]; used {
		base := name + "gen"
		name = base
		for i := 2; ; i++ {
			if _, taken := im.byName[name]; !taken {
				break
			}
			name = fmt.Sprintf("%s%d", base, i)
		}
	}
	im.byPath[pkg.Path()] = name
	im.byName[name] = pkg.Path()
	return name
}

func packageStubWithAccessors(pkgName, typeName, localPath string, methods []stubAccessor) []byte {
	im := newStubImports(localPath)
	type renderedAccessor struct {
		name   string
		result string
	}
	rendered := make([]renderedAccessor, len(methods))
	for i, method := range methods {
		rendered[i] = renderedAccessor{
			name:   method.name,
			result: types.TypeString(method.result, im.qualifier),
		}
	}
	contextAlias := im.byPath["context"]
	containerAlias := im.byPath["github.com/concertalis/container"]
	paths := make([]string, 0, len(im.byPath))
	for path := range im.byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\nimport (\n", pkgName)
	for _, path := range paths {
		alias := im.byPath[path]
		if alias == filepath.Base(path) {
			fmt.Fprintf(&b, "\t%q\n", path)
		} else {
			fmt.Fprintf(&b, "\t%s %q\n", alias, path)
		}
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "type %s struct{}\n\nfunc New%s() *%s { return &%s{} }\n\n",
		typeName, typeName, typeName, typeName)
	fmt.Fprintf(&b, "func (*%s) Start(%s.Context) error { return nil }\n", typeName, contextAlias)
	fmt.Fprintf(&b, "func (*%s) Stop(%s.Context) error { return nil }\n", typeName, contextAlias)
	fmt.Fprintf(&b, "func (*%s) Runtime() *%s.Runtime { return nil }\n", typeName, containerAlias)
	for _, method := range rendered {
		fmt.Fprintf(&b, "\nfunc (*%s) %s() (%s, error) {\n\tvar zero %s\n\treturn zero, nil\n}\n",
			typeName, method.name, method.result, method.result)
	}
	return []byte(b.String())
}

func packagesDir(pkg *packages.Package) string {
	files := pkg.GoFiles
	if len(files) == 0 {
		files = pkg.CompiledGoFiles
	}
	for _, file := range files {
		if filepath.Base(file) != outputName {
			if dir, err := filepath.Abs(filepath.Dir(file)); err == nil {
				return dir
			}
			return filepath.Dir(file)
		}
	}
	if len(files) > 0 {
		if dir, err := filepath.Abs(filepath.Dir(files[0])); err == nil {
			return dir
		}
		return filepath.Dir(files[0])
	}
	return ""
}

func readPackage(pkg *packages.Package, cleaner *cleaner, mapper pathMapper) (Package, bool) {
	result := Package{
		ImportPath: pkg.PkgPath,
		Name:       pkg.Name,
		Dir:        packagesDir(pkg),
		Fset:       pkg.Fset,
		Types:      pkg.Types,
	}
	result.DirRel = mapper.dirRel(result.Dir)
	result.Problems = append(result.Problems, packageErrors(pkg, cleaner, mapper)...)

	markers := scanPackageMarkers(pkg, mapper)
	if len(markers) == 0 {
		return result, false
	}
	result.HasMarker = true
	primary := markers[0]
	result.MarkerLocation = primary.location
	for _, extra := range markers[1:] {
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeSecondMarker,
			extra.location,
			result.ImportPath,
			"second //concertalis:container marker in the same package",
		))
	}
	switch primary.state {
	case markerNameMissing:
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeMarkerMissingName,
			primary.location,
			result.ImportPath,
			"marker needs an exported generated type name",
		))
		return result, true
	case markerNameInvalid:
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeMarkerInvalidName,
			primary.location,
			result.ImportPath,
			"marker type name "+strconv.Quote(primary.rawName)+" is not an exported Go identifier",
		))
		return result, true
	}
	result.TypeName = primary.name
	if primary.target == nil || len(primary.target.Values) != 1 {
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeMarkerTarget,
			primary.location,
			result.ImportPath,
			"marker must be on a var declaration whose value is a []container.Descriptor literal",
		))
		return result, true
	}
	listExpr := unparen(primary.target.Values[0])
	list, ok := listExpr.(*ast.CompositeLit)
	if !ok {
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeMarkerTarget,
			primary.location,
			result.ImportPath,
			"marked var must have a []container.Descriptor literal",
		))
		return result, true
	}
	descriptorType, keyType := containerTypes(pkg.Types)
	if descriptorType == nil || keyType == nil || pkg.TypesInfo == nil {
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeMarkerTarget,
			primary.location,
			result.ImportPath,
			"cannot resolve github.com/concertalis/container Descriptor type",
		))
		return result, true
	}
	listType := pkg.TypesInfo.TypeOf(list)
	if listType == nil || !types.Identical(listType, types.NewSlice(descriptorType)) {
		result.Problems = append(result.Problems, diag.Error(
			diag.CodeMarkerTarget,
			primary.location,
			result.ImportPath,
			"marked var must have type []container.Descriptor",
		))
		return result, true
	}
	result.HasList = true
	result.ListElements = len(list.Elts)
	result.ListLocation = mapper.location(pkg.Fset, list.Pos())
	for _, raw := range list.Elts {
		descriptor, problems, ok := parseDescriptor(pkg, mapper, raw, descriptorType, keyType, result.ImportPath)
		result.Problems = append(result.Problems, problems...)
		switch {
		case ok:
			result.Descriptors = append(result.Descriptors, descriptor)
		case descriptor.Provides.Type != "":
			result.Unread = append(result.Unread, descriptor.Provides)
		default:
			result.UnreadUnknown = true
		}
	}
	return result, true
}

func containerTypes(pkg *types.Package) (types.Type, types.Type) {
	if pkg == nil {
		return nil, nil
	}
	for _, imported := range pkg.Imports() {
		if imported.Path() != "github.com/concertalis/container" {
			continue
		}
		scope := imported.Scope()
		descriptor := scope.Lookup("Descriptor")
		key := scope.Lookup("Key")
		if descriptor == nil || key == nil {
			return nil, nil
		}
		return descriptor.Type(), key.Type()
	}
	return nil, nil
}

func packageErrors(pkg *packages.Package, cleaner *cleaner, mapper pathMapper) []diag.Problem {
	problems := make([]diag.Problem, 0, len(pkg.Errors))
	for _, loadErr := range pkg.Errors {
		location := mapper.packagesErrorLocation(loadErr.Pos)
		problems = append(problems, diag.Error(
			diag.CodePackageError,
			location,
			pkg.PkgPath,
			cleaner.clean(loadErr.Msg),
		))
	}
	return problems
}

type pathMapper struct {
	root string
}

func (m pathMapper) rel(file string) string {
	if file == "" {
		return ""
	}
	if !filepath.IsAbs(file) {
		if abs, err := filepath.Abs(file); err == nil {
			file = abs
		}
	}
	rel, err := filepath.Rel(m.root, file)
	if err != nil {
		return filepath.ToSlash(filepath.Base(file))
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return filepath.ToSlash(filepath.Base(file))
	}
	return rel
}

func (m pathMapper) dirRel(dir string) string {
	if dir == "" {
		return ""
	}
	rel, err := filepath.Rel(m.root, dir)
	if err != nil {
		return filepath.ToSlash(filepath.Base(dir))
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return filepath.ToSlash(filepath.Base(dir))
	}
	return rel
}

func (m pathMapper) location(fset *token.FileSet, pos token.Pos) contracts.Location {
	if fset == nil || !pos.IsValid() {
		return contracts.Location{}
	}
	position := fset.Position(pos)
	return contracts.Location{
		File:   m.rel(position.Filename),
		Line:   positionPart(position.Line),
		Column: positionPart(position.Column),
	}
}

func positionPart(value int) uint32 {
	if value < 0 {
		return 0
	}
	if value > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(value)
}

func (m pathMapper) packagesErrorLocation(pos string) contracts.Location {
	if pos == "" {
		return contracts.Location{}
	}
	file, line, col, ok := parseErrorPos(pos)
	if !ok {
		return contracts.Location{}
	}
	return contracts.Location{File: m.rel(file), Line: line, Column: col}
}

func parseErrorPos(pos string) (string, uint32, uint32, bool) {
	// packages.Error.Pos is file:line:col or file:line. The path itself may
	// contain a colon on Windows, so numbers are peeled from the right.
	last := strings.LastIndex(pos, ":")
	if last < 0 {
		return "", 0, 0, false
	}
	third := pos[last+1:]
	col, err := strconv.ParseUint(third, 10, 32)
	if err != nil {
		return "", 0, 0, false
	}
	rest := pos[:last]
	last = strings.LastIndex(rest, ":")
	if last < 0 {
		return "", 0, 0, false
	}
	second := rest[last+1:]
	line, err := strconv.ParseUint(second, 10, 32)
	if err != nil {
		return "", 0, 0, false
	}
	file := rest[:last]
	if file == "" {
		return "", 0, 0, false
	}
	return file, uint32(line), uint32(col), true
}

func revision(module Module, packages []Package) string {
	var b strings.Builder
	b.WriteString("concertalis revision 1\n")
	for _, pkg := range packages {
		if !pkg.HasList {
			continue
		}
		fmt.Fprintf(&b, "package %s type %s\n", pkg.ImportPath, pkg.TypeName)
		for _, descriptor := range pkg.Descriptors {
			requires := make([]string, 0, len(descriptor.Requires))
			for _, required := range descriptor.Requires {
				requires = append(requires, required.String())
			}
			row := fmt.Sprintf("%s|%s|%s|%s",
				descriptor.Provider,
				descriptor.Provides.String(),
				descriptor.Lifetime.String(),
				strings.Join(requires, ","),
			)
			if descriptor.Accessor != "" {
				row += "|" + descriptor.Accessor
			}
			b.WriteString(row + "\n")
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

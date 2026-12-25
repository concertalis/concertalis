package source

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/concertalis/concertalis/internal/diag"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatalf("abs repo root: %v", err)
	}
	return root
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module example.com/reader\n\ngo 1.27\n\nrequire github.com/concertalis/container v0.4.0\n"
	writeFile(t, filepath.Join(dir, "go.mod"), goMod)
	sum, err := os.ReadFile(filepath.Join(repoRoot(t), "go.sum"))
	if err != nil {
		t.Fatalf("read repo go.sum: %v", err)
	}
	writeFile(t, filepath.Join(dir, "go.sum"), string(sum))
	for name, content := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}
	return dir
}

func readProject(t *testing.T, dir string, files map[string]string) *Project {
	t.Helper()
	module, err := FindModule(dir)
	if err != nil {
		t.Fatalf("FindModule: %v", err)
	}
	project, err := Read(module, dir, "./...")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return project
}

func locate(t *testing.T, content, needle string, occurrence int) (uint32, uint32) {
	t.Helper()
	offset := 0
	for i := 0; i <= occurrence; i++ {
		index := strings.Index(content[offset:], needle)
		if index < 0 {
			t.Fatalf("needle %q occurrence %d not found", needle, occurrence)
		}
		if i == occurrence {
			offset += index
			break
		}
		offset += index + len(needle)
	}
	line := uint32(1 + strings.Count(content[:offset], "\n"))
	last := strings.LastIndex(content[:offset], "\n")
	col := uint32(offset - last)
	return line, col
}

func findProblem(problems []diag.Problem, code string) (diag.Problem, bool) {
	for _, problem := range problems {
		if problem.Code == code {
			return problem, true
		}
	}
	return diag.Problem{}, false
}

func requireProblem(t *testing.T, problems []diag.Problem, code string) diag.Problem {
	t.Helper()
	problem, ok := findProblem(problems, code)
	if !ok {
		t.Fatalf("problems %+v do not include %s", problems, code)
	}
	return problem
}

func TestReadDescriptorList(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*dep.Repo"}}, Lifetime: container.Singleton},
}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)

	if project.Module.Path != "example.com/reader" {
		t.Fatalf("module path = %q", project.Module.Path)
	}
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	if len(project.Packages) != 1 {
		t.Fatalf("packages = %d, want 1", len(project.Packages))
	}
	pkg := project.Packages[0]
	if pkg.ImportPath != "example.com/reader/app" || pkg.Name != "app" || pkg.DirRel != "app" {
		t.Fatalf("package = %+v", pkg)
	}
	if !pkg.HasList || pkg.TypeName != "App" {
		t.Fatalf("marker = %+v", pkg)
	}
	markerLine, markerCol := locate(t, app, "//concertalis:container", 0)
	if pkg.MarkerLocation.File != "app/app.go" || pkg.MarkerLocation.Line != markerLine || pkg.MarkerLocation.Column != markerCol {
		t.Errorf("marker location = %+v, want app/app.go:%d:%d", pkg.MarkerLocation, markerLine, markerCol)
	}
	if len(pkg.Descriptors) != 2 {
		t.Fatalf("descriptors = %+v", pkg.Descriptors)
	}
	first := pkg.Descriptors[0]
	if first.Provider != "NewRepo" || first.Provides.Type != "*dep.Repo" || first.Lifetime.String() != "singleton" {
		t.Errorf("first descriptor = %+v", first)
	}
	line, col := locate(t, app, `{Provider: "NewRepo"`, 0)
	if first.Location.File != "app/app.go" || first.Location.Line != line || first.Location.Column != col {
		t.Errorf("first location = %+v, want app/app.go:%d:%d", first.Location, line, col)
	}
	second := pkg.Descriptors[1]
	if second.Provider != "NewService" || second.Provides.Type != "*app.Service" || len(second.Requires) != 1 || second.Requires[0].Type != "*dep.Repo" {
		t.Errorf("second descriptor = %+v", second)
	}
	if len(project.Revision) != 64 {
		t.Fatalf("revision = %q, want 64 hex characters", project.Revision)
	}
	again := readProject(t, dir, nil)
	if again.Revision != project.Revision {
		t.Fatalf("revision changed: %q then %q", project.Revision, again.Revision)
	}
}

func TestReadConstantsAliasesAndParentheses(t *testing.T) {
	t.Parallel()

	dep := `package dep

import c "github.com/concertalis/container"

const RepoKey = "*dep.Repo"
const RepoProvider = "NewRepo"
const RepoLife = c.Singleton

type Repo struct{}
`
	app := `package app

import (
	d "example.com/reader/dep"
	c "github.com/concertalis/container"
)

//concertalis:container App
var services = []c.Descriptor{
	{Provider: d.RepoProvider, Provides: c.Key{Type: (d.RepoKey)}, Lifetime: (d.RepoLife)},
	{Provider: ("New" + "Service"), Provides: c.Key{Type: "*dep." + "Repo"}, Requires: []c.Key{{Type: d.RepoKey}}, Lifetime: c.Transient},
}
`
	dir := fixture(t, map[string]string{"dep/dep.go": dep, "app/app.go": app})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	if len(project.Packages) != 2 {
		t.Fatalf("packages = %+v", project.Packages)
	}
	var appPackage *Package
	for i := range project.Packages {
		if project.Packages[i].ImportPath == "example.com/reader/app" {
			appPackage = &project.Packages[i]
		}
	}
	if appPackage == nil || !appPackage.HasList {
		t.Fatalf("app package = %+v", appPackage)
	}
	descriptors := appPackage.Descriptors
	if len(descriptors) != 2 {
		t.Fatalf("descriptors = %+v", descriptors)
	}
	if descriptors[0].Provider != "NewRepo" || descriptors[0].Provides.Type != "*dep.Repo" || descriptors[0].Lifetime.String() != "singleton" {
		t.Errorf("first = %+v", descriptors[0])
	}
	if descriptors[1].Provider != "NewService" || descriptors[1].Provides.Type != "*dep.Repo" || descriptors[1].Lifetime.String() != "transient" {
		t.Errorf("second = %+v", descriptors[1])
	}
	if len(descriptors[1].Requires) != 1 || descriptors[1].Requires[0].Type != "*dep.Repo" {
		t.Errorf("requires = %+v", descriptors[1].Requires)
	}
}

func TestAnotherDescriptorTypeIsNotRecognized(t *testing.T) {
	t.Parallel()

	app := `package app

type Descriptor struct {
	Provider string
	Provides Key
	Lifetime uint8
}

type Key struct {
	Type string
}

//concertalis:container App
var services = []Descriptor{{Provider: "NewRepo", Provides: Key{Type: "*dep.Repo"}, Lifetime: 1}}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	if len(project.Problems) == 0 {
		t.Fatal("expected MARKER_TARGET")
	}
	problem := requireProblem(t, project.Problems, diag.CodeMarkerTarget)
	line, col := locate(t, app, "//concertalis:container", 0)
	if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
		t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
	}
	if len(project.Packages) != 1 || project.Packages[0].HasList {
		t.Fatalf("package should not have a valid list: %+v", project.Packages)
	}
}

func TestUnnamedFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		list       string
		needle     string
		occurrence int
	}{
		{
			name:   "descriptor",
			list:   `{container.Key{Type: "*dep.Repo"}, "NewRepo", "", nil, container.Singleton}`,
			needle: `container.Key{Type: "*dep.Repo"}`,
		},
		{
			name:   "key",
			list:   `{Provider: "NewRepo", Provides: container.Key{"*dep.Repo"}, Lifetime: container.Singleton}`,
			needle: `"*dep.Repo"`,
		},
		{
			name:       "requires key",
			list:       `{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Requires: []container.Key{{"*dep.Repo"}}, Lifetime: container.Singleton}`,
			needle:     `"*dep.Repo"`,
			occurrence: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	` + tc.list + `,
}
`
			dir := fixture(t, map[string]string{"app/app.go": app})
			project := readProject(t, dir, nil)
			problem := requireProblem(t, project.Problems, diag.CodeUnnamedField)
			line, col := locate(t, app, tc.needle, tc.occurrence)
			if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
				t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
			}
		})
	}
}

func TestEmptyList(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	if len(project.Packages) != 1 || !project.Packages[0].HasList || len(project.Packages[0].Descriptors) != 0 {
		t.Fatalf("packages = %+v", project.Packages)
	}
	if len(project.Revision) != 64 {
		t.Fatalf("revision = %q", project.Revision)
	}
}

func TestMarkerNameDiagnostics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		marker  string
		code    string
		hasList bool
	}{
		{name: "missing", marker: "//concertalis:container", code: diag.CodeMarkerMissingName},
		{name: "bad", marker: "//concertalis:container app", code: diag.CodeMarkerInvalidName},
		{name: "extra", marker: "//concertalis:container App Extra", code: diag.CodeMarkerInvalidName},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := `package app

import "github.com/concertalis/container"

` + tc.marker + `
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
}
`
			dir := fixture(t, map[string]string{"app/app.go": app})
			project := readProject(t, dir, nil)
			problem := requireProblem(t, project.Problems, tc.code)
			line, col := locate(t, app, tc.marker, 0)
			if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
				t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
			}
			if len(project.Packages) != 1 || project.Packages[0].HasList {
				t.Errorf("package should have no list: %+v", project.Packages)
			}
		})
	}
}

func TestMarkerInsideVarBlock(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

var (
	//concertalis:container App
	services = []container.Descriptor{
		{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
	}
	other = 1
)
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	if len(project.Packages) != 1 || !project.Packages[0].HasList || len(project.Packages[0].Descriptors) != 1 {
		t.Fatalf("packages = %+v", project.Packages)
	}
}

func TestTestFileIgnored(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
}
`
	dir := fixture(t, map[string]string{
		"app/app.go":      "package app\n",
		"app/app_test.go": app,
	})
	project := readProject(t, dir, nil)
	requireProblem(t, project.Problems, diag.CodeNoMarkedList)
	for _, pkg := range project.Packages {
		if pkg.HasList {
			t.Errorf("test file list was read: %+v", pkg)
		}
	}
}

func TestBuildTagsHonoured(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
}
`
	tagged := `//go:build ignore

package app

import "github.com/concertalis/container"

//concertalis:container Other
var other = []container.Descriptor{
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Lifetime: container.Singleton},
}
`
	dir := fixture(t, map[string]string{
		"app/app.go":    app,
		"app/tagged.go": tagged,
		"dep/dep.go":    "package dep\n",
	})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	if len(project.Packages) != 2 {
		t.Fatalf("packages = %+v", project.Packages)
	}
	var appPkg *Package
	for i := range project.Packages {
		if project.Packages[i].ImportPath == "example.com/reader/app" {
			appPkg = &project.Packages[i]
		}
	}
	if appPkg == nil || !appPkg.HasList || appPkg.TypeName != "App" || len(appPkg.Descriptors) != 1 {
		t.Fatalf("app package = %+v", appPkg)
	}
}

func TestPackageWithCompileErrorsStillReads(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
}

var broken = doesNotExist
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	problem := requireProblem(t, project.Problems, diag.CodePackageError)
	line, col := locate(t, app, "doesNotExist", 0)
	if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
		t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
	}
	if len(project.Packages) != 1 || !project.Packages[0].HasList || len(project.Packages[0].Descriptors) != 1 {
		t.Fatalf("packages = %+v", project.Packages)
	}
}

func TestFunctionCallIsNotConstant(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

func makeProvider() string { return "NewRepo" }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: makeProvider(), Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	problem := requireProblem(t, project.Problems, diag.CodeNotConstant)
	line, col := locate(t, app, "makeProvider()", 1)
	if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
		t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
	}
}

func TestSecondMarker(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
}

//concertalis:container Other
var more = []container.Descriptor{
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Lifetime: container.Singleton},
}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	problem := requireProblem(t, project.Problems, diag.CodeSecondMarker)
	line, col := locate(t, app, "//concertalis:container", 1)
	if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
		t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
	}
	if len(project.Packages) != 1 || len(project.Packages[0].Descriptors) != 1 {
		t.Fatalf("packages = %+v", project.Packages)
	}
}

func TestNoMarkedList(t *testing.T) {
	t.Parallel()

	dir := fixture(t, map[string]string{"app/app.go": "package app\n"})
	project := readProject(t, dir, nil)
	problem := requireProblem(t, project.Problems, diag.CodeNoMarkedList)
	if problem.Location.File != "go.mod" || problem.Location.Line != 1 || problem.Location.Column != 1 {
		t.Errorf("location = %+v, want go.mod:1:1", problem.Location)
	}
	if problem.Symbol != "example.com/reader" {
		t.Errorf("symbol = %q, want module path", problem.Symbol)
	}
}

func TestMarkerWrongTarget(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Key{{Type: "*dep.Repo"}}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	problem := requireProblem(t, project.Problems, diag.CodeMarkerTarget)
	line, col := locate(t, app, "//concertalis:container", 0)
	if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != col {
		t.Errorf("location = %+v, want app/app.go:%d:%d", problem.Location, line, col)
	}
}

func TestInvalidLiteral(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Requires: nil, Lifetime: container.Singleton},
}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	problem := requireProblem(t, project.Problems, diag.CodeInvalidLiteral)
	if problem.Location.File != "app/app.go" || problem.Location.Line == 0 || problem.Location.Column == 0 {
		t.Errorf("location = %+v", problem.Location)
	}
}

func TestSamePackageAccessorCallLoads(t *testing.T) {
	t.Parallel()

	app := `package app

import (
	"example.com/reader/dep"
	"github.com/concertalis/container"
)

func NewRepo() *dep.Repo { return &dep.Repo{} }

func Use() (*dep.Repo, error) {
	return NewApp().Repo()
}

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton, Accessor: "Repo"},
}
`
	dir := fixture(t, map[string]string{
		"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
		"app/app.go": app,
	})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	var appPackage *Package
	for i := range project.Packages {
		if project.Packages[i].ImportPath == "example.com/reader/app" {
			appPackage = &project.Packages[i]
		}
	}
	if appPackage == nil || !appPackage.HasList || len(appPackage.Descriptors) != 1 {
		t.Fatalf("packages = %+v", project.Packages)
	}
	if appPackage.Descriptors[0].Accessor != "Repo" {
		t.Fatalf("accessor = %q", appPackage.Descriptors[0].Accessor)
	}
}

func TestAccessorStubAvoidsApplicationNameClash(t *testing.T) {
	t.Parallel()

	staffetta := `package staffetta

type Bus struct{}
`
	app := `package app

import (
	stf "example.com/reader/staffetta"
	"github.com/concertalis/container"
)

const staffetta = "a name of the application"

func NewBus() *stf.Bus { return &stf.Bus{} }

func Use() (*stf.Bus, error) {
	return NewApp().Bus()
}

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewBus", Provides: container.Key{Type: "*staffetta.Bus"}, Lifetime: container.Singleton, Accessor: "Bus"},
}
`
	dir := fixture(t, map[string]string{
		"staffetta/staffetta.go": staffetta,
		"app/app.go":             app,
	})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	var appPackage *Package
	for i := range project.Packages {
		if project.Packages[i].ImportPath == "example.com/reader/app" {
			appPackage = &project.Packages[i]
		}
	}
	if appPackage == nil || !appPackage.HasList || len(appPackage.Descriptors) != 1 {
		t.Fatalf("packages = %+v", project.Packages)
	}
	if appPackage.Descriptors[0].Accessor != "Bus" {
		t.Fatalf("accessor = %q", appPackage.Descriptors[0].Accessor)
	}
}

func TestBasicStubAvoidsApplicationNames(t *testing.T) {
	t.Parallel()

	app := `package app

import ctr "github.com/concertalis/container"

const (
	context   = "application context"
	container = "application container"
)

type Repo struct{}

func NewRepo() *Repo { return &Repo{} }

func Use() string { return context + container }

//concertalis:container App
var services = []ctr.Descriptor{
	{Provider: "NewRepo", Provides: ctr.Key{Type: "*app.Repo"}, Lifetime: ctr.Singleton},
}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
	if len(project.Packages) != 1 || !project.Packages[0].HasList || len(project.Packages[0].Descriptors) != 1 {
		t.Fatalf("packages = %+v", project.Packages)
	}
}

func TestAccessorStubAvoidsZeroTypeName(t *testing.T) {
	t.Parallel()

	app := `package app

import "github.com/concertalis/container"

type zero struct{}

func NewValue() zero { return zero{} }

func Use() (zero, error) {
	return NewApp().Value()
}

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewValue", Provides: container.Key{Type: "app.zero"}, Lifetime: container.Singleton, Accessor: "Value"},
}
`
	dir := fixture(t, map[string]string{"app/app.go": app})
	project := readProject(t, dir, nil)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %+v", project.Problems)
	}
}

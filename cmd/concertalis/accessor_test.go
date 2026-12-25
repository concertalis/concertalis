package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/concertalis/container"
	"github.com/concertalis/container/gen"
	"github.com/concertalis/contracts"
)

const accessorApp = `package app

import (
	"example.com/fixture/dep"
	"github.com/concertalis/container"
)

type Service struct {
	Repo *dep.Repo
}

func NewRepo() *dep.Repo { return &dep.Repo{} }

func NewService(repo *dep.Repo) *Service { return &Service{Repo: repo} }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton, Accessor: "Repo"},
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*dep.Repo"}}, Lifetime: container.Singleton, Accessor: "Service"},
}
`

const accessorTest = `package app_test

import (
	"context"
	"errors"
	"testing"

	"example.com/fixture/app"
	"github.com/concertalis/container"
)

func TestAccessorLifecycle(t *testing.T) {
	instance := app.NewApp()
	if value, err := instance.Repo(); value != nil || !errors.Is(err, container.ErrNotStarted) {
		t.Fatalf("before Start: Repo() = %v, %v", value, err)
	}
	if err := instance.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	repo, err := instance.Repo()
	if err != nil || repo == nil {
		t.Fatalf("while running: Repo() = %v, %v", repo, err)
	}
	service, err := instance.Service()
	if err != nil || service == nil || service.Repo != repo {
		t.Fatalf("while running: Service() = %v, %v", service, err)
	}
	if err := instance.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if value, err := instance.Repo(); value != nil || !errors.Is(err, container.ErrNotStarted) {
		t.Fatalf("after Stop: Repo() = %v, %v", value, err)
	}
}
`

func accessorFiles() map[string]string {
	return map[string]string{
		"dep/dep.go":           "package dep\n\ntype Repo struct{}\n",
		"app/app.go":           accessorApp,
		"app/accessor_test.go": accessorTest,
	}
}

func TestBinaryAccessorGenerateCheckAndRun(t *testing.T) {
	dir := newFixture(t, accessorFiles())
	out, stderr, code := runBinary(t, dir, "generate", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("generate with accessors: exit %d stderr %q\n%s", code, stderr, out)
	}
	data := decodeData[generatePayload](t, parseEnvelope(t, out))
	if len(data.Files) != 1 || data.Files[0].Path != "app/container_gen.go" {
		t.Fatalf("generate data = %+v", data)
	}
	if _, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate --check after accessor generation: exit %d stderr %q", code, stderr)
	}
	if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("validate after accessor generation: exit %d stderr %q", code, stderr)
	}
	runGo(t, dir, "test", "-count=1", "./...")
}

func TestBinaryGeneratedFileMatchesContainerGen(t *testing.T) {
	dir := newFixture(t, accessorFiles())
	if out, stderr, code := runBinary(t, dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s%s", code, out, stderr)
	}
	got, err := os.ReadFile(filepath.Join(dir, "app", "container_gen.go"))
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	graph := []container.Descriptor{
		{
			Provider: "NewRepo",
			Provides: container.Key{Type: "*dep.Repo"},
			Lifetime: container.Singleton,
			Accessor: "Repo",
		},
		{
			Provider: "NewService",
			Provides: container.Key{Type: "*app.Service"},
			Requires: []container.Key{{Type: "*dep.Repo"}},
			Lifetime: container.Singleton,
			Accessor: "Service",
		},
	}
	want, err := gen.Generate(gen.Request{
		Dir:      dir,
		Package:  "example.com/fixture/app",
		TypeName: "App",
		Output:   "container_gen.go",
		Graph:    graph,
	})
	if err != nil {
		t.Fatalf("container/gen Generate: %v", err)
	}
	if !bytes.Equal(got, want.Source) {
		t.Fatalf("CLI generated file differs from container/gen v0.4.1\n--- CLI\n%s\n--- gen\n%s", got, want.Source)
	}
}

func TestBinaryAccessorChangeMakesCheckFail(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
		"app/app.go": accessorApp,
	})
	if out, stderr, code := runBinary(t, dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s%s", code, out, stderr)
	}
	changed := strings.Replace(accessorApp, `Accessor: "Repo"`, `Accessor: "Repository"`, 1)
	if changed == accessorApp {
		t.Fatal("fixture did not contain the Repo accessor")
	}
	writeFile(t, filepath.Join(dir, "app", "app.go"), changed)

	checkOut, _, code := runBinary(t, dir, "generate", "--check", "--format=json")
	if code != 1 {
		t.Fatalf("generate --check after accessor change: exit %d\n%s", code, checkOut)
	}
	checkData := decodeData[generatePayload](t, parseEnvelope(t, checkOut))
	if len(checkData.Files) != 0 || len(checkData.Diagnostics) != 1 || checkData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("generate --check after accessor change = %+v", checkData)
	}

	validateOut, _, code := runBinary(t, dir, "validate", "--format=json")
	if code != 1 {
		t.Fatalf("validate after accessor change: exit %d\n%s", code, validateOut)
	}
	validateData := decodeData[validatePayload](t, parseEnvelope(t, validateOut))
	if validateData.Valid || len(validateData.Diagnostics) != 1 || validateData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("validate after accessor change = %+v", validateData)
	}

	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 {
		t.Fatalf("generate reparsing changed accessor: exit %d stderr %q\n%s", code, stderr, out)
	}
	if _, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json"); code != 0 {
		t.Fatalf("generate --check after repair: exit %d stderr %q", code, stderr)
	}
	if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 {
		t.Fatalf("validate after repair: exit %d stderr %q", code, stderr)
	}
}

func TestBinaryAccessorConstantAndFunction(t *testing.T) {
	t.Run("constant from another package", func(t *testing.T) {
		dep := `package dep

type Repo struct{}

const RepoAccessor = "Repo"
`
		app := `package app

import (
	d "example.com/fixture/dep"
	"github.com/concertalis/container"
)

func NewRepo() *d.Repo { return &d.Repo{} }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton, Accessor: d.RepoAccessor},
}
`
		dir := newFixture(t, map[string]string{
			"dep/dep.go": dep,
			"app/app.go": app,
		})
		if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 {
			t.Fatalf("generate with constant accessor: exit %d stderr %q\n%s", code, stderr, out)
		}
		generated, err := os.ReadFile(filepath.Join(dir, "app", "container_gen.go"))
		if err != nil {
			t.Fatalf("read generated file: %v", err)
		}
		if !strings.Contains(string(generated), "func (a *App) Repo() (*dep.Repo, error)") {
			t.Fatalf("generated file has no Repo accessor:\n%s", generated)
		}
		if out, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 {
			t.Fatalf("validate with constant accessor: exit %d stderr %q\n%s", code, stderr, out)
		}
	})

	t.Run("function call is not constant", func(t *testing.T) {
		app := `package app

import "github.com/concertalis/container"

type Repo struct{}

func NewRepo() *Repo { return &Repo{} }

func makeAccessor() string { return "Repo" }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: makeAccessor()},
}
`
		dir := newFixture(t, map[string]string{
			"app/app.go": app,
		})
		out, stderr, code := runBinary(t, dir, "validate", "--format=json")
		if code != 1 || stderr != "" {
			t.Fatalf("validate with function accessor: exit %d stderr %q\n%s", code, stderr, out)
		}
		data := decodeData[validatePayload](t, parseEnvelope(t, out))
		if len(data.Diagnostics) != 1 || data.Diagnostics[0].Code != "NOT_CONSTANT" {
			t.Fatalf("diagnostics = %+v", data.Diagnostics)
		}
		line, column := locate(t, app, "makeAccessor()", 1)
		location := data.Diagnostics[0].Location
		if location.File != "app/app.go" || location.Line != line || location.Column != column {
			t.Fatalf("location = %+v, want app/app.go:%d:%d", location, line, column)
		}
		if out, _, code := runBinary(t, dir, "generate", "--format=json"); code != 1 {
			t.Fatalf("generate with function accessor: exit %d\n%s", code, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "app", "container_gen.go")); !os.IsNotExist(err) {
			t.Fatalf("generate wrote a file for a non-constant accessor: %v", err)
		}
	})
}

const accessorCallMain = `package main

import (
	"context"
	"fmt"

	"example.com/fixture/app"
)

func main() {
	instance := app.NewApp()
	if err := instance.Start(context.Background()); err != nil {
		panic(err)
	}
	repo, err := instance.Repo()
	if err != nil || repo == nil {
		panic("repo")
	}
	service, err := instance.Service()
	if err != nil || service == nil || service.Repo != repo {
		panic("service")
	}
	fmt.Println("accessor ok")
	if err := instance.Stop(context.Background()); err != nil {
		panic(err)
	}
}
`

func accessorCallerFiles() map[string]string {
	return map[string]string{
		"dep/dep.go":  "package dep\n\ntype Repo struct{}\n",
		"app/app.go":  accessorApp,
		"cmd/main.go": accessorCallMain,
	}
}

func TestBinaryAccessorCalledFromAnotherPackage(t *testing.T) {
	dir := newFixture(t, accessorCallerFiles())

	out, stderr, code := runBinary(t, dir, "generate", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("generate with caller: exit %d stderr %q\n%s", code, stderr, out)
	}
	if _, checkErr, checkCode := runBinary(t, dir, "generate", "--check", "--format=json"); checkCode != 0 || checkErr != "" {
		t.Fatalf("generate --check with caller: exit %d stderr %q", checkCode, checkErr)
	}
	validateOut, stderr, code := runBinary(t, dir, "validate", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("validate with caller: exit %d stderr %q\n%s", code, stderr, validateOut)
	}
	validateData := decodeData[validatePayload](t, parseEnvelope(t, validateOut))
	if !validateData.Valid || len(validateData.Diagnostics) != 0 {
		t.Fatalf("validate with caller = %+v", validateData)
	}
	debugOut, stderr, code := runBinary(t, dir, "debug:container", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("debug:container with caller: exit %d stderr %q\n%s", code, stderr, debugOut)
	}
	debugData := decodeData[debugPayload](t, parseEnvelope(t, debugOut))
	if !debugData.Complete || len(debugData.Services) != 2 || debugData.Services[0].Accessor != "Service" {
		t.Fatalf("debug:container with caller = %+v", debugData)
	}
	runGo(t, dir, "build", "./...")
	if output := runGo(t, dir, "run", "./cmd"); output != "accessor ok\n" {
		t.Fatalf("running caller = %q", output)
	}
}

func TestBinaryAccessorCalledFromSamePackage(t *testing.T) {
	files := accessorCallerFiles()
	files["app/use.go"] = `package app

import "example.com/fixture/dep"

const context = "a name of the application"

func UseRepo(instance *App) (*dep.Repo, error) { return instance.Repo() }
`
	dir := newFixture(t, files)

	for _, args := range [][]string{{"generate"}, {"generate", "--check"}, {"validate"}, {"debug:container"}} {
		if out, stderr, code := runBinary(t, dir, args...); code != 0 || stderr != "" {
			t.Fatalf("%v: exit %d stderr %q\n%s", args, code, stderr, out)
		}
	}
	if output := runGo(t, dir, "run", "./cmd"); output != "accessor ok\n" {
		t.Fatalf("running caller = %q", output)
	}
}

func TestBinaryAccessorAddedWithFirstCallToExistingGeneratedFile(t *testing.T) {
	dir := newFixture(t, goodFiles())
	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("initial generate: exit %d stderr %q\n%s", code, stderr, out)
	}

	writeFile(t, filepath.Join(dir, "app", "app.go"), accessorApp)
	writeFile(t, filepath.Join(dir, "cmd", "main.go"), accessorCallMain)

	validateOut, stderr, code := runBinary(t, dir, "validate", "--format=json")
	if code != 1 || stderr != "" {
		t.Fatalf("validate after edit: exit %d stderr %q\n%s", code, stderr, validateOut)
	}
	validateData := decodeData[validatePayload](t, parseEnvelope(t, validateOut))
	if len(validateData.Diagnostics) != 1 || validateData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("validate after edit = %+v", validateData)
	}
	checkOut, _, code := runBinary(t, dir, "generate", "--check", "--format=json")
	if code != 1 {
		t.Fatalf("generate --check after edit: exit %d\n%s", code, checkOut)
	}
	checkData := decodeData[generatePayload](t, parseEnvelope(t, checkOut))
	if len(checkData.Files) != 0 || len(checkData.Diagnostics) != 1 || checkData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("generate --check after edit = %+v", checkData)
	}
	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate after edit: exit %d stderr %q\n%s", code, stderr, out)
	}
	if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("validate after repair: exit %d stderr %q", code, stderr)
	}
	if _, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate --check after repair: exit %d stderr %q", code, stderr)
	}
	if output := runGo(t, dir, "run", "./cmd"); output != "accessor ok\n" {
		t.Fatalf("running caller after repair = %q", output)
	}
}

func TestBinaryTwoMarkedPackagesAccessorUse(t *testing.T) {
	appA := `package a

import (
	"example.com/fixture/dep"
	"github.com/concertalis/container"
)

func NewBus() *dep.Bus { return &dep.Bus{} }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewBus", Provides: container.Key{Type: "*dep.Bus"}, Lifetime: container.Singleton, Accessor: "Bus"},
}
`
	appB := `package b

import (
	"example.com/fixture/a"
	"github.com/concertalis/container"
)

type Thing struct{}

func NewThing() *Thing { return &Thing{} }

func Use(instance *a.App) error {
	_, err := instance.Bus()
	return err
}

//concertalis:container Box
var services = []container.Descriptor{
	{Provider: "NewThing", Provides: container.Key{Type: "*b.Thing"}, Lifetime: container.Singleton},
}
`
	main := `package main

import (
	"context"
	"fmt"

	"example.com/fixture/a"
	"example.com/fixture/b"
)

func main() {
	instance := a.NewApp()
	if err := instance.Start(context.Background()); err != nil {
		panic(err)
	}
	if err := b.Use(instance); err != nil {
		panic(err)
	}
	bus, err := instance.Bus()
	if err != nil || bus == nil {
		panic("bus")
	}
	box := b.NewBox()
	if err := box.Start(context.Background()); err != nil {
		panic(err)
	}
	fmt.Println("two marked packages")
	if err := box.Stop(context.Background()); err != nil {
		panic(err)
	}
	if err := instance.Stop(context.Background()); err != nil {
		panic(err)
	}
}
`
	dir := newFixture(t, map[string]string{
		"dep/dep.go":  "package dep\n\ntype Bus struct{}\n",
		"a/a.go":      appA,
		"b/b.go":      appB,
		"cmd/main.go": main,
	})
	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate two marked packages: exit %d stderr %q\n%s", code, stderr, out)
	}
	if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("validate two marked packages: exit %d stderr %q", code, stderr)
	}
	if _, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate --check two marked packages: exit %d stderr %q", code, stderr)
	}
	runGo(t, dir, "build", "./...")
	if output := runGo(t, dir, "run", "./cmd"); output != "two marked packages\n" {
		t.Fatalf("running two marked packages = %q", output)
	}
}

func TestBinaryRenamedAccessorLeavesCallError(t *testing.T) {
	dir := newFixture(t, accessorCallerFiles())
	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate before rename: exit %d stderr %q\n%s", code, stderr, out)
	}
	renamed := strings.Replace(accessorApp, `Accessor: "Repo"`, `Accessor: "Repository"`, 1)
	if renamed == accessorApp {
		t.Fatal("fixture did not contain the Repo accessor")
	}
	writeFile(t, filepath.Join(dir, "app", "app.go"), renamed)
	line, column := locate(t, accessorCallMain, "instance.Repo()", 0)

	for _, command := range []string{"validate", "generate"} {
		out, stderr, code := runBinary(t, dir, command, "--format=json")
		if code != 1 || stderr != "" {
			t.Fatalf("%s after rename: exit %d stderr %q\n%s", command, code, stderr, out)
		}
		var diagnostics []contracts.Diagnostic
		if command == "validate" {
			diagnostics = decodeData[validatePayload](t, parseEnvelope(t, out)).Diagnostics
		} else {
			diagnostics = decodeData[generatePayload](t, parseEnvelope(t, out)).Diagnostics
		}
		var found *contracts.Diagnostic
		for i := range diagnostics {
			if diagnostics[i].Code == "PACKAGE_ERROR" {
				found = &diagnostics[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("%s diagnostics do not include PACKAGE_ERROR: %+v", command, diagnostics)
		}
		// The compiler points at Repo, the selector after the dot.
		location := found.Location
		if location.File != "cmd/main.go" || location.Line != line || location.Column < column || location.Column > column+uint32(len("instance.")) {
			t.Fatalf("%s PACKAGE_ERROR location = %+v, want cmd/main.go:%d near %d", command, location, line, column)
		}
	}
}

const wrongResultMain = `package main

import (
	"context"

	"example.com/fixture/app"
)

func use() error {
	instance := app.NewApp()
	if err := instance.Start(context.Background()); err != nil {
		return err
	}
	repo, err := instance.Repo()
	if err != nil {
		return err
	}
	var wrong int = repo
	_ = wrong
	return nil
}

func main() {
	_ = use()
}
`

func TestBinaryWrongAccessorResultUseIsPackageError(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go":  "package dep\n\ntype Repo struct{}\n",
		"app/app.go":  accessorApp,
		"cmd/main.go": wrongResultMain,
	})
	line, column := locate(t, wrongResultMain, "repo", 1)
	for _, command := range []string{"validate", "generate"} {
		out, stderr, code := runBinary(t, dir, command, "--format=json")
		if code != 1 || stderr != "" {
			t.Fatalf("%s with wrong result use: exit %d stderr %q\n%s", command, code, stderr, out)
		}
		diagnostics := decodeData[messagePayloadData](t, parseEnvelope(t, out)).Diagnostics
		var found *messageDiagnostic
		for i := range diagnostics {
			if diagnostics[i].Code == "PACKAGE_ERROR" {
				found = &diagnostics[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("%s diagnostics do not include PACKAGE_ERROR: %+v", command, diagnostics)
		}
		location := found.Location
		if location.File != "cmd/main.go" || location.Line != line || location.Column != column {
			t.Fatalf("%s PACKAGE_ERROR location = %+v, want cmd/main.go:%d:%d", command, location, line, column)
		}
		if !strings.Contains(found.Message, "*dep.Repo") {
			t.Fatalf("%s PACKAGE_ERROR message = %q, want the real accessor result type", command, found.Message)
		}
	}
}

func TestBinaryDebugContainerShowsAccessor(t *testing.T) {
	dir := newFixture(t, accessorFiles())
	debugJSON, stderr, code := runBinary(t, dir, "debug:container", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("debug:container with accessors: exit %d stderr %q\n%s", code, stderr, debugJSON)
	}
	data := decodeData[debugPayload](t, parseEnvelope(t, debugJSON))
	if len(data.Services) != 2 {
		t.Fatalf("services = %+v", data.Services)
	}
	if data.Services[0].Provider != "NewService" || data.Services[0].Accessor != "Service" {
		t.Fatalf("service 0 = %+v, want NewService with accessor Service", data.Services[0])
	}
	if data.Services[1].Provider != "NewRepo" || data.Services[1].Accessor != "Repo" {
		t.Fatalf("service 1 = %+v, want NewRepo with accessor Repo", data.Services[1])
	}
	if !strings.Contains(debugJSON, `"accessor":"Service"`) || !strings.Contains(debugJSON, `"accessor":"Repo"`) {
		t.Fatalf("debug JSON does not show accessors:\n%s", debugJSON)
	}

	debugText, stderr, code := runBinary(t, dir, "debug:container")
	if code != 0 || stderr != "" {
		t.Fatalf("debug:container text: exit %d stderr %q\n%s", code, stderr, debugText)
	}
	for _, want := range []string{"accessor=Service", "accessor=Repo"} {
		if !strings.Contains(debugText, want) {
			t.Fatalf("debug text does not contain %q:\n%s", want, debugText)
		}
	}

	plain := newFixture(t, goodFiles())
	plainJSON, stderr, code := runBinary(t, plain, "debug:container", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("debug:container without accessors: exit %d stderr %q", code, stderr)
	}
	if strings.Contains(plainJSON, `"accessor"`) {
		t.Fatalf("debug JSON for a graph without accessors contains accessor:\n%s", plainJSON)
	}
	plainText, _, code := runBinary(t, plain, "debug:container")
	if code != 0 {
		t.Fatalf("debug:container text without accessors: exit %d", code)
	}
	if strings.Contains(plainText, "accessor=") {
		t.Fatalf("debug text for a graph without accessors contains accessor:\n%s", plainText)
	}
	compareGolden(t, "debug-container.json", plainJSON)
}

func TestBinaryAccessorProblemsInValidateAndGenerate(t *testing.T) {
	cases := []struct {
		name   string
		app    string
		code   string
		needle string
	}{
		{
			name: "invalid lowercase",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "db"},`+"\n"+serviceRow),
			code:   "INVALID_DESCRIPTOR",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "invalid hyphen",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "my-db"},`+"\n"+serviceRow),
			code:   "INVALID_DESCRIPTOR",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "duplicate",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "Value"},`+"\n"+
					`	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*app.Repo"}}, Lifetime: container.Singleton, Accessor: "Value"},`),
			code:   "DUPLICATE_ACCESSOR",
			needle: `{Provider: "NewService"`,
		},
		{
			name: "collides with Start",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "Start"},`+"\n"+serviceRow),
			code:   "ACCESSOR_COLLISION",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "collides with Stop",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "Stop"},`+"\n"+serviceRow),
			code:   "ACCESSOR_COLLISION",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "collides with Runtime",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "Runtime"},`+"\n"+serviceRow),
			code:   "ACCESSOR_COLLISION",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "collides with application method",
			app: appSource(containerImport, selfContained+"\nfunc (a *App) Extra() {}\n",
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Accessor: "Extra"},`+"\n"+serviceRow),
			code:   "ACCESSOR_COLLISION",
			needle: `{Provider: "NewRepo"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := newFixture(t, map[string]string{"app/app.go": tc.app})
			before := snapshot(t, dir)
			line, column := locate(t, tc.app, tc.needle, 0)

			for _, command := range []string{"validate", "generate"} {
				out, stderr, code := runBinary(t, dir, command, "--format=json")
				if code != 1 || stderr != "" {
					t.Fatalf("%s: exit %d stderr %q\n%s", command, code, stderr, out)
				}
				if command == "validate" {
					data := decodeData[validatePayload](t, parseEnvelope(t, out))
					if len(data.Diagnostics) != 1 {
						t.Fatalf("validate diagnostics = %+v", data.Diagnostics)
					}
					problem := data.Diagnostics[0]
					if problem.Code != tc.code {
						t.Fatalf("validate code = %s, want %s", problem.Code, tc.code)
					}
					if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != column {
						t.Fatalf("validate location = %+v, want app/app.go:%d:%d", problem.Location, line, column)
					}
				} else {
					data := decodeData[generatePayload](t, parseEnvelope(t, out))
					if len(data.Diagnostics) != 1 || len(data.Files) != 0 {
						t.Fatalf("generate data = %+v", data)
					}
					problem := data.Diagnostics[0]
					if problem.Code != tc.code {
						t.Fatalf("generate code = %s, want %s", problem.Code, tc.code)
					}
					if problem.Location.File != "app/app.go" || problem.Location.Line != line || problem.Location.Column != column {
						t.Fatalf("generate location = %+v, want app/app.go:%d:%d", problem.Location, line, column)
					}
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "app", "container_gen.go")); !os.IsNotExist(err) {
				t.Fatalf("refused generate wrote container_gen.go: %v", err)
			}
			if !equalSnapshots(before, snapshot(t, dir)) {
				t.Fatal("refused generate changed files")
			}
		})
	}
}

type messageDiagnostic struct {
	Code     string             `json:"code"`
	Message  string             `json:"message"`
	Location contracts.Location `json:"location"`
}

type messagePayloadData struct {
	Diagnostics []messageDiagnostic `json:"diagnostics"`
}

func TestBinaryUnknownDescriptorAndKeyFields(t *testing.T) {
	cases := []struct {
		name   string
		app    string
		field  string
		needle string
	}{
		{
			name: "descriptor field",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton, Future: "next"},`),
			field:  "Future",
			needle: "Future:",
		},
		{
			name: "key field",
			app: appSource(containerImport, selfContained,
				`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo", Future: "next"}, Lifetime: container.Singleton},`),
			field:  "Future",
			needle: "Future:",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := newFixture(t, map[string]string{"app/app.go": tc.app})
			line, column := locate(t, tc.app, tc.needle, 0)
			for _, command := range []string{"validate", "generate"} {
				out, stderr, code := runBinary(t, dir, command, "--format=json")
				if code != 1 || stderr != "" {
					t.Fatalf("%s: exit %d stderr %q\n%s", command, code, stderr, out)
				}
				diagnostics := decodeData[messagePayloadData](t, parseEnvelope(t, out)).Diagnostics
				var found *messageDiagnostic
				for i := range diagnostics {
					if diagnostics[i].Code == "UNKNOWN_FIELD" {
						found = &diagnostics[i]
						break
					}
				}
				if found == nil {
					t.Fatalf("%s diagnostics do not include UNKNOWN_FIELD: %+v", command, diagnostics)
				}
				if found.Location.File != "app/app.go" || found.Location.Line != line || found.Location.Column != column {
					t.Fatalf("%s UNKNOWN_FIELD location = %+v, want app/app.go:%d:%d", command, found.Location, line, column)
				}
				if !strings.Contains(found.Message, tc.field) || !strings.Contains(found.Message, "CLI version") {
					t.Fatalf("%s UNKNOWN_FIELD message = %q", command, found.Message)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "app", "container_gen.go")); !os.IsNotExist(err) {
				t.Fatalf("refused generate wrote container_gen.go: %v", err)
			}
		})
	}
}

func TestBinaryConstructorReturnsCleanupError(t *testing.T) {
	app := appSource(containerImport,
		`type Repo struct{}

func NewRepo() (*Repo, func() error, error) {
	return &Repo{}, func() error { return nil }, nil
}
`,
		`	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton},`)
	dir := newFixture(t, map[string]string{"app/app.go": app})
	if out, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 1 || stderr != "" {
		t.Fatalf("validate before generate: exit %d stderr %q\n%s", code, stderr, out)
	} else {
		data := decodeData[validatePayload](t, parseEnvelope(t, out))
		for _, diagnostic := range data.Diagnostics {
			if diagnostic.Code == "CONSTRUCTOR_MISMATCH" {
				t.Fatalf("constructor returning (T, func() error, error) was refused: %+v", data.Diagnostics)
			}
		}
	}
	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate with (T, func() error, error): exit %d stderr %q\n%s", code, stderr, out)
	}
	if out, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate --check with (T, func() error, error): exit %d stderr %q\n%s", code, stderr, out)
	}
	if out, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("validate with (T, func() error, error): exit %d stderr %q\n%s", code, stderr, out)
	}
	runGo(t, dir, "build", "./...")
}

const oldGeneratedSource = `// Code generated by container/gen. DO NOT EDIT.
// container: fingerprint 1dee511a58b5ee08d59d36b12a4b8d84c5d973a007fe82f1e1b3f339adcb9b94

package app

import (
	"context"
	"errors"
	"fmt"

	"example.com/fixture/dep"
	"github.com/concertalis/container"
)

// App is the generated container for this package.
type App struct {
	rt       *container.Runtime
	cleanups []func()
}

// NewApp returns a container with its own runtime.
func NewApp() *App {
	return &App{rt: container.NewRuntime()}
}

// Runtime returns the runtime overrides attach to.
func (a *App) Runtime() *container.Runtime {
	return a.rt
}

// Start constructs the graph in dependency order.
func (a *App) Start(ctx context.Context) error {
	_ = ctx
	if err := a.rt.Seal(); err != nil {
		return err
	}

	var errs []error
	var (
		p0   *dep.Repo
		p1   *Service
		bad0 bool
		bad1 bool
	)

	if override, ok := a.rt.Override(container.Key{Type: "*dep.Repo"}); ok {
		if value, ok := override.(*dep.Repo); ok {
			p0 = value
		} else {
			bad0 = true
			errs = append(errs, fmt.Errorf("container: override for %q has type %T, want %q", "*dep.Repo", override, "*dep.Repo"))
		}
	} else {
		p0 = NewRepo()
	}

	if bad0 {
		bad1 = true
	} else if override, ok := a.rt.Override(container.Key{Type: "*app.Service"}); ok {
		if value, ok := override.(*Service); ok {
			p1 = value
		} else {
			bad1 = true
			errs = append(errs, fmt.Errorf("container: override for %q has type %T, want %q", "*app.Service", override, "*Service"))
		}
	} else {
		p1 = NewService(p0)
	}

	_, _, _, _ = p0, bad0, p1, bad1

	if len(errs) > 0 {
		a.stop()
		return errors.Join(errs...)
	}
	if err := a.rt.Unused(); err != nil {
		a.stop()
		return err
	}
	return nil
}

// Stop runs the cleanups in reverse creation order.
func (a *App) Stop(ctx context.Context) error {
	_ = ctx
	a.stop()
	return nil
}

func (a *App) stop() {
	for i := len(a.cleanups) - 1; i >= 0; i-- {
		a.cleanups[i]()
	}
	a.cleanups = nil
}
`

func TestBinaryGenerateRepairsOldGeneratedFile(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go":           "package dep\n\ntype Repo struct{}\n",
		"app/app.go":           goodApp,
		"app/container_gen.go": oldGeneratedSource,
	})
	validateOut, _, code := runBinary(t, dir, "validate", "--format=json")
	if code != 1 {
		t.Fatalf("validate old generated file: exit %d\n%s", code, validateOut)
	}
	validateData := decodeData[validatePayload](t, parseEnvelope(t, validateOut))
	if len(validateData.Diagnostics) != 1 || validateData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("validate old generated file data = %+v", validateData)
	}
	location := validateData.Diagnostics[0].Location
	if location.File != "app/container_gen.go" || location.Line != 1 || location.Column != 1 {
		t.Fatalf("stale location = %+v", location)
	}

	checkOut, _, code := runBinary(t, dir, "generate", "--check", "--format=json")
	if code != 1 {
		t.Fatalf("generate --check old generated file: exit %d\n%s", code, checkOut)
	}
	checkData := decodeData[generatePayload](t, parseEnvelope(t, checkOut))
	if len(checkData.Files) != 0 || len(checkData.Diagnostics) != 1 || checkData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("generate --check old generated file data = %+v", checkData)
	}
	stillOld, err := os.ReadFile(filepath.Join(dir, "app", "container_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(stillOld) != oldGeneratedSource {
		t.Fatal("generate --check changed the old generated file")
	}

	if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate repairing old file: exit %d stderr %q\n%s", code, stderr, out)
	}
	repaired, err := os.ReadFile(filepath.Join(dir, "app", "container_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(repaired) == oldGeneratedSource {
		t.Fatal("generate did not replace the old generated file")
	}
	if string(repaired) == "" || !strings.HasPrefix(string(repaired), "// Code generated by container/gen. DO NOT EDIT.\n") {
		t.Fatalf("repaired file has no generated header:\n%s", repaired)
	}
	if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("validate after repair: exit %d stderr %q", code, stderr)
	}
	if _, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json"); code != 0 || stderr != "" {
		t.Fatalf("generate --check after repair: exit %d stderr %q", code, stderr)
	}
	runGo(t, dir, "build", "./...")
}

const oldContainerSum = `github.com/concertalis/container v0.3.0 h1:jaGOcaitn5XitUvEkIO/KAUw7Q+kX+rVq2rEDQxYqGs=
github.com/concertalis/container v0.3.0/go.mod h1:55GBiER4UOcURr5qoZvFhkTdJ6EU+Q5Z+wPEIhZKu8c=
github.com/concertalis/contracts v0.1.0 h1:XZfaDl6rc5K69BIQgLa6/zx4i1qCp3evNxFG4a16E/Q=
github.com/concertalis/contracts v0.1.0/go.mod h1:jPZCoML2wksRu1IWUFxq/8rk+S2DjmGPX68HdWju9zM=
golang.org/x/mod v0.43.0 h1:MFuq5J6s35W9D3IjkwyWc9vHh0nENOrt5K8Iof4ofmg=
golang.org/x/mod v0.43.0/go.mod h1:4ec1JnuyBz5+FIVhg86UsA39YG8BpnrZdJYSNHmGzHY=
golang.org/x/sync v0.25.0 h1:dJnifr0nMV8/SBnBvdo4eSGGnrc3O4FFx6IqvtLcmRs=
golang.org/x/sync v0.25.0/go.mod h1:sUUOizhqBxiL6pEWpqNLUiaJn1ShEbZ6BBqskPbjZm0=
golang.org/x/tools v0.53.0 h1:T3bIVp3zjHG9/aEiFk6BXxFh5/Vcbk7JA5hRq1cG8IU=
golang.org/x/tools v0.53.0/go.mod h1:vg+Vrb7y5mTTtxZLTdbTK8G745wcaLcsCtgCWgQONCI=
`

func newOldContainerFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/fixture\n\ngo 1.27\n\nrequire github.com/concertalis/container v0.3.0\n")
	writeFile(t, filepath.Join(dir, "go.sum"), oldContainerSum)
	for name, content := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}
	return dir
}

func TestBinaryGeneratesForContainerV030Application(t *testing.T) {
	t.Run("plain graph", func(t *testing.T) {
		dir := newOldContainerFixture(t, goodFiles())
		if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
			t.Fatalf("generate for v0.3.0 plain graph: exit %d stderr %q\n%s", code, stderr, out)
		}
		runGo(t, dir, "build", "./...")
		if out := runGo(t, dir, "run", "./cmd"); out != "started and stopped\n" {
			t.Fatalf("running v0.3.0 plain graph = %q", out)
		}
		if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
			t.Fatalf("validate v0.3.0 plain graph: exit %d stderr %q", code, stderr)
		}
	})

	t.Run("cleanups", func(t *testing.T) {
		app := `package app

import (
	"example.com/fixture/dep"
	"github.com/concertalis/container"
)

type Service struct {
	Repo *dep.Repo
}

func NewRepo() (*dep.Repo, func(), error) {
	return &dep.Repo{}, func() {}, nil
}

func NewService(repo *dep.Repo) (*Service, func() error, error) {
	return &Service{Repo: repo}, func() error { return nil }, nil
}

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*dep.Repo"}}, Lifetime: container.Singleton},
}
`
		main := `package main

import (
	"context"
	"fmt"

	"example.com/fixture/app"
)

func main() {
	instance := app.NewApp()
	if err := instance.Start(context.Background()); err != nil {
		panic(err)
	}
	if err := instance.Stop(context.Background()); err != nil {
		panic(err)
	}
	fmt.Println("clean")
}
`
		dir := newOldContainerFixture(t, map[string]string{
			"dep/dep.go":  "package dep\n\ntype Repo struct{}\n",
			"app/app.go":  app,
			"cmd/main.go": main,
		})
		if out, stderr, code := runBinary(t, dir, "generate", "--format=json"); code != 0 || stderr != "" {
			t.Fatalf("generate for v0.3.0 cleanup graph: exit %d stderr %q\n%s", code, stderr, out)
		}
		runGo(t, dir, "build", "./...")
		if out := runGo(t, dir, "run", "./cmd"); out != "clean\n" {
			t.Fatalf("running v0.3.0 cleanup graph = %q", out)
		}
		if _, stderr, code := runBinary(t, dir, "validate", "--format=json"); code != 0 || stderr != "" {
			t.Fatalf("validate v0.3.0 cleanup graph: exit %d stderr %q", code, stderr)
		}
	})
}

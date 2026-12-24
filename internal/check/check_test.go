package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/concertalis/concertalis/internal/diag"
	"github.com/concertalis/concertalis/internal/source"
	"github.com/concertalis/container"
	"github.com/concertalis/contracts"
)

func TestExpectedFileReportsGeneratorErrorAtList(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pkg := source.Package{
		ImportPath:   "example.com/fixture/app",
		Name:         "app",
		Dir:          filepath.Join(root, "app"),
		DirRel:       "app",
		TypeName:     "bad name",
		HasList:      true,
		ListLocation: contracts.Location{File: "app/app.go", Line: 5, Column: 2},
		ListElements: 1,
		Descriptors: []source.Descriptor{{
			Package:  "example.com/fixture/app",
			Provider: "NewRepo",
			Provides: container.Key{Type: "*dep.Repo"},
			Lifetime: container.Singleton,
			Location: contracts.Location{File: "app/app.go", Line: 6, Column: 2},
		}},
	}
	project := &source.Project{
		Module:   source.Module{Root: root, Path: "example.com/fixture"},
		Packages: []source.Package{pkg},
	}
	_, problem, err := expectedFile(project, pkg)
	if err != nil {
		t.Fatalf("expectedFile: %v", err)
	}
	if problem == nil {
		t.Fatal("expected a GENERATOR_ERROR problem")
	}
	if problem.Code != diag.CodeGeneratorError {
		t.Fatalf("code = %s, want %s", problem.Code, diag.CodeGeneratorError)
	}
	if problem.Location != pkg.ListLocation {
		t.Fatalf("location = %+v, want list location %+v", problem.Location, pkg.ListLocation)
	}
	if problem.Location.File != "app/app.go" || problem.Location.Line != 5 || problem.Location.Column != 2 {
		t.Fatalf("location = %+v, want app/app.go:5:2", problem.Location)
	}
}

func TestGuardOutputRefusesOutsideModule(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	root := filepath.Join(base, "module")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	file := File{
		Path:    "../outside/container_gen.go",
		Package: "example.com/fixture/app",
		absPath: filepath.Join(outside, "container_gen.go"),
	}
	problems, err := guardOutput(root, file)
	if err != nil {
		t.Fatalf("guardOutput: %v", err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %+v, want one", problems)
	}
	problem := problems[0]
	if problem.Code != diag.CodeOutputOutsideModule {
		t.Fatalf("code = %s, want %s", problem.Code, diag.CodeOutputOutsideModule)
	}
	if problem.Location.File != "../outside/container_gen.go" || problem.Location.Line != 1 || problem.Location.Column != 1 {
		t.Fatalf("location = %+v, want ../outside/container_gen.go:1:1", problem.Location)
	}
}

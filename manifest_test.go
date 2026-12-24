package concertalis

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestVersionConstant(t *testing.T) {
	t.Parallel()

	if Version != "0.2.0" {
		t.Errorf("Version = %q, want 0.2.0", Version)
	}
	if !validVersion(Version) {
		t.Errorf("Version %q is not major.minor.patch", Version)
	}
}

func TestReleaseValidate(t *testing.T) {
	t.Parallel()

	good := Release{Component: "contracts", Version: "0.1.0"}
	if err := good.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	for _, tc := range []struct {
		name    string
		release Release
	}{
		{"empty component", Release{Version: "0.1.0"}},
		{"uppercase component", Release{Component: "Contracts", Version: "0.1.0"}},
		{"empty version", Release{Component: "contracts"}},
		{"two parts", Release{Component: "contracts", Version: "0.1"}},
		{"v prefix", Release{Component: "contracts", Version: "v0.1.0"}},
		{"range", Release{Component: "contracts", Version: "^0.1.0"}},
		{"non numeric", Release{Component: "contracts", Version: "0.x.0"}},
	} {
		if err := tc.release.Validate(); err == nil {
			t.Errorf("%s: got nil, want an error", tc.name)
		}
	}
}

func TestManifestValidate(t *testing.T) {
	t.Parallel()

	if err := Pinned().Validate(); err != nil {
		t.Fatalf("Pinned().Validate(): %v", err)
	}

	for _, tc := range []struct {
		name    string
		mutate  func(*Manifest)
		message string
	}{
		{"empty name", func(m *Manifest) { m.Name = "" }, "manifest.name"},
		{"bad version", func(m *Manifest) { m.Version = "0.1" }, "manifest.version"},
		{"invalid release", func(m *Manifest) { m.Components[0].Version = "latest" }, "manifest.components[0]"},
		{"duplicate component", func(m *Manifest) {
			m.Components = append(m.Components, m.Components[0])
		}, "duplicate contracts"},
	} {
		manifest := Pinned()
		tc.mutate(&manifest)
		err := manifest.Validate()
		if err == nil {
			t.Errorf("%s: got nil, want an error", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.message) {
			t.Errorf("%s: error %q does not name %q", tc.name, err.Error(), tc.message)
		}
	}
}

func TestManifestLookup(t *testing.T) {
	t.Parallel()

	manifest := Pinned()
	release, ok := manifest.Lookup("kernel")
	if !ok {
		t.Fatal("Lookup(kernel): not found")
	}
	if release.Version != "0.2.0" {
		t.Errorf("Lookup(kernel): got version %q, want 0.2.0", release.Version)
	}
	if _, ok := manifest.Lookup("distribution"); ok {
		t.Error("Lookup(distribution): the distribution does not pin itself as a component")
	}
}

func TestPinnedVersions(t *testing.T) {
	t.Parallel()

	want := map[string]string{
		"contracts":    "0.1.0",
		"container":    "0.2.1",
		"config":       "0.2.0",
		"kernel":       "0.2.0",
		"console":      "0.2.0",
		"intelligence": "0.6.0",
	}
	manifest := Pinned()
	if len(manifest.Components) != len(want) {
		t.Fatalf("Pinned has %d components, want %d", len(manifest.Components), len(want))
	}
	for _, release := range manifest.Components {
		if got := want[release.Component]; got != release.Version {
			t.Errorf("%s = %q, want %q", release.Component, release.Version, got)
		}
		delete(want, release.Component)
	}
	if len(want) != 0 {
		t.Errorf("Pinned is missing components: %v", want)
	}
}

func TestPinnedIsACopy(t *testing.T) {
	t.Parallel()

	first := Pinned()
	first.Components[0].Version = "9.9.9"
	first.Components = append(first.Components, Release{Component: "extra", Version: "1.0.0"})

	second := Pinned()
	if second.Components[0].Version != "0.1.0" {
		t.Errorf("Pinned returned shared state: first component is %q", second.Components[0].Version)
	}
	if _, ok := second.Lookup("extra"); ok {
		t.Error("Pinned returned a shared slice: the appended component survived")
	}
}

func TestValidationError(t *testing.T) {
	t.Parallel()

	err := (&ValidationError{Field: "manifest.name", Problem: "want a name"}).Error()
	if !strings.Contains(err, "manifest.name") {
		t.Errorf("Error: got %q", err)
	}
}

func TestRootImportsOnlyStandardLibrary(t *testing.T) {
	t.Parallel()

	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	fset := token.NewFileSet()
	for _, name := range matches {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("%s: import %s: %v", name, spec.Path.Value, err)
			}
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") {
				t.Errorf("%s imports %q, want only the standard library", name, path)
			}
		}
	}
}

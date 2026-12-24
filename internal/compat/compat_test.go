package compat

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "github.com/concertalis/config"
	_ "github.com/concertalis/console"
	_ "github.com/concertalis/container"
	_ "github.com/concertalis/contracts"
	_ "github.com/concertalis/intelligence"
	_ "github.com/concertalis/kernel"

	"github.com/concertalis/concertalis"
)

const modulePrefix = "github.com/concertalis/"

type requireLine struct {
	path     string
	version  string
	indirect bool
}

type replaceLine struct {
	oldPath string
	newPath string
}

func parseGoMod(t *testing.T, text string) ([]requireLine, []replaceLine) {
	t.Helper()
	var requires []requireLine
	var replaces []replaceLine
	inRequireBlock := false
	inReplaceBlock := false
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if line == "require (" {
			inRequireBlock = true
			continue
		}
		if line == "replace (" {
			inReplaceBlock = true
			continue
		}
		if line == ")" {
			inRequireBlock = false
			inReplaceBlock = false
			continue
		}
		if !inRequireBlock && strings.HasPrefix(line, "require ") {
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				requires = append(requires, requireLine{
					path:     fields[1],
					version:  fields[2],
					indirect: strings.Contains(line, "// indirect"),
				})
			}
			continue
		}
		if !inReplaceBlock && strings.HasPrefix(line, "replace ") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "replace "))
			if oldPath, target, ok := strings.Cut(rest, " => "); ok {
				replaces = append(replaces, replaceLine{oldPath: strings.TrimSpace(oldPath), newPath: strings.TrimSpace(target)})
			}
			continue
		}
		if inRequireBlock {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				requires = append(requires, requireLine{
					path:     fields[0],
					version:  fields[1],
					indirect: strings.Contains(line, "// indirect"),
				})
			}
			continue
		}
		if inReplaceBlock {
			if oldPath, target, ok := strings.Cut(line, "=>"); ok {
				replaces = append(replaces, replaceLine{oldPath: strings.TrimSpace(oldPath), newPath: strings.TrimSpace(target)})
			}
		}
	}
	return requires, replaces
}

func checkGoMod(t *testing.T, requires []requireLine, replaces []replaceLine, pinned concertalis.Manifest) {
	t.Helper()
	direct := make(map[string]string)
	for _, r := range requires {
		if r.path == "github.com/concertalis/concertalis" {
			continue
		}
		if !r.indirect {
			direct[r.path] = r.version
		}
	}
	allowedExtra := map[string]bool{"golang.org/x/tools": true}
	for path := range direct {
		if strings.HasPrefix(path, modulePrefix) {
			continue
		}
		if !allowedExtra[path] {
			t.Errorf("unexpected direct dependency %s", path)
		}
	}
	if len(replaces) > 1 {
		t.Fatalf("got %d replacements, want at most the container one", len(replaces))
	}
	for _, r := range replaces {
		if r.oldPath != "github.com/concertalis/container" {
			t.Errorf("unexpected replacement for %s", r.oldPath)
		}
	}
	containerReplaced := len(replaces) == 1 && replaces[0].oldPath == "github.com/concertalis/container" &&
		replaces[0].newPath == "../container"

	for _, release := range pinned.Components {
		path := modulePrefix + release.Component
		version, ok := direct[path]
		if !ok {
			t.Errorf("%s is pinned but not required directly in go.mod", release.Component)
			continue
		}
		want := "v" + release.Version
		if version == want {
			continue
		}
		if release.Component == "container" && containerReplaced &&
			release.Version == "0.2.1" && version == "v0.2.0" {
			continue
		}
		t.Errorf("%s: Pinned says %s but go.mod requires %s", release.Component, want, version)
	}
}

func TestGoModMatchesPinned(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	requires, replaces := parseGoMod(t, string(text))
	checkGoMod(t, requires, replaces, concertalis.Pinned())
}

var tableRow = regexp.MustCompile(`^\|\s*([a-z0-9-]+)\s*\|\s*([0-9]+\.[0-9]+\.[0-9]+)\s*\|$`)

func TestCompatibilityDocMatchesPinned(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.Join("..", "..", "docs", "compatibility.md"))
	if err != nil {
		t.Fatalf("read docs/compatibility.md: %v", err)
	}
	documented := make(map[string]string)
	for line := range strings.SplitSeq(string(text), "\n") {
		match := tableRow.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		if _, exists := documented[match[1]]; exists {
			t.Errorf("docs/compatibility.md lists %s twice", match[1])
		}
		documented[match[1]] = match[2]
	}
	want := make(map[string]string)
	for _, release := range concertalis.Pinned().Components {
		want[release.Component] = release.Version
	}
	if len(documented) != len(want) {
		t.Errorf("docs/compatibility.md lists %d components, want %d", len(documented), len(want))
	}
	for component, version := range want {
		if got, ok := documented[component]; !ok {
			t.Errorf("docs/compatibility.md is missing %s", component)
		} else if got != version {
			t.Errorf("docs/compatibility.md: %s is %s, want %s", component, got, version)
		}
	}
	for component := range documented {
		if _, ok := want[component]; !ok {
			t.Errorf("docs/compatibility.md lists unknown component %s", component)
		}
	}
}

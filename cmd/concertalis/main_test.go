package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/concertalis/contracts"
)

var testBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "concertalis-test-bin-*")
	if err != nil {
		panic(err)
	}
	name := "concertalis"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	testBinary = filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", testBinary, ".")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		panic("build test binary: " + err.Error() + "\n" + string(output))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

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

func containerRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join(repoRoot(t), "..", "container"))
	if err != nil {
		t.Fatalf("abs container root: %v", err)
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

func newFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module example.com/fixture\n\ngo 1.27\n\nrequire github.com/concertalis/container v0.2.0\n\nreplace github.com/concertalis/container => " + filepath.ToSlash(containerRoot(t)) + "\n"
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

func runBinary(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(testBinary, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func runGo(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %v: %v\n%s", args, err, output)
	}
	return string(output)
}

//nolint:govet // fieldalignment: test envelope field order
type envelope struct {
	SchemaVersion int             `json:"schema_version"`
	OK            bool            `json:"ok"`
	ExitCode      int             `json:"exit_code"`
	Command       []string        `json:"command"`
	Data          json.RawMessage `json:"data"`
	Problems      []struct {
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
		Detail  string `json:"detail"`
	} `json:"problems"`
	Error string `json:"error"`
}

//nolint:govet // fieldalignment: JSON payload field order
type validatePayload struct {
	SchemaVersion int                    `json:"schema_version"`
	Kind          string                 `json:"kind"`
	Module        string                 `json:"module"`
	Revision      string                 `json:"revision"`
	Valid         bool                   `json:"valid"`
	Diagnostics   []contracts.Diagnostic `json:"diagnostics"`
}

//nolint:govet // fieldalignment: JSON payload field order
type generatePayload struct {
	SchemaVersion int                    `json:"schema_version"`
	Kind          string                 `json:"kind"`
	Module        string                 `json:"module"`
	Revision      string                 `json:"revision"`
	Check         bool                   `json:"check"`
	Files         []generateFile         `json:"files"`
	Diagnostics   []contracts.Diagnostic `json:"diagnostics"`
}

type generateFile struct {
	Path        string `json:"path"`
	Package     string `json:"package"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
}

//nolint:govet // fieldalignment: JSON payload field order
type debugPayload struct {
	SchemaVersion int                    `json:"schema_version"`
	Kind          string                 `json:"kind"`
	Module        string                 `json:"module"`
	Revision      string                 `json:"revision"`
	Complete      bool                   `json:"complete"`
	Services      []debugService         `json:"services"`
	Diagnostics   []contracts.Diagnostic `json:"diagnostics"`
}

type debugService struct {
	Package  string             `json:"package"`
	Key      string             `json:"key"`
	Provider string             `json:"provider"`
	Lifetime string             `json:"lifetime"`
	Requires []string           `json:"requires"`
	Location contracts.Location `json:"location"`
}

//nolint:govet // fieldalignment: JSON payload field order
type versionPayload struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`
	Version       string `json:"version"`
	Components    []struct {
		Component string `json:"component"`
		Version   string `json:"version"`
	} `json:"components"`
}

func parseEnvelope(t *testing.T, output string) envelope {
	t.Helper()
	if strings.Count(output, "\n") != 1 || !strings.HasSuffix(output, "\n") {
		t.Fatalf("JSON stdout should be one line:\n%s", output)
	}
	var env envelope
	if err := json.Unmarshal([]byte(output), &env); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, output)
	}
	return env
}

func decodeData[T any](t *testing.T, env envelope) T {
	t.Helper()
	var data T
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode data: %v\n%s", err, env.Data)
	}
	return data
}

func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir golden: %v", err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden %s: %v", path, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with UPDATE_GOLDEN=1 after reviewing output)", path, err)
	}
	if !bytes.Equal(want, []byte(got)) {
		t.Fatalf("output differs from testdata/golden/%s\n--- want\n%s\n--- got\n%s", name, want, got)
	}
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

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, linkErr := os.Readlink(path)
			if linkErr != nil {
				return linkErr
			}
			files[filepath.ToSlash(rel)] = "symlink:" + target
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(content)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	return files
}

func equalSnapshots(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func TestBinaryVersionJSON(t *testing.T) {
	dir := t.TempDir()
	output, stderr, code := runBinary(t, dir, "version", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("version: exit %d stderr %q", code, stderr)
	}
	env := parseEnvelope(t, output)
	if !env.OK || env.ExitCode != 0 {
		t.Fatalf("version envelope: %+v", env)
	}
	data := decodeData[versionPayload](t, env)
	if data.Kind != "version" || data.Version != "0.2.0" || len(data.Components) != 6 {
		t.Fatalf("version data = %+v", data)
	}
	compareGolden(t, "version.json", output)
	again, _, _ := runBinary(t, dir, "version", "--format=json")
	if again != output {
		t.Fatal("version JSON is not byte-stable")
	}
	text, stderr, code := runBinary(t, dir, "version")
	if code != 0 || stderr != "" || !strings.HasPrefix(text, "concertalis 0.2.0\n") {
		t.Fatalf("version text: exit %d stdout %q stderr %q", code, text, stderr)
	}
	textAgain, _, _ := runBinary(t, dir, "version")
	if textAgain != text {
		t.Fatal("version text is not byte-stable")
	}
}

const goodApp = `package app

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
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*dep.Repo"}}, Lifetime: container.Singleton},
}
`

const goodAppError = `package app

import (
	"example.com/fixture/dep"
	"github.com/concertalis/container"
)

type Service struct {
	Repo *dep.Repo
}

func NewRepo() *dep.Repo { return &dep.Repo{} }

func NewService(repo *dep.Repo) (*Service, error) { return &Service{Repo: repo}, nil }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*dep.Repo"}}, Lifetime: container.Singleton},
}
`

const goodMain = `package main

import (
	"context"
	"fmt"
	"os"

	"example.com/fixture/app"
)

func main() {
	instance := app.NewApp()
	if err := instance.Start(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := instance.Stop(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("started and stopped")
}
`

func goodFiles() map[string]string {
	return map[string]string{
		"dep/dep.go":  "package dep\n\ntype Repo struct{}\n",
		"app/app.go":  goodApp,
		"cmd/main.go": goodMain,
	}
}

func TestBinaryGoodAppAndStaleCycle(t *testing.T) {
	dir := newFixture(t, goodFiles())

	generateJSON, stderr, code := runBinary(t, dir, "generate", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("generate: exit %d stderr %q\n%s", code, stderr, generateJSON)
	}
	generateEnv := parseEnvelope(t, generateJSON)
	generateData := decodeData[generatePayload](t, generateEnv)
	if generateData.Kind != "generate" || len(generateData.Files) != 1 || generateData.Files[0].Path != "app/container_gen.go" {
		t.Fatalf("generate data = %+v", generateData)
	}
	compareGolden(t, "generate-good.json", generateJSON)
	generateAgain, _, _ := runBinary(t, dir, "generate", "--format=json")
	if generateAgain != generateJSON {
		t.Fatal("second generate JSON differs from the first")
	}
	generated, err := os.ReadFile(filepath.Join(dir, "app", "container_gen.go"))
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	if !strings.HasPrefix(string(generated), "// Code generated by container/gen. DO NOT EDIT.\n") {
		t.Fatalf("generated file has no header:\n%s", generated)
	}
	runGo(t, dir, "build", "./...")
	if output := runGo(t, dir, "run", "./cmd"); output != "started and stopped\n" {
		t.Fatalf("running generated app = %q", output)
	}

	validateJSON, stderr, code := runBinary(t, dir, "validate", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("validate: exit %d stderr %q\n%s", code, stderr, validateJSON)
	}
	validateEnv := parseEnvelope(t, validateJSON)
	validateData := decodeData[validatePayload](t, validateEnv)
	if !validateData.Valid || validateData.Kind != "validate" || len(validateData.Diagnostics) != 0 {
		t.Fatalf("validate data = %+v", validateData)
	}
	compareGolden(t, "validate-valid.json", validateJSON)
	validateAgain, _, _ := runBinary(t, dir, "validate", "--format=json")
	if validateAgain != validateJSON {
		t.Fatal("second validate JSON differs from the first")
	}
	validateText, stderr, code := runBinary(t, dir, "validate")
	if code != 0 || stderr != "" || validateText != "valid: example.com/fixture (revision "+validateData.Revision+")\n" {
		t.Fatalf("validate text: exit %d stdout %q stderr %q", code, validateText, stderr)
	}
	validateTextAgain, _, _ := runBinary(t, dir, "validate")
	if validateTextAgain != validateText {
		t.Fatal("validate text is not byte-stable")
	}

	debugJSON, stderr, code := runBinary(t, dir, "debug:container", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("debug:container: exit %d stderr %q\n%s", code, stderr, debugJSON)
	}
	debugEnv := parseEnvelope(t, debugJSON)
	debugData := decodeData[debugPayload](t, debugEnv)
	if !debugData.Complete || debugData.Kind != "debug:container" || len(debugData.Services) != 2 {
		t.Fatalf("debug data = %+v", debugData)
	}
	if debugData.Services[0].Key != "*app.Service" || debugData.Services[1].Key != "*dep.Repo" {
		t.Fatalf("services are not sorted by package then key: %+v", debugData.Services)
	}
	compareGolden(t, "debug-container.json", debugJSON)
	debugAgain, _, _ := runBinary(t, dir, "debug", "container", "--format=json")
	if debugAgain != debugJSON {
		t.Fatal("debug:container and debug container JSON differ")
	}
	debugText, stderr, code := runBinary(t, dir, "debug:container")
	if code != 0 || stderr != "" || len(strings.Split(strings.TrimSpace(debugText), "\n")) != 2 {
		t.Fatalf("debug text: exit %d stdout %q stderr %q", code, debugText, stderr)
	}
	debugTextAgain, _, _ := runBinary(t, dir, "debug", "container")
	if debugTextAgain != debugText {
		t.Fatal("debug text is not byte-stable")
	}

	writeFile(t, filepath.Join(dir, "app", "app.go"), goodAppError)
	checkStaleJSON, _, code := runBinary(t, dir, "generate", "--check", "--format=json")
	if code != 1 {
		t.Fatalf("generate --check on stale file: exit %d\n%s", code, checkStaleJSON)
	}
	checkStaleEnv := parseEnvelope(t, checkStaleJSON)
	checkStaleData := decodeData[generatePayload](t, checkStaleEnv)
	if checkStaleData.Check != true || len(checkStaleData.Files) != 0 || len(checkStaleData.Diagnostics) != 1 ||
		checkStaleData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("generate --check stale data = %+v", checkStaleData)
	}
	compareGolden(t, "generate-check-stale.json", checkStaleJSON)

	validateStaleJSON, _, code := runBinary(t, dir, "validate", "--format=json")
	if code != 1 {
		t.Fatalf("validate stale: exit %d\n%s", code, validateStaleJSON)
	}
	validateStaleData := decodeData[validatePayload](t, parseEnvelope(t, validateStaleJSON))
	if validateStaleData.Valid || len(validateStaleData.Diagnostics) != 1 || validateStaleData.Diagnostics[0].Code != "GENERATED_STALE" {
		t.Fatalf("validate stale data = %+v", validateStaleData)
	}
	if validateStaleData.Diagnostics[0].Location.File != "app/container_gen.go" ||
		validateStaleData.Diagnostics[0].Location.Line != 1 || validateStaleData.Diagnostics[0].Location.Column != 1 {
		t.Fatalf("stale location = %+v", validateStaleData.Diagnostics[0].Location)
	}
	compareGolden(t, "validate-stale.json", validateStaleJSON)

	generateFixed, _, code := runBinary(t, dir, "generate", "--format=json")
	if code != 0 {
		t.Fatalf("generate after constructor change: exit %d\n%s", code, generateFixed)
	}
	generateFixedAgain, _, _ := runBinary(t, dir, "generate", "--format=json")
	if generateFixedAgain != generateFixed {
		t.Fatal("generate after constructor change is not byte-stable")
	}
	checkOKJSON, stderr, code := runBinary(t, dir, "generate", "--check", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("generate --check after fixing: exit %d stderr %q\n%s", code, stderr, checkOKJSON)
	}
	checkOKData := decodeData[generatePayload](t, parseEnvelope(t, checkOKJSON))
	if !checkOKData.Check || len(checkOKData.Files) != 1 || len(checkOKData.Diagnostics) != 0 {
		t.Fatalf("generate --check ok data = %+v", checkOKData)
	}
	compareGolden(t, "generate-check-ok.json", checkOKJSON)
	runGo(t, dir, "build", "./...")
	if output := runGo(t, dir, "run", "./cmd"); output != "started and stopped\n" {
		t.Fatalf("running regenerated app = %q", output)
	}
}

func appSource(imports, declarations, list string) string {
	return "package app\n\nimport (\n" + imports + "\n)\n\n" + declarations + "\n//concertalis:container App\nvar services = []container.Descriptor{\n" + list + "\n}\n"
}

const (
	depImport       = `"example.com/fixture/dep"`
	containerImport = `"github.com/concertalis/container"`
)

//nolint:govet // fieldalignment: fixture case fields are grouped together
type diagnosticCase struct {
	name       string
	files      map[string]string
	code       string
	file       string
	needle     string
	occurrence int
	prepare    func(t *testing.T, dir string)
}

func TestBinaryDiagnosticCodes(t *testing.T) {
	cases := []diagnosticCase{
		{
			name: "MARKER_MISSING_NAME",
			files: map[string]string{
				"app/app.go": "package app\n\nimport " + containerImport + "\n\n//concertalis:container\nvar services = []container.Descriptor{\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n",
			},
			code:   "MARKER_MISSING_NAME",
			file:   "app/app.go",
			needle: "//concertalis:container",
		},
		{
			name: "MARKER_INVALID_NAME",
			files: map[string]string{
				"app/app.go": "package app\n\nimport " + containerImport + "\n\n//concertalis:container app\nvar services = []container.Descriptor{\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n",
			},
			code:   "MARKER_INVALID_NAME",
			file:   "app/app.go",
			needle: "//concertalis:container",
		},
		{
			name: "MARKER_TARGET",
			files: map[string]string{
				"app/app.go": "package app\n\nimport " + containerImport + "\n\n//concertalis:container App\nvar services = []container.Key{{Type: \"*dep.Repo\"}}\n",
			},
			code:   "MARKER_TARGET",
			file:   "app/app.go",
			needle: "//concertalis:container",
		},
		{
			name: "SECOND_MARKER",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": "package app\n\nimport (\n" + depImport + "\n" + containerImport + "\n)\n\nfunc NewRepo() *dep.Repo { return &dep.Repo{} }\n\n//concertalis:container App\nvar services = []container.Descriptor{\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n\n//concertalis:container Other\nvar more = []container.Descriptor{\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n",
			},
			code:       "SECOND_MARKER",
			file:       "app/app.go",
			needle:     "//concertalis:container",
			occurrence: 1,
		},
		{
			name: "NO_MARKED_LIST",
			files: map[string]string{
				"app/app.go": "package app\n",
			},
			code: "NO_MARKED_LIST",
			file: "go.mod",
		},
		{
			name: "NOT_CONSTANT",
			files: map[string]string{
				"app/app.go": "package app\n\nimport " + containerImport + "\n\nfunc makeProvider() string { return \"NewRepo\" }\n\n//concertalis:container App\nvar services = []container.Descriptor{\n\t{Provider: makeProvider(), Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n",
			},
			code:       "NOT_CONSTANT",
			file:       "app/app.go",
			needle:     "makeProvider()",
			occurrence: 1,
		},
		{
			name: "UNNAMED_FIELD",
			files: map[string]string{
				"app/app.go": appSource(containerImport, "", `	{"NewRepo", container.Key{Type: "*dep.Repo"}, nil, container.Singleton},`),
			},
			code:   "UNNAMED_FIELD",
			file:   "app/app.go",
			needle: `"NewRepo"`,
		},
		{
			name: "INVALID_LITERAL",
			files: map[string]string{
				"app/app.go": appSource(containerImport, "", `	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Requires: nil, Lifetime: container.Singleton},`),
			},
			code:   "INVALID_LITERAL",
			file:   "app/app.go",
			needle: "nil,",
		},
		{
			name: "EMPTY_DESCRIPTOR_LIST",
			files: map[string]string{
				"app/app.go": appSource(containerImport, "", "\t"),
			},
			code:   "EMPTY_DESCRIPTOR_LIST",
			file:   "app/app.go",
			needle: "[]container.Descriptor",
		},
		{
			name: "INVALID_DESCRIPTOR",
			files: map[string]string{
				"app/app.go": appSource(containerImport, "", `	{Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},`),
			},
			code:   "INVALID_DESCRIPTOR",
			file:   "app/app.go",
			needle: `{Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton}`,
		},
		{
			name: "DUPLICATE_PROVIDER",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": appSource(depImport+"\n"+containerImport,
					"func NewRepo() *dep.Repo { return &dep.Repo{} }\n",
					"\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},"),
			},
			code:       "DUPLICATE_PROVIDER",
			file:       "app/app.go",
			needle:     `{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},`,
			occurrence: 1,
		},
		{
			name: "MISSING_BINDING",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": appSource(depImport+"\n"+containerImport,
					"type Service struct { Repo *dep.Repo }\n\nfunc NewService(repo *dep.Repo) *Service { return &Service{Repo: repo} }\n",
					"\t{Provider: \"NewService\", Provides: container.Key{Type: \"*app.Service\"}, Requires: []container.Key{{Type: \"*dep.Repo\"}}, Lifetime: container.Singleton},"),
			},
			code:   "MISSING_BINDING",
			file:   "app/app.go",
			needle: `{Provider: "NewService"`,
		},
		{
			name: "CYCLE",
			files: map[string]string{
				"app/app.go": appSource(containerImport,
					"type A struct{}\ntype B struct{}\n\nfunc NewA(b *B) *A { return &A{} }\nfunc NewB(a *A) *B { return &B{} }\n",
					"\t{Provider: \"NewA\", Provides: container.Key{Type: \"*app.A\"}, Requires: []container.Key{{Type: \"*app.B\"}}, Lifetime: container.Singleton},\n\t{Provider: \"NewB\", Provides: container.Key{Type: \"*app.B\"}, Requires: []container.Key{{Type: \"*app.A\"}}, Lifetime: container.Singleton},"),
			},
			code:   "CYCLE",
			file:   "app/app.go",
			needle: `{Provider: "NewA"`,
		},
		{
			name: "SCOPE_LEAK",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": appSource(depImport+"\n"+containerImport,
					"type Service struct { Repo *dep.Repo }\n\nfunc NewRepo() *dep.Repo { return &dep.Repo{} }\n\nfunc NewService(repo *dep.Repo) *Service { return &Service{Repo: repo} }\n",
					"\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Transient},\n\t{Provider: \"NewService\", Provides: container.Key{Type: \"*app.Service\"}, Requires: []container.Key{{Type: \"*dep.Repo\"}}, Lifetime: container.Singleton},"),
			},
			code:   "SCOPE_LEAK",
			file:   "app/app.go",
			needle: `{Provider: "NewService"`,
		},
		{
			name: "CONSTRUCTOR_MISMATCH",
			files: map[string]string{
				"app/app.go": appSource(containerImport,
					"type Service struct{}\n\nfunc NewRepo() *Service { return &Service{} }\n",
					"\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},"),
			},
			code:   "CONSTRUCTOR_MISMATCH",
			file:   "app/app.go",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "UNSUPPORTED_LIFETIME",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": appSource(depImport+"\n"+containerImport,
					"func NewRepo() *dep.Repo { return &dep.Repo{} }\n",
					"\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Scoped},"),
			},
			code:   "UNSUPPORTED_LIFETIME",
			file:   "app/app.go",
			needle: `{Provider: "NewRepo"`,
		},
		{
			name: "GENERATED_MISSING",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": goodApp,
			},
			code: "GENERATED_MISSING",
			file: "app/container_gen.go",
		},
		{
			name: "GENERATED_STALE",
			files: map[string]string{
				"dep/dep.go":           "package dep\n\ntype Repo struct{}\n",
				"app/app.go":           goodApp,
				"app/container_gen.go": "// Code generated by container/gen. DO NOT EDIT.\n// container: fingerprint " + strings.Repeat("0", 64) + "\n\npackage app\n",
			},
			code: "GENERATED_STALE",
			file: "app/container_gen.go",
		},
		{
			name: "GENERATED_NOT_OURS",
			files: map[string]string{
				"dep/dep.go":           "package dep\n\ntype Repo struct{}\n",
				"app/app.go":           goodApp,
				"app/container_gen.go": "package app\n\nvar byHand = true\n",
			},
			code: "GENERATED_NOT_OURS",
			file: "app/container_gen.go",
		},
		{
			name: "GENERATED_SYMLINK",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": goodApp,
				"target.txt": "// Code generated by container/gen. DO NOT EDIT.\n",
			},
			code: "GENERATED_SYMLINK",
			file: "app/container_gen.go",
			prepare: func(t *testing.T, dir string) {
				link := filepath.Join(dir, "app", "container_gen.go")
				if err := os.Symlink(filepath.Join("..", "target.txt"), link); err != nil {
					t.Skipf("symlinks unavailable on this platform: %v", err)
				}
			},
		},
		{
			name: "PACKAGE_ERROR",
			files: map[string]string{
				"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
				"app/app.go": "package app\n\nimport (\n" + depImport + "\n" + containerImport + "\n)\n\nfunc NewRepo() *dep.Repo { return &dep.Repo{} }\n\n//concertalis:container App\nvar services = []container.Descriptor{\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n\nvar broken = doesNotExist\n",
			},
			code:   "PACKAGE_ERROR",
			file:   "app/app.go",
			needle: "doesNotExist",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := newFixture(t, tc.files)
			if tc.prepare != nil {
				tc.prepare(t, dir)
			}
			stdout, stderr, code := runBinary(t, dir, "validate", "--format=json")
			if code != 1 {
				t.Fatalf("validate exit = %d, want 1\nstdout: %s\nstderr: %s", code, stdout, stderr)
			}
			if stderr != "" {
				t.Fatalf("JSON validate wrote stderr: %q", stderr)
			}
			env := parseEnvelope(t, stdout)
			if env.OK || env.ExitCode != 1 {
				t.Fatalf("envelope = %+v", env)
			}
			data := decodeData[validatePayload](t, env)
			if data.Valid || len(data.Diagnostics) != 1 {
				t.Fatalf("diagnostics = %+v", data.Diagnostics)
			}
			problem := data.Diagnostics[0]
			if problem.Code != tc.code {
				t.Fatalf("code = %s, want %s (all: %+v)", problem.Code, tc.code, data.Diagnostics)
			}
			if err := problem.Validate(); err != nil {
				t.Fatalf("diagnostic does not satisfy contracts: %v", err)
			}
			if problem.Severity != contracts.SeverityError {
				t.Fatalf("severity = %v", problem.Severity)
			}
			wantFile := tc.file
			if wantFile == "" {
				wantFile = "app/app.go"
			}
			line, column := uint32(1), uint32(1)
			if tc.needle != "" {
				content := tc.files[wantFile]
				line, column = locate(t, content, tc.needle, tc.occurrence)
			}
			if problem.Location.File != wantFile || problem.Location.Line != line || problem.Location.Column != column {
				t.Fatalf("location = %+v, want %s:%d:%d", problem.Location, wantFile, line, column)
			}
			if problem.Symbol == "" {
				t.Fatal("diagnostic has an empty symbol")
			}
			if problem.Revision != contracts.Revision(data.Revision) {
				t.Fatalf("diagnostic revision = %q, want %q", problem.Revision, data.Revision)
			}
		})
	}
}

func TestBinaryUsageErrorsJSON(t *testing.T) {
	dir := t.TempDir()
	usageJSON, stderr, code := runBinary(t, dir, "validate", "--bogus", "--format=json")
	if code != 2 || stderr != "" {
		t.Fatalf("usage error: exit %d stderr %q\n%s", code, stderr, usageJSON)
	}
	usageEnv := parseEnvelope(t, usageJSON)
	if usageEnv.OK || usageEnv.ExitCode != 2 || len(usageEnv.Problems) != 1 {
		t.Fatalf("usage envelope = %+v", usageEnv)
	}
	compareGolden(t, "validate-usage.json", usageJSON)

	empty := t.TempDir()
	noModuleJSON, stderr, code := runBinary(t, empty, "validate", "--format=json")
	if code != 2 || stderr != "" {
		t.Fatalf("no-module: exit %d stderr %q\n%s", code, stderr, noModuleJSON)
	}
	noModuleEnv := parseEnvelope(t, noModuleJSON)
	if noModuleEnv.OK || noModuleEnv.ExitCode != 2 || !strings.Contains(noModuleEnv.Error, "no go.mod found") {
		t.Fatalf("no-module envelope = %+v", noModuleEnv)
	}
	compareGolden(t, "no-module.json", noModuleJSON)

	missingJSON, _, code := runBinary(t, empty, "validate", "--format=json", "--dir", "missing")
	if code != 2 {
		t.Fatalf("missing dir: exit %d\n%s", code, missingJSON)
	}
	missingEnv := parseEnvelope(t, missingJSON)
	if missingEnv.OK || missingEnv.ExitCode != 2 || missingEnv.Error == "" {
		t.Fatalf("missing-dir envelope = %+v", missingEnv)
	}
}

func TestBinaryGenerateCheckMissingWritesNothing(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
		"app/app.go": goodApp,
	})
	out, _, code := runBinary(t, dir, "generate", "--check", "--format=json")
	if code != 1 {
		t.Fatalf("generate --check missing: exit %d\n%s", code, out)
	}
	data := decodeData[generatePayload](t, parseEnvelope(t, out))
	if len(data.Files) != 0 || len(data.Diagnostics) != 1 || data.Diagnostics[0].Code != "GENERATED_MISSING" {
		t.Fatalf("generate --check missing data = %+v", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "app", "container_gen.go")); !os.IsNotExist(err) {
		t.Fatalf("generate --check created the file: %v", err)
	}
}

func TestBinaryTwoPackages(t *testing.T) {
	alpha := `package alpha

import "github.com/concertalis/container"

type Alpha struct{}

func NewAlpha() *Alpha { return &Alpha{} }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewAlpha", Provides: container.Key{Type: "*alpha.Alpha"}, Lifetime: container.Singleton},
}
`
	beta := `package beta

import "github.com/concertalis/container"

type Beta struct{}

func NewBeta() *Beta { return &Beta{} }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewBeta", Provides: container.Key{Type: "*beta.Beta"}, Lifetime: container.Singleton},
}
`
	dir := newFixture(t, map[string]string{
		"alpha/alpha.go": alpha,
		"beta/beta.go":   beta,
	})
	generateJSON, _, code := runBinary(t, dir, "generate", "--format=json")
	if code != 0 {
		t.Fatalf("generate two packages: exit %d\n%s", code, generateJSON)
	}
	data := decodeData[generatePayload](t, parseEnvelope(t, generateJSON))
	if len(data.Files) != 2 || data.Files[0].Path != "alpha/container_gen.go" || data.Files[1].Path != "beta/container_gen.go" {
		t.Fatalf("files = %+v", data.Files)
	}
	compareGolden(t, "generate-two.json", generateJSON)
	again, _, _ := runBinary(t, dir, "generate", "--format=json")
	if again != generateJSON {
		t.Fatal("two-package generate JSON is not byte-stable")
	}
	runGo(t, dir, "build", "./...")
	validateJSON, _, code := runBinary(t, dir, "validate", "--format=json")
	if code != 0 {
		t.Fatalf("validate two packages: exit %d\n%s", code, validateJSON)
	}
	debugJSON, _, code := runBinary(t, dir, "debug:container", "--format=json")
	if code != 0 {
		t.Fatalf("debug two packages: exit %d\n%s", code, debugJSON)
	}
	debugData := decodeData[debugPayload](t, parseEnvelope(t, debugJSON))
	if !debugData.Complete || len(debugData.Services) != 2 ||
		debugData.Services[0].Package != "example.com/fixture/alpha" ||
		debugData.Services[1].Package != "example.com/fixture/beta" {
		t.Fatalf("debug services = %+v", debugData.Services)
	}
	compareGolden(t, "debug-two.json", debugJSON)
	debugAgain, _, _ := runBinary(t, dir, "debug:container", "--format=json")
	if debugAgain != debugJSON {
		t.Fatal("two-package debug JSON is not byte-stable")
	}
}

func TestBinaryDebugIncomplete(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
		"app/app.go": appSource(depImport+"\n"+containerImport,
			"func NewRepo() *dep.Repo { return &dep.Repo{} }\n",
			"\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},"),
	})
	debugJSON, stderr, code := runBinary(t, dir, "debug:container", "--format=json")
	if code != 1 || stderr != "" {
		t.Fatalf("debug incomplete: exit %d stderr %q\n%s", code, stderr, debugJSON)
	}
	data := decodeData[debugPayload](t, parseEnvelope(t, debugJSON))
	if data.Complete || len(data.Diagnostics) != 1 || data.Diagnostics[0].Code != "DUPLICATE_PROVIDER" || len(data.Services) != 2 {
		t.Fatalf("debug incomplete data = %+v", data)
	}
	compareGolden(t, "debug-incomplete.json", debugJSON)

	text, stderr, code := runBinary(t, dir, "debug:container")
	if code != 1 || stderr == "" || len(strings.Split(strings.TrimSpace(text), "\n")) != 2 || !strings.Contains(stderr, "incomplete") {
		t.Fatalf("debug incomplete text: exit %d stdout %q stderr %q", code, text, stderr)
	}
}

func TestBinaryFailedGenerateLeavesFilesUnchanged(t *testing.T) {
	files := map[string]string{
		"alpha/alpha.go": `package alpha

import "github.com/concertalis/container"

type Alpha struct{}

func NewAlpha() *Alpha { return &Alpha{} }

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewAlpha", Provides: container.Key{Type: "*alpha.Alpha"}, Lifetime: container.Singleton},
}
`,
		"beta/beta.go": `package beta

import "github.com/concertalis/container"

//concertalis:container App
var services = []container.Descriptor{
	{Provider: "Missing", Provides: container.Key{Type: "*beta.Beta"}, Lifetime: container.Singleton},
}
`,
		"alpha/container_gen.go": "// Code generated by container/gen. DO NOT EDIT.\n// container: fingerprint " + strings.Repeat("0", 64) + "\n\npackage alpha\n",
	}
	dir := newFixture(t, files)
	before := snapshot(t, dir)
	out, _, code := runBinary(t, dir, "generate", "--format=json")
	if code != 1 {
		t.Fatalf("failed generate exit = %d\n%s", code, out)
	}
	after := snapshot(t, dir)
	if !equalSnapshots(before, after) {
		t.Fatalf("failed generate changed files\nbefore: %v\nafter: %v", before, after)
	}
	data := decodeData[generatePayload](t, parseEnvelope(t, out))
	if len(data.Files) != 0 || len(data.Diagnostics) == 0 {
		t.Fatalf("failed generate data = %+v", data)
	}
}

func TestBinaryGenerateRefusesHandwrittenAndSymlink(t *testing.T) {
	t.Run("handwritten", func(t *testing.T) {
		dir := newFixture(t, map[string]string{
			"dep/dep.go":           "package dep\n\ntype Repo struct{}\n",
			"app/app.go":           goodApp,
			"app/container_gen.go": "package app\n\nvar writtenByHand = true\n",
		})
		before := snapshot(t, dir)
		out, _, code := runBinary(t, dir, "generate", "--format=json")
		if code != 1 {
			t.Fatalf("generate handwritten: exit %d\n%s", code, out)
		}
		data := decodeData[generatePayload](t, parseEnvelope(t, out))
		if len(data.Diagnostics) != 1 || data.Diagnostics[0].Code != "GENERATED_NOT_OURS" {
			t.Fatalf("diagnostics = %+v", data.Diagnostics)
		}
		if after := snapshot(t, dir); !equalSnapshots(before, after) {
			t.Fatal("generate changed a handwritten file")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		dir := newFixture(t, map[string]string{
			"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
			"app/app.go": goodApp,
			"target.txt": "keep me\n",
		})
		link := filepath.Join(dir, "app", "container_gen.go")
		if err := os.Symlink(filepath.Join("..", "target.txt"), link); err != nil {
			t.Skipf("symlinks unavailable on this platform: %v", err)
		}
		before := snapshot(t, dir)
		out, _, code := runBinary(t, dir, "generate", "--format=json")
		if code != 1 {
			t.Fatalf("generate symlink: exit %d\n%s", code, out)
		}
		data := decodeData[generatePayload](t, parseEnvelope(t, out))
		if len(data.Diagnostics) != 1 || data.Diagnostics[0].Code != "GENERATED_SYMLINK" {
			t.Fatalf("diagnostics = %+v", data.Diagnostics)
		}
		info, err := os.Lstat(link)
		if err != nil {
			t.Fatalf("lstat link: %v", err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Fatal("generate replaced the symlink")
		}
		if after := snapshot(t, dir); !equalSnapshots(before, after) {
			t.Fatal("generate changed files when refusing a symlink")
		}
	})
}

func TestBinaryMissingGeneratedDoesNotHideRealCompileError(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
		"app/app.go": "package app\n\nimport (\n" + depImport + "\n" + containerImport + "\n)\n\nfunc NewRepo() *dep.Repo { return &dep.Repo{} }\n\nfunc Build() *App { return NewApp() }\n\n//concertalis:container App\nvar services = []container.Descriptor{\n\t{Provider: \"NewRepo\", Provides: container.Key{Type: \"*dep.Repo\"}, Lifetime: container.Singleton},\n}\n\nvar broken = doesNotExist\n",
	})
	out, _, code := runBinary(t, dir, "validate", "--format=json")
	if code != 1 {
		t.Fatalf("validate exit = %d\n%s", code, out)
	}
	data := decodeData[validatePayload](t, parseEnvelope(t, out))
	if len(data.Diagnostics) != 1 || data.Diagnostics[0].Code != "PACKAGE_ERROR" {
		t.Fatalf("diagnostics = %+v", data.Diagnostics)
	}
	// The detail is not in contracts.Diagnostic; the error text is checked
	// through the text output below.
	textOut, textErr, textCode := runBinary(t, dir, "validate")
	if textCode != 1 || textOut != "" {
		t.Fatalf("text validate: exit %d stdout %q stderr %q", textCode, textOut, textErr)
	}
	if !strings.Contains(textErr, "PACKAGE_ERROR") || !strings.Contains(textErr, "doesNotExist") {
		t.Fatalf("real compile error missing from text: %q", textErr)
	}
	if strings.Contains(textErr, "undefined: App") || strings.Contains(textErr, "undefined: NewApp") || strings.Contains(textErr, "GENERATED_MISSING") {
		t.Fatalf("missing generated file leaked into diagnostics: %q", textErr)
	}
}

func TestBinaryValidateTextErrorsGoToStderr(t *testing.T) {
	dir := newFixture(t, map[string]string{
		"dep/dep.go": "package dep\n\ntype Repo struct{}\n",
		"app/app.go": goodApp,
	})
	stdout, stderr, code := runBinary(t, dir, "validate")
	if code != 1 || stdout != "" {
		t.Fatalf("validate missing text: exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "GENERATED_MISSING") || !strings.Contains(stderr, "app/container_gen.go:1:1") {
		t.Fatalf("stderr = %q", stderr)
	}
}

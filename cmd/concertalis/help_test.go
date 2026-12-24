package main

import (
	"strings"
	"testing"
)

//nolint:govet // fieldalignment: JSON payload field order
type helpPayload struct {
	SchemaVersion int           `json:"schema_version"`
	Kind          string        `json:"kind"`
	Commands      []helpCommand `json:"commands"`
}

type helpCommand struct {
	Name    string       `json:"name"`
	Summary string       `json:"summary"`
	Options []helpOption `json:"options"`
}

type helpOption struct {
	Name     string `json:"name"`
	Usage    string `json:"usage"`
	Default  string `json:"default"`
	Required bool   `json:"required"`
}

func TestBinaryHelp(t *testing.T) {
	dir := t.TempDir()

	helpJSON, stderr, code := runBinary(t, dir, "help", "--format=json")
	if code != 0 || stderr != "" {
		t.Fatalf("help --format=json: exit %d stderr %q\n%s", code, stderr, helpJSON)
	}
	env := parseEnvelope(t, helpJSON)
	if !env.OK || env.ExitCode != 0 {
		t.Fatalf("help envelope = %+v", env)
	}
	data := decodeData[helpPayload](t, env)
	if data.Kind != "help" || data.SchemaVersion != 1 {
		t.Fatalf("help data = %+v", data)
	}
	commands := make(map[string]map[string]bool)
	for _, command := range data.Commands {
		options := make(map[string]bool)
		for _, option := range command.Options {
			options[option.Name] = true
		}
		commands[command.Name] = options
	}
	for _, name := range []string{
		"concertalis",
		"concertalis generate",
		"concertalis validate",
		"concertalis debug",
		"concertalis debug:container",
		"concertalis version",
		"concertalis help",
	} {
		if _, ok := commands[name]; !ok {
			t.Errorf("help commands missing %q: %v", name, commands)
		}
	}
	for _, option := range []string{"format", "dir", "package"} {
		if !commands["concertalis validate"][option] {
			t.Errorf("validate help missing --%s", option)
		}
	}
	for _, option := range []string{"format", "dir", "package", "check"} {
		if !commands["concertalis generate"][option] {
			t.Errorf("generate help missing --%s", option)
		}
	}
	if !commands["concertalis version"]["format"] || !commands["concertalis help"]["format"] {
		t.Errorf("version/help missing --format: %v", commands)
	}
	compareGolden(t, "help.json", helpJSON)
	again, _, _ := runBinary(t, dir, "help", "--format=json")
	if again != helpJSON {
		t.Fatal("help JSON is not byte-stable")
	}

	rootText, stderr, code := runBinary(t, dir)
	if code != 0 || stderr != "" {
		t.Fatalf("bare root: exit %d stderr %q\n%s", code, stderr, rootText)
	}
	for _, want := range []string{"Usage:", "debug:container", "--format", "generate", "validate", "version", "help"} {
		if !contains(rootText, want) {
			t.Errorf("root help does not contain %q:\n%s", want, rootText)
		}
	}
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		text, errOut, exit := runBinary(t, dir, args...)
		if exit != 0 || errOut != "" || text != rootText {
			t.Errorf("%v text differs from bare root: exit %d stderr %q\n%s", args, exit, errOut, text)
		}
	}

	generateText, _, code := runBinary(t, dir, "help", "generate")
	if code != 0 {
		t.Fatalf("help generate exit = %d", code)
	}
	for _, want := range []string{"concertalis generate", "--check", "--dir", "--package", "--format"} {
		if !contains(generateText, want) {
			t.Errorf("generate help lacks %q:\n%s", want, generateText)
		}
	}
	for _, args := range [][]string{{"generate", "--help"}, {"generate", "-h"}, {"help", "generate"}} {
		text, errOut, exit := runBinary(t, dir, args...)
		if exit != 0 || errOut != "" || text != generateText {
			t.Errorf("%v differs from help generate: exit %d stderr %q\n%s", args, exit, errOut, text)
		}
	}

	debugText, _, code := runBinary(t, dir, "help", "debug:container")
	if code != 0 {
		t.Fatalf("help debug:container exit = %d", code)
	}
	for _, want := range []string{"concertalis debug:container", "--dir", "--package", "--format"} {
		if !contains(debugText, want) {
			t.Errorf("debug:container help lacks %q:\n%s", want, debugText)
		}
	}
	for _, args := range [][]string{{"debug:container", "--help"}, {"debug", "container", "--help"}} {
		text, errOut, exit := runBinary(t, dir, args...)
		if exit != 0 || errOut != "" || text != debugText {
			t.Errorf("%v differs from help debug:container: exit %d stderr %q\n%s", args, exit, errOut, text)
		}
	}

	generateHelpJSON, _, code := runBinary(t, dir, "generate", "--help", "--format=json")
	if code != 0 {
		t.Fatalf("generate --help JSON exit = %d\n%s", code, generateHelpJSON)
	}
	generateHelpData := decodeData[helpPayload](t, parseEnvelope(t, generateHelpJSON))
	if len(generateHelpData.Commands) != 1 || generateHelpData.Commands[0].Name != "concertalis generate" {
		t.Fatalf("generate help JSON = %+v", generateHelpData)
	}
	debugHelpJSON, _, code := runBinary(t, dir, "debug:container", "--help", "--format=json")
	if code != 0 {
		t.Fatalf("debug --help JSON exit = %d\n%s", code, debugHelpJSON)
	}
	debugHelpData := decodeData[helpPayload](t, parseEnvelope(t, debugHelpJSON))
	if len(debugHelpData.Commands) != 1 || debugHelpData.Commands[0].Name != "concertalis debug:container" {
		t.Fatalf("debug help JSON = %+v", debugHelpData)
	}
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

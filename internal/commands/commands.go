// Package commands builds the concertalis command tree, runs handlers and
// renders their results.
package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/concertalis/concertalis"
	"github.com/concertalis/concertalis/internal/check"
	"github.com/concertalis/concertalis/internal/diag"
	"github.com/concertalis/concertalis/internal/source"
	"github.com/concertalis/console"
	"github.com/concertalis/contracts"
)

const schemaVersion = 1

type generateFile struct {
	Path        string `json:"path"`
	Package     string `json:"package"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
}

//nolint:govet // fieldalignment: JSON field order is the wire format
type validateData struct {
	SchemaVersion    int                    `json:"schema_version"`
	Kind             string                 `json:"kind"`
	Module           string                 `json:"module"`
	Revision         string                 `json:"revision"`
	Valid            bool                   `json:"valid"`
	Diagnostics      []contracts.Diagnostic `json:"diagnostics"`
	internalProblems []diag.Problem
}

//nolint:govet // fieldalignment: JSON field order is the wire format
type generateData struct {
	SchemaVersion    int                    `json:"schema_version"`
	Kind             string                 `json:"kind"`
	Module           string                 `json:"module"`
	Revision         string                 `json:"revision"`
	Check            bool                   `json:"check"`
	Files            []generateFile         `json:"files"`
	Diagnostics      []contracts.Diagnostic `json:"diagnostics"`
	internalProblems []diag.Problem
}

type debugService struct {
	Package  string             `json:"package"`
	Key      string             `json:"key"`
	Provider string             `json:"provider"`
	Lifetime string             `json:"lifetime"`
	Requires []string           `json:"requires"`
	Location contracts.Location `json:"location"`
}

//nolint:govet // fieldalignment: JSON field order is the wire format
type debugData struct {
	SchemaVersion    int                    `json:"schema_version"`
	Kind             string                 `json:"kind"`
	Module           string                 `json:"module"`
	Revision         string                 `json:"revision"`
	Complete         bool                   `json:"complete"`
	Services         []debugService         `json:"services"`
	Diagnostics      []contracts.Diagnostic `json:"diagnostics"`
	internalProblems []diag.Problem
}

type versionComponent struct {
	Component string `json:"component"`
	Version   string `json:"version"`
}

//nolint:govet // fieldalignment: JSON field order is the wire format
type versionData struct {
	SchemaVersion int                `json:"schema_version"`
	Kind          string             `json:"kind"`
	Version       string             `json:"version"`
	Components    []versionComponent `json:"components"`
}

func formatOption() console.Option[console.Format] {
	return console.Option[console.Format]{
		Name:    "format",
		Usage:   "output format: text or json",
		Default: console.FormatText,
		Parse:   console.ParseFormat,
	}
}

func dirOption() console.Option[string] {
	return console.Option[string]{
		Name:    "dir",
		Usage:   "folder inside the Go module to analyse",
		Default: ".",
	}
}

func packageOption() console.Option[string] {
	return console.Option[string]{
		Name:    "package",
		Usage:   "Go package pattern, relative to --dir",
		Default: "./...",
	}
}

func checkOption() console.Option[bool] {
	return console.Option[bool]{
		Name:    "check",
		Usage:   "write nothing; fail when a generated file is missing or old",
		Default: false,
	}
}

func buildRoot() (console.TypedCommand, error) {
	if _, err := diag.Registry(); err != nil {
		return console.TypedCommand{}, err
	}
	format := formatOption()
	dir := dirOption()
	pkg := packageOption()
	checkOnly := checkOption()
	helpArg := console.Arg[string]{
		Name:    "command",
		Usage:   "command to describe, for example generate or debug:container",
		Default: "",
	}
	var root console.TypedCommand
	helpHandler := func(ctx context.Context, values console.Values) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target, _ := helpArg.Value(values)
		data, err := buildHelpData(&root, target)
		if err != nil {
			return nil, &console.CommandError{Err: err, Class: console.ClassUsage}
		}
		return data, nil
	}
	root = console.TypedCommand{
		Name:    "concertalis",
		Summary: "Concertalis framework distribution and CLI",
		Options: []console.OptionDef{format},
		Subcommands: []console.TypedCommand{
			{
				Name:    "generate",
				Summary: "Write container_gen.go for each marked service list",
				Options: []console.OptionDef{format, dir, pkg, checkOnly},
				Handler: func(ctx context.Context, values console.Values) (any, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					dirValue, _ := dir.Value(values)
					pattern, _ := pkg.Value(values)
					checkValue, _ := checkOnly.Value(values)
					_, project, err := readProject(dirValue, pattern)
					if err != nil {
						return nil, err
					}
					result, err := check.Generate(project, checkValue)
					if err != nil {
						return nil, err
					}
					data := buildGenerateData(project, result, checkValue)
					return data, problemsError(project, result.Problems)
				},
			},
			{
				Name:    "validate",
				Summary: "Report every service graph problem without writing files",
				Options: []console.OptionDef{format, dir, pkg},
				Handler: func(ctx context.Context, values console.Values) (any, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					dirValue, _ := dir.Value(values)
					pattern, _ := pkg.Value(values)
					_, project, err := readProject(dirValue, pattern)
					if err != nil {
						return nil, err
					}
					result, err := check.Validate(project)
					if err != nil {
						return nil, err
					}
					data := buildValidateData(project, result)
					return data, problemsError(project, result.Problems)
				},
			},
			{
				Name:    "debug",
				Summary: "Inspect component state",
				Options: []console.OptionDef{format},
				Handler: func(ctx context.Context, _ console.Values) (any, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					data, err := buildHelpData(&root, "debug")
					if err != nil {
						return nil, err
					}
					return data, nil
				},
				Subcommands: []console.TypedCommand{
					{
						Name:    "container",
						Summary: "List the services in the container graph",
						Options: []console.OptionDef{format, dir, pkg},
						Handler: func(ctx context.Context, values console.Values) (any, error) {
							if err := ctx.Err(); err != nil {
								return nil, err
							}
							dirValue, _ := dir.Value(values)
							pattern, _ := pkg.Value(values)
							_, project, err := readProject(dirValue, pattern)
							if err != nil {
								return nil, err
							}
							result, err := check.Debug(project)
							if err != nil {
								return nil, err
							}
							data := buildDebugData(project, result)
							return data, problemsError(project, result.Problems)
						},
					},
				},
			},
			{
				Name:    "version",
				Summary: "Print the CLI version and pinned component versions",
				Options: []console.OptionDef{format},
				Handler: func(ctx context.Context, _ console.Values) (any, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					return buildVersionData(), nil
				},
			},
			{
				Name:    "help",
				Summary: "Print help for a command",
				Args:    []console.ArgDef{helpArg},
				Options: []console.OptionDef{format},
				Handler: helpHandler,
			},
		},
	}
	root.Handler = func(ctx context.Context, _ console.Values) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := buildHelpData(&root, "")
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	return root, nil
}

func readProject(dir, pattern string) (source.Module, *source.Project, error) {
	module, err := source.FindModule(dir)
	if err != nil {
		return source.Module{}, nil, &console.CommandError{Err: err, Class: console.ClassUsage}
	}
	project, err := source.Read(module, dir, pattern)
	if err != nil {
		return source.Module{}, nil, err
	}
	return module, project, nil
}

func diagnosticsFrom(problems []diag.Problem, revision string) []contracts.Diagnostic {
	out := make([]contracts.Diagnostic, 0, len(problems))
	for _, problem := range problems {
		out = append(out, problem.Diagnostic(revision))
	}
	return out
}

func problemsError(project *source.Project, problems []diag.Problem) error {
	if len(problems) == 0 {
		return nil
	}
	diags := diagnosticsFrom(problems, project.Revision)
	if err := contracts.Diagnostics(diags).Err(); err != nil {
		return err
	}
	return errors.New("command failed")
}

func buildValidateData(project *source.Project, result check.Result) validateData {
	problems := result.Problems
	return validateData{
		SchemaVersion:    schemaVersion,
		Kind:             "validate",
		Module:           project.Module.Path,
		Revision:         project.Revision,
		Valid:            len(problems) == 0,
		Diagnostics:      diagnosticsFrom(problems, project.Revision),
		internalProblems: problems,
	}
}

func buildGenerateData(project *source.Project, result check.Result, checkOnly bool) generateData {
	files := make([]generateFile, 0, len(result.Files))
	for _, file := range result.Files {
		files = append(files, generateFile{
			Path:        file.Path,
			Package:     file.Package,
			Type:        file.Type,
			Fingerprint: file.Fingerprint,
		})
	}
	return generateData{
		SchemaVersion:    schemaVersion,
		Kind:             "generate",
		Module:           project.Module.Path,
		Revision:         project.Revision,
		Check:            checkOnly,
		Files:            files,
		Diagnostics:      diagnosticsFrom(result.Problems, project.Revision),
		internalProblems: result.Problems,
	}
}

func buildDebugData(project *source.Project, result check.Result) debugData {
	services := make([]debugService, 0, len(result.Services))
	for _, service := range result.Services {
		requires := service.Requires
		if requires == nil {
			requires = []string{}
		}
		services = append(services, debugService{
			Package:  service.Package,
			Key:      service.Key,
			Provider: service.Provider,
			Lifetime: service.Lifetime,
			Requires: requires,
			Location: service.Location,
		})
	}
	return debugData{
		SchemaVersion:    schemaVersion,
		Kind:             "debug:container",
		Module:           project.Module.Path,
		Revision:         project.Revision,
		Complete:         len(result.Problems) == 0,
		Services:         services,
		Diagnostics:      diagnosticsFrom(result.Problems, project.Revision),
		internalProblems: result.Problems,
	}
}

func buildVersionData() versionData {
	manifest := concertalis.Pinned()
	components := make([]versionComponent, 0, len(manifest.Components))
	for _, release := range manifest.Components {
		components = append(components, versionComponent{Component: release.Component, Version: release.Version})
	}
	return versionData{
		SchemaVersion: schemaVersion,
		Kind:          "version",
		Version:       concertalis.Version,
		Components:    components,
	}
}

func detectFormat(argv []string) console.Format {
	format := console.FormatText
	positionalOnly := false
	for i := 0; i < len(argv); i++ {
		token := argv[i]
		if !positionalOnly && token == "--" {
			positionalOnly = true
			continue
		}
		if positionalOnly {
			continue
		}
		if token == "--format" && i+1 < len(argv) {
			i++
			switch argv[i] {
			case "json":
				format = console.FormatJSON
			case "text":
				format = console.FormatText
			}
			continue
		}
		if name, value, ok := strings.Cut(token, "="); ok && name == "--format" {
			switch value {
			case "json":
				format = console.FormatJSON
			case "text":
				format = console.FormatText
			}
		}
	}
	return format
}

func normalizeArgv(argv []string) []string {
	if len(argv) == 0 {
		return argv
	}
	first := argv[0]
	if strings.HasPrefix(first, "-") {
		return argv
	}
	before, after, ok := strings.Cut(first, ":")
	if !ok {
		return argv
	}
	out := make([]string, 0, len(argv)+1)
	out = append(out, before, after)
	out = append(out, argv[1:]...)
	return out
}

// Run parses argv, runs the command and renders the result, returning the
// process exit status.
func Run(ctx context.Context, argv []string, stdout, stderr io.Writer) int {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	root, err := buildRoot()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return int(console.ExitFailure)
	}
	return execute(ctx, root, argv, stdout, stderr)
}

func execute(ctx context.Context, root console.TypedCommand, argv []string, stdout, stderr io.Writer) int {
	format := detectFormat(argv)
	argv = normalizeArgv(argv)
	argv, _ = extractHelp(root, argv)
	if err := ctx.Err(); err != nil {
		result := console.Result{ExitCode: console.ExitCodeFor(err), Err: err}
		if renderErr := renderOutcome(format, result, stdout, stderr); renderErr != nil {
			_, _ = fmt.Fprintln(stderr, renderErr)
			return int(console.ExitFailure)
		}
		return int(result.ExitCode)
	}
	invocation, problems := root.Parse(argv, console.Machine, false)
	command := append([]string{root.Name}, invocation.Request.Path...)
	if len(problems) > 0 {
		result := console.Result{
			ExitCode: problems.ExitCode(),
			Command:  command,
			Problems: problems,
			Err:      problems,
		}
		if err := renderOutcome(format, result, stdout, stderr); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return int(console.ExitFailure)
		}
		return int(result.ExitCode)
	}
	resolved, ok := root.Lookup(invocation.Request.Path...)
	if !ok || resolved.Handler == nil {
		result := console.Result{
			ExitCode: console.ExitFailure,
			Command:  command,
			Err:      errors.New("command has no handler: " + strings.Join(command, " ")),
		}
		if err := renderOutcome(format, result, stdout, stderr); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return int(console.ExitFailure)
		}
		return int(result.ExitCode)
	}
	type outcome struct {
		data any
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		data, err := resolved.Handler(ctx, invocation.Values)
		done <- outcome{data: data, err: err}
	}()
	result := console.Result{Command: command}
	select {
	case got := <-done:
		result.Data = got.data
		if got.err != nil {
			result.Err = got.err
			result.ExitCode = console.ExitCodeFor(got.err)
		} else if err := ctx.Err(); err != nil {
			result.Err = err
			result.ExitCode = console.ExitCodeFor(err)
		} else {
			result.ExitCode = console.ExitOK
		}
	case <-ctx.Done():
		result.Err = ctx.Err()
		result.ExitCode = console.ExitCodeFor(result.Err)
	}
	if err := renderOutcome(format, result, stdout, stderr); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return int(console.ExitFailure)
	}
	return int(result.ExitCode)
}

func renderOutcome(format console.Format, result console.Result, stdout, stderr io.Writer) error {
	if format == console.FormatJSON {
		return console.RenderJSON(stdout, result)
	}
	return renderText(result, stdout, stderr)
}

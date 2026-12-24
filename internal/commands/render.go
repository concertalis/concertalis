package commands

import (
	"fmt"
	"io"
	"strings"

	"github.com/concertalis/concertalis/internal/diag"
	"github.com/concertalis/console"
	"github.com/concertalis/contracts"
)

func renderText(result console.Result, stdout, stderr io.Writer) error {
	if result.OK() {
		switch data := result.Data.(type) {
		case validateData:
			_, err := fmt.Fprintf(stdout, "valid: %s (revision %s)\n", data.Module, data.Revision)
			return err
		case generateData:
			for _, file := range data.Files {
				if _, err := fmt.Fprintln(stdout, file.Path); err != nil {
					return err
				}
			}
			return nil
		case debugData:
			writeServices(stdout, data.Services)
			return nil
		case versionData:
			if _, err := fmt.Fprintf(stdout, "concertalis %s\n", data.Version); err != nil {
				return err
			}
			for _, component := range data.Components {
				if _, err := fmt.Fprintf(stdout, "%s %s\n", component.Component, component.Version); err != nil {
					return err
				}
			}
			return nil
		case helpData:
			return renderHelp(stdout, data)
		default:
			return nil
		}
	}
	switch data := result.Data.(type) {
	case debugData:
		writeServices(stdout, data.Services)
		_, _ = fmt.Fprintln(stderr, "incomplete: list is not complete")
		writeProblems(stderr, data.internalProblems, data.Diagnostics)
	case generateData:
		writeProblems(stderr, data.internalProblems, data.Diagnostics)
	case validateData:
		writeProblems(stderr, data.internalProblems, data.Diagnostics)
	default:
		if len(result.Problems) > 0 {
			for _, problem := range result.Problems {
				if _, err := fmt.Fprintln(stderr, problem.Error()); err != nil {
					return err
				}
			}
		} else if result.Err != nil {
			if _, err := fmt.Fprintln(stderr, result.Err.Error()); err != nil {
				return err
			}
		}
	}
	return nil
}

func renderHelp(w io.Writer, data helpData) error {
	if len(data.Commands) == 0 {
		return nil
	}
	first := data.Commands[0]
	if first.Name == "concertalis" {
		_, _ = fmt.Fprintf(w, "%s - %s\n\n", first.Name, first.Summary)
		_, _ = fmt.Fprintf(w, "Usage:\n  %s <command> [options]\n\n", first.Name)
		_, _ = fmt.Fprintln(w, "Commands:")
		width := 0
		for _, command := range data.Commands[1:] {
			name := strings.TrimPrefix(command.Name, "concertalis ")
			if len(name) > width {
				width = len(name)
			}
		}
		for _, command := range data.Commands[1:] {
			name := strings.TrimPrefix(command.Name, "concertalis ")
			_, _ = fmt.Fprintf(w, "  %-*s  %s\n", width, name, command.Summary)
		}
		writeHelpOptions(w, first.Options)
		return nil
	}
	_, _ = fmt.Fprintf(w, "%s - %s\n\n", first.Name, first.Summary)
	_, _ = fmt.Fprintf(w, "Usage:\n  %s [options]\n", first.Name)
	if len(data.Commands) > 1 {
		_, _ = fmt.Fprintln(w, "\nCommands:")
		width := 0
		for _, command := range data.Commands[1:] {
			name := strings.TrimPrefix(command.Name, "concertalis ")
			if len(name) > width {
				width = len(name)
			}
		}
		for _, command := range data.Commands[1:] {
			name := strings.TrimPrefix(command.Name, "concertalis ")
			_, _ = fmt.Fprintf(w, "  %-*s  %s\n", width, name, command.Summary)
		}
	}
	writeHelpOptions(w, first.Options)
	return nil
}

func writeHelpOptions(w io.Writer, options []helpOption) {
	if len(options) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nOptions:")
	for _, option := range options {
		_, _ = fmt.Fprintf(w, "  --%s  %s", option.Name, option.Usage)
		if option.Default != "" {
			_, _ = fmt.Fprintf(w, " (default %s)", option.Default)
		}
		if option.Required {
			_, _ = fmt.Fprint(w, " (required)")
		}
		_, _ = fmt.Fprintln(w)
	}
}

func writeServices(w io.Writer, services []debugService) {
	for _, service := range services {
		requires := "none"
		if len(service.Requires) > 0 {
			requires = strings.Join(service.Requires, ",")
		}
		_, _ = fmt.Fprintf(w, "%s:%d:%d %s %s %s %s requires=%s\n",
			service.Location.File,
			service.Location.Line,
			service.Location.Column,
			service.Package,
			service.Key,
			service.Provider,
			service.Lifetime,
			requires,
		)
	}
}

func writeProblems(w io.Writer, problems []diag.Problem, diagnostics []contracts.Diagnostic) {
	if len(problems) > 0 {
		for _, problem := range problems {
			location := problem.Location
			switch {
			case location.File == "":
				_, _ = fmt.Fprintf(w, "%s: %s", problem.Code, problem.Symbol)
			case problem.Detail != "":
				_, _ = fmt.Fprintf(w, "%s:%d:%d: %s: %s: %s",
					location.File, location.Line, location.Column, problem.Code, problem.Symbol, problem.Detail)
			default:
				_, _ = fmt.Fprintf(w, "%s:%d:%d: %s: %s",
					location.File, location.Line, location.Column, problem.Code, problem.Symbol)
			}
			_, _ = fmt.Fprintln(w)
			for _, related := range problem.Related {
				_, _ = fmt.Fprintf(w, "  related: %s: %s\n", related.Symbol, related.Message)
			}
		}
		return
	}
	for _, diagnostic := range diagnostics {
		location := diagnostic.Location
		_, _ = fmt.Fprintf(w, "%s:%d:%d: %s: %s\n",
			location.File, location.Line, location.Column, diagnostic.Code, diagnostic.Symbol)
		for _, related := range diagnostic.Related {
			_, _ = fmt.Fprintf(w, "  related: %s: %s\n", related.Symbol, related.Message)
		}
	}
}

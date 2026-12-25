// Package diag holds the CLI's diagnostic codes and the internal problem value
// that becomes a contracts.Diagnostic in output.
package diag

import (
	"sort"

	"github.com/concertalis/contracts"
)

// The CLI's stable diagnostic codes. Every code is registered in Registry.
const (
	CodeMarkerMissingName   = "MARKER_MISSING_NAME"
	CodeMarkerInvalidName   = "MARKER_INVALID_NAME"
	CodeMarkerTarget        = "MARKER_TARGET"
	CodeSecondMarker        = "SECOND_MARKER"
	CodeNoMarkedList        = "NO_MARKED_LIST"
	CodeNotConstant         = "NOT_CONSTANT"
	CodeUnnamedField        = "UNNAMED_FIELD"
	CodeUnknownField        = "UNKNOWN_FIELD"
	CodeInvalidLiteral      = "INVALID_LITERAL"
	CodeEmptyDescriptorList = "EMPTY_DESCRIPTOR_LIST"
	CodeInvalidDescriptor   = "INVALID_DESCRIPTOR"
	CodeDuplicateProvider   = "DUPLICATE_PROVIDER"
	CodeMissingBinding      = "MISSING_BINDING"
	CodeCycle               = "CYCLE"
	CodeScopeLeak           = "SCOPE_LEAK"
	CodeConstructorMismatch = "CONSTRUCTOR_MISMATCH"
	CodeUnsupportedLifetime = "UNSUPPORTED_LIFETIME"
	CodeDuplicateAccessor   = "DUPLICATE_ACCESSOR"
	CodeAccessorCollision   = "ACCESSOR_COLLISION"
	CodeGeneratedMissing    = "GENERATED_MISSING"
	CodeGeneratedStale      = "GENERATED_STALE"
	CodeGeneratedNotOurs    = "GENERATED_NOT_OURS"
	CodeGeneratedSymlink    = "GENERATED_SYMLINK"
	CodeOutputOutsideModule = "OUTPUT_OUTSIDE_MODULE"
	CodePackageError        = "PACKAGE_ERROR"
	CodeGeneratorError      = "GENERATOR_ERROR"
)

func codes() []string {
	return []string{
		CodeMarkerMissingName,
		CodeMarkerInvalidName,
		CodeMarkerTarget,
		CodeSecondMarker,
		CodeNoMarkedList,
		CodeNotConstant,
		CodeUnnamedField,
		CodeUnknownField,
		CodeInvalidLiteral,
		CodeEmptyDescriptorList,
		CodeInvalidDescriptor,
		CodeDuplicateProvider,
		CodeMissingBinding,
		CodeCycle,
		CodeScopeLeak,
		CodeConstructorMismatch,
		CodeUnsupportedLifetime,
		CodeDuplicateAccessor,
		CodeAccessorCollision,
		CodeGeneratedMissing,
		CodeGeneratedStale,
		CodeGeneratedNotOurs,
		CodeGeneratedSymlink,
		CodeOutputOutsideModule,
		CodePackageError,
		CodeGeneratorError,
	}
}

// Codes returns the registered codes in declaration order.
func Codes() []string {
	return codes()
}

// Registry builds the code registry for the CLI's diagnostics.
func Registry() (*contracts.CodeRegistry, error) {
	return contracts.NewCodeRegistry(codes()...)
}

// Problem is one diagnostic before it is projected onto contracts.Diagnostic.
// contracts.Diagnostic has no message field, so Report adds Detail.
//
//nolint:govet // fieldalignment: fields are grouped by meaning for the CLI
type Problem struct {
	Code        string
	Severity    contracts.Severity
	Symbol      string
	Location    contracts.Location
	Related     []contracts.Related
	Suggestions []contracts.Suggestion
	Detail      string
}

// Error builds an error-severity problem.
func Error(code string, location contracts.Location, symbol, detail string) Problem {
	return Problem{
		Code:     code,
		Severity: contracts.SeverityError,
		Symbol:   symbol,
		Location: location,
		Detail:   detail,
	}
}

// Diagnostic projects the problem onto the shared contracts diagnostic.
func (p Problem) Diagnostic(revision string) contracts.Diagnostic {
	severity := p.Severity
	if severity == 0 {
		severity = contracts.SeverityError
	}
	related := p.Related
	if related == nil {
		related = []contracts.Related{}
	}
	suggestions := p.Suggestions
	if suggestions == nil {
		suggestions = []contracts.Suggestion{}
	}
	return contracts.Diagnostic{
		SchemaVersion: contracts.SchemaVersion{Major: 1},
		Code:          p.Code,
		Severity:      severity,
		Symbol:        p.Symbol,
		Location:      p.Location,
		Related:       related,
		Suggestions:   suggestions,
		Revision:      contracts.Revision(revision),
	}
}

// Report is one diagnostic in JSON: the shared diagnostic and a message for the
// reader. The message may change between versions; the code does not.
type Report struct {
	contracts.Diagnostic
	Message string `json:"message"`
}

// Report projects the problem onto its JSON form.
func (p Problem) Report(revision string) Report {
	return Report{Diagnostic: p.Diagnostic(revision), Message: p.Detail}
}

// Sort orders problems by file, line, column and code, with symbol and detail
// as deterministic tie-breakers.
func Sort(problems []Problem) {
	sort.SliceStable(problems, func(i, j int) bool {
		a, b := problems[i], problems[j]
		if a.Location.File != b.Location.File {
			return a.Location.File < b.Location.File
		}
		if a.Location.Line != b.Location.Line {
			return a.Location.Line < b.Location.Line
		}
		if a.Location.Column != b.Location.Column {
			return a.Location.Column < b.Location.Column
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Symbol != b.Symbol {
			return a.Symbol < b.Symbol
		}
		return a.Detail < b.Detail
	})
}

// Dedupe removes identical problems, assuming the slice is already sorted.
func Dedupe(problems []Problem) []Problem {
	if len(problems) == 0 {
		return problems
	}
	out := problems[:1]
	for _, problem := range problems[1:] {
		last := out[len(out)-1]
		if problem.Code == last.Code && problem.Symbol == last.Symbol &&
			problem.Location == last.Location && problem.Detail == last.Detail {
			continue
		}
		out = append(out, problem)
	}
	return out
}

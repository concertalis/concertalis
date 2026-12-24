package diag

import (
	"testing"

	"github.com/concertalis/contracts"
)

func TestRegistryContainsEveryCode(t *testing.T) {
	t.Parallel()

	registry, err := Registry()
	if err != nil {
		t.Fatalf("Registry: %v", err)
	}
	seen := make(map[string]bool)
	for _, code := range Codes() {
		if seen[code] {
			t.Errorf("code %s is listed twice", code)
		}
		seen[code] = true
		if !registry.Has(code) {
			t.Errorf("registry does not contain %s", code)
		}
	}
	if _, err := contracts.NewCodeRegistry(Codes()...); err != nil {
		t.Errorf("codes are not a valid registry: %v", err)
	}
}

func TestDiagnosticProjection(t *testing.T) {
	t.Parallel()

	problem := Error(CodeNotConstant, contracts.Location{File: "app/app.go", Line: 9, Column: 3}, "app", "want a constant")
	problem.Related = []contracts.Related{{Symbol: "first", Message: "first declared at app/app.go:2:2"}}
	diagnostic := problem.Diagnostic("abc")
	if diagnostic.SchemaVersion != (contracts.SchemaVersion{Major: 1}) {
		t.Errorf("schema version = %+v", diagnostic.SchemaVersion)
	}
	if diagnostic.Severity != contracts.SeverityError {
		t.Errorf("severity = %v", diagnostic.Severity)
	}
	if diagnostic.Revision != "abc" {
		t.Errorf("revision = %q", diagnostic.Revision)
	}
	if err := diagnostic.Validate(); err != nil {
		t.Errorf("Diagnostic.Validate: %v", err)
	}
	if diagnostic.Related == nil || diagnostic.Suggestions == nil {
		t.Errorf("related and suggestions should be non-nil empty slices: %+v", diagnostic)
	}
}

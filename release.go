// Package concertalis is the Concertalis framework distribution. It pins the
// component versions known to work together and carries the canonical CLI in
// cmd/concertalis.
package concertalis

import (
	"strconv"
	"strings"
)

// Version is the distribution's own version.
const Version = "0.2.0"

// Release pins one component at one exact version.
type Release struct {
	Component string
	Version   string
}

// Validate requires a dotted lower-case component name and a major.minor.patch
// version.
func (r Release) Validate() error {
	if !validComponent(r.Component) {
		return &ValidationError{Field: "release.component", Problem: "want dotted lower-case segments"}
	}
	if !validVersion(r.Version) {
		return &ValidationError{Field: "release.version", Problem: "want major.minor.patch, got " + strconv.Quote(r.Version)}
	}
	return nil
}

// Manifest is the pinned matrix this distribution ships with.
type Manifest struct {
	Name       string
	Version    string
	Components []Release
}

// Validate checks the name, the version and every entry.
func (m Manifest) Validate() error {
	if !validComponent(m.Name) {
		return &ValidationError{Field: "manifest.name", Problem: "want dotted lower-case segments"}
	}
	if !validVersion(m.Version) {
		return &ValidationError{Field: "manifest.version", Problem: "want major.minor.patch, got " + strconv.Quote(m.Version)}
	}
	seen := make(map[string]struct{}, len(m.Components))
	for i, release := range m.Components {
		if err := release.Validate(); err != nil {
			return &ValidationError{Field: "manifest.components[" + strconv.Itoa(i) + "]", Problem: err.Error()}
		}
		if _, ok := seen[release.Component]; ok {
			return &ValidationError{Field: "manifest.components[" + strconv.Itoa(i) + "]", Problem: "duplicate " + release.Component}
		}
		seen[release.Component] = struct{}{}
	}
	return nil
}

// Lookup returns the pinned release for a component.
func (m Manifest) Lookup(component string) (Release, bool) {
	for _, release := range m.Components {
		if release.Component == component {
			return release, true
		}
	}
	return Release{}, false
}

// Pinned returns the matrix for this release. It returns a fresh slice each call
// so a caller cannot mutate the pinned set in place.
func Pinned() Manifest {
	components := []Release{
		{Component: "contracts", Version: "0.1.0"},
		{Component: "container", Version: "0.4.0"},
		{Component: "config", Version: "0.2.0"},
		{Component: "kernel", Version: "0.2.0"},
		{Component: "console", Version: "0.2.0"},
		{Component: "intelligence", Version: "0.6.0"},
	}
	return Manifest{Name: "concertalis", Version: Version, Components: components}
}

// validComponent reports whether name is dotted lower-case segments.
func validComponent(name string) bool {
	if name == "" {
		return false
	}
	for segment := range strings.SplitSeq(name, ".") {
		if segment == "" || len(segment) > 128 {
			return false
		}
		for i := 0; i < len(segment); i++ {
			switch c := segment[i]; {
			case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			case c == '-' || c == '_':
				if i == 0 || i == len(segment)-1 {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// validVersion reports whether v is three decimal numbers separated by dots.
func validVersion(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			if part[i] < '0' || part[i] > '9' {
				return false
			}
		}
	}
	return true
}

// ValidationError names the field that broke a rule and the rule it broke.
type ValidationError struct {
	Field   string
	Problem string
}

// Error renders one line.
func (e *ValidationError) Error() string {
	return "concertalis: " + e.Field + ": " + e.Problem
}

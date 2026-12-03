# ADR 0001: The concertalis public contract

- **Status:** Accepted
- **Date:** 2026-12-02
- **Deciders:** Phillarmonic Software
- **Scope:** the v0.1.0 public API of `github.com/concertalis/concertalis`
- **Sources:** ecosystem specification §13, §2, ADR 0003, `contracts` ADR 0001

## Context

This is the only module an application may import to get the ecosystem, and the
only one that may import every component. Specification §2 gives it "framework
distribution, glue and CLI" and the dependency row "selected libraries". Section
13 fixes the command surface and one rule that shapes the CLI rather than the
library: every machine command has a versioned JSON schema, stable exit codes,
deterministic ordering, and diagnostics that never corrupt a stdout protocol
stream.

That leaves a distribution with two faces. The CLI is `cmd/concertalis`: a process,
tested end to end, not a library API. The library is what an application imports,
and its first job is the one ADR 0003 gives it in passing: "It pins supported
component versions." A consumer that imports the distribution gets a set of
components that are known to work together, and that set has to be data, not a
blog post.

The rest of the distribution — re-exporting the selected libraries, the `make:*`
recipes, the `debug:*` commands, MCP and LSP — arrives in later waves of this plan.
This ADR decides the pinned manifest and the boundary, not the surface of every
command.

## Decision

### 1. The compatibility matrix is a value

```go
manifest := concertalis.Pinned()
release, ok := manifest.Lookup("contracts")
```

`Pinned` returns the matrix this release was built and tested against: the
distribution's own name and version, and one entry per component. `Lookup` answers
by component name. The value is a copy of `compatibility/manifest.json` for the M1
window; a later wave makes the JSON generate the Go value so the two cannot drift.

### 2. Versions are exact

A `Release.Version` is `major.minor.patch`, no `v` prefix, no range, no `latest`.
A pinned matrix with a range is not a pin. `Release.Validate` enforces the form,
and `Manifest.Validate` enforces a non-empty name, a non-empty version, unique
component names and no empty component version.

The distribution's own `Manifest.Version` uses the same form. Because this module
carries the CLI, its version and the matrix version move together.

### 3. The boundary is one direction

No component imports this module; `go list -deps` in any component must not
contain it. The distribution imports the components, never the reverse. ADR 0003
already states the rule; the pinned manifest is how a consumer sees the result of
it.

### 4. The CLI is a program, not a library

`cmd/concertalis` is the canonical binary. Its command names, aliases and JSON
schemas follow §13 and land in W02 and later waves. Nothing in `cmd/` is
importable, and the library package does not expose helpers that exist only for
the binary. A test that needs the CLI runs it as a process.

The package name is `concertalis`, which is not a standard-library package name:

```console
$ go version
go version go1.27.4 darwin/arm64
$ go list std | grep -Ex 'concertalis'
$ echo $?
1
```

### 5. API sketch for v0.1.0

```go
package concertalis

const Version = "0.1.0"

type Release struct {
	Component string
	Version   string
}

func (r Release) Validate() error

type Manifest struct {
	Name       string
	Version    string
	Components []Release
}

func (m Manifest) Validate() error
func (m Manifest) Lookup(component string) (Release, bool)

func Pinned() Manifest
```

`Pinned` is a function rather than a package-level variable so a caller cannot
mutate the matrix in place: it returns a fresh slice every call, which the probe's
tests check.

### 6. Error model

`Validate` returns a `*ValidationError` naming the field (`manifest.version`,
`component[2].version`) and the rule. There is no batch error type in v0.1.0: a
manifest is small and a consumer validates it once at startup, so the first
problem is enough and the message names it precisely.

The CLI's exit codes come from `console` (0 ok, 1 failure, 2 usage, 3
unauthorized) and are not re-declared here.

### 7. Allowed ecosystem dependencies

The specification §2 row for the distribution, which matches the README:

| Component | Allowed direct ecosystem dependencies |
|---|---|
| `concertalis` | selected libraries |

v0.1.0's library imports only the standard library; the components arrive with the
re-exports in a later wave. None of them is published yet, so there is no
`require` line and no local `replace`. No optional adapter and no nested module.

### 8. Descriptor node kinds exported to the intelligence graph

None. The distribution is glue plus a binary; it defines no vocabulary of its own.
Its commands and their flags are described to `intelligence` through the `console`
tree the CLI builds, which is where the `handler` vocabulary belongs.

### 9. Milestone and compatibility

v0.1.0 is the pinned manifest, in M1. The CLI skeleton and the matrix generation
land in W02; re-exports, recipes, `debug:*`, MCP and LSP follow. Adding a
component to the matrix is an additive change; changing a pinned version is a
release, and removing `Pinned` is a major version.

## Non-goals

- **A service locator for the ecosystem.** The distribution exports components, it
  does not hand out a global registry of them.
- **A plugin host.** The CLI's extension points are the commands it ships.
- **Version ranges.** A range is not a pin.
- **The CLI's own surface.** Command names, aliases and JSON schemas are §13's
  subject and the binary's concern, not this package's.

## Consequences

A consumer can print the matrix it was built against in one call, and a maintainer
can diff two matrices without parsing a blog post. The cost is that the matrix is
duplicated between JSON and Go until W02 generates one from the other, which this
ADR states rather than hides.

## Validation

```console
$ test -s docs/adr/0001-public-contract.md
$ go vet ./...
$ go test -race ./...
$ xdrun ci
```

The probe compiles the sketch; its tests cover validation, lookup and the copy on
return. Section 13's examples are shell invocations, not Go, so there is no Go
example to amend.

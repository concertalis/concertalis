# ADR 0002: The core `concertalis` CLI commands

- **Status:** Accepted on 2026-12-24
- **Date:** 2026-12-24
- **Deciders:** Phillarmonic Software
- **Scope:** the `generate`, `validate`, `debug:container`, `version` and `help` commands and the pinned compatibility library
- **Sources:** ecosystem specification §13, ADR 0001, container ADRs 0002 and 0003, console ADR 0001, contracts ADR 0001

## Context

ADR 0001 fixed the distribution's public contract and left the CLI surface to later
work. The first useful CLI wave is `generate`, `validate`, `debug:container`,
`version` and offline help. It must work on a real Go project without running
the application, including when the application does not compile.

The prototypes found three module constraints that shape this record. `console`
rejects `:` in a command name and has no built-in help, and `console.Run` drops
handler data when a handler returns an error, while `validate` needs both the
diagnostics and the data on a failing check. `container/gen` v0.2.0 also refuses
to regenerate its own stale output because the old file no longer type-checks.
`container` v0.3.0 fixes that, under its ADR 0002 amendment dated 2026-12-24.

## Decision

### 1. The CLI reads source and never runs the application

The CLI loads the selected Go packages with `go/packages` and reads descriptors
through `go/ast` and `go/types`. It never builds or runs the application's
constructors. `go list` may download modules according to the caller's own Go
settings, but the CLI itself makes no network request.

Reading through type information lets a marker use an import alias and refuses a
different type that merely has the same name. It also gives a file, line and
column for every refused value, and it still reads a package that has compile
errors elsewhere.

### 2. A marker comment names the generated type

A marker is a line comment attached to a `var` declaration, or to a `var` spec
inside a `var ( … )` block. Its exact grammar is:

```text
marker      = "//concertalis:container" ( end-of-line | hspace+ type-name )
type-name   = exported Go identifier accepted by container/gen
```

`exported Go identifier` means the first rune is an upper-case letter and the
rest are letters, digits or `_`. The marker may follow other comments in the
same doc comment group, but it must be directly above the declaration it marks.
There is no space between `//` and `concertalis`. `App` is the generated type in:

```go
//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*dep.Repo"}, Lifetime: container.Singleton},
	{Provider: "NewService", Provides: container.Key{Type: "*app.Service"}, Requires: []container.Key{{Type: "*dep.Repo"}}, Lifetime: container.Singleton},
}
```

A marker with no name is `MARKER_MISSING_NAME`; a marker whose text is not one
exported identifier is `MARKER_INVALID_NAME`. A marker on anything other than a
`var` declaration whose initializer is a literal `[]container.Descriptor{…}` is
`MARKER_TARGET`. All marker diagnostics point at the `//` that starts the
marker.

### 3. Values are literals, fields are named and values are constants

The marked list is written as a `[]container.Descriptor` composite literal. A
descriptor is a `container.Descriptor` composite literal with named fields.
`Provides` is a `container.Key` literal with named fields, and `Requires` is a
`[]container.Key` literal whose elements use named fields. Fields that are
absent keep their Go zero value; an absent `Requires` means no requirements.

The descriptor, `Provides` and `Requires` elements, and `Key` literals must be
composite literals of the expected type as resolved by `go/types`, not by text.
A positional composite literal is `UNNAMED_FIELD` at its first unnamed element.
A missing or wrong literal is `INVALID_LITERAL` at the offending expression.

`Provider`, `Key.Type`, `Key.Qualifier` and `Lifetime` are constants. A string
field reads any `go/constant` string value, including a constant from another
package, a parenthesised value, a constant expression such as `"*dep." + "Repo"`
and an identifier constant. `Lifetime` reads any integer constant and converts
it to `container.Lifetime`; an out-of-range or zero lifetime is then an invalid
descriptor. A function call or any other expression with no constant value is
`NOT_CONSTANT` at the expression. It is never skipped or guessed.

A marked list may be empty. Reading yields zero descriptors, and the check
commands report `EMPTY_DESCRIPTOR_LIST` at the list expression. A marker without
a name, a bad name, a wrong target or a second marker never contributes
descriptors.

### 4. One marked list per package

A package may have one marked list. A second marker in the same package is
`SECOND_MARKER` at the second marker, even when it is otherwise valid. Each
marked list is one service graph and generates one `container_gen.go` next to
the file declaring the list. Several packages in one module may each have a
list; each package's graph is validated, generated and checked independently.
`debug:container` lists services across every selected package.

A test file is ignored because the reader loads the package without tests. Build
tags are honoured by `go/packages`. A package with no marked list in a module
that has at least one marked list is allowed. A run in which no selected package
has a marker is `NO_MARKED_LIST`, reported at `go.mod:1:1` with the module path as
its symbol.

### 5. `debug:container` and parsing before `console`

The program accepts both `debug:container` and `debug container`. Before parsing,
only the first argument is split at its first `:` into two arguments, so
`debug:container` becomes `debug container`. Help always shows the `debug:container`
form. Options follow the command path as usual; all commands accept
`--format=text|json`.

### 6. The CLI runs handlers and renders results itself

The CLI reuses `console`'s typed parser, command validation, exit codes and JSON
envelope, but runs the resolved handler itself. It keeps the handler's data when
the handler also returns an error, so a failing `validate` or
`debug:container` can carry its diagnostics and partial services in `data`.

Exit codes are `console`'s: `0` success, `1` a failed check or command, `2` wrong
usage. The format is detected before parsing the rest of the arguments, so a
usage error with `--format=json` still writes one JSON envelope to stdout.
Handler-returned usage errors (for example a missing `--dir` or a folder not in
a Go module) exit `2`; they are error envelopes when the format is JSON.

### 7. `go.mod` is the version source

The public version list is the `Pinned` value in the root package, and the root
module's `go.mod` requires the same six components. The private ecosystem list is
not read by any test or CI job; the maintainer compares the two before a release.
The root package keeps only the standard library. The released versions for this
work are `contracts 0.1.0`, `container 0.3.0`, `config 0.2.0`, `console 0.2.0`,
`kernel 0.2.0` and `intelligence 0.6.0`, with the distribution at `0.2.0`.

A test fails when `Pinned` and `go.mod` differ, or when `go.mod` has a
replacement. `docs/compatibility.md` lists every
component and version and is kept equal to `Pinned` by a test.

## Commands

| Command | Does | Options |
|---|---|---|
| `generate` | Writes `container_gen.go` for each marked list | `--check` (write nothing; fail when missing or old), `--dir`, `--package`, `--format` |
| `validate` | Reports every problem, writes nothing | `--dir`, `--package`, `--format` |
| `debug:container` | Lists the services | `--dir`, `--package`, `--format` |
| `version` | Prints the CLI version and pinned component versions | `--format` |
| `help [command]` | Prints help | `--format` |

`--dir` defaults to the current folder and must be inside a Go module. A folder
that does not exist, or a folder with no `go.mod` above it, is a usage error.
`--package` defaults to `./...` and is resolved relative to `--dir`. `--format`
defaults to `text`. `--help` and `-h` print help for the command before them, or
root help when none; a command's help is also available through `help <command>`.
The root invocation with no arguments prints root help and exits `0`.

## Output

JSON is written to stdout as one `console.NewEnvelope` result. It is written
also when the command fails. Text errors and diagnostics go to stderr; text
success output goes to stdout. Text is made for reading and never contains a Go
`%v` struct or the console text envelope.

The same input produces the same bytes: fixed ordering, no clock and no absolute
path. File paths are relative to the module root and use `/` on every platform.
Every analysis `data` object has its own `schema_version` (number `1`), a `kind`,
the module path from `go.mod` and a `revision`. `revision` is the lower-case
hex SHA-256 of this canonical text, using `\n` after every line:

```text
concertalis revision 1
package <import-path> type <generated-type>
<provider>|<provides>|<lifetime>|<requires comma separated>\n
```

Rows are ordered by package import path and then source order in the marked
list, and are written for every descriptor that was read.

### `validate` data

```json
{
  "schema_version": 1,
  "kind": "validate",
  "module": "example.com/app",
  "revision": "…64 hex…",
  "valid": false,
  "diagnostics": [
    {
      "schema_version": 1,
      "code": "MISSING_BINDING",
      "severity": "error",
      "symbol": "NewService",
      "location": {"file": "app/app.go", "line": 12, "column": 2},
      "related": [],
      "suggestions": [],
      "revision": "…64 hex…",
      "message": "required by NewService"
    }
  ]
}
```

`diagnostics` is sorted by file, line, column, then code. It is an empty array
when the graph is valid. `valid` is true only when there are no diagnostics.
`validate` exits `1` when there is any diagnostic; the envelope's `error` names
the diagnostic count and first failing code through `contracts.ErrorList`.

### `generate` data

```json
{
  "schema_version": 1,
  "kind": "generate",
  "module": "example.com/app",
  "revision": "…64 hex…",
  "check": false,
  "files": [
    {
      "path": "app/container_gen.go",
      "package": "example.com/app",
      "type": "App",
      "fingerprint": "…64 hex…"
    }
  ],
  "diagnostics": []
}
```

`files` is ordered by package import path. `diagnostics` uses the same
diagnostic shape and sort order as `validate`. On a failed check the
diagnostics are present, `files` is empty and no file is written. On success a
normal run writes missing or changed files and leaves an already matching file
untouched; `--check` writes nothing and fails when a file is missing or differs
from the generated source. Text success prints one file path per line; text
failure prints diagnostics to stderr.

### `debug:container` data

```json
{
  "schema_version": 1,
  "kind": "debug:container",
  "module": "example.com/app",
  "revision": "…64 hex…",
  "complete": true,
  "services": [
    {
      "package": "example.com/app",
      "key": "*app.Service",
      "provider": "NewService",
      "lifetime": "singleton",
      "requires": ["*dep.Repo"],
      "location": {"file": "app/app.go", "line": 12, "column": 2}
    }
  ],
  "diagnostics": []
}
```

Services are sorted by package, then key, then provider and location. `requires`
keeps the descriptor order. `complete` is false when any source, graph,
constructor or lifetime diagnostic exists; the services that could be read are
still listed and the command exits `1`. `debug:container` does not require the
generated file to exist or be current. Text prints one readable service per line
to stdout; when incomplete it also prints the diagnostics to stderr.

### `version` and `help` data

`version` data has `schema_version`, `kind: "version"`, `version` (the CLI
version) and `components`, an array of `{component, version}` in the order
`Pinned` returns. Text prints one component per line.

`help --format=json` data has `schema_version`, `kind: "help"` and `commands`, an
array of `{name, summary, options}` covering every command in the parser tree,
including `concertalis debug:container`. Every option is
`{name, usage, default, required}`. Per-command help returns the same shape for
the requested command. Text help is generated from the same tree.

## Validation and diagnostic codes

Every problem is a `contracts.Diagnostic` with schema version `1.0.0`, severity
`error`, a stable `Code`, a non-empty `Symbol`, a `Location` and the source
`Revision`. `contracts.Diagnostic` has no text for a reader, so the CLI adds a
`message` next to its fields. The code is stable and the message is not. In a
message from the Go tools, paths in the module are relative and the folders of
the Go installation and module cache are written as `$GOROOT` and `$GOMODCACHE`. Every code is registered in a `contracts.CodeRegistry` built from
the list below; a duplicate or malformed code fails construction. The symbol is
the package import path for marker, package and generated-file problems, the
descriptor's provider (then key, then package path) for descriptor problems, and
the module path for `NO_MARKED_LIST`. The duplicate provider's `related` entry
names the first provider and its first declaration location.

| Code | Reported at |
|---|---|
| `MARKER_MISSING_NAME` | marker `//` |
| `MARKER_INVALID_NAME` | marker `//` |
| `MARKER_TARGET` | marker `//` |
| `SECOND_MARKER` | second marker `//` |
| `NO_MARKED_LIST` | `go.mod:1:1` |
| `NOT_CONSTANT` | value expression |
| `UNNAMED_FIELD` | first unnamed element |
| `INVALID_LITERAL` | offending expression |
| `EMPTY_DESCRIPTOR_LIST` | list expression |
| `INVALID_DESCRIPTOR` | descriptor literal |
| `DUPLICATE_PROVIDER` | later descriptor; first in `related` |
| `MISSING_BINDING` | descriptor that requires the missing key |
| `CYCLE` | descriptor for the cycle key |
| `SCOPE_LEAK` | singleton descriptor that captures a shorter lifetime |
| `CONSTRUCTOR_MISMATCH` | descriptor whose constructor does not fit |
| `UNSUPPORTED_LIFETIME` | descriptor with `Scoped` |
| `GENERATED_MISSING` | `container_gen.go:1:1` |
| `GENERATED_STALE` | `container_gen.go:1:1` |
| `GENERATED_NOT_OURS` | `container_gen.go:1:1` |
| `GENERATED_SYMLINK` | `container_gen.go:1:1` |
| `OUTPUT_OUTSIDE_MODULE` | target path relative to module root |
| `PACKAGE_ERROR` | error position from `go/packages`; empty when it has none |
| `GENERATOR_ERROR` | marked list expression |

The graph checks call `container.Validate` per package graph and map each
`container.ViolationKind` to its own code. Violations carry a key, not a
position: the descriptor is found by its key/provider in that package's list.
A duplicate provider points at the later descriptor and names the first in
`related`. A missing binding points at a descriptor that requires it. It is
not reported for a key whose descriptor was refused, or in a package where a
refused descriptor has no readable key: that would be a second report of one
mistake. A cycle
points at the descriptor providing the cycle key. A scope leak points at the
singleton descriptor that captures the shorter lifetime.

Constructor checks mirror `container/gen`'s rules without parsing its error
texts: the provider must be an exported, non-variadic function in the same
package whose parameter count, order and canonical types match `Requires`, whose
result is `T`, `(T, error)` or `(T, func(), error)`, and whose value type matches
`Provides`. A descriptor whose constructor does not fit gets
`CONSTRUCTOR_MISMATCH`. `Scoped` gets `UNSUPPORTED_LIFETIME`.

The generated-file checks run only for a package whose source, graph and
constructor checks have no diagnostic and whose package has no compile error.
When they run they report a missing target, a stale file (content differs from a
fresh `gen.Generate`, apart from Windows line endings), a file whose first line is not
`// Code generated by container/gen. DO NOT EDIT.`, or a symbolic-link target.

`validate` checks all of the above. `generate` checks everything except
missing/stale generated files, which it fixes, and refuses any diagnostic before
writing a file. `debug:container` checks source, graph, constructor and lifetime
problems but not generated files.

`generate` writes to a temporary file in the same folder and renames it, so a
destination is replaced atomically. It never overwrites a file whose first line
is not the generator header, never follows an output symbolic link, never writes
a target outside the module, and leaves a file untouched when its content would
not change. All preflight checks finish before any write; one package's problem
means no file is written. Every temporary file is written before the first
rename, so a failed write replaces nothing.

A package may use the generated type of another selected package. Reading and
generating both use stand-in declarations for the generated file of every
marked package (`gen.Request.Overlay`), so neither has to be generated first.

`internal/source` reads, `internal/check` validates and plans writes, and
`internal/commands` owns parsing, rendering and CLI wiring. The root package
does not import them. `internal/probe` was deleted when the library moved to
the root package and its tests moved with it.

## Non-goals

`new`, `make:*`, every other `debug:*`, `context`, `inspect`, `graph`, `impact`,
MCP, LSP, architecture rules, shell completion, a release and anything on
GitHub are excluded from this wave.

## Tested behaviour

| Behaviour | Result or test |
|---|---|
| Read `[]container.Descriptor` from source with `go/packages` without running the app | Reader and binary tests |
| Constant or `"*dep." + "Repo"` in a descriptor | Reader test |
| Function call in a descriptor refused with line and column | Reader/binary diagnostic test |
| Reading when the package has compile errors | Reader/binary diagnostic test |
| `gen.Generate` on what was read | Generate binary test |
| Regeneration after a constructor changes with the old output present | Container test and CLI old-file fixture |
| First generation when the package already uses `NewApp` | Container test |
| First generation of a package that uses another package's generated type | Container test and CLI fixture |
| `debug:container` accepted and `debug container` accepted | Binary tests |
| `help` and `--help` offline | Binary tests |
| Failed command keeps data in JSON | Validate failure golden test |
| Missing or old generated file does not hide a real compile error | Package-error fixture |

## Consequences

A project can generate and check its service wiring from source without running
the application. The cost is a CLI that parses Go with `go/packages` and keeps
a second copy of `container/gen`'s constructor rules for validation; both are
tested against the same fixtures. The distribution's root package stays small:
it carries only the version manifest, and its dependency budget is checked by
the compatibility test.

## Validation

```console
$ test -s docs/adr/0002-cli-core.md
$ go vet ./...
$ go test -race ./...
$ xdrun ci
```

## Amendments

### 2026-12-25: accessors, `container` v0.4.0 and unknown fields (Proposed)

- The distribution pins `container` v0.4.0. The CLI reads
  `container.Descriptor.Accessor` as a constant string using the same rule as
  `Provider`: a literal, a constant expression or a constant from another
  package is accepted, and a function call is `NOT_CONSTANT` at the expression.
- A field of `container.Descriptor` or `container.Key` that this CLI version
  does not know is `UNKNOWN_FIELD` at that field. Its message names the field
  and says that this CLI version does not support it, so an application built
  against a newer `container` fails clearly instead of losing the field.
- Accessor validation mirrors `container/gen` v0.4.0. An invalid accessor name
  fails through `container.Descriptor.Validate` as `INVALID_DESCRIPTOR` at the
  descriptor. Two descriptors in one package graph with the same accessor are
  `DUPLICATE_ACCESSOR` at the later descriptor, with the first in `related`. An
  accessor that collides with `Start`, `Stop`, `Runtime` or with a method the
  application declares on the generated type in another file is
  `ACCESSOR_COLLISION` at that descriptor. `validate` and `generate` both report
  these, and `generate` writes no file when any is present.
- Constructors returning `(T, func() error, error)` are accepted beside
  `T`, `(T, error)` and `(T, func(), error)`.
- `debug:container` carries the optional accessor in each service. JSON adds
  `accessor` only when it is non-empty; text appends `accessor=<name>` only
  when it is non-empty. The output for a graph without accessors is
  byte-for-byte unchanged. The revision canonical row gains an optional fifth
  `|<accessor>` segment only when the accessor is non-empty.
- The diagnostic registry gains `UNKNOWN_FIELD`, `DUPLICATE_ACCESSOR` and
  `ACCESSOR_COLLISION`.

  | Code | Reported at |
  |---|---|
  | `UNKNOWN_FIELD` | the unknown field name in a `container.Descriptor` or `container.Key` literal |
  | `DUPLICATE_ACCESSOR` | the later descriptor declaring an accessor already used in the graph; the first is in `related` |
  | `ACCESSOR_COLLISION` | the descriptor whose accessor collides with a method on the generated type |

- `container/gen` v0.4.0 uses fingerprint schema `container/gen 2`. Existing
  files generated by the earlier CLI are reported as `GENERATED_STALE` by
  `validate` and `generate --check`; `generate` rewrites them once after the
  update.
- A module whose own `go.mod` still requires `container` v0.3.0 compiles and
  runs the v0.4.0-generated wiring for a plain graph and for cleanup
  constructors, so `generate` does not refuse it for its `container` version
  alone. Accessors require the v0.4.0 descriptor field.
- While loading, the CLI replaces the generated file of every marked package
  with stand-in declarations for the generated type, `NewType`, `Start`, `Stop`,
  `Runtime` and, when the package declares valid non-colliding accessors, one
  method per accessor returning `(T, error)`, where `T` is the constructor's
  return type. The first load reads the descriptors even if package errors from
  missing accessor methods are present. If any package declares an accessor that
  can be stubbed, the CLI loads once more with the accessor-aware stand-ins and
  takes every package result and diagnostic from that second load only; as a
  result an error caused by an accessor call disappears and every unrelated
  error keeps its code, position and order and is reported once. Invalid,
  duplicate and colliding accessors are not added to the stand-ins, so their
  descriptor diagnostic is reported; stand-in methods are not treated as
  application methods for `ACCESSOR_COLLISION`. A project without accessors is
  loaded once, as before, with no extra load. Loading accepts a call to an
  accessor in the same package as its marked list; `container/gen` v0.4.0 still
  refuses that call during generation, which is a container limitation rather
  than a CLI reading limitation.
- Every import in a stand-in file is explicitly aliased as `containerstub1`,
  `containerstub2`, and so on, and its zero-value local variables use fixed
  `containerstubZero` names. An application's package-level names therefore
  cannot collide with the stand-in's imports or hide its types while loading,
  unless the application itself declares one of those exact `containerstub…`
  identifiers. A package-level declaration that shadows the predeclared
  `error` type remains unsupported: once a package declares its own `error`,
  nothing in that package can name the predeclared one, and the generated file
  needs it too.

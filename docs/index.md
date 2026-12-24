# Concertalis Go framework distribution and CLI

Concertalis is the framework distribution for Go teams building on the
Concertalis ecosystem: one module that pins the selected libraries to versions
known to work together, and one `concertalis` command that scaffolds,
generates, validates, debugs, makes and exposes the MCP and LSP surfaces.

> **Status: v0.1.0 released (contract only).** The
> [public contract ADR](adr/0001-public-contract.md) fixes the v0.1.0 surface.
> The unreleased work on `master` adds the pinned compatibility library and the
> core CLI commands (`generate`, `validate`, `debug:container`, `version` and
> `help`). It is not in a release yet; [ADR 0002](adr/0002-cli-core.md) is
> **Proposed**. See [the CLI guide](cli.md) and
> [compatibility](compatibility.md).

## What this repository is

Two things, deliberately in one module:

- **The distribution.** The root package carries the compatibility library:
  `Version`, `Release`, `Manifest`, `ValidationError` and `Pinned`. It pins the
  component versions that are known to work together.
- **The CLI.** `cmd/concertalis` is the canonical command. The current core
  commands generate, validate, inspect the container graph, print the version
  and show offline help; later waves add the rest of the planned surface.

```mermaid
flowchart LR
    pinned["Pinned()"] --> manifest["Manifest: name, version, components"]
    manifest --> releases["Release: component and exact version"]
    releases --> validate["Manifest.Validate"]
    validate --> lookup["Manifest.Lookup(component)"]
    lookup --> app["application"]
```

A consumer never negotiates a version: it calls `Pinned` or `Lookup` and gets back
the exact `major.minor.patch` this release was built and tested against, because
a range is not a pin.

Nothing else in the ecosystem may import this module. Every component works
without it: the distribution is convenient, not required.

## Module

```text
github.com/concertalis/concertalis
```

Ecosystem dependencies: `contracts`, `container`, `config`, `kernel`, `console`
and `intelligence`.

## Build and run

```bash
go run ./cmd/concertalis help
go install ./cmd/concertalis
xdrun build      # writes the binary to bin/
xdrun ci         # formatting, analysis, lint, tests, build, security, docs
```

## License

BSD-3-Clause. See [LICENSE](https://github.com/concertalis/concertalis/blob/master/LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.

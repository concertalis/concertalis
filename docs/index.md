# Concertalis Go framework distribution and CLI

Concertalis is the framework distribution for Go teams building on the
Concertalis ecosystem: one module that pins the selected libraries to versions
known to work together, and one `concertalis` command that scaffolds,
generates, validates, debugs, makes and exposes the MCP and LSP surfaces.

> **Status: v0.1.0, contract only.** The
> [public contract ADR](adr/0001-public-contract.md) fixes the v0.1.0 surface and
> `internal/probe` compiles it. The CLI skeleton and the pinned compatibility
> matrix land in a later minor version; the proposed surface comes from the
> ecosystem specification §13.

## What this repository is

Two things, deliberately in one module:

- **The distribution.** It re-exports the selected libraries a consumer starts
  from and pins the versions that are known to work together. This is the one
  module an application may import to get the ecosystem.
- **The CLI.** `cmd/concertalis` is the canonical command: it scaffolds, generates,
  validates, inspects the graph and exposes the MCP and LSP surfaces.

```mermaid
flowchart LR
    json["compatibility/manifest.json"] --> pinned["Pinned()"]
    pinned --> manifest["Manifest: name, version, components"]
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
go run ./cmd/concertalis
xdrun build      # writes the binary to bin/
xdrun ci         # formatting, analysis, lint, tests, build, security, docs
```

## License

BSD-3-Clause. See [LICENSE](https://github.com/concertalis/concertalis/blob/master/LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.

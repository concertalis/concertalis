# Changelog

All notable changes to Concertalis are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project adheres
to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.0] - 2026-12-24

### Added

- The pinned compatibility library in the root package (`Version`, `Release`,
  `Manifest`, `ValidationError`, `Pinned`) and
  [docs/compatibility.md](docs/compatibility.md). `internal/compat` keeps
  `Pinned`, `go.mod` and the compatibility page in agreement.
- The core CLI commands `generate`, `validate`, `debug:container`, `version` and
  offline `help`, with textual and JSON output, registered diagnostic codes and
  golden tests that run the real binary on fixture modules.
- [The CLI guide](docs/cli.md) and [ADR 0002](docs/adr/0002-cli-core.md).

### Changed

- The module requires the six pinned components and `golang.org/x/tools`. The
  root package still imports only the standard library.

### Removed

- `internal/probe`; its API and tests moved to the root package.

## [0.1.0] - 2026-12-03

### Added

- The public contract fixed by [ADR 0001](docs/adr/0001-public-contract.md) and
  compiled by `internal/probe`, so the declared API cannot drift from the
  specification without a failing test.
- The published documentation site and the ecosystem specification reference.

### Notes

- v0.1.0 is a contract release. The importable package holds its documentation
  only; the implementation lands in a later minor version, which may add
  identifiers but cannot remove or change the ones fixed here.

### Added

- Repository skeleton: README, LICENSE (BSD-3-Clause), AGENTS.md, SCAFFOLDING.md.

# Concertalis

**Documentation:** <https://concertalis.github.io/concertalis/> — guides, the public contract ADR and the API reference.

Framework distribution, glue and the canonical concertalis CLI (generate, validate, debug, make, context, MCP, LSP).

> **Status: v0.1.0 released (contract only).** v0.1.0 publishes the public
> contract in [ADR 0001](docs/adr/0001-public-contract.md); the importable package
> carries only its package documentation. The unreleased work on `master` adds
> the pinned compatibility library in the root package and the core `concertalis`
> CLI (`generate`, `validate`, `debug:container`, `version`, `help`). It is not in
> a release yet. See [the CLI guide](docs/cli.md) and
> [ADR 0002](docs/adr/0002-cli-core.md) (Proposed).

## Module

```text
github.com/concertalis/concertalis
```

## Place in the ecosystem

| | |
|---|---|
| Layer | distribution |
| Umbrella milestone | M1 |
| Ecosystem dependencies | `contracts`, `container`, `config`, `kernel`, `console`, `intelligence` |
| Optional adapters | none |
| Used by | `skeleton` |

No component may import this distribution. It pins supported component versions.

Every Concertalis component works without the framework distribution, an LLM,
MCP, a network connection or telemetry.

## License

BSD-3-Clause. See [LICENSE](LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.

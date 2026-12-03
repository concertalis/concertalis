# Concertalis

**Documentation:** <https://concertalis.github.io/concertalis/> — guides, the public contract ADR and the API reference.

Framework distribution, glue and the canonical concertalis CLI (generate, validate, debug, make, context, MCP, LSP).

> **Status: v0.1.0, contract only.** v0.1.0 publishes the public contract in
> [ADR 0001](docs/adr/0001-public-contract.md); no implementation ships yet, so
> the importable package carries only its package documentation. The proposed
> surface comes from the
> [ecosystem specification](https://github.com/concertalis/documentation/blob/master/spec/concertalis-ecosystem-spec.md) (§13).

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

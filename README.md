# Concertalis

**Documentation:** <https://concertalis.github.io/concertalis/> — guides, the public contract ADR and the API reference.

Framework distribution, glue and the canonical concertalis CLI (generate, validate, debug, make, context, MCP, LSP).

> **Status: v0.3.0.** The CLI has its core commands: `generate`, `validate`,
> `debug:container`, `version` and `help`. The root package lists the component
> versions that belong together. Scaffolding (`new`, `make`), the other `debug`
> commands, MCP and LSP are planned. Until v1.0.0 a minor version may change the
> commands and the API.

## Install

```text
go install github.com/concertalis/concertalis/cmd/concertalis@v0.3.0
```

Requires Go 1.27 or later. Mark your services in Go code, then let the CLI write
and check the code that builds them:

```go
//concertalis:container App
var services = []container.Descriptor{
	{Provider: "NewRepo", Provides: container.Key{Type: "*app.Repo"}, Lifetime: container.Singleton},
}
```

```text
concertalis generate
concertalis validate
```

The CLI reads the source and never runs your application. See
[the CLI guide](docs/cli.md).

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

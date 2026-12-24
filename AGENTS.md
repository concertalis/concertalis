# AGENTS.md — Concertalis

Framework distribution, glue and the canonical concertalis CLI (generate, validate, debug, make, context, MCP, LSP).

## Where things are

- Design: ADRs in `docs/adr/` are the design authority. ADR 0001 fixes the public
  contract; ADR 0002 (Proposed) records the core CLI.
- Plan: Omniclank project `concertalis-distribution`, plan `concertalis-v1`.
  Cross-repo sequencing lives in the umbrella plan `initiative-v1`.
- Foundation: applied by the scaffold task. `.drun/spec.drun` is the task list, `docs/` is the Zensical site and `docs/adr/` holds the ADRs. `SCAFFOLDING.md` records how the skeleton was made.
- This repository ships the `concertalis` CLI: `cmd/concertalis/` stays, and the build and package tasks produce the binary.

## Rules

- Allowed direct ecosystem dependencies: `contracts`, `container`, `config`, `kernel`, `console`, `intelligence`. Optional adapters (none) live in separate modules.
- Never import `github.com/concertalis/concertalis` (the distribution).
- Explicit constructor injection, no global service locator, no hidden I/O, standard library first.
- Runtime reflection only where justified and documented; prefer static analysis and generated code.
- Never present runtime behavior as statically proven.
- Go 1.27 minimum. Verify every API against the installed toolchain before relying on it.
- Nothing is pushed, tagged, published, opened as a pull request, released or
  changed on GitHub without the maintainer's approval.
- Remove the temporary local `container` replacement from `go.mod` before
  publishing.
- Public contracts consumed by other repos change only through an ADR in `docs/adr/`.

<!-- scaffold-go-project:agents:start -->
# Concertalis agent guide

Project-specific guidance for coding agents working in this repository. The
managed sections below this block are maintained by Repertoire; edit the guidance
here, not those blocks.

## Verify your work

- Run `xdrun ci` after finishing an implementation to confirm formatting, static
  analysis, linting, tests, build, security, and the docs build all pass.

## Navigate with the knowledge graph

- Prefer `graphify query` to explore the codebase instead of blindly grepping.
  The graph resolves symbols and relationships far faster than a text scan.
- After finishing an implementation, run `graphify update .` so the knowledge
  graph stays current for the next change.

## Architecture

- Prefer small, maintainable files over monolithic walls of code; large files are
  painful to evolve when fixing features later.
- Separate concerns by domain. Keep each package and file focused on one
  responsibility so `concertalis` stays easy to navigate and extend.
<!-- scaffold-go-project:agents:end -->

<!-- repertoire:drun:agents:drun-guidance:start -->
## drun

When `.drun/spec.drun` exists or a task mentions drun or xdrun, load and follow
the installed `drun` skill before editing automation or suggesting commands.
<!-- repertoire:drun:agents:drun-guidance:end -->

<!-- repertoire:graphify:agents:agents-guidance:start -->
## graphify

This repository uses Graphify. For codebase questions, load and follow the installed `graphify` skill when `graphify-out/graph.json` exists. When the user invokes `/graphify`, load that skill first.
<!-- repertoire:graphify:agents:agents-guidance:end -->

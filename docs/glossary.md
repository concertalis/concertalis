# Glossary

The vocabulary this site uses for the distribution, as the
[public contract ADR](adr/0001-public-contract.md) defines it.

## Distribution

The one module an application imports to get the selected Concertalis libraries at versions known to work together.

## CLI

The `concertalis` command in `cmd/concertalis`, the canonical binary that scaffolds, generates, validates and exposes the MCP and LSP surfaces.

## Scaffold

A CLI command that writes the starting files for a new Concertalis project so a consumer begins from a working layout.

## Compatibility matrix

The pinned set of component versions a release of the distribution was built and tested against, returned by `Pinned`.

## Manifest

The value carrying the distribution's own name and version plus one exact version per component.

## Pin

An exact `major.minor.patch` version recorded in the compatibility matrix; a version range is not a pin.

## Component

One of the Concertalis libraries the distribution pins in its compatibility matrix, recorded by name and by its exact version.

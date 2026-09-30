## Why

Stele's linkage depends on understanding code: which declaration an `@implements` names, which named test a `@verifies` selects, and, for scoped staleness (#55) and spec coverage (#62), which files a piece of evidence depends on and which declarations could have been anchored. Today this is built into core for two languages, a line-based TypeScript lexer and `go/parser`, and every further language or better scanner means changing the closed core. The decision on #64 is that core ships no built-in language: every language, Go included, goes through one versioned protocol, and adapters live in `stele-languages`. The protocol has to be frozen before anything moves, so core never depends on a moving target.

## What Changes

- Define the **language-adapter protocol version 1**: an adapter is an executable that reads one JSON request on standard input and writes one JSON response on standard output. A `describe` request returns the adapter's name, version, supported protocol versions, and the languages and file extensions it handles. An `analyze` request names a project root and repository-relative files, optionally with their unsaved content, and the annotation tags to report; the response gives, per file, its language and role (code or test), its declarations, its tests with title paths, its Stele annotations with the declaration or test each binds to, its dependencies with repository-relative resolution, or a file error; and the other repository files the adapter read.
- Publish the protocol as JSON Schemas and a reference document, and ship **canonical conformance cases** in the package under `fixtures/language-adapter/v1/`: protocol cases every adapter must pass (describe, unsupported version, unknown operation, malformed request) and language cases for Go and TypeScript (declarations, tests and title paths, annotation forms and binding, dependencies, content overlays, syntax errors).
- Validate adapter output **strictly** in core: unknown fields, unsupported versions or kinds, files missing from or added to the response, unsorted or duplicate entries, lines outside the file, bindings to the wrong inventory or to a position before the annotation, and paths that are absolute or escape the root are all rejected with a finding that names the file and field. A validated response has a deterministic output digest.
- Add `stele language conformance -- <command…>`: runs an adapter against the shipped cases for the languages it declares (and optional `--cases` of its own), compares each response with the expected one, runs every analyze case a second time with the files in reverse order and requires byte-identical output, reports each case, and exits `0` when all pass, `1` when any fails, and `2` when the adapter cannot be described or the arguments are invalid.

Wiring adapters into verification (configuration, recording the adapter's identity and digest with evidence, and moving the built-in scanners out) is a follow-up change once version 1 is frozen.

## Capabilities

### New Capabilities

- `language-adapters`: The language-adapter protocol version 1, its strict validation and output digest, the canonical conformance cases shipped in the package, and the conformance command.

### Modified Capabilities

None. The built-in TypeScript and Go scanners, verification, and evidence are unchanged.

## Impact

- New CLI command `stele language conformance`; no existing command changes.
- New package files under `fixtures/language-adapter/v1/`, including JSON Schemas and Go and TypeScript fixture projects. Each Go fixture project has its own `go.mod`, so it is never part of Stele's module.
- New code in `internal/stele` for the protocol types, validation, digest, and the conformance runner; no new dependencies.
- Documentation: a protocol reference page, the CLI reference, the architecture page, and the changelog.
- `stele-languages` consumes the schemas, cases, and runner from a pinned Stele artifact, never core sources.

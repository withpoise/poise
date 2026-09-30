## 1. Protocol

- [x] 1.1 Write the protocol reference `docs/reference/language-adapters.md`: the exchange, describe, analyze, the file and its inventories, bindings, dependencies, errors, determinism, the Go and TypeScript notes, and the conformance case format.
- [x] 1.2 Publish `request.schema.json` and `response.schema.json` under `fixtures/language-adapter/v1/`, and test that their enumerations equal the validator's.
- [x] 1.3 Add the protocol types, the strict reader for requests, describe, analyze, and error responses, and the output digest in `internal/stele/language_protocol.go`; verify every finding with a table and the digest with two encodings.

## 2. Canonical cases

- [x] 2.1 Write the protocol cases (describe, unsupported version and operation, invalid JSON, unknown field, unclean path, no files, relative root, unsupported file).
- [x] 2.2 Write the Go cases (declarations, tests, annotations, dependencies, errors, overlay), each project with its own `go.mod`, and review each expected response against the rules.
- [x] 2.3 Write the TypeScript cases without markup or styling files, and review the TypeScript adapter's responses against the rules.
- [x] 2.4 Ship `fixtures/language-adapter/v1/` in the package, and test that every case loads and validates.

## 3. Conformance command

- [x] 3.1 Add `stele language conformance` with `--fixtures`, `--cases`, `--timeout`, and `--json`; describe the adapter, select cases by language, run each in a fresh project copy, compare, and report differences by path.
- [x] 3.2 Run every analyze case again with its files reversed and require byte-identical output; stop adapters after the timeout.
- [x] 3.3 Test the command with the test binary as a stub adapter (replay, rename, order, sleep, failing and version-2 describe) and with a fake exchange for every other failure.
- [x] 3.4 Run the installed package's command without `--fixtures` against a protocol-only adapter in the packed-package test.

## 4. Documentation and traceability

- [x] 4.1 Document the command in the CLI reference, the protocol in the architecture page, and both in the changelog; add the reference to the documentation sidebar; verify `npm run docs:build`.
- [x] 4.2 Add `@implements` anchors for every requirement and `@verifies` anchors for all 13 planned evidence entries; check with `npm run stele -- check --change language-adapter-protocol` (it reports the unapproved plan until the maintainer approves it).
- [x] 4.3 Run `npm run verify`.

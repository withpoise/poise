## Context

Stele understands code with two built-in scanners: a line-based TypeScript lexer (`internal/stele/anchors.go`, `title_paths.go`) and `go/parser` (`goanchors.go`). The decision on #64 is that core ships no built-in language: Go, TypeScript, and every later language become adapters in `stele-languages`, behind one protocol that core owns. Scoped staleness (#55) and spec coverage (#62) need facts the scanners do not produce today, the import graph and the declarations that could have been anchored, so the protocol carries them from its first version. #65 lists what a parser-based TypeScript adapter must fix; the protocol has to leave room for it.

This change only defines and proves the protocol. Nothing in verification changes: moving the built-in scanners out and recording an adapter's identity and digest with evidence are follow-up changes, once version 1 is frozen.

The normative text is `docs/reference/language-adapters.md`; this document records why it is shaped as it is.

## Goals / Non-Goals

**Goals:**

- One versioned protocol that any language can implement, in any language, with no Stele source to import.
- Facts, not policy: the adapter reports what the code says; core keeps deciding what a valid anchor, a selector, or a stale result is.
- Strict validation in core, so a broken adapter fails loudly instead of silently resolving nothing.
- Determinism that an adapter can prove: the same request gives the same bytes, and core's digest ignores formatting.
- Canonical cases that make "implements the protocol" checkable by anyone, shipped in the package that adapter repositories already pin.

**Non-Goals:**

- Using adapters in `verify`, `test`, the index, or the language server; configuration in `stele.config.json`; recording adapter identity with evidence.
- Subtests, semantic traits such as "route" or "component", and following `tsconfig` `extends`. Each can be added in a later protocol version without breaking version 1 adapters.
- Moving the Go scanner out (stele-languages#3) or embedding adapters in releases (#51's mechanism).

## Decisions

### 1. One JSON request on standard input, one response on standard output

Stele already runs the UI adapter as a command without a shell; the language adapter follows the same convention. Standard input and output, not a request file, because an analysis is a pure function of its input and the language server needs to send unsaved editor content (`content` per file) without writing to disk. A long-lived server protocol was considered and rejected for version 1: one process per request keeps adapters trivial to write and test, and batching every file of a scan into one request amortizes start-up. A persistent mode can be added as another operation later.

`describe` is the same in every version, so core can negotiate before it knows which version the adapter speaks; a request for an unsupported version is refused before its fields are read, because another version's request may have other fields.

### 2. The adapter reports facts; core keeps the grammar

The adapter reports each requested tag found in a comment with its raw `text`, and core keeps parsing identities, steps, and descriptions from that text. Adapters therefore know nothing of Verification-IDs, and a change to the identity grammar never needs a new adapter. The request names the tags, so core can add an anchor family (as UI verification added `@presents` and `@captures`) without an adapter release.

Tests carry their title path, not a runner selector. The selector depends on the runner (a Vitest title path joined by spaces, a Node bare title, `go test -run`), which the project configures in core; the adapter cannot know it. Titles that are templates (`test.each`) or unknown (an interpolated title) are marked instead of guessed, so core can decide later whether to select all rows or leave the anchor unresolved.

Declarations carry a syntactic `kind` and `exported`, which is enough for spec coverage's per-kind rules; semantic traits were left out of version 1 to keep adapters comparable. Functions declared inside other functions are declarations too, named after their container and never exported: comparing the TypeScript adapter with the built-in scanner on stele-ui, the stele-examples showcase, and Stele itself (107 anchors) found exactly one anchor only the scanner bound, on a handler declared inside a React component.

### 3. The binding rule is in the protocol

Which declaration an annotation belongs to is the fact users see most, so it must not differ between adapters. The rule is the one the TypeScript scanner already uses, stated exactly: skip comment-only lines and at most six blank lines, then bind to the outermost declaration (or, in a test file, test) that starts on the first code line. Both scanners agree with it for every form they support today, except that the Go scanner counted comment lines against the window; the protocol follows the TypeScript scanner, which the configurable-test-runners change made deliberate.

### 4. Positions are lines and UTF-8 byte columns

Lines end at `\n` only, and columns are UTF-8 byte offsets, the one unit every implementation language can compute without ambiguity (Go positions are already bytes; a JavaScript adapter converts from UTF-16). Declarations and tests have only lines: columns would force adapters to agree on where a declaration's first token is to the byte, which is fragile and not needed for binding or coverage.

### 5. Every list has a protocol order, and core validates strictly

Files by path, entries by position with defined tie-breakers. A fixed order makes byte-identical output possible and lets the conformance runner compare responses without normalizing them. Validation uses a small hand-written reader over decoded JSON instead of a JSON Schema library, which keeps core dependency-free and gives findings with exact paths (`files[0] (a.go).annotations[1].binding: …`). The JSON Schemas ship for adapter authors and their tools; a test keeps their enumerations equal to the validator's.

### 6. The output digest is over Stele's canonical encoding

Adapters in different languages serialize JSON differently. The digest is computed from the validated response re-encoded by core, so it is a function of the facts alone. Byte-identical output is still required of each adapter, run twice, because it is the cheapest way to prove it has no hidden nondeterminism (map order, parallelism).

### 7. Conformance cases are directories with projects

A case is a `case.json` (request without `root`, expected exit and error code), a `project/`, and an `expected.json` without the adapter's identity. The runner copies the project to a fresh directory, fills in `root`, and compares; file error messages and lines are not compared, since they are the parser's words. Protocol cases run for every adapter; language cases for adapters that describe the language. `--cases` lets an adapter repository add its own cases in the same format.

Each Go project carries its own `go.mod`, which keeps it out of Stele's module and gives the dependency case a module path. The TypeScript cases contain no `.tsx` or styling files, because the public package ships no presentation; JSX cases belong to the adapter's own cases.

The expected Go responses were written against `go/ast` and reviewed by hand; the expected TypeScript responses are those of the TypeScript adapter (stele-languages#2), reviewed against the rules, and that adapter passes every case. The Go adapter (stele-languages#3) will be the reference implementation the suite is proven against.

### 8. The runner finds the cases beside the executable

The package installs `dist/stele` next to `fixtures/`, so the command reads `../fixtures/language-adapter/v1` relative to the resolved executable. Embedding the cases in the binary was rejected: `go:embed` cannot include directories that hold their own `go.mod`, and the files must ship in the package anyway for adapters and their tools.

## Risks / Trade-offs

- [Version 1 freezes too early] → It is published as a draft; the reference says so. Version 1 is frozen only when a release marks it, after the Go adapter proves it.
- [Adapters disagree on edge cases the cases do not cover] → The reference states every rule a case depends on, and adapters add their own cases with `--cases`; core adds canonical cases when a disagreement is found.
- [Batch requests get large] → Content is sent only for unsaved files; everything else is read from disk.
- [An adapter counts columns in another unit] → The Go and TypeScript annotation cases put an annotation after multi-byte text, where UTF-8 bytes, UTF-16 units, and code points all differ; a mistake shows as a column difference.

## Verification plan

Proposed, awaiting approval.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Accept an adapter's description | unit | `scn.languageadapters.9bfe5cad8da3.unit` | `internal/stele/language_conformance_test.go` | The description is read from a real child process (the test binary acting as the stub adapter), which covers the exchange; no outside tool is involved. |
| Reject an adapter that does not speak version 1 | unit | `scn.languageadapters.5eb969a6e60b.unit` | `internal/stele/language_conformance_test.go` | Negotiation is validator logic reached through the command with a stub adapter. |
| Reject a response that leaves out a requested file | unit | `scn.languageadapters.93d90a2ded34.unit` | `internal/stele/language_protocol_test.go` | Pure validation over JSON; a table covers every other finding beside it. |
| Reject a binding to the wrong inventory | unit | `scn.languageadapters.a804a93f3043.unit` | `internal/stele/language_protocol_test.go` | Pure validation over JSON. |
| Reject an unknown field | unit | `scn.languageadapters.1b447280282f.unit` | `internal/stele/language_protocol_test.go` | Pure validation over JSON. |
| Digest a response independently of its formatting | unit | `scn.languageadapters.bfaf8bd6e987.unit` | `internal/stele/language_protocol_test.go` | The digest is a pure function of the decoded response. |
| Validate every canonical case | unit | `scn.languageadapters.b1cf3b206d37.unit` | `internal/stele/language_conformance_test.go` | Loads the committed cases with the same loader the command uses; the risk is a malformed case, which needs no process. |
| Find the cases from the installed package | e2e | `scn.languageadapters.553cf7dbd533.e2e` | `tests/package_install_test.go` | The risk is packaging: the files and the executable-relative lookup only exist in an installed package, which the existing packed-package test builds. |
| Pass an adapter that answers every case | unit | `scn.languageadapters.2d29588109cc.unit` | `internal/stele/language_conformance_test.go` | The command runs the canonical cases against a stub adapter process that replays the expected responses; real adapters are proven in stele-languages. |
| Name the differences of a failed case | unit | `scn.languageadapters.fb4b912c346c.unit` | `internal/stele/language_conformance_test.go` | A stub that renames one declaration proves the report's path and values. |
| Refuse an adapter that cannot be described | unit | `scn.languageadapters.36848aba0b48.unit` | `internal/stele/language_conformance_test.go` | A stub that exits with code 1 proves the exit code and message. |
| Stop an adapter that does not answer | unit | `scn.languageadapters.3ce596ac3f9a.unit` | `internal/stele/language_conformance_test.go` | A stub that never answers one case and a two-second timeout prove the kill and that later cases still run. |
| Fail an adapter whose output depends on the request order | unit | `scn.languageadapters.584ffa76fa8c.unit` | `internal/stele/language_conformance_test.go` | A stub whose formatting depends on the request order proves the second run and the byte comparison. |

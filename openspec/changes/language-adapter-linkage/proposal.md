## Why

Stele still understands code with two scanners built into core: a line-based TypeScript lexer and a `go/parser` scanner. The `language-adapter-protocol` change defined protocol version 1 and deferred wiring adapters into verification until version 1 is frozen. The maintainer has decided that core ships no built-in language scanner, Go included. First-party adapters come from `jensvansteen/stele-languages`: `stele-typescript`, a Node program for TypeScript and JavaScript bundled into one `.cjs` file that needs Node.js 24 or newer, and `stele-go`, a dependency-free Go executable. This change switches every anchor Stele reads over to those adapters, lets a project add or replace adapters, records which adapter produced the linkage, and freezes protocol version 1.

## What Changes

- **Built-in adapters, embedded and required.** Every Stele executable embeds the TypeScript adapter and the Go adapter for its own platform. Both come from one pinned private release of `stele-languages`. Stele extracts them to a content-addressed cache and runs them as commands. No configuration or network access is needed to scan TypeScript, JavaScript, or Go. A build without the verified pinned release fails with an error that says how to authenticate.
- **A `languages` section in `stele.config.json`.** A project can add an adapter for another language, replace a built-in adapter's command, narrow the extensions an adapter handles, or disable a built-in adapter. Stele decodes the section strictly. Files go to adapters by the extensions each adapter describes, and two adapters that claim one extension are a configuration error.
- **One analysis per adapter.** Stele sends each adapter one analyze request for all of its discovered files and validates the response strictly. From the response it builds the existing anchors, including the `@presents` and `@captures` UI anchors. A code anchor's selector is the declaration's name. A test anchor's selector comes from the title path in the form the file's runner selects tests by: the test's own title for Node, the title path joined by spaces for Vitest, Jest, and Playwright, and `TestXxx` for Go. The language server sends unsaved documents as content overlays and caches each file's result by its content. `anchors.go`'s TypeScript lexer, `title_paths.go`, and `goanchors.go` are deleted. File discovery is unchanged.
- **Adapters in evidence and staleness.** Evidence moves to schema version 4. It records every adapter that analyzed the run: name, version, artifact digest, source, and output digest. The input digest includes each such adapter's identity, so a changed adapter makes recorded outcomes stale. Evidence of versions 1 to 3 is still read, and is stale.
- **Protocol version 1 is frozen.** The reference and `stele language conformance` say so, and the package's version 1 schemas can no longer change. Any later change to the protocol needs protocol version 2.
- User-visible changes to what an anchor binds to:
  - **BREAKING** A TypeScript or JavaScript class member is now named `Class.member` instead of `member`. A method or property of an object literal that initializes a top-level variable is named `variable.key`, and a function declared inside another declaration's body is named `Outer.inner`. (An anonymous default export, which had no name before, now resolves as `default`; a named one keeps its name.) A version 1 plan that targets the old name now reports `LINK_TARGET_MISMATCH`, and the index and editor show the new names.
  - **BREAKING** JavaScript files (`.js`, `.jsx`, `.mjs`, `.cjs`) and `.cts` files are now scanned. An anchor in them now counts, and an anchor that names an unknown identity is now `ANCHOR_DANGLING`. A test anchor in a JavaScript test file resolves, but it still fails with `unsupported-test-extension` when it runs, because no runner supports JavaScript test files yet.
  - **BREAKING** A TypeScript or JavaScript file that does not parse now stops verification with exit code `2`, naming the file and line, as a Go file already does. The line lexer never failed.
  - **BREAKING** Scanning TypeScript or JavaScript files needs Node.js 24 or newer on `PATH`. The npm package already requires it, and a project with only Go files does not start Node.
  - Anchors that were unresolved now resolve. In Go, comment lines no longer count against the six-line window, and anchors bind to variables, constants, interfaces, and each name of a grouped specification. A test function whose `testing` import is aliased counts as a test. In TypeScript, escaped titles, titles that name a top-level string constant, and tests with modifiers such as `test.only` now resolve, and anchors bind to namespaces. Annotations inside regular-expression literals and JSX text are no longer read. No Go anchor that resolved before binds to a different declaration.
  - All stored evidence becomes stale once, because the input digest now includes the adapters.

## Capabilities

### New Capabilities

None. `language-adapters` is created by the active `language-adapter-protocol` change; this change adds requirements to it.

### Modified Capabilities

- `language-adapters`: Adds embedding and running the built-in adapters, the `languages` configuration, routing by extension, building anchors from one analysis per adapter, open documents in the language server, adapter identity in evidence and the input digest, and freezing protocol version 1.
- `verify`: "Resolve anchors to declarations" now reads anchors through language adapters, and JavaScript is supported.
- `go-support`: "Resolve Go anchors to declarations" follows the Go adapter's binding: comment lines are skipped, and variables, constants, interfaces, grouped specifications, and aliased `testing` imports are recognized.
- `ts-anchors`: "Resolve variable, type, and default declarations" (added by `adoption-feedback`) qualifies members and nested functions and names anonymous default exports `default`. "Read quoted test titles exactly" (added by `adoption-feedback`) resolves escapes and constant titles.
- `test-runners`: "Name tests by their title path in Vitest, Jest, and Playwright files" (added by `configurable-test-runners`) follows the adapter's tests and exact titles, and leaves steps unresolved.

## Impact

- **Dependency:** implementation waits for the first `languages-v<version>` release of `jensvansteen/stele-languages`, which that repository's own change sets up. Its contents are listed under Decision 1 in `design.md`.
- **Code:** `internal/stele` gains the pin, the embedded files, adapter runtime and extraction, `languages` configuration, routing, analysis-to-anchor mapping, the language server's overlay cache, and evidence version 4. It loses `anchors.go`'s lexer, `title_paths.go`, and `goanchors.go`. Discovery and the anchor grammar stay.
- **Build and CI:** `scripts/build-go.mts` and a new `scripts/languages-release.mts` download, verify, and stage the pinned release. The committed pin is `internal/stele/languages.pin.json`, and the download cache is gitignored. Every CI job that builds needs the release token or `gh` authentication.
- **Package:** each platform executable grows by the gzip-compressed TypeScript bundle and one Go adapter binary.
- **Docs:** the language-adapter reference (frozen, built-in adapters, configuration), the CLI and configuration reference, architecture, the evidence format, CONTRIBUTING (building needs access to the pinned release), and the changelog.
- **Archive order:** `language-adapter-protocol`, `configurable-test-runners`, `adoption-feedback`, and `ordered-implementation-anchors` must be archived before this change. See Decision 7 in `design.md`.

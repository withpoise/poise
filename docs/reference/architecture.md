# Package architecture

Stele is one npm package with a compiled core and a narrow npm installation boundary.

```text
stele-spec npm package
├── dist/stele             npm-exposed Go executable
├── internal/stele/        parser, scanner, runner, report model, CLI
├── cmd/stele/             Go executable entry point
├── fixtures/review-snapshot/v1/  canonical ReviewSnapshotV1 fixtures
├── fixtures/language-adapter/v1/ language-adapter protocol schemas and conformance cases
├── fixtures/test-runner/v1/      Playwright runner contract: schema, invocation, report, outcomes
├── fixtures/ui-adapter/v1/       UI adapter contract: schemas, requests, adapter output, outcomes
├── OpenSpec dependency    pinned adapter runtime
└── embedded templates     stele-plan and stele-verify skills
```

## Deterministic Go core

The Go implementation owns parsing, identity validation, anchor scanning, linkage resolution, exact test selection, evidence generation, and exit codes. Static typing and compile-time checks make changes to the evidence model visible across the codebase, while the compiled binary keeps repeated local checks fast.

`cmd/stele/main.go` is intentionally a small composition root. The implementation remains one cohesive private package under `internal/stele`; Go convention places each `*_test.go` file beside the source it verifies, and those files are excluded from normal builds. Splitting parser, runner, report, and CLI packages now would expose internal plumbing and introduce shared-model dependencies without an independent reuse boundary. A dashboard server or second specification adapter would create a useful boundary and trigger that split.

## npm distribution

npm provides familiar installation and executable linking for TypeScript and Go projects. The package exposes the compiled binary directly, removing a JavaScript process from every command invocation. Node remains necessary for npm, the bundled OpenSpec tool, and TypeScript test execution. Go test execution needs the Go toolchain.

Stele supports TypeScript and Go consumers, which lets it verify its own Go implementation. TypeScript tests run with the built-in Node runner or with a configured Vitest, Jest, or Playwright runner. Each additional consumer language needs an explicit declaration scanner and exact test-runner adapter, and each additional TypeScript test runner needs an adapter that selects exact names and reads per-test results.

The current `prepack` step builds for the machine creating the archive. A public cross-platform release should move each operating-system and architecture build into its own optional npm package or release artifact.

## Review adapters

The transport-neutral review service composes the phase-aware `ReviewSnapshotV1` from saved specifications, planning artifacts, anchors, verification plans, execution evidence, and human review records, then derives deterministic attention and applies a focused selection as a lens. The CLI and local MCP server serialize this same contract instead of reimplementing joins or status rules.

`stele mcp --root <path>` uses the official Go MCP SDK over standard input and output. It fixes one canonical project root for the process and exposes separate list, read, open, full-review, evidence, plan-approval, and human-review tools. Every mutation and full-review open checks the displayed phase-bound digest under a project lock.

Stele owns no review presentation. RC.8 publishes the enriched structured contract and canonical fixtures without a renderer. The follow-up `embed-review-ui` change integrates the `stele-ui` renderer, MCP Apps resource, and loopback full-review endpoint.

Human decisions are stored through a review-record store; the local implementation writes the versioned `artifacts/review.json`. The record is separate from `linkage-plan.json` because accepting an evidence plan and signing off on a plan or an implementation answer different questions.

## OpenSpec adapter

The first adapter reads the standard OpenSpec change layout and invokes the pinned OpenSpec strict validator. OpenSpec remains the authority for proposal, design, task, requirement, scenario, and archive semantics.

This specification adapter is separate from language and test-runner adapters. It explains where behavior is declared; it does not inspect implementation code or execute tests.

## Language adapters

How code is understood moves out of core behind the [language-adapter protocol](/reference/language-adapters): an adapter is an external executable that reports, for requested files, their declarations, tests with title paths, annotations bound to them, and resolved dependencies, as versioned JSON. Core owns the protocol, its strict validation and canonical digest (`internal/stele/language_protocol.go`), and the conformance cases and runner (`internal/stele/language_conformance.go`, `stele language conformance`); adapters live in the `stele-languages` repository and consume the protocol from a pinned Stele release. Core never imports an adapter's source. Until version 1 is frozen and a later change wires adapters into verification, the built-in scanners below remain the only ones Stele uses.

## Current anchor scanners

`internal/stele/anchors.go` implements the linkage pass. It:

- walks configured source and test directories, and Go files in the repository root, for supported TypeScript and Go files;
- finds `@implements` and `@verifies` annotations containing a stable requirement or scenario ID, only inside comments;
- classifies each annotation as a code or test anchor from its file location;
- reads each anchor's first token as its identity, separately for `@implements` (a requirement ID with an optional `.<step>`) and `@verifies` (the full evidence ID), and the rest of the line as an optional description;
- keeps an `@implements` anchor with a malformed step suffix only for the `ANCHOR_FLOW_INVALID` finding, so it never links, navigates, or selects a test;
- recognizes a nearby declaration to capture a code symbol or exact test selector;
- normalizes paths and sorts the result before verification.

TypeScript files go through a small comment-aware lexer and line-based declaration patterns. In the test files of a configured Vitest or Playwright runner, the lexer also counts code brackets to find the enclosing `describe` blocks, so a test's selector is its title path. Go files are parsed with the standard library `go/parser` (`internal/stele/goanchors.go`), and `internal/stele/gorunner.go` builds the `go test -json -count=1` command of a batch, deriving build tags from the file's `//go:build` line. `internal/stele/batch.go` groups the selected tests into one batch per Go package and tag set or per TypeScript test file, and reads each test's result and the batch's completion from the streamed output. `internal/stele/testrunners.go` decodes the `runners` configuration and chooses each TypeScript file's runner, command, and working directory; `internal/stele/runner_reports.go` builds the Vitest, Jest, and Playwright commands and reads their JSON reports, which the runners write to a temporary file, once the batch's process ended.

Steps and descriptions are metadata on the physical anchor. Linkage, test grouping, target selection, evidence outcomes, and approval digests use only the canonical IDs; `internal/stele/index.go` derives each requirement's ordered `implementationFlow` from the metadata, and the language server renders that flow without changing definitions or references.

The scanners prove that an explicit anchor resolves to a nearby declaration. It does not parse a complete abstract syntax tree, discover every exported symbol or route, infer behavior from source code, or prove that an unanchored implementation has a specification. Those broader checks and support for other consumer languages belong to planned language adapters.

## Skills

`stele init` writes versioned lifecycle, planning, and verification skills into the consuming repository and extends the project's OpenSpec setup with a `stele` workflow schema and configuration guidance, using the OpenSpec CLI bundled with the package. Agents can read the same project-local workflow instructions without requiring a provider-specific service. The CLI remains the authority for deterministic results.

## Consumer boundary

Stele resolves all project paths from the consumer root. A packed-package integration test installs the archive into a fresh repository to detect accidental imports from the Stele source checkout.

## Why one package

Keeping the core, OpenSpec adapter, distribution metadata, and skill templates together avoids version skew while the model is still evolving. A second independent spec adapter would provide concrete evidence for extracting an adapter package later.

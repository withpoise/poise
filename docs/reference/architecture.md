# Package architecture

Stele is one npm package with a compiled core and a narrow npm installation boundary, plus one platform package per supported platform that carries the compiled binary.

```text
@jensvansteen/stele-spec npm package
├── bin/stele              npm-exposed Go executable, from the platform package
├── scripts/               binary selection at install, advisory example
├── internal/stele/        parser, adapter host, runner, report model, CLI
├── cmd/stele/             Go executable entry point
├── fixtures/review-snapshot/v1/  canonical ReviewSnapshotV1 fixtures
├── fixtures/language-adapter/v1/ language-adapter protocol schemas and conformance cases
├── fixtures/test-runner/v1/      Playwright runner contract: schema, invocation, report, outcomes
├── fixtures/ui-adapter/v1/       UI adapter contract: schemas, requests, adapter output, outcomes
├── OpenSpec dependency    pinned adapter runtime
└── embedded templates     stele-plan and stele-verify skills

@jensvansteen/stele-<os>-<cpu>   one per platform, restricted by os and cpu
└── bin/stele              the Go executable for that platform
```

## Deterministic Go core

The Go implementation owns parsing, identity validation, anchor scanning, linkage resolution, exact test selection, evidence generation, and exit codes. Static typing and compile-time checks make changes to the evidence model visible across the codebase, while the compiled binary keeps repeated local checks fast.

`cmd/stele/main.go` is intentionally a small composition root. The implementation remains one cohesive private package under `internal/stele`; Go convention places each `*_test.go` file beside the source it verifies, and those files are excluded from normal builds. Splitting parser, runner, report, and CLI packages now would expose internal plumbing and introduce shared-model dependencies without an independent reuse boundary. A dashboard server or second specification adapter would create a useful boundary and trigger that split.

## npm distribution

npm provides familiar installation and executable linking for TypeScript and Go projects. The package exposes the compiled binary directly, removing a JavaScript process from every command invocation. Node remains necessary for npm, the bundled OpenSpec tool, the built-in TypeScript and JavaScript language adapter, and TypeScript test execution. Go test execution needs the Go toolchain; reading Go anchors does not.

Stele supports TypeScript, JavaScript, and Go consumers through its built-in language adapters, which lets it verify its own Go implementation. TypeScript tests run with the built-in Node runner or with a configured Vitest, Jest, or Playwright runner. Each additional consumer language needs a language adapter, configured in `languages`, and an exact test-runner adapter, and each additional TypeScript test runner needs an adapter that selects exact names and reads per-test results.

The current `prepack` step builds for the machine creating the archive. A public cross-platform release should move each operating-system and architecture build into its own optional npm package or release artifact.

## Review adapters

The transport-neutral review service composes the phase-aware `ReviewSnapshotV1` from saved specifications, planning artifacts, anchors, verification plans, execution evidence, and human review records, then derives deterministic attention and applies a focused selection as a lens. The CLI and local MCP server serialize this same contract instead of reimplementing joins or status rules.

The project composer builds `ProjectSnapshotV1` from the same review building blocks: the current specifications' implementation review without excerpts, history, or actions, and for each active change its review, its implementation verification report over stored evidence, and its task checkboxes, from which it derives the lifecycle stage. `stele project` and the read-only MCP tool `stele_get_project` serialize it. The [app map](/reference/app-map) composer builds `ProjectAppMapV1` the same way, from the implementation-stage UI model of the current specifications and of each active change, their stage from the project snapshot, and the stored design catalog; `stele ui map`, `stele_get_app_map`, and the workspace route `api/app-map` serialize it, and it never runs an adapter.

`stele mcp --root <path>` uses the official Go MCP SDK over standard input and output. It fixes one canonical project root for the process and exposes separate list, read, open, project, full-review, evidence, plan-approval, and human-review tools. Every mutation and full-review open checks the displayed phase-bound digest under a project lock.

Stele owns no review presentation. RC.8 publishes the enriched structured contract and canonical fixtures without a renderer. The follow-up `embed-review-ui` change integrates the `stele-ui` renderer, MCP Apps resource, and loopback full-review endpoint.

`stele open` and `stele_open_full_review` share one local review host, compiled into every build; only the renderer files it serves are release-only. The host is an adapter like the CLI and MCP server: it renders nothing itself, pins one scope and selection, and routes each action through the same guarded services with the displayed digest.

Human decisions are stored through a review-record store; the local implementation writes the versioned `artifacts/review.json`. The record is separate from `linkage-plan.json` because accepting an evidence plan and signing off on a plan or an implementation answer different questions.

## OpenSpec adapter

The first adapter reads the standard OpenSpec change layout and invokes the pinned OpenSpec strict validator. OpenSpec remains the authority for proposal, design, task, requirement, scenario, and archive semantics.

This specification adapter is separate from language and test-runner adapters. It explains where behavior is declared; it does not inspect implementation code or execute tests.

## Language adapters

How code is understood lives outside core, behind the frozen [language-adapter protocol](/reference/language-adapters) version 1: an adapter is an external executable that reports, for requested files, their declarations, tests with title paths, annotations bound to them, and resolved dependencies, as versioned JSON. Core owns the protocol, its strict validation and canonical digest (`internal/stele/language_protocol.go`), and the conformance cases and runner (`internal/stele/language_conformance.go`, `stele language conformance`). Adapters live in the `stele-languages` repository; core never imports their source and has no language scanner of its own.

Every build embeds the first-party adapters of one pinned `stele-languages` release (`internal/stele/languages.pin.json`). `scripts/languages-release.mts` downloads the release once into `.cache/stele-languages/`, verifies it against the pin, and stages each file gzip-compressed and named by its SHA-256 under `internal/stele/languages/dist/`; `languages_embedded_<os>_<arch>.go` embeds the shared files and only its own platform's Go adapter. `internal/stele/language_builtin.go` selects each adapter's executable file by the manifest's `platform` and `executable` fields and extracts it into a SHA-256-named user cache directory. `internal/stele/language_config.go` decodes the `languages` configuration, and `internal/stele/language_runtime.go` resolves the enabled adapters, describes configured ones, routes extensions, and starts adapters from the project root.

## Anchors

`internal/stele/anchors.go` discovers the files the enabled adapters handle in the configured source and test directories, target and runner folders, and the project root, and keeps the anchor grammar. `internal/stele/language_anchors.go` sends each adapter one analyze request with all of its files and the tags `captures`, `implements`, `presents`, and `verifies`, validates the answer, and builds the anchors:

- reads each annotation's first token as its identity, separately for `@implements` (a requirement ID with an optional `.<step>`) and `@verifies` (the full evidence ID), and the rest of the text as an optional description, with one grammar for every language;
- keeps an `@implements` anchor with a malformed step suffix only for the `ANCHOR_FLOW_INVALID` finding, so it never links, navigates, or selects a test;
- takes an anchor's kind from the file's role, a code selector from the bound declaration, and a test selector from the title path in the form the file's runner selects tests by;
- normalizes paths and sorts the result before verification.

An analysis is kept for its adapter, request, and file contents within one process, so the behavioral and UI anchors of one command come from one request per adapter; the language server keeps each file's analysis by adapter, path, and content digest and sends unsaved documents as content. Evidence records the adapters of a run, and the input digest includes their identity.

`internal/stele/gorunner.go` builds the `go test -json -count=1` command of a batch, deriving build tags from the file's `//go:build` line. `internal/stele/batch.go` groups the selected tests into one batch per Go package and tag set or per TypeScript test file, and reads each test's result and the batch's completion from the streamed output. `internal/stele/testrunners.go` decodes the `runners` configuration and chooses each TypeScript file's runner, command, and working directory; `internal/stele/runner_reports.go` builds the Vitest, Jest, and Playwright commands and reads their JSON reports, which the runners write to a temporary file, once the batch's process ended.

Steps and descriptions are metadata on the physical anchor. Linkage, test grouping, target selection, evidence outcomes, and approval digests use only the canonical IDs; `internal/stele/index.go` derives each requirement's ordered `implementationFlow` from the metadata, and the language server renders that flow without changing definitions or references.

Anchors prove that an explicit annotation resolves to a nearby declaration. They do not discover every exported symbol or route, infer behavior from source code, or prove that an unanchored implementation has a specification.

## Skills

`stele init` writes versioned lifecycle, planning, and verification skills into the consuming repository and extends the project's OpenSpec setup with a `stele` workflow schema and configuration guidance, using the OpenSpec CLI bundled with the package. Agents can read the same project-local workflow instructions without requiring a provider-specific service. The CLI remains the authority for deterministic results.

## Consumer boundary

Stele resolves all project paths from the consumer root. A packed-package integration test installs the archive into a fresh repository to detect accidental imports from the Stele source checkout.

## Why one package

Keeping the core, OpenSpec adapter, distribution metadata, and skill templates together avoids version skew while the model is still evolving. A second independent spec adapter would provide concrete evidence for extracting an adapter package later.

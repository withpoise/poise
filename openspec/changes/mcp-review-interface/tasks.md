Tasks are grouped by origin. **Foundation** tasks carry forward the review-core and MCP direction that implementation work has already started on; **New** and **Reframed** tasks come from the phase-aware contract and release split. Renderer integration is tracked separately in `embed-review-ui`.

## 0. Planning prerequisites

- [x] 0.1 New: Verification-IDs for every new requirement and scenario are assigned by `stele ids --change mcp-review-interface`, and every evidence entry from the `design.md` table is in `linkage-plan.json`; verify `openspec validate mcp-review-interface --strict` passes and `stele verify --stage proposal --change mcp-review-interface` reports only `PLAN_UNAPPROVED`.
- [x] 0.2 New: resolve the open questions in `design.md` (phase default, fixture publication, and editor-hosted ownership) and update the artifacts where an answer changes behavior.

## 1. Shared review model

- [x] 1.1 Foundation: land or extract the bounded excerpt and review-composition primitives from `editor-review-experience` into transport-neutral `internal/stele` services, add `@implements` anchors for the review-service requirements, and verify the existing LSP/index tests plus composer tests pass.
- [x] 1.2 Reframed: make `ReviewSnapshotV1` phase-aware (`phase`, `scope`, `selection`, optional `revision`, `digest`, attention list and total, server-owned actions) before it ships; verify scenario, change aggregation, unavailable excerpt, deterministic ordering, and repeated-digest unit cases pass for the implementation phase.
- [x] 1.3 Reframed: include the phase and, for plan snapshots, every planning artifact in the snapshot digest while excluding volatile and review-record fields; verify mutations to every included input invalidate the digest and identical inputs do not.
- [x] 1.4 New: add requirement-owned implementation sources and scenario-owned evidence sources with multiple sources per item, deterministic short summaries, exact run state with run revision, and a separate source comparison; verify the source-comparison unit case passes.
- [x] 1.5 New: limit provenance to repository-read data and remove any pull-request or hosted-review fields; verify the repository-provenance unit case passes.
- [x] 1.6 New: compose the plan-phase bundle from proposal, delta specs, design, tasks, and linkage-plan entries labelled as suggestions until approved; verify the plan-bundle unit case, including per-artifact digest changes and absent artifacts.
- [x] 1.7 New: derive attention items in fixed class order with reason codes, readable reasons, targets, and total count, and implement scenario focus as a restriction of the change composition; verify the attention and focus unit cases pass.
- [x] 1.8 New: generate canonical plan-phase and implementation-phase snapshots under `fixtures/review-snapshot/v1/` from committed fixture projects with the real composer, include them in the public `stele-spec` package, and verify regenerating them is byte-stable.
- [x] 1.9 New: carry the link index's ordered implementation flow into implementation-phase requirement snapshots, preserving repeated-step contributors, descriptions, unnumbered contributors, and the compatible flat source list; verify the ordered-flow unit evidence passes.

## 2. Human review and approval services

- [x] 2.1 Reframed: introduce the review-record store interface and its local `artifacts/review.json` implementation with phase-scoped decision history and current/stale projection; verify approve, changes-requested, narrower-scope, stale-input, and plan-phase suggestion-separation unit cases pass.
- [x] 2.2 Reframed: project only current implementation-phase change-level human review into `VerificationStages.Review` without changing deterministic verdicts; verify change approval, plan-phase decisions, narrow decisions, requested changes, and stale approval report cases pass.
- [x] 2.3 Foundation: refactor verification-plan approval into a shared atomic service used by the existing CLI, preserve current terminal behavior, add `mcp-ui` provenance, and verify all existing approval tests plus selected-entry and stale multi-entry cases pass.

## 3. Review CLI

- [x] 3.1 Reframed: add `stele review` option parsing with `--phase plan|implementation` and focused selection validation while keeping `cmd/stele/main.go` a composition root; verify direct CLI unit cases cover change, specs, path, requirement, scenario, phase, ambiguity, and outside-root errors.
- [x] 3.2 Foundation: emit canonical review JSON to stdout or `--output-file` and add `@verifies` anchors for the installed-command scenarios; verify the built executable end-to-end tests assert bytes, diagnostics, and exit codes.

## 4. MCP server and tools

- [x] 4.1 Foundation: add and pin the official MCP Go SDK, implement `stele mcp --root <path>` over stdio with stdout reserved for protocol messages, and verify initialization, tool discovery, framing, cancellation plumbing, and stderr logging through a paired MCP client.
- [x] 4.2 Reframed: implement `stele_list_reviews`, `stele_get_review`, and `stele_open_review` with phase-aware schemas and configured-root containment; verify structured clients receive the same canonical data.
- [x] 4.3 Foundation: implement `stele_run_evidence` through the shared exact runner with progress, single-project exclusion, cancellation, and refreshed snapshots; verify a real child process stops without partial evidence and successful runs merge outcomes.
- [x] 4.4 Reframed: implement `stele_approve_plan` and `stele_record_review` with phase, explicit IDs, reviewer validation, phase-bound digest checks, project locking, and atomic refresh responses; verify selected approval, state separation, requested changes, and two-client stale conflicts.

## 5. Public source boundary

- [x] 5.1 Reframed: delete the prototype MCP Apps renderer, its CSS/TypeScript/HTML source, browser build and development scripts, presentation dependencies, DOM fixtures, and presentation tests from open Stele; keep canonical fixture projects and generated snapshots, and verify the public source and packed package contain no product presentation implementation.
- [x] 5.2 Reframed: keep `stele mcp` fully useful without a renderer package, with structured review data and mutations available to non-Apps clients.

## 6. Documentation and RC.7 packaging

- [x] 6.1 Reframed: document `stele review --phase`, `stele mcp`, the structured tools, plan and implementation review, attention ordering, reviewer identity, persisted review records, plan approval versus human review, the renderer boundary, and unsupported hosted transports; verify `npm run docs:build` succeeds.
- [x] 6.2 Publish `stele-spec@0.1.0-rc.7` with the canonical plan and implementation fixtures and no renderer pin, registry credential, UI resource, or browser host dependency. (Closed 2026-10-03: `stele-spec@0.1.0-rc.7` is on npmjs.com, published 2026-09-22; its tarball ships `fixtures/review-snapshot/v1/` with the plan and implementation fixtures and no renderer files, and depends only on OpenSpec. Any further public publication under this task is obsolete: Stele is now distributed privately through GitHub Packages as `@jensvansteen/stele-spec` (see CONTRIBUTING, Releases), the public candidates rc.1 to rc.7 stay as published, and every private release ships the same fixtures. Nothing was published for this note.)

## 7. Final verification

- [x] 7.1 Run `openspec validate mcp-review-interface --strict`, `stele validate --change mcp-review-interface`, and `npm run verify`; fix every contract and packaging failure. (Done 2026-10-03 on `main` at 54ff933: `openspec validate --strict` and `npm run verify` pass locally, and `stele validate` passes 35/35 tests in the `check-changes` CI job, which embeds the pinned renderer (run 37123352453 on 76db044). Locally, without the renderer, the release-only `TestInstalledEmbeddedReviewWorksWithoutNPMOrNetwork` is skipped by design; nothing needed fixing.)
- [x] 7.2 Review the generated evidence matrix and confirm every contract scenario has current passing evidence at its approved level. Renderer-dependent evidence belongs to `embed-review-ui`. (Done 2026-10-03: the matrix of CI run 37123352453 shows 9/9 requirements and 33/33 scenarios linked, 34/34 entries approved, and 35/35 tests passing at their planned levels (unit 23, integration 9, e2e 3) across `mcp-review`, `review-service`, and `verification-strategy`.)

Tasks are grouped by origin. **Foundation** tasks carry forward the review-core and MCP direction that implementation work has already started on; this branch contains no implementation, so none is checked, and each must be reconciled with the revised contract and verified before it is marked done. **New** and **Reframed** tasks come from the phase-aware, compact-surface, and embedded-renderer decisions.

## 0. Planning prerequisites

- [ ] 0.1 New: Verification-IDs for the 4 new requirements and 13 new scenarios are assigned by `stele ids --change mcp-review-interface`, and their evidence entries from the `design.md` table are in `linkage-plan.json`; remaining: verify `openspec validate mcp-review-interface --strict` passes and `stele verify --stage proposal --change mcp-review-interface` reports only `PLAN_UNAPPROVED`.
- [ ] 0.2 New: resolve the open questions in `design.md` (phase default, full-review provenance, renderer package and credentials, fixture publication, editor-hosted ownership) and update the artifacts where an answer changes behavior.

## 1. Shared review model

- [ ] 1.1 Foundation: land or extract the bounded excerpt and review-composition primitives from `editor-review-experience` into transport-neutral `internal/stele` services, add `@implements` anchors for the review-service requirements, and verify the existing LSP/index tests plus composer tests pass.
- [ ] 1.2 Reframed: make `ReviewSnapshotV1` phase-aware (`phase`, `scope`, `selection`, optional `revision`, `digest`, attention list and total, server-owned actions) before it ships; verify scenario, change aggregation, unavailable excerpt, deterministic ordering, and repeated-digest unit cases pass for the implementation phase.
- [ ] 1.3 Reframed: include the phase and, for plan snapshots, every planning artifact in the snapshot digest while excluding volatile and review-record fields; verify mutations to every included input invalidate the digest and identical inputs do not.
- [ ] 1.4 New: add requirement-owned implementation sources and scenario-owned evidence sources with multiple sources per item, deterministic short summaries, exact run state with run revision, and a separate source comparison; verify the source-comparison unit case passes.
- [ ] 1.5 New: limit provenance to repository-read data and remove any pull-request or hosted-review fields; verify the repository-provenance unit case passes.
- [ ] 1.6 New: compose the plan-phase bundle from proposal, delta specs, design, tasks, and linkage-plan entries labelled as suggestions until approved; verify the plan-bundle unit case, including per-artifact digest changes and absent artifacts.
- [ ] 1.7 New: derive attention items in fixed class order with reason codes, readable reasons, targets, and total count, and implement scenario focus as a restriction of the change composition; verify the attention and focus unit cases pass.
- [ ] 1.8 New: generate canonical plan-phase and implementation-phase snapshot fixtures from committed fixture projects with the real composer, and verify regenerating them is byte-stable.

## 2. Human review and approval services

- [ ] 2.1 Reframed: introduce the review-record store interface and its local `artifacts/review.json` implementation with phase-scoped decision history and current/stale projection; verify approve, changes-requested, narrower-scope, stale-input, and plan-phase suggestion-separation unit cases pass.
- [ ] 2.2 Reframed: project only current implementation-phase change-level human review into `VerificationStages.Review` without changing deterministic verdicts; verify change approval, plan-phase decisions, narrow decisions, requested changes, and stale approval report cases pass.
- [ ] 2.3 Foundation: refactor verification-plan approval into a shared atomic service used by the existing CLI, preserve current terminal behavior, add `mcp-ui` provenance, and verify all existing approval tests plus selected-entry and stale multi-entry cases pass.

## 3. Review CLI

- [ ] 3.1 Reframed: add `stele review` option parsing with `--phase plan|implementation` and focused selection validation while keeping `cmd/stele/main.go` a composition root; verify direct CLI unit cases cover change, specs, path, requirement, scenario, phase, ambiguity, and outside-root errors.
- [ ] 3.2 Foundation: emit canonical review JSON to stdout or `--output-file` and add `@verifies` anchors for the installed-command scenarios; verify the built executable end-to-end tests assert bytes, diagnostics, and exit codes.

## 4. MCP server and tools

- [ ] 4.1 Foundation: add and pin the official MCP Go SDK, implement `stele mcp --root <path>` over stdio with stdout reserved for protocol messages, and verify initialization, tool discovery, framing, cancellation plumbing, and stderr logging through a paired MCP client.
- [ ] 4.2 Reframed: implement `stele_list_reviews`, `stele_get_review`, and `stele_open_review` with phase-aware schemas, configured-root containment, and UI resource metadata only when a verified renderer is embedded; verify Apps and non-Apps clients receive the same canonical data.
- [ ] 4.3 Foundation: implement `stele_run_evidence` through the shared exact runner with progress, single-project exclusion, cancellation, and refreshed snapshots; verify a real child process stops without partial evidence and successful runs merge outcomes.
- [ ] 4.4 Reframed: implement `stele_approve_plan` and `stele_record_review` with phase, explicit IDs, reviewer validation, phase-bound digest checks, project locking, and atomic refresh responses; verify selected approval, state separation, requested changes, and two-client stale conflicts.

## 5. Full-review handoff

- [ ] 5.1 New: implement `stele_open_full_review` and the shared open action with digest validation and a server-constructed opaque target preserving phase, scope, selection, revision, and digest; verify the stale full-review unit case.
- [ ] 5.2 New: implement the lazily started loopback full-review endpoint with per-process token, `Host`/`Origin` checks, root containment, no-network CSP, embedded-renderer serving, and snapshot and action routes through the shared services; verify the context-preserving and unauthorized-request integration cases.

## 6. Embedded renderer

- [ ] 6.1 New: remove the prototype MCP Apps renderer from public ownership, keeping only fixture projects, the fixture generator, the compatibility harness, and embedding code; verify no public build or test depends on prototype presentation.
- [ ] 6.2 New: commit the renderer pin (package, exact version, integrity, file digests, supported snapshot versions) and implement fetch-and-verify for release CI, failing the build on any mismatch; verify the incompatible-bundle unit case.
- [ ] 6.3 New: embed verified renderer files in release executables and serve `ui://stele/review/v1` and the full review from them; build public CI without a renderer and verify the degradation integration case.
- [ ] 6.4 New: add the release-CI compatibility harness that renders every canonical fixture in the embedded compact surface and full review through the installed server; verify the canonical-fixture end-to-end case.

## 7. End-to-end review journey

- [ ] 7.1 Reframed: with the embedded renderer, add an installed-server MCP Apps journey that opens a compact review, runs one scenario, approves selected plan entries, records a human decision, and opens the full review, carrying the rendered-surface evidence anchors; verify it passes in release CI.
- [ ] 7.2 Reframed: extend the packaged-install test to start the MCP server and load the compact resource and full review with npm and network unavailable; verify the offline end-to-end case in release CI.
- [ ] 7.3 Foundation: run the same journey in an available real MCP Apps-capable ChatGPT/Codex host, record it directly to `$(rec-path stele-mcp-review)`, and verify `record-url` returns the tailnet URL for the final report.

## 8. Documentation and packaging

- [ ] 8.1 Reframed: document `stele review --phase`, `stele mcp`, the seven tools, plan and implementation review, attention ordering, the full-review handoff and its local security model, reviewer identity, persisted review records, plan approval versus human review, the renderer boundary, and unsupported hosted transports; verify `npm run docs:build` succeeds.
- [ ] 8.2 Reframed: include the embedded renderer in release npm/native packaging only, exclude fetched and generated browser output from commits, and verify the external packed-package smoke test passes both with and without a renderer.

## 8a. UI verification integration

- [ ] 8a.1 Follow-up from `ui-verification` (Decision 15): embed `UiReviewV1` scope fragments under linked behavior in `ReviewSnapshotV1`, add the `ui-failed`, `ui-stale`, `ui-unavailable`, and `ui-mapping-pending` attention items, expose capability-gated `ui.discover` and `ui.capture` host actions over the core UI adapter service with digest checking, and add a `via: mcp-ui` UI-mapping approval mutation to the shared approval service; plan its scenarios and evidence with `openspec-update-change` before implementing, and verify a project without a UI plan keeps identical snapshots.

## 9. Final verification

- [ ] 9.1 Run `openspec validate mcp-review-interface --strict`, `stele validate --change mcp-review-interface`, and `npm run verify`; fix every failure and verify all three commands pass.
- [ ] 9.2 Review the generated evidence matrix, confirm all 40 scenarios have current passing evidence at their approved levels, with release-CI evidence for renderer-dependent scenarios, and include the real-host recording URL in the implementation handoff.

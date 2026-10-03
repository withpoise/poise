## 0. Prerequisite

- [x] 0.1 After `review-host` lands on `main`, merge `main` into this branch (`chore: merge main into feat/approval-at-scale`); verify `ApprovePlanEntries` accepts `local-review` and `npm test` passes before any change here.

## 1. Decision service and log

- [x] 1.1 Add the `approval-log.json` store beside each plan: read (missing file is empty; malformed or unknown version is an error), append with the atomic writer under the project mutation lock, canonical decision JSON, and the content-digest decision ID; verify with store tests for the empty, malformed, newer-version, and round-trip cases.
- [x] 1.2 Extend `PlanApprovalRequest` with `AllShown`, `Skip`, `Reject`, `Levels`, `RequirementIDs`, `ScenarioIDs`, `EvidenceFilter`, and `Note`, accept `cli`, `agent-confirmed`, `mcp-ui`, and `local-review`, write the log first and then the plans, add `decision` to `EvidenceApproval`, and split `--specs` decisions per plan; verify `scn.planapproval.103dceec6e3c.unit`, `scn.planapproval.16f4bd50c8df.unit`, `scn.planapproval.b2814ab457bd.unit`, and the existing `approve_test.go` suite.
- [x] 1.3 Route MCP `stele_approve_plan` and every `stele approve` mode through the service, with the interactive per-entry review submitting one request at the end; verify `scn.planapproval.8188f186ddb0.unit` and the existing CLI and MCP approval tests.

## 2. Terminal summary and bulk approval

- [x] 2.1 Add `--show`, `--expect-digest`, `--skip`, `--requirement`, and `--level` to `stele approve`, with option validation and help text; verify option-error tests (exit `2`, nothing written) and `scn.planapproval.09d62c13007f.unit`.
- [x] 2.2 Render the summary: counts by state and level, grouping by capability, requirement, and scenario, wording, rationale, placement, digest, and approving command; `--all` in a terminal asks once; verify `scn.planapproval.7bfced354321.unit` and `scn.planapproval.4bd87ef34680.unit`.
- [x] 2.3 Add the built-CLI journey: `--show`, parse the digest, `--all --expect-digest`, proposal check; and the reworded-between refusal; verify `scn.planapproval.f73750782b1f.e2e` in `tests/cli.test.mts`.

## 3. Re-approval with earlier content

- [x] 3.1 Add `approvedAs` to stale `ReviewPlanEntry` values from the log, the `was:` lines and word-level diff in the summary and per-entry prompt, and the "earlier content not recorded" case; regenerate `fixtures/review-snapshot/v1` with `tools/reviewfixtures`; verify `scn.planapproval.24f521474c42.unit` and the review fixture tests.

## 4. Human-only policy

- [x] 4.1 Parse `approval.agents` in `stele.config.json` with errors for unknown keys and non-boolean values; verify configuration tests.
- [x] 4.2 Enforce the policy in `stele approve`, `stele ui approve`, the decision service, and the MCP tool, with refusal text for humans only; verify `scn.planapproval.cbd3fdbf2fd0.unit`, `scn.planapproval.a3c1b7555041.unit`, and `scn.planapproval.fb2ae0af0b16.unit`.
- [x] 4.3 Report `PLAN_APPROVAL_NOT_ALLOWED` for current `agent-confirmed` approvals in change scope, with its fix text and terminal-report entry; verify `scn.planapproval.a9372002be77.unit`.

## 5. Audit

- [x] 5.1 Add `stele approvals [--change ID | --specs] [--json]` with `ApprovalAuditV1`, entry states, `altered` decisions, and the unrecorded group; verify `scn.planapproval.753b8fc80ce8.unit`.

## 6. Skill, documentation, and gates

- [x] 6.1 Update the `stele-plan` template and `.claude/skills/stele-plan` approval step (`--show` with digest, `--confirmed-in-chat --expect-digest`, `--skip`, hand-over under the policy, browser review for large plans); verify `scn.verificationstrategy.17786fd23375.unit` with new assertions and the other `init_test.go` skill tests.
- [x] 6.2 Document the new options, `stele approvals`, `approval-log.json`, the policy and its limits, and what a skip means for the stage in `docs/reference/cli.md`, the approval sections of `docs/guide/getting-started.md`, `docs/guide/verified-change.md`, `docs/guide/mcp-review.md`, `docs/reference/project-snapshot.md`, and `CHANGELOG.md` under Unreleased (referencing #56); verify `npm run docs:build`.
- [x] 6.3 Anchor every requirement and planned evidence entry; verify `npm run verify`, `npm run stele -- check --change approval-at-scale`, and the renderer tests with `STELE_EMBED_REVIEW_UI=1`.

## 7. Selecting by capability and target

- [x] 7.1 Add `--capability` and `--target` to `stele approve` (repeatable, comma-separated), `Capabilities` and `Targets` to `PlanApprovalRequest` and `decisionFilters` (capability at or below on a segment boundary), the exit-`2` refusal for a capability or target the scope lacks, and repeat both in the summary's approving command; print the review digest the scope has after a decision; verify `scn.planapproval.42c1cab7c414.unit` and the existing filter tests.

## 8. Grouped review in the terminal

- [x] 8.1 Add `--group capability|requirement|scenario|level|target` with option validation (refused with `--all`, `--yes`, `--confirmed-in-chat`, `--expect-digest`, `--skip`, and without `--show` outside a terminal) and the group ordering; with `--show`, print the per-group overview with stale changes, digest, and command; verify `scn.planapproval.26fef4d053f9.unit` and option-error tests.
- [x] 8.2 Add the interactive grouped review: per-group question (approve all, reject all, skip, each, stop), entry-by-entry review inside a group with earlier content for stale entries, the tally and final confirmation, and one decision through `ApprovePlanEntries`; name `--group` when the per-entry review starts with more than 20 entries; verify `scn.planapproval.9ef10d220fb3.unit` and `scn.planapproval.d3470a14a5de.unit`.

## 9. Digest-bound conversational confirmation

- [x] 9.1 Require `--expect-digest` with `--confirmed-in-chat` in `stele approve` and `stele ui approve` (exit `2`, nothing written, message naming `--show`); update the existing tests that confirm in chat to pass the digest they composed; verify `scn.verificationstrategy.e7777aae3ad8.unit`, `scn.verificationstrategy.1eaf664142c0.unit`, `scn.verificationstrategy.4e5b236cc0c8.unit`, `scn.uiverification.b47ba4b7412e.unit`, `scn.uiverification.abb9fde76845.unit`, and `scn.uiverification.cccc8149ecec.unit`.

## 10. UI mappings at scale

- [x] 10.1 Add `--show` to `stele ui approve` (pending and stale scopes, plan-phase UI review digest, approving command) and the plan modes `--all` (one question after the summary in a terminal) and `--all --expect-digest` (no prompt); verify `scn.uiverification.1f0f00472cd6.unit` and option-error tests.
- [x] 10.2 Record every UI mapping decision in `approval-log.json` beside the UI plan (kind `ui-mapping`, UI review phase and digest, scopes with outcome, mapping and inventory digests, content-digest ID), written in the same `writeFilesTogether` step as the plan and snapshots; schema version `2` for a log holding a UI decision, version `1` and `2` read; from `stele ui approve` and `api/ui-approve`; verify `scn.uiverification.2ac8baf920b5.unit` and the store tests for both versions.
- [x] 10.3 Add the built-CLI journey: `stele ui approve --show`, parse the digest, `--all --expect-digest`, read the log; and the refusal after an inventory change in a second fixture; verify `scn.uiverification.d39905ece00a.e2e` in `tests/cli.test.mts`.
- [x] 10.4 List UI mapping decisions in `stele approvals` and `ApprovalAuditV1` (`kind`, scopes with `current`, `stale`, `superseded`, `removed`, `not-applied`); verify `scn.planapproval.10aa18c1b7af.unit` and the existing audit tests.

## 11. Browser review routes

- [x] 11.1 Accept `reject`, `skip`, and `note` in `POST api/approve` on the review host and the workspace host, passed to `ApprovePlanEntries` as one decision; verify `scn.planapproval.8c8ce1993276.unit` and `scn.planapproval.dbf8dc418cae.unit`.
- [x] 11.2 Serve `GET api/approvals` on both hosts (own scope; `change` or `specs=1` on the workspace host) with the bytes of `stele approvals --json`, and list it in `api/session`; verify `scn.planapproval.55bbaa2234cf.unit`.

## 12. Skill, documentation, and gates

- [x] 12.1 Update the `stele-plan` template and `.claude/skills/stele-plan` approval step (grouped overview for more than 20 entries, one narrowed `--confirmed-in-chat --expect-digest` command, the separate `stele ui approve --show` step); verify `scn.verificationstrategy.17786fd23375.unit` with new assertions and the other `init_test.go` skill tests.
- [x] 12.2 Document `--capability`, `--target`, `--group`, the required digest for `--confirmed-in-chat`, `stele ui approve --show` and its modes, UI mapping decisions in the log and its version `2`, and the host's `api/approve` fields and `api/approvals` route in `docs/reference/cli.md`, `docs/guide/getting-started.md`, `docs/guide/verified-change.md`, `docs/guide/ui-verification.md`, `docs/guide/mcp-review.md`, and `CHANGELOG.md` under Unreleased (referencing #56, the `--confirmed-in-chat` change marked **BREAKING**); verify `npm run docs:build`.
- [x] 12.3 Anchor every new requirement and evidence entry (at most six stacked anchors per site); verify `npm run verify`, `npm run stele -- check --change approval-at-scale`, and the renderer tests with `STELE_EMBED_REVIEW_UI=1`.

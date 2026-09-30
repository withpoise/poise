## 0. Prerequisite

- [ ] 0.1 After `review-host` lands on `main`, merge `main` into this branch (`chore: merge main into feat/approval-at-scale`); verify `ApprovePlanEntries` accepts `local-review` and `npm test` passes before any change here.

## 1. Decision service and log

- [ ] 1.1 Add the `approval-log.json` store beside each plan: read (missing file is empty; malformed or unknown version is an error), append with the atomic writer under the project mutation lock, canonical decision JSON, and the content-digest decision ID; verify with store tests for the empty, malformed, newer-version, and round-trip cases.
- [ ] 1.2 Extend `PlanApprovalRequest` with `AllShown`, `Skip`, `Reject`, `Levels`, `RequirementIDs`, `ScenarioIDs`, `EvidenceFilter`, and `Note`, accept `cli`, `agent-confirmed`, `mcp-ui`, and `local-review`, write the log first and then the plans, add `decision` to `EvidenceApproval`, and split `--specs` decisions per plan; verify `scn.planapproval.103dceec6e3c.unit`, `scn.planapproval.16f4bd50c8df.unit`, `scn.planapproval.b2814ab457bd.unit`, and the existing `approve_test.go` suite.
- [ ] 1.3 Route MCP `stele_approve_plan` and every `stele approve` mode through the service, with the interactive per-entry review submitting one request at the end; verify `scn.planapproval.8188f186ddb0.unit` and the existing CLI and MCP approval tests.

## 2. Terminal summary and bulk approval

- [ ] 2.1 Add `--show`, `--expect-digest`, `--skip`, `--requirement`, and `--level` to `stele approve`, with option validation and help text; verify option-error tests (exit `2`, nothing written) and `scn.planapproval.09d62c13007f.unit`.
- [ ] 2.2 Render the summary: counts by state and level, grouping by capability, requirement, and scenario, wording, rationale, placement, digest, and approving command; `--all` in a terminal asks once; verify `scn.planapproval.7bfced354321.unit` and `scn.planapproval.4bd87ef34680.unit`.
- [ ] 2.3 Add the built-CLI journey: `--show`, parse the digest, `--all --expect-digest`, proposal check; and the reworded-between refusal; verify `scn.planapproval.f73750782b1f.e2e` in `tests/cli.test.mts`.

## 3. Re-approval with earlier content

- [ ] 3.1 Add `approvedAs` to stale `ReviewPlanEntry` values from the log, the `was:` lines and word-level diff in the summary and per-entry prompt, and the "earlier content not recorded" case; regenerate `fixtures/review-snapshot/v1` with `tools/reviewfixtures`; verify `scn.planapproval.24f521474c42.unit` and the review fixture tests.

## 4. Human-only policy

- [ ] 4.1 Parse `approval.agents` in `stele.config.json` with errors for unknown keys and non-boolean values; verify configuration tests.
- [ ] 4.2 Enforce the policy in `stele approve`, `stele ui approve`, the decision service, and the MCP tool, with refusal text for humans only; verify `scn.planapproval.cbd3fdbf2fd0.unit`, `scn.planapproval.a3c1b7555041.unit`, and `scn.planapproval.fb2ae0af0b16.unit`.
- [ ] 4.3 Report `PLAN_APPROVAL_NOT_ALLOWED` for current `agent-confirmed` approvals in change scope, with its fix text and terminal-report entry; verify `scn.planapproval.a9372002be77.unit`.

## 5. Audit

- [ ] 5.1 Add `stele approvals [--change ID | --specs] [--json]` with `ApprovalAuditV1`, entry states, `altered` decisions, and the unrecorded group; verify `scn.planapproval.753b8fc80ce8.unit`.

## 6. Skill, documentation, and gates

- [ ] 6.1 Update the `stele-plan` template and `.claude/skills/stele-plan` approval step (`--show` with digest, `--confirmed-in-chat --expect-digest`, `--skip`, hand-over under the policy, browser review for large plans); verify `scn.verificationstrategy.17786fd23375.unit` with new assertions and the other `init_test.go` skill tests.
- [ ] 6.2 Document the new options, `stele approvals`, `approval-log.json`, the policy and its limits, and what a skip means for the stage in `docs/reference/cli.md`, the approval sections of `docs/guide/getting-started.md`, `docs/guide/verified-change.md`, `docs/guide/mcp-review.md`, `docs/reference/project-snapshot.md`, and `CHANGELOG.md` under Unreleased (referencing #56); verify `npm run docs:build`.
- [ ] 6.3 Anchor every requirement and planned evidence entry; verify `npm run verify`, `npm run stele -- check --change approval-at-scale`, and the renderer tests with `STELE_EMBED_REVIEW_UI=1`.

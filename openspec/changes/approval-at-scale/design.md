## Context

See proposal.md for motivation. Current state:

- `approve.go` has one write path, `approveEvidence`, used by `stele approve` (interactive per entry, `--all --yes`, `--confirmed-in-chat`) and by `ApprovePlanEntries`, the digest-checked service behind MCP `stele_approve_plan` (`via: mcp-ui`). The in-flight `review-host` change makes it also accept `via: local-review` for `stele open`, and fixes plan validation to accept both (#77).
- The CLI never checks a digest: `--all --yes` approves whatever is pending when it runs. `stele ui approve` already has `--expect-digest` against its UI review digest.
- An approval stores only `approver`, `date`, `digest`, `via`, and `revision`. The digest covers the entry's ID, target, level, rationale, and the whitespace-normalized scenario text, so a stale entry can be detected but not explained: what was approved is not recorded.
- A plan review snapshot (`--phase plan`, change scope only) has no repository input digest; its digest covers the planning artifacts, the plan entries, and their approval states. An implementation review digest also covers the input digest.
- `ProjectSnapshotV1` derives the stage `approved` from per-entry approval states only.

## Goals / Non-Goals

**Goals:**

- One decision service that every surface calls, so a terminal summary, the MCP tool, and the browser review record the same kind of decision.
- A decision is bound to what the reviewer saw and records it, so a changed plan is refused before writing and a change after writing makes approvals stale, as today.
- A deterministic, documented human-only policy, honest about what it cannot prevent.

**Non-Goals:**

- Host or renderer UI; `review-host` adopts the service's new request fields in a later change.
- One decision across several changes; UI mapping approval beyond the policy refusals; authenticating who a reviewer is.
- Changing the `ProjectSnapshotV1` contract or the existing `Record and enforce approvals` requirement, which `review-host` and `mcp-review-interface` modify.

## Decisions

### 1. Grow `ApprovePlanEntries` into the decision service

`PlanApprovalRequest` gains `AllShown bool`, `Skip`, `Reject`, `Levels`, `RequirementIDs`, `ScenarioIDs`, `EvidenceFilter`, and `Note`; `PlanApprovalResult` gains `Skipped` and the written `Decisions`. The accepted `via` values become `cli`, `agent-confirmed`, `mcp-ui`, and `local-review`, subject to the policy. Every mode of `stele approve` composes the review, shows or prompts, and then calls the service with the digest it composed or was given. The interactive per-entry review collects its answers and submits them as one request at the end.

```go
// Host adoption: approve everything the reviewer saw except two entries.
ApprovePlanEntries(PlanApprovalRequest{Root: root, Review: review, AllShown: true,
    Skip: []string{a, b}, Approver: name, Via: "local-review", ExpectedDigest: shown})
```

- Alternative: a separate bulk function. Two write paths would drift, which is how the CLI came to skip the digest check.
- Alternative: keep the CLI on `approveEvidence`. The CLI would stay the one blind surface.

### 2. Bind to the review digest

The expected digest is the plan review digest for a change and the implementation review digest for `--specs`: exactly what `stele review` prints for the scope and what the host and MCP already send. Filters (`--requirement`, `--level`, `--scenario`, `--evidence`, `--skip`) narrow what is decided, never what the digest covers, so one summary and one digest describe the whole scope.

- Alternative: a narrower digest over only the selected entries. A second digest for the same view, which the host does not have; the plan digest already excludes source code, so code edits during review do not invalidate it.

### 3. `approval-log.json` beside each plan

Decisions are appended to `approval-log.json` (`schemaVersion: 1`, `decisions: []`) in the directory of the plan whose entries they decide, written only by Stele with the atomic JSON writer and the project mutation lock. It moves with the change on archive. A `--specs` decision spanning several archived plans is written as one decision per plan, each listing its own entries and sharing the review digest.

- Alternative: a `decisions` array inside `linkage-plan.json`. Agents write that file by hand while planning; a Stele-owned log keeps the plan readable and makes a hand edit of a decision stand out.
- Alternative: `artifacts/review.json`. Generated output that is not committed or archived; approvals must travel with the plan.

### 4. Decision ID is the digest of its content

`id` is `sha256:` over the canonical JSON of the decision without its `id`. It is deterministic, needs no clock or randomness, and lets `stele approvals` mark an edited decision `altered`. Each approval record gets `decision: <id>`; the field is not part of the entry's approval digest, and plan validation ignores it, so older Stele versions and the published package read these plans unchanged.

### 5. Record what the reviewer saw

Each decided entry stores its outcome, approval digest, level, target, rationale, and scenario ID; the decision stores each scenario's normalized wording once. This makes before/after for re-approval a lookup in the log instead of a Git archaeology through a `revision` that is often uncommitted at approval time.

- Alternative: read the earlier plan and specification from Git at the approval's `revision`. Unavailable for uncommitted approvals, and slower and non-local.

### 6. Terminal flow keeps today's defaults

Plain `stele approve` in a terminal still reviews each entry, now preceded by counts and followed by one decision. `--show` is read-only and needs no terminal, so an agent can run it and paste the table. `--all` without `--yes` in a terminal shows the summary and asks once (today it silently fell back to per-entry review). `--all --yes` keeps working and records a decision bound to the review as composed at start. The summary groups by capability, requirement, and scenario, prints scenario wording and full rationales, and ends with the digest and the exact approving command. Stale entries show `was:` lines and a word-level diff (longest common subsequence over whitespace-separated words, deterministic).

- Alternative: make the summary the default interactive flow. It changes behavior the existing `Record and enforce approvals` requirement specifies, which two in-flight changes modify.

### 7. Skips live in the decision, not in the lifecycle

A skip or rejection is recorded in the log and leaves the entry unapproved; the stage stays `planned` with `plan-unapproved`. `docs/reference/project-snapshot.md` says so.

- Alternative: a `partial` plan approval status or `plan-skipped` blocker. A `ProjectSnapshotV1` contract change for information the audit already gives; deferred.

### 8. Policy: `approval.agents`

`"approval": { "agents": false }` is parsed with the configuration (unknown keys and non-boolean values are errors). Enforcement points: `selectApprovalMode` and its UI twin (no `--confirmed-in-chat`; every approving mode needs `inputIsTerminal()`), the service (refuses `agent-confirmed`, and `mcp-ui` so the MCP tool refuses), and plan validation (`PLAN_APPROVAL_NOT_ALLOWED`, error, for a current `agent-confirmed` approval in change scope). `local-review` and interactive `cli` stay allowed. Archived approvals are history and are not reported: this repository's own archive is approved `agent-confirmed`.

- Alternative: an allowlist `approval.via`. `cli` covers both a human at a terminal and `--all --yes` from a script, so an allowlist cannot express "terminal only".
- Alternative: hide `stele_approve_plan` from the model with MCP Apps app-only visibility. Enforced by the host, not by Stele; refusing is deterministic.

The policy removes every path Stele offers an agent and flags honest agent records. It does not authenticate: a pseudo-terminal, a hand-edited plan, or driving a browser session can still bypass it. The docs pair it with required review of plan files.

### 9. Earlier content in the plan review snapshot

A stale `ReviewPlanEntry` gains optional `approvedAs` (`decision`, `level`, `target`, `rationale`, `scenarioText`) from the log. It is part of the snapshot digest like the rest of the plan. The renderer can show before/after without new routes. `approvalRecord.decision` appears through the existing `EvidenceApproval` type.

### 10. `stele approvals`

A read-only listing (`ApprovalAuditV1` with `--json`) over the scope's logs and plans, newest first by date and then log order. Entry states: `current`, `stale`, `superseded`, `removed`, `not-applied`; decisions whose ID no longer matches are `altered`; approvals naming no decision are grouped as unrecorded. It is a listing, not a verification stage, so reports and exit codes of `verify` do not change.

## Risks / Trade-offs

- [A plan artifact such as `tasks.md` changes between summary and approval, and the approval is refused] → the refusal names the current digest and the command to show the summary again; in a terminal `--all` shows the new summary.
- [Plan and log writes are separate files] → the log is written first; an approval never names a missing decision, and a decision whose approvals were not written is listed `not-applied`.
- [Additive snapshot fields break the pinned renderer or the review fixtures] → regenerate `fixtures/review-snapshot/v1` with `tools/reviewfixtures` and run the renderer tests with `STELE_EMBED_REVIEW_UI=1`.
- [The policy is mistaken for authentication] → the docs state its limits and recommend required review of plan files.
- [The log grows with every re-approval] → one short record per decided entry and one wording per scenario; history is the point of the file.
- [Merge conflicts with `review-host` in `approve.go` and `plan.go`] → implement after it lands and merge `main` first.

## Migration Plan

No data migration. Plans without a log keep verifying; their approvals appear as unrecorded in `stele approvals` and as "earlier content not recorded" when stale. Projects opt into the policy by editing `stele.config.json`. Rollback is reverting the change; a log left behind is an ignored file.

## Open Questions

- Whether a later release deprecates `--all --yes`, which approves without a summary.
- Whether the policy should also withhold plan approval from a review host started without a terminal, such as through `stele_open_full_review`.
- Whether `ProjectSnapshotV1` should later count skipped entries per change.
- Whether this repository sets `"approval": { "agents": false }` itself; that is the maintainer's decision, not this change's.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
| --- | --- | --- | --- | --- |
| Approve every shown entry as one decision | unit | `scn.planapproval.103dceec6e3c.unit` | `internal/stele/approve_decision_test.go` | The service on a temporary fixture project proves the approval records, the single log decision, its content digest ID, and the following proposal check in process. |
| Refuse a decision on a plan that changed since it was shown | unit | `scn.planapproval.16f4bd50c8df.unit` | `internal/stele/approve_decision_test.go` | Editing and adding an entry between composing and deciding, in process, proves the refusal, the current digest, and that no file changed. |
| Record decisions from every approval surface | unit | `scn.planapproval.8188f186ddb0.unit` | `internal/stele/approve_decision_test.go`, `internal/stele/mcp_tools_test.go` | The CLI command and an in-memory MCP session both reach the service in process; the log shows one decision per surface with its `via`. |
| Summarize pending entries without deciding | unit | `scn.planapproval.7bfced354321.unit` | `internal/stele/approve_summary_test.go` | Running the command in process with a non-terminal stub shows the grouping, counts, digest, and command, and file digests prove nothing was written. |
| Approve every shown entry after one question | unit | `scn.planapproval.4bd87ef34680.unit` | `internal/stele/approve_summary_test.go` | The terminal stub and injected yes and no answers prove the single prompt and both outcomes. |
| Approve exactly what the summary showed | e2e | `scn.planapproval.f73750782b1f.e2e` | `tests/cli.test.mts` | Only the built CLI across two separate invocations proves the printed digest round-trips from standard output into `--expect-digest`, and that a rewording in between exits `2`. |
| Skip entries in a bulk decision | unit | `scn.planapproval.09d62c13007f.unit` | `internal/stele/approve_decision_test.go` | Approving with a skip, then verifying and composing the project snapshot in process, proves the recorded skip, the single diagnostic, and the unchanged stage. |
| Narrow a bulk decision by requirement and level | unit | `scn.planapproval.b2814ab457bd.unit` | `internal/stele/approve_decision_test.go` | Selection by requirement and level is filtering logic over a fixture plan. |
| Refuse approvals recorded by an agent | unit | `scn.planapproval.cbd3fdbf2fd0.unit` | `internal/stele/approve_policy_test.go` | Both commands in process under a policy fixture prove the exit code, the unchanged files, and the message text. |
| Require a terminal for bulk approval | unit | `scn.planapproval.a3c1b7555041.unit` | `internal/stele/approve_policy_test.go` | The terminal stub toggles the only condition the rule depends on. |
| Refuse MCP plan approval | unit | `scn.planapproval.fb2ae0af0b16.unit` | `internal/stele/mcp_tools_test.go` | An in-memory MCP session calling the tool under the policy proves the error result and that no entry changed. |
| Report agent-confirmed approvals in a human-only project | unit | `scn.planapproval.a9372002be77.unit` | `internal/stele/plan_test.go` | Change-scope and specs-scope verification of fixture plans is in-process plan validation. |
| Show a reworded entry before and after | unit | `scn.planapproval.24f521474c42.unit` | `internal/stele/approve_summary_test.go` | The summary text and the composed plan snapshot for a fixture with and without a recorded decision prove both presentations and the word diff. |
| List who approved what, when, and how | unit | `scn.planapproval.753b8fc80ce8.unit` | `internal/stele/approvals_test.go` | The command in process over fixture logs and plans proves ordering, states, the unrecorded group, and byte-identical JSON across runs. |
| Install planning guidance | unit | `scn.verificationstrategy.f60e81cbfa96.unit` | `internal/stele/init_test.go`, existing | The installed skill content is checked in process. |
| Install guidance for targets | unit | `scn.verificationstrategy.1ca6af4620e9.unit` | `internal/stele/init_test.go`, existing | The installed skill content is checked in process. |
| Describe the conversational approval step | unit | `scn.verificationstrategy.17786fd23375.unit` | `internal/stele/init_test.go`, existing test with new assertions | The installed skill must name `--show`, the digest, and the hand-over to the human; string checks on the installed file prove it. |
| Keep project placement skills | unit | `scn.verificationstrategy.9dad8263a6c0.unit` | `internal/stele/init_test.go`, existing | Re-running init over temporary files is in process. |

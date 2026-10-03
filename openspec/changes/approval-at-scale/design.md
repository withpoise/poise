## Context

See proposal.md for motivation. Decisions 1 to 10 are implemented and released in 0.1.0-rc.15; decisions 11 to 17 are the amendment of 3 October 2026, after one change of a real project waited on 106 plan entries and 3 UI mappings. State before the first part:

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
- Deciding a plan of a hundred entries in about as many questions as it has requirements, without losing what one decision covers or what changed since an earlier approval.
- UI mapping approval with the same summary, digest, and log as plan approval.
- The host routes a renderer needs to decide a group of entries in the browser.

**Non-Goals:**

- Renderer UI: `@stele/review-ui` adopts the new `api/approve` fields and `api/approvals` in its own change.
- One decision across several changes; authenticating who a reviewer is.
- Changing the `ProjectSnapshotV1` contract.
- New fields in `ui-verification-plan.json`, which older Stele decodes strictly.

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

### 11. Filters by capability and target

`--capability` and `--target` join `--requirement`, `--scenario`, `--evidence`, and `--level`. Values of one option are alternatives and options combine with AND, as today. A capability selects its nested capabilities on a segment boundary, the same rule as the host's `path` selection. A capability or target the scope does not have is an error rather than an empty selection, because a typo in an approval command should not look like "nothing to approve". After a decision the command prints the scope's new digest, since approval states are part of the plan review digest: a second command with the first digest is refused, which is the intended safety and the reason the skill asks for one narrowed command.

- Alternative: per-group digests, so several group commands can follow one summary. A second digest family for the same view that the host does not have; one narrowed command is simpler.

### 12. Grouped review is a front end of the same decision

`--group KEY` changes only how the terminal asks: per group instead of per entry, with "review each" as an escape into the existing per-entry prompt. The answers become one `PlanApprovalRequest` with explicit `EvidenceIDs`, `Reject`, and `Skip`, bound to the digest composed at the start, so the decision lists exactly what the reviewer decided, and a plan edited during the review is refused as for every other surface. A tally and one final yes come before anything is written, because a group answer decides many entries at once. `--show --group` is the read-only overview an agent pastes into the conversation; it prints counts per group and every stale entry in full, since stale entries are the ones a bulk yes must not hide. The default interactive mode stays per entry, as `Record and enforce approvals` specifies; it names `--group` once when there are more than 20 entries.

- Alternative: make grouping the default for large plans. It changes a specified default; the hint gets the same effect.

### 13. `--confirmed-in-chat` needs the shown digest

`stele archive` already requires `--expect-digest` with `--confirmed-in-chat`. For approvals the digest was optional, so an agent could show a summary, edit the plan, and approve the edited entries under the human's earlier yes. Requiring it closes that path for plans and UI mappings: an entry added or reworded after the summary is refused, never silently included. This is a breaking change for agents and scripts that confirm in chat without a digest; the `stele-plan` skill already passes it. `--all --yes` keeps binding to the review as composed, because it is the explicit human "approve everything" and many fixtures and scripts rely on it. This modifies `Record and enforce approvals` and `Approve UI mappings explicitly`, which `review-host`, `mcp-review-interface`, and `change-archive` also modify; this change's text includes theirs (and `remote-review`), so it archives after them.

- Alternative: refuse only stale entries without a digest. Still lets an added entry through.

### 14. UI mapping decisions in the same log

`stele ui approve` gains `--show`, `--all` after the summary, and `--all --expect-digest`, bound to the plan-phase `UiReviewV1` digest the host already uses. Every UI decision is appended to `approval-log.json` beside the UI plan, with `kind: "ui-mapping"`, the UI review phase and digest, and per scope its outcome, mapping digest, and inventory digest, and the log is written in the same `writeFilesTogether` step as the plan and inventory snapshots. UI approval records do not name their decision: older Stele decodes `ui-verification-plan.json` strictly and would reject a new field, so `stele approvals` matches a scope's approval to a decision by its digests, reviewer, and date.

A plan-only log stays schema version `1`, which 0.1.0-rc.15 to rc.23 read and append to. A log with a UI decision is version `2`: an older Stele would rewrite the log through its own types and drop the UI fields, so it must refuse instead, which it does for any other version.

- Alternative: a separate `ui-approval-log.json`. Two histories for one change; the maintainer asked for one log.
- Alternative: always write version `2`. Breaks older Stele on plan-only projects for no gain.

### 15. Browser routes stay explicit

`POST api/approve` gains `reject`, `skip`, and `note`, and keeps explicit `evidenceIds`: the browser groups entries from the snapshot it shows and sends the IDs of the group, so the decision lists exactly what was on screen and no server-side filter can widen it. `AllShown` and the filters stay command-line options. `GET api/approvals` serves the audit (`ApprovalAuditV1`, same bytes as `stele approvals --json`) so the renderer can show who approved what and why an entry is stale. A full group is far below the 64 KiB body limit (106 IDs are about 5 KiB).

### 16. MCP stays as it is

`stele_approve_plan` keeps its explicit-ID schema; the human-only policy refuses it anyway, and grouped approval belongs to a surface a human uses.

### 17. Fixtures

Invented fixture data only: capabilities such as `catalog`, `catalog/search`, and `checkout`, targets `ios` and `web`, reviewers such as `Tester`.

## Risks / Trade-offs

- [A plan artifact such as `tasks.md` changes between summary and approval, and the approval is refused] → the refusal names the current digest and the command to show the summary again; in a terminal `--all` shows the new summary.
- [Plan and log writes are separate files] → the log is written first; an approval never names a missing decision, and a decision whose approvals were not written is listed `not-applied`.
- [Additive snapshot fields break the pinned renderer or the review fixtures] → regenerate `fixtures/review-snapshot/v1` with `tools/reviewfixtures` and run the renderer tests with `STELE_EMBED_REVIEW_UI=1`.
- [The policy is mistaken for authentication] → the docs state its limits and recommend required review of plan files.
- [The log grows with every re-approval] → one short record per decided entry and one wording per scenario; history is the point of the file.
- [Merge conflicts with `review-host` in `approve.go` and `plan.go`] → implement after it lands and merge `main` first.
- [Agents that confirm in chat without a digest start failing] → the message names `stele approve --show` / `stele ui approve --show`; the skill and CHANGELOG say so, marked breaking.
- [A grouped "approve all" hides a reworded entry] → stale entries are always printed in full with what changed, in the group and in the overview.
- [An older Stele meets a version 2 log] → it refuses to decide in that change instead of rewriting the log; the CHANGELOG names the version that writes it.
- [Another branch archives this change first] → this change modifies requirements other active changes also modify and must archive after them; archiving it while this amendment is open would lose the amendment.

## Migration Plan

No data migration. Plans without a log keep verifying; their approvals appear as unrecorded in `stele approvals` and as "earlier content not recorded" when stale. Projects opt into the policy by editing `stele.config.json`. Rollback is reverting the change; a log left behind is an ignored file.

## Open Questions

- Whether a later release deprecates `--all --yes`, which approves without a summary.
- Whether the policy should also withhold plan approval from a review host started without a terminal, such as through `stele_open_full_review`.
- Whether `ProjectSnapshotV1` should later count skipped entries per change.
- Whether this repository sets `"approval": { "agents": false }` itself; that is the maintainer's decision, not this change's.
- Whether `--all --yes` should also require `--expect-digest` in a later release.

## Verification plan

The evidence entries, their levels, rationales, placements, and approvals are in `linkage-plan.json`.

## Why

Approving a verification plan does not scale. On 30 September 2026 the maintainer approved plans of 12 to 48 evidence entries, and re-approved reworded ones, entirely in a terminal: one prompt per entry, no overview, and no way to see what a reworded entry used to say. `--all --yes` is the only bulk path, and it approves whatever is pending when it runs, including entries nobody looked at. Backfilling an existing application is worse: one pilot project ended with 1,249 unapproved entries over 33 changes (jensvansteen/stele#56). And "only humans approve" is a convention each agent prompt has to repeat; a project cannot make Stele enforce it.

In October 2026 one change of a real project waited on 106 plan entries and 3 UI mappings. The first part of this change made one decision possible, but deciding it well still meant either one prompt per entry or one yes for everything: there was no way to decide a requirement or a capability at a time in the terminal, to select by capability or target, to approve UI mappings from a summary bound to a digest, or to decide a group in the browser except some entries. A confirmation given in chat could still approve entries edited after the summary was shown.

## What Changes

- **One decision per viewing.** Every plan approval, from `stele approve`, the MCP `stele_approve_plan` tool, or the local review host, goes through one shared decision service bound to the review digest the reviewer was shown. It refuses, writing nothing, when the plan changed since it was shown, including an entry added since. It records one decision in a new, Stele-written `approval-log.json` beside the plan: reviewer, date, `via`, revision, the review digest, and every decided entry with its outcome (`approved`, `rejected`, or `skipped`), its approval digest, and the level, target, rationale, and scenario wording the reviewer saw. Each approval record names its decision. Per-entry approval digests keep working as today, so anything that changes after the decision makes its approvals stale.
- **Bulk review in the terminal.** `stele approve --show` prints a summary of the pending and stale entries, grouped by capability, requirement, and scenario, with counts by state and level, the review digest, and the command to approve; it writes nothing and needs no terminal. `stele approve --all` in an interactive terminal shows the same summary and asks once. `--all --expect-digest DIGEST` approves exactly what a summary showed. `--expect-digest` is also accepted with `--confirmed-in-chat` and `--all --yes`.
- **Partial approval.** `--skip ID` (repeatable) leaves entries out of a bulk decision, recorded as skipped. `--requirement ID` and `--level LEVEL` narrow a decision, as `--scenario` and `--evidence` already do. A skipped or rejected entry stays unapproved: the lifecycle stage of the change does not advance until every entry is approved.
- **Human-only policy.** `"approval": { "agents": false }` in `stele.config.json` makes Stele refuse `--confirmed-in-chat` (for plans and UI mappings), refuse bulk approval without an interactive terminal, refuse the MCP `stele_approve_plan` tool, and report `PLAN_APPROVAL_NOT_ALLOWED` for an approval recorded with `via: agent-confirmed` in a change. The refusals address the human and never suggest a command for an agent. Without the setting, behavior is unchanged.
- **Re-approval shows what changed.** For a stale entry whose approval names a recorded decision, the summary, the per-entry prompt, and the plan review snapshot show what was approved next to the current level, target, rationale, and scenario wording.
- **Audit.** New `stele approvals [--change ID | --specs] [--json]` lists every recorded decision newest first, with who decided, when, through which surface, which entries, and whether each approval is still current, and lists approvals recorded before decisions existed.
- The `stele-plan` skill's approval step shows the summary and its digest, passes the digest with `--confirmed-in-chat`, and hands the approval to the human when the project refuses agent approvals.

Amendment of 3 October 2026 (the items above are implemented and released):

- **Select by capability and target.** `--capability NAME` (with nested capabilities) and `--target NAME` join the selection options; a capability or target the scope lacks is an error. After a decision the command prints the scope's new digest.
- **Grouped review.** `stele approve --group capability|requirement|scenario|level|target` in a terminal asks once per group (approve all, reject all, skip, review each, stop), shows stale entries with what changed, and records one decision after a final yes. `--show --group` prints a per-group overview with every stale entry for the conversation.
- **BREAKING: `--confirmed-in-chat` needs `--expect-digest`**, for `stele approve` and `stele ui approve`, as `stele archive` already does, so an entry edited or added after the summary is never approved under an earlier yes.
- **UI mappings at scale.** `stele ui approve --show` prints the pending and stale scopes with the UI review digest; `--all` asks once after it and `--all --expect-digest` approves exactly what it showed. Every UI mapping decision, from the command line or the host, is recorded in `approval-log.json` (`kind: "ui-mapping"`, schema version `2` once a log holds one), and `stele approvals` lists them.
- **Browser routes.** `POST api/approve` accepts `reject`, `skip`, and `note`, so the browser decides a group except some entries as one decision; `GET api/approvals` serves the audit on the review and workspace hosts.

## Capabilities

### New Capabilities

- `plan-approval`: Deciding verification-plan approvals at scale: the digest-bound decision and its log, the terminal summary and bulk approval, partial approval, the human-only policy, re-approval with the earlier content, and the approval audit.

### Modified Capabilities

- `verification-strategy`: `Guide planning and approval with the stele-plan skill` changes the conversational approval step to show the summary (grouped for a large plan), bind the confirmation to its digest, ask for UI mappings separately, and defer to the human under a human-only policy. `Record and enforce approvals` requires the shown digest with `--confirmed-in-chat` and names `remote-review`.
- `ui-verification`: `Approve UI mappings explicitly` adds the summary, `--all` after it, `--all --expect-digest`, the required digest for `--confirmed-in-chat`, and recording every UI decision in the approval log.

## Impact

- `stele approve` gains `--show`, `--expect-digest`, `--skip`, `--requirement`, and `--level`, and `--all` in a terminal asks once after a summary. New command `stele approvals`. New optional file `approval-log.json` beside each plan, written only by Stele. Plan approval records gain an optional `decision` field, and plan review entries an optional record of what was approved; both are additive.
- `internal/stele`: the approval service (`approve.go`), plan validation, the MCP approval tool, the plan review composer, configuration, and the `stele-plan` template. Standard library only.
- Docs: `docs/reference/cli.md`, the approval sections of the guides, `docs/reference/project-snapshot.md` (what a skip means for the stage), and `CHANGELOG.md`.
- Depends on `review-host` (in flight): its host approves through `ApprovePlanEntries` with `via: local-review`, which this change turns into the decision service, so the host records decisions without changes and can later offer "approve all shown except these". Implementation merges `main` after `review-host` lands; archive after `review-host`, `mcp-review-interface`, and `adoption-feedback`, which touch `verification-strategy` approval requirements.
- Amendment: `stele approve` gains `--capability`, `--target`, and `--group`; `stele ui approve` gains `--show` and the summary modes; `approval-log.json` gains UI mapping decisions and schema version `2`; `ApprovalAuditV1` gains `kind` and UI scopes; the hosts gain `api/approve` fields and `api/approvals`. Docs: also `docs/guide/ui-verification.md`. Archive after `change-archive` and `browser-workspace-host` too.
- No change to the `ProjectSnapshotV1` contract, the MCP tool's schema, the renderer, or hosted review. Approving several changes in one decision is out of scope.

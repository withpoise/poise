## Context

See proposal.md for motivation. What exists:

- Every human decision already goes through one shared, locked service: `ApprovePlanEntries` (`approve.go`, used by `stele approve`, `stele_approve_plan`, and `api/approve` on both hosts), `RecordReviewDecision` (`review_record.go`, used by `stele_record_review` and `api/record`), `approveUIMappings` (`ui_approve.go`, used by `stele ui approve` and `api/ui-approve`), and `ArchiveChange` (`archive.go`, used by `stele archive` and `api/archive`). Each holds `lockProjectMutations(root)` (a `flock` outside the project, per machine) and checks the displayed digest before writing.
- Provenance is already recorded per decision: `cli`, `agent-confirmed`, `mcp-ui`, `local-review`, `remote-review` (with the Tailscale login the host mapped through `review.remote.people`). `"approval": {"agents": false}` refuses `agent-confirmed`/`mcp-ui` and non-interactive command lines.
- Plan decisions are committed in `approval-log.json` with a content-derived ID; implementation review decisions live in `artifacts/review.json`, which many projects (Stele included) do not commit.
- `advisory-assessment` established the pattern this change reuses: model- or agent-facing files committed below a change directory, excluded from `reviewedDigest`, `changedFiles`, and `WORKTREE_DIRTY` by one predicate (`isAdvisoryPath`), workspace routes registered through `workspaceHostRoutes`, an MCP tool guarded by a digest, and all requirements in a new capability.
- The `stele-ui` changes `review-backing` and `github-backed-review` keep Stele the authority for decisions and ask Stele for decision identity, scope, disposition, and digest (their task 1.2). An event carries exactly that.

## Goals / Non-Goals

**Goals:** one event model that every decision surface feeds and every consumer (agents, the browser, MCP, CI in `github-integration`) reads; requests that a human creates and exactly one agent works on; a start-implementation intent that removes the "now go tell the agent" step; zero influence on verdicts; the human-only approval invariant kept and strengthened.

**Non-Goals:** see proposal.md. In particular no agent runner, no push notifications, no host jobs, no project-level requests for changes that do not exist yet.

## Decisions

### 1. One writer: events come from the decision services, not from the surfaces

`appendEvent(root, change, kind, actor, digest, data)` is called inside `ApprovePlanEntries`, `RecordReviewDecision`, `approveUIMappings`, `ArchiveChange`, and the request service, after their own records are written and before the lock is released. The CLI, hosts, and MCP add nothing, so a new surface can never forget or duplicate an event. The event's `actor` is copied from the decision (`Reviewer`/`Approver`, `Via`, `Login`); MCP request operations use the new provenance `mcp`.

- Alternative: derive the feed on read from `approval-log.json`, `artifacts/review.json`, `archived-by.json`, and the UI plan. No new files, but it cannot carry the start intent or request transitions, review decisions are often uncommitted, and archive and UI approvals have no ordered history to replay. Rejected.
- Risk: a crash between the decision write and the event write loses the event. The decision remains authoritative, and consumers act on state (decision 7), so a missing notification delays an agent but misleads nobody.

### 2. Storage: committed, one file per event, below the change

Events are files `openspec/changes/<change>/events/<id>.json`; requests are `openspec/changes/<change>/requests/<id>.json`. Both are written to the working tree and committed with the project's normal workflow, like `approval-log.json`.

Why committed (Jens leaned this way for requests; the same reasons hold for events): teammates and other machines see them after a pull, CI can mirror them to GitHub without any service, a request made on a laptop through the remote review can be picked up by an agent on the Mac mini, and they are archived with the change as its coordination history. Why one file per event rather than one JSON Lines log: two branches or machines that both add events never conflict in Git (different file names), and an event is never rewritten. Why below the change: they archive with it, and every event has a change (requests for changes that do not exist yet are out of scope).

- Alternative: a local append-only log outside the repository (beside the project locks, or under `.git/`). Lowest noise and no commits, but invisible to teammates, other machines, and CI, which is exactly where requests and the GitHub mirror need it. Rejected; the open question below keeps a local-only mode as a later option.
- Alternative: `events.jsonl` per change with a `merge=union` attribute. Needs `.gitattributes` in every consumer and still reorders and duplicates lines on merge. Rejected.
- Alternative: one project-level `openspec/events/` directory. Simpler to scan, but never archived with the change and grows forever. Rejected.

### 3. Identity and order

An event ID is `YYYYMMDDTHHMMSS.mmmZ-<12 hex>`, the time plus the start of the SHA-256 of the canonical event without its ID, so IDs sort by time and tampering is detectable (`id` must match the content, like `decisionID`). The writer reads the newest stored `at` in the project and uses `max(now, newest + 1 ms)`, so one machine's events are strictly ordered as they happened and a test clock can be injected (`eventClock`). Feed order is ID order across all changes, active and archived.

Across machines, events that were written concurrently on two branches interleave by time after a merge. A `--since` consumer can therefore miss an event that a pull brings in with an earlier time than its cursor. This is acceptable because events are notifications and requests are state (decision 7): a consumer that re-reads `stele requests --state open` after every pull loses nothing. Documented in the guide.

- Alternative: per-change sequence numbers. Two machines both write `0005.json`; Git then reports an add/add conflict that a human must resolve. Rejected.

### 4. Isolation from digests and verdicts

`isAdvisoryPath` becomes `isCoordinationPath`, true for `advisory/`, `events/`, and `requests/` directly below an active or archived change directory, and the three existing call sites (`reviewedDigest`, `reviewChangeSet`, `archiveEligibility`'s `WORKTREE_DIRTY`) use it. No other code path reads these directories except the event and request services. Without the exclusion, approving a plan would write an event that makes the review digest change, so every decision would make itself stale.

The folder names `events/` and `requests/` become reserved below a change, as `advisory/` already is; documented.

### 5. Requests: immutable file, state from events

A request file holds only what the human asked (kind, phase, target, note, digest, requester, time). Its state is folded from its `request.*` events: no file is ever updated, so claims and answers on two machines never conflict as files. `stale` is derived on read.

Staleness is based on the **target**, not the digest. The digest records what the human saw and listings show whether it is still current, but a busy change moves its digest with every commit; making every request stale on any digest change would make requests useless while an agent works. A target that no longer resolves (the attention item is gone, the requirement was removed, a newer review supersedes the one to address, the plan is already approved, the change was archived) is a real reason not to start.

- Alternative: a mutable request file with a `state` field. One file per request is simpler to read, but two machines claiming produce a content conflict and the history of who claimed what is lost. Rejected.
- Alternative: no request file; the `request.created` event carries the request. Fewer files, but Jens asked for a validated request file, and keeping the human's ask separate from its transitions keeps the event small and the request readable on its own. Kept as files.

Target identities: an attention item is `{ code, subject }` where `subject` is the snapshot's `ReviewTarget` (kind, ID or path); a review to address is the `review.recorded` event ID, since review decisions have no ID of their own.

### 6. Claiming without double pickup

Claim and answer hold `lockProjectMutations`, fold the request's events, and write `request.claimed` only from `open`. On one machine the lock makes this exact, which covers the main case: several agent sessions and loops on the same checkout. Across machines, the lock cannot help; two claims made on two machines before either is pushed both exist after merging. The fold then takes the earlier claim (feed order) as the claimant, and the later agent sees the request as claimed by someone else on its next read and must stop; `stele requests` reports such a lost claim as a problem. The skill tells agents to pull before claiming.

- Alternative: a lock service or GitHub as the arbiter. Contradicts offline-first and dependency-light. Rejected.

### 7. Agents act on state, are woken by events

Events say something happened; authority stays in the decision records. Therefore:

- `approvalCurrent` is derived when a `plan.approved` event is listed (every entry it approved still names its decision and is not stale), and the skill starts only while it is true. A hand-written or replayed event can never start work on an unapproved plan.
- `github-integration` derives labels from the approval state and events together, never from events alone.
- Requests are listed with derived state, so a missed event changes nothing.

### 8. The start intent and its implement request

The intent is a field of the approval request (`StartImplementation *bool`), resolved against `agents.onPlanApproved` (`"ask"` default, or `"start"`) and recorded only in the event as `{ value, source }`. It is not part of `PlanDecision`, so decision IDs, `approval-log.json`, and the plan are unchanged: approving and asking an agent to start are different statements.

When the value is true, the same locked mutation also creates an `implement` request for the whole change. An event alone would let two listening agents (a local Claude Code session and a runner loop) both start; going through a claim gives exactly one. The agent verifies `approvalCurrent`, implements, answers the request, and stops at the implementation review, which only a human records.

The configuration key is a new top-level `agents` object, next to the existing `approval.agents` boolean, which stays the policy for who may approve. The guide names both.

- Alternative: store the intent in the decision. It would change decision IDs for an operational choice and mix "what is approved" with "what happens next". Rejected.
- Alternative: event only, no request. Simpler, but no double-pickup protection. Rejected.

### 9. Requests never approve

Requests have no code path to the approval, review, UI approval, or archive services. In addition, while any request of a change is claimed, those services apply the existing human-only rule to that change, as if `"approval": {"agents": false}` were set for it: `agent-confirmed`, `mcp-ui`, and non-interactive command-line decisions are refused; the interactive terminal and the browser review still work. An agent working unattended on a request therefore cannot run `stele approve --confirmed-in-chat` without a person, which skill text alone could not prevent. A `plan` request is answered `done` only when the proposal-stage check reports nothing but `PLAN_UNAPPROVED`, so "plan this change" ends at awaiting approval.

- Alternative: rely on the skill only. Not enforceable. Rejected.
- Trade-off: a person chatting with an agent while it holds a claimed request cannot approve through that chat; they approve in the terminal or browser, or the agent answers the request first.

### 10. Consumers

- `stele events` reads every `events/` directory of active and archived changes, validates, sorts, and filters. `--wait` polls the directories every 500 ms (no file-watching dependency) until a matching event is newer than the cursor or `--timeout` (default 10m, at most 1h) passes, then exits `0` either way with `timedOut` set accordingly, so a loop can be `while true; do stele events --wait --since "$cursor" --json; done`.
- `stele requests` lists and runs create, claim, and answer; refusals exit `1`, invalid invocations `2`.
- MCP: `stele_list_events` and `stele_list_requests` (read tools), `stele_claim_request` and `stele_answer_request` (mutation tools). No tool creates a request: requests express what a human wants, and an agent creating its own would turn the feed into an agent loop inside Stele. MCP tools do not wait; pushing events into a session is the later notifications work.
- Workspace host: `review_host_events.go` registers `GET api/events`, `GET api/requests`, and `POST api/requests` through `workspaceHostRoutes` (workspace host only, like the advisory routes), with the requester from `hostActor`. `api/approve` on both hosts accepts `startImplementation`.
- `stele-apply` gains steps; `stele-propose` and `stele-archive` do not change.

### 11. Anchor placement

Each requirement is implemented by a small number of functions, and no declaration should carry more than six stacked `@implements` anchors. The writer (`appendEvent`) anchors only the storage and ordering requirement; the decision-point requirement is anchored at each call site's service function; request rules are anchored on their own functions (`createRequest`, `foldRequestState`, `claimRequest`, `answerRequest`, `refuseWhileClaimed`).

### 12. Contract additions from the first renderer (4 October 2026)

The `stele-ui` requests screen (its draft PR 50) was built against this change and listed five gaps. Each is additive:

- **Approval response.** `api/approve` answers the refreshed snapshot plus `implementRequest: { opened, id? }`. `recordPlanEvents` already creates the request in the locked mutation, so it returns the ID, `PlanApprovalResult.ImplementRequest` carries it, and the host wraps the snapshot. The backend's `ApprovePlan` returns that result beside the snapshot; the MCP tool still returns the snapshot only, because its output schema is closed.
- **Session default.** `api/session` gains `agents.onPlanApproved`, read with the same strict parser as the approval, and is omitted when the configuration is invalid rather than guessed.
- **Event limit.** `limit` keeps the newest N events after the other filters and before approval currency is derived (which composes a plan snapshot per change, so it is the costly part). Feed order and the cursor semantics are unchanged: the cursor is the last returned event. A consumer that combines `since` with `limit` skips what the limit cut, which is why only the host route offers it, for a renderer that wants a recent tail, and `--wait` consumers keep reading everything after their cursor.
- **`canWithdraw`.** Core applies the withdrawal rule (`requesterMatches` plus the withdrawable states, now shared with `WithdrawRequest`) to the viewer: the mapped identity on a remote host, otherwise the `reviewer` query parameter, otherwise the project's Git user, the same fallback the `POST` routes use. The field is set only on host responses, where a viewer exists; the command line and MCP have none.
- **Dirty flag.** `gitState` now reads `git status --porcelain=v1 -z --untracked-files=all --no-renames` and ignores paths below a change's `events/` or `requests/`, active or archived, after removing the prefix `git rev-parse --show-prefix` reports for a project inside a larger repository. Reading all untracked files, as the archive check already does, avoids collapsed directory entries. `advisory/` files are still counted, since the advisory capability does not exclude them from dirtiness.

Not now: a streaming route (renderers poll `api/events`) and titles in events (renderers have them from the snapshot).

## Risks / Trade-offs

- [Commit noise from many small files] → One file per decision, the same order of magnitude as `approval-log.json` entries; archived with the change. A local-only mode stays an open question.
- [Cross-machine claim race] → Earlier claim wins on merge, the loser is told, agents pull before claiming (decision 6).
- [Forged or hand-edited events] → Content-derived IDs, `approvalCurrent` from the authoritative plan, labels from state (decision 7).
- [Clock skew between machines] → Affects only interleaving across machines; one machine's order is strict.
- [Agents approving unattended] → Human-only rule while a request is claimed (decision 9), plus `approval.agents: false` for projects that want it always.
- [Lost event on crash] → Decision stays authoritative; state-based consumers recover.
- [Renderer lags] → Routes and fields are additive; renderers that ignore them keep working.

## Migration Plan

Additive. Existing projects get events from the first decision after upgrading; earlier decisions have none (no backfill). Rollback: older Stele versions ignore the directories, which stay excluded only in newer versions, so a project that downgrades sees `events/` and `requests/` files as reviewed inputs again until they are removed or the upgrade is restored.

## Resolved questions (Jens, 3 October 2026)

- Committed storage only; no local-only mode now.
- A start intent opens one claimable `implement` request (decision 8).
- Staleness is target-based (decision 5).
- A claimed request applies the human-only rule to its change (decision 9).
- The requester can withdraw an open, stale, or claimed request: state `withdrawn`, event `request.withdrawn`, by the same reviewer name (and tailnet login for a remote request), from `stele requests withdraw` or `POST api/requests/withdraw`. No MCP tool withdraws, since agents are not requesters.
- Project-level requests for changes that do not exist yet are later work.
- The cross-machine `--since` caveat (decision 3) is accepted.
- Examples and fixtures use invented, non-billing domains (a library, a bookshop, recipes).

## Open Questions

- **How long `--wait` may block** (10m default, 1h max) may need tuning once a runner loop uses it.

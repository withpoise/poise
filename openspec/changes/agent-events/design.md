## Context

See proposal.md for motivation. What exists:

- Every human decision already goes through one shared, locked service: `ApprovePlanEntries` (`approve.go`, used by `stele approve`, `stele_approve_plan`, and `api/approve` on both hosts), `RecordReviewDecision` (`review_record.go`, used by `stele_record_review` and `api/record`), `approveUIMappings` (`ui_approve.go`, used by `stele ui approve` and `api/ui-approve`), and `ArchiveChange` (`archive.go`, used by `stele archive` and `api/archive`). Each holds `lockProjectMutations(root)` (a `flock` outside the project, per machine) and checks the displayed digest before writing.
- Provenance is already recorded per decision: `cli`, `agent-confirmed`, `mcp-ui`, `local-review`, `remote-review` (with the Tailscale login the host mapped through `review.remote.people`). `"approval": {"agents": false}` refuses `agent-confirmed`/`mcp-ui` and non-interactive command lines.
- Plan decisions are committed in `approval-log.json` with a content-derived ID; implementation review decisions live in `artifacts/review.json`, which many projects (Stele included) do not commit.
- `advisory-assessment` established the pattern this change reuses: model- or agent-facing files committed below a change directory, excluded from `reviewedDigest`, `changedFiles`, and `WORKTREE_DIRTY` by one predicate (`isAdvisoryPath`), workspace routes registered through `workspaceHostRoutes`, an MCP tool, and all requirements in a new capability.
- The `stele-ui` changes `review-backing` and `github-backed-review` keep Stele the authority for decisions and ask Stele for decision identity, scope, disposition, and digest (their task 1.2). An event carries exactly that.
- Review snapshots already say where each requirement and scenario is written (`sourceRange`), and the specification parser knows each block's lines; annotations reuse both.

## Goals / Non-Goals

**Goals:** one event model that every decision surface feeds and every consumer (agents, the browser, MCP, CI in `github-integration`) reads; a start-implementation intent that removes the "now go tell the agent" step; reviewer notes that an agent can pick up while it works, without a record in Git; zero influence on verdicts; the human-only approval invariant kept.

**Non-Goals:** see proposal.md. In particular no agent runner, no push notifications, no host jobs, and no task records for agents.

## Decisions

### 1. One writer: events come from the decision services, not from the surfaces

`appendEvent(root, change, kind, actor, digest, data)` is called inside `ApprovePlanEntries`, `RecordReviewDecision`, `approveUIMappings`, and `ArchiveChange`, after their own records are written and before the lock is released. The CLI, hosts, and MCP add nothing, so a new surface can never forget or duplicate an event. The event's `actor` is copied from the decision (`Reviewer`/`Approver`, `Via`, `Login`).

- Alternative: derive the feed on read from `approval-log.json`, `artifacts/review.json`, `archived-by.json`, and the UI plan. No new files, but it cannot carry the start intent, review decisions are often uncommitted, and archive and UI approvals have no ordered history to replay. Rejected.
- Risk: a crash between the decision write and the event write loses the event. The decision remains authoritative, and consumers act on state (decision 6), so a missing notification delays an agent but misleads nobody.

### 2. Storage: committed, one file per event, below the change

Events are files `openspec/changes/<change>/events/<id>.json`, written to the working tree and committed with the project's normal workflow, like `approval-log.json`.

Why committed: teammates and other machines see them after a pull, CI can mirror them to GitHub without any service, and they are archived with the change as its coordination history. Why one file per event rather than one JSON Lines log: two branches or machines that both add events never conflict in Git (different file names), and an event is never rewritten. Why below the change: they archive with it, and every event has a change.

- Alternative: a local append-only log outside the repository. Lowest noise, but invisible to teammates, other machines, and CI, which is exactly where the GitHub mirror needs it. Rejected for events (decision 8 chooses the opposite for annotations, for the opposite reason).
- Alternative: `events.jsonl` per change with a `merge=union` attribute. Needs `.gitattributes` in every consumer and still reorders and duplicates lines on merge. Rejected.
- Alternative: one project-level `openspec/events/` directory. Never archived with the change and grows forever. Rejected.

### 3. Identity and order

An event ID is `YYYYMMDDTHHMMSS.mmmZ-<12 hex>`, the time plus the start of the SHA-256 of the canonical event without its ID, so IDs sort by time and tampering is detectable (`id` must match the content, like `decisionID`). The writer reads the newest stored `at` in the project and uses `max(now, newest + 1 ms)`, so one machine's events are strictly ordered as they happened and a test clock can be injected (`eventClock`). Feed order is ID order across all changes, active and archived.

Across machines, events that were written concurrently on two branches interleave by time after a merge. A `--since` consumer can therefore miss an event that a pull brings in with an earlier time than its cursor. This is acceptable because events are notifications and the decision records are state (decision 6). Documented in the guide.

- Alternative: per-change sequence numbers. Two machines both write `0005.json`; Git then reports an add/add conflict. Rejected.

### 4. Isolation from digests and verdicts

`isAdvisoryPath` becomes `isCoordinationPath`, true for `advisory/` and `events/` directly below an active or archived change directory, and the three existing call sites (`reviewedDigest`, `reviewChangeSet`, `archiveEligibility`'s `WORKTREE_DIRTY`) use it. No other code path reads these directories except the event service. Without the exclusion, approving a plan would write an event that makes the review digest change, so every decision would make itself stale. The folder name `events/` becomes reserved below a change, as `advisory/` already is; documented.

### 5. The start intent

The intent is a field of the approval request (`StartImplementation *bool`), resolved against `agents.onPlanApproved` (`"ask"` default, or `"start"`) and recorded only in the `plan.approved` event as the boolean `startImplementation`. It is not part of `PlanDecision`, so decision IDs, `approval-log.json`, and the plan are unchanged: approving and asking an agent to start are different statements. The configuration key is a new top-level `agents` object, next to the existing `approval.agents` boolean, which stays the policy for who may approve. The guide names both.

The event records the resolved value only. The earlier `{ value, source }` shape also said whether the approval or the project default decided; no consumer needed that, and a plain boolean is what a renderer and a loop test. `api/approve` answers the same value (`false` for an approval that approved nothing and so wrote no event).

The intent opens nothing. An earlier plan opened one claimable request so that exactly one of two listening agents would start; with no requests, two agents that both watch the feed can both start. The skill tells an agent to start only on a current approval and to check `git status` and its own branch first, and a person who runs several agents on one project chooses one to listen. This trade-off is accepted with the removal of requests.

- Alternative: store the intent in the decision. It would change decision IDs for an operational choice. Rejected.

### 6. Agents act on state, are woken by events

Events say something happened; authority stays in the decision records. Therefore `approvalCurrent` is derived when a `plan.approved` event is listed (every entry it approved still names its decision and is not stale), and the skill starts only while it is true. A hand-written or replayed event can never start work on an unapproved plan. `github-integration` derives labels from the approval state and events together, never from events alone.

### 7. Consumers of events

- `stele events` reads every `events/` directory of active and archived changes, validates, sorts, and filters. `--wait` polls the directories every 500 ms (no file-watching dependency) until a matching event is newer than the cursor or `--timeout` (default 10m, at most 1h) passes, then exits `0` either way with `timedOut` set accordingly.
- MCP: `stele_list_events` (read tool). MCP tools do not wait; pushing events into a session is later work.
- Workspace host: `review_host_events.go` registers `GET api/events` through `workspaceHostRoutes` (workspace host only, like the advisory routes). `api/approve` on both hosts accepts `startImplementation` and answers it.
- `stele-apply` gains steps; `stele-propose` and `stele-archive` do not change.

### 8. Annotations are context held by the host, not records in Git

A reviewer's note to an agent is conversation, like the annotators in the Claude and Codex browsers: it is useful while the person and the agent work, stale a day later, and noise in a pull request. So it is not an event and not a file in the repository. It is held per project in the user's state directory, `~/Library/Application Support/Stele/annotations/<sha256 of the absolute project root>.json` on macOS and `$XDG_STATE_HOME/stele/annotations/` (default `~/.local/state`) on Linux, with symbolic links in the root resolved so one project has one document however it is reached. The directory is a package variable and the platform logic one function, so tests point it at a temporary directory without touching the real one.

Writes are read-modify-write of one small document, so they take a project lock of their own (`lockProject(root, "annotations", ...)`, outside the project, per machine) and go through a temporary file and a rename. A document that cannot be read is refused by name and never overwritten, so a human's notes are not silently dropped; an unknown schema version is refused the same way.

- Alternative: events (`annotation.created` in the feed). Committed, shared across machines, but it is the record in Git Jens ruled out, and notes would churn the feed and pull requests. Rejected.
- Alternative: one file per annotation below the project, ignored by Git. Still a file in the project the reviewed-input scans and editors see, and a `.gitignore` entry every consumer would need. Rejected; outside the project is the only place nothing needs to know to ignore.
- Consequence: notes exist only on the machine whose host the person used. An agent on another machine does not see them; a shared notes service is the later Stele Cloud work.

An annotation is `{ id, change?, anchor, note, author, createdAt }` with `anchor` `{ kind: change | requirement | scenario | step | text, id?, path, line?, quote?, prefix?, suffix? }`, `id` a Verification-ID. `schemaVersion` is on the document. IDs are random (`crypto/rand`), not content-derived: there is no tamper check to make, and two identical notes are two notes.

### 9. Creating an annotation validates against what exists

Creation refuses what could never resolve: a Verification-ID that no specification declares (the current specifications and every active change are searched, the annotation's `change` first), a kind that does not match the ID's prefix, and a path outside the project. The path rule is lexical (relative, no `..` after cleaning) and, for a path that exists, checks the resolved file through symbolic links, so a link inside the project to a file outside does not smuggle a read in. A path that does not exist yet is accepted if it is lexically inside: the note may be about a file that a change is about to add. Text limits: note 4,000 characters, quote 2,000, prefix and suffix 500 each. The author is supplied by the surface (the workspace host's `hostActor`: the mapped name on a remote host, the given or Git user name locally); the command line and MCP never create.

### 10. Re-resolving an anchor

Listing resolves each annotation against the working tree and writes nothing back. The block of a requirement or scenario is found by Verification-ID through the same specification parser every verification uses (`parseScopeSpecs` for the current specifications and the annotation's change), so a block that moved to another file or changed line is found, and its lines are read from the file. With a quote, the candidates are the occurrences inside that block (or inside the file when the anchor has no Verification-ID) whose surrounding text matches the stored prefix and suffix; of several, the one nearest the stored line wins. The statuses are `matches` (found on the stored line), `moved` (found elsewhere), `changed` (not found; the document falls back to the requirement or scenario block, or only the file), and `missing` (neither exists). A quote that does not match is the signal that the text under a note changed, so an agent re-reads the block before acting on it. Matching is exact on the text of one file, no fuzzy matching: a wrong "it still matches" is worse than an honest "changed".

The listing carries the quote, which the anchor stores, and `current.text`, so an agent sees what the reviewer pointed at and what is there now without opening a file.

### 11. Surfaces and guards

- Workspace host: `GET api/annotations[?change=]`, `POST api/annotations`, `DELETE api/annotations?id=`, `POST api/annotations/clear` (`{ change }` or `{ ids }`, exactly one). They are registered through `workspaceHostRoutes`, so the session lists them. The host's `authorize` applied its same-origin rule to `POST` only; a `DELETE` carries no JSON body but changes state, so the rule now covers `DELETE`: it needs the host's own `Origin`, as `POST` does. A remote login without a mapped person is refused with `403` on the writing routes, like the request routes it replaces.
- The document of every listing carries `notice`: "An annotation is context for an agent, never a decision. It changes no stage." A renderer shows it near the annotator, so the person's mental model matches what Stele does.
- CLI: `stele annotations [--change ID] [--json]` and `stele annotations clear [--change ID | --id ID...]`. No command creates: a person annotates in the browser.
- MCP: `stele_list_annotations` (read-only) and `stele_clear_annotations` (mutating; an agent clears notes it addressed). No tool creates; agents do not leave notes for themselves in the reviewer's voice.
- Clearing is all-or-nothing: one unknown ID refuses the call and removes nothing, so a typo does not half-apply.

### 12. Anchor placement

Each requirement is implemented by a small number of functions, and no declaration should carry more than six stacked `@implements` anchors. The event writer (`appendEvent`) anchors only the storage and ordering requirement; the decision-point requirement is anchored at each call site's service function. Annotations: the store and its location on `noteDirectoryIn`, `changeNotes`, and `ClearNotes`, validation on `CreateNote`, resolution on `noteProject.resolve`, the exclusion from every digest on `ListNotes`, the host routes on their handlers, and the command and tools on theirs. The Go names say "note" because `annotation` already names the specification annotation (`stele annotate`, `<!-- stele: spec v1 -->`); the routes, commands, tools, and the user's word stay "annotations".

### 13. Contract additions from the first renderer (4 October 2026)

The `stele-ui` requests screen (its draft PR 50) was built against this change and listed gaps; the ones that outlive the removal of requests:

- **Approval response.** `api/approve` answers the refreshed snapshot plus `startImplementation: true | false`. The backend's `ApprovePlan` returns the approval's resolved intent beside the snapshot; the MCP tool still returns the snapshot only, because its output schema is closed.
- **Session default.** `api/session` gains `agents.onPlanApproved`, read with the same strict parser as the approval, and is omitted when the configuration is invalid rather than guessed.
- **Event limit.** `limit` keeps the newest N events after the other filters and before approval currency is derived (which composes a plan snapshot per change, so it is the costly part). Feed order and the cursor semantics are unchanged: the cursor is the last returned event.
- **Dirty flag.** `gitState` reads `git status --porcelain=v1 -z --untracked-files=all --no-renames` and ignores paths below a change's `events/`, active or archived, after removing the prefix `git rev-parse --show-prefix` reports for a project inside a larger repository. `advisory/` files are still counted, since the advisory capability does not exclude them from dirtiness.

Not now: a streaming route (renderers poll `api/events`) and titles in events (renderers have them from the snapshot).

## Risks / Trade-offs

- [Commit noise from many small files] → One file per decision, the same order of magnitude as `approval-log.json` entries; archived with the change.
- [Forged or hand-edited events] → Content-derived IDs, `approvalCurrent` from the authoritative plan, labels from state (decision 6).
- [Clock skew between machines] → Affects only interleaving across machines; one machine's order is strict.
- [Two agents both start after a start approval] → No claim exists; the skill checks for a current approval and for work already begun, and the person chooses which agent listens (decision 5).
- [Lost event on crash] → Decision stays authoritative; state-based consumers recover.
- [An annotation's text changes under it] → Re-resolution reports `moved` or `changed` with the block's current text, and an agent re-reads before acting (decision 10).
- [Notes exist on one machine only] → Accepted; a shared service is later work (decision 8).
- [A DELETE with no CSRF check] → The host's same-origin rule now covers `DELETE` (decision 11), and the session token stays in the path.
- [Renderer lags] → Routes and fields are additive; renderers that ignore them keep working. The removed request routes and `implementRequest` were never released.

## Migration Plan

Additive for released versions: nothing described here shipped before this change. Existing projects get events from the first decision after upgrading; earlier decisions have none (no backfill). Rollback: older Stele versions ignore the `events/` directories, which stay excluded only in newer versions, so a project that downgrades sees `events/` files as reviewed inputs again until they are removed or the upgrade is restored. Annotations live outside the project; a downgrade leaves them unread.

The two `plan.approved` events this change's own review wrote under an earlier draft (this change's and `github-integration`'s) record `startImplementation` as `{ "value", "source" }`, which the boolean form no longer reads, and their approvals stay in `approval-log.json`. They were notifications of the draft, never released, and are removed with this revision; the next approval of each change writes a current one.

## Resolved questions (Jens, 3 and 4 October 2026)

- Committed storage only for events; no local-only mode now.
- Reviewer notes for agents are annotations held by the host, outside the repository and never in Git; agent requests (request files, claims, answers, withdrawals, request events, `canWithdraw`, the human-only lock while claimed) are removed. Events, the start intent, and `agents.onPlanApproved` stay.
- The `plan.approved` event and `api/approve` carry `startImplementation: true | false`.
- Examples and fixtures use invented, non-billing domains; the specifications of this revision use none.

## Open Questions

- **How long `--wait` may block** (10m default, 1h max) may need tuning once a runner loop uses it.
- **Where notes go when a project is opened from two paths** (a symbolic link and its target) is settled by resolving links; a project moved on disk starts with no notes. A `stele annotations` export or move command is later work if people hit it.

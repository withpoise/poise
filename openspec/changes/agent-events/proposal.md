## Why

Stele already records every human decision: plan approvals in `approval-log.json`, implementation reviews in the review record, UI mapping approvals, and archives. Coding agents (Claude Code, Codex, a loop on a self-hosted runner) cannot see when those decisions happen, so a person who approves a plan in the browser still has to switch to a terminal and tell the agent to start. A person who reviews also has small, precise things to say to the agent ("this step is ambiguous", "reword this requirement") that belong to the conversation with the agent, not in the repository: the way the annotators of the Claude and Codex browsers hand an agent context it grabs while you work with it. Stele stays a coordination and verification layer next to coding agents, not an agent harness: it should publish what happened and hold reviewer notes for the agent to read, and agents act on them. Only a human approves or signs off; that invariant must hold for every new path.

An earlier plan of this change also had agents claim committed request files. That is withdrawn (Jens, 4 October 2026): a note is context, not a task record in Git, so requests, claims, answers, and the human-only lock around them do not exist.

## What Changes

- Add an append-only **event feed** per project. Core's existing decision points write one event each, through the services every surface already shares (command line, review hosts, MCP tools): a plan decision that approved entries (`plan.approved`, with the decided entry IDs, the decision ID, the review digest, and `startImplementation`), one that rejected entries (`plan.rejected`), an implementation or plan review decision (`review.recorded`, approved or changes requested, with its note), a UI mapping approval (`ui.approved`), and an archive (`change.archived`). Every event records who and how (`cli`, `agent-confirmed`, `mcp-ui`, `local-review`, or `remote-review` with the Tailscale login), its time, and the digest the decision was made at.
- **Storage:** each event is one canonical JSON file, `openspec/changes/<change>/events/<id>.json`, committed like the approval log so teammates, other machines, and CI see it, and archived with the change. IDs sort by time; a file is never rewritten. Event files are excluded from every digest, from `changedFiles`, and from the archive's uncommitted-path check, and nothing deterministic reads them: they never change a verdict, an approval, attention, or archive eligibility.
- **Start implementation after approving:** an approval can carry an explicit intent to start implementing, off by default, with an optional project default `agents.onPlanApproved: "ask" | "start"`. The resolved intent is recorded in the `plan.approved` event as `startImplementation: true | false`, never in the approval itself, and opens nothing. `api/approve` answers `startImplementation: true | false`. The feed reports whether the approval is still current, and the agent stops at the implementation review.
- **Reviewer annotations:** a person leaves notes anchored to a change, requirement, scenario, scenario step, or any text. They are held by the host in the user's state directory, per project, never inside the repository and never committed, and excluded from every digest and verdict. Each anchor carries a Verification-ID and a quote with its prefix and suffix, so it re-resolves when the text moves and falls back to the requirement or scenario when the text changed. The workspace host creates, lists, deletes, and clears them; `stele annotations` lists and clears; the MCP tools list them (with the current text at each anchor and a flag for an anchor whose text no longer matches) and let an agent clear the ones it addressed. An annotation is context for an agent, never a decision, and changes no stage.
- **Consumers:** `stele events [--since ID] [--change ID] [--kind KIND]... [--json]`, `stele events --wait [--timeout DURATION]`, `stele annotations [--change ID] [--json]`, `stele annotations clear [--change ID | --id ID...]`; MCP tools `stele_list_events`, `stele_list_annotations`, and `stele_clear_annotations` (no tool creates an annotation); workspace host routes `GET api/events`, `GET`/`POST`/`DELETE api/annotations`, and `POST api/annotations/clear`; and the `stele-apply` skill checks events, reads and clears reviewer notes, and starts only on a current approval with the intent.
- **Renderer contract additions:** `api/session` reports the project's `agents.onPlanApproved` default, `api/events` accepts `limit` (the newest N), `api/approve` answers `startImplementation`, and event files no longer make `repository.dirty` true.
- **Docs:** a guide page for working with agents, CLI and configuration reference, the routes and MCP tools, and `CHANGELOG.md`.

## Non-goals

- Running an agent. Core never starts a coding agent. A configured agent command run on events (like `advisory.command`) is a later, optional change.
- Requests, claims, answers, and withdrawals as committed records. Withdrawn; see Why.
- Pushing events or notes into a running Claude Code session through MCP notifications or channels. Later.
- Annotations in the repository, on other machines, or in a hosted service. A person's notes live on the machine whose host they use; a shared notes service is the later `Stele Cloud` work, not this change.
- Deterministic jobs such as re-running evidence, verifying, or capturing UI previews from the browser. `api/run` already runs evidence.
- GitHub. Mirroring events to GitHub is the `github-integration` change, which builds on this event model as a sink.

## Capabilities

### New Capabilities

- `agent-events`: the event contract and its single writer at core's decision points, committed append-only storage, isolation from every digest and verdict, the event feed on the command line (list and bounded wait), the workspace host route, the MCP tool, the start-implementation intent, its currency, and its answer in `api/approve`, and the `stele-apply` skill steps.
- `reviewer-annotations`: the annotation contract, its storage outside the repository, validated creation, re-resolution of anchors against the current text, the rule that an annotation decides nothing, and the workspace host, command line, and MCP surfaces. It is a capability of its own because it is not committed, not an event, and not read by any decision: it shares nothing with the feed except the host it is served from.

### Modified Capabilities

None. The approval route's new field, the new MCP tools, the skill steps, and the exclusions are specified as added requirements of the two new capabilities, so no requirement that another active change adds or modifies is touched (the same choice `advisory-assessment` made).

## Impact

- **Go core (`internal/stele`):** `events.go` (contract, writer, reader, validation), `events_cli.go` (`stele events`), `events_decisions.go`, `annotations.go` (contract, store, validation, resolution), `annotations_cli.go` (`stele annotations`), `review_host_events.go` and `review_host_annotations.go` (workspace routes through `workspaceHostRoutes`), `mcp_events.go` and `mcp_annotations.go` (MCP tools), the `agents` key of `stele.config.json`, event calls in `approve.go`, `review_record.go`, `ui_approve.go`, and `archive.go`, the `--start`/`--no-start` flags of `stele approve`, the `startImplementation` field of `api/approve`, the same-origin check the host applies to `DELETE`, and the shared exclusion predicate in `inputs.go`, `review_git.go`, and `archive.go`. Standard library only.
- **Embedded skills:** `stele-apply` gains its event and reviewer note steps.
- **Renderer (`stele-ui`, follow-up):** the "start implementation" choice beside plan approval, and an annotator: select text, write a note, list and clear notes. The overlapping `stele-ui` changes `review-backing` and `github-backed-review` gain a Stele-owned source for decision identity: an event has a stable ID, scope, outcome, and digest (their task 1.2 contract gap).
- **`github-integration`:** one scenario named a `request.created` event; it names a `review.recorded` event now. Its approval of that scenario is stale and waits for a person.
- **Docs:** `docs/guide/agents.md`, `docs/reference/events.md`, `docs/reference/cli.md`, `docs/guide/mcp-review.md`, `CHANGELOG.md`.

## Sources

- Source: conversation 2026-10-03 planning brief from Jens Van Steen — Stele publishes what happened; agents act; only humans approve.
- Source: conversation 2026-10-04 decision from Jens Van Steen — reviewer notes for agents are annotations like the Claude and Codex browsers' annotators, held by the host and not in git; agent requests come out, agent events stay.
- Source: stele-ui openspec/changes/review-backing — provider-neutral backing seam; Stele owns decisions.
- Source: stele-ui openspec/changes/github-backed-review — needs recorded decisions with stable identity, scope, disposition, and digest (its task 1.2).

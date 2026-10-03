## Why

Stele already records every human decision: plan approvals in `approval-log.json`, implementation reviews in the review record, UI mapping approvals, and archives. Coding agents (Claude Code, Codex, a loop on a self-hosted runner) cannot see when those decisions happen, so a person who approves a plan in the browser still has to switch to a terminal and tell the agent to start, and has no way to hand an agent a precise task ("fix this attention item", "address this changes-requested note") from the review UI. Stele stays a coordination and verification layer next to coding agents, not an agent harness: it should publish what happened and accept precise requests, and agents act on them. Only a human approves or signs off; that invariant must hold for every new path.

## What Changes

- Add an append-only **event feed** per project. Core's existing decision points write one event each, through the services every surface already shares (command line, review hosts, MCP tools): a plan decision that approved entries (`plan.approved`, with the decided entry IDs, the decision ID, and the review digest), one that rejected entries (`plan.rejected`), an implementation or plan review decision (`review.recorded`, approved or changes requested, with its note), a UI mapping approval (`ui.approved`), an archive (`change.archived`), and each request transition (`request.created`, `request.claimed`, `request.answered`, `request.withdrawn`). Every event records who and how (`cli`, `agent-confirmed`, `mcp-ui`, `local-review`, `remote-review` with the Tailscale login, or `mcp`), its time, and the digest the decision was made at.
- **Storage:** each event is one canonical JSON file, `openspec/changes/<change>/events/<id>.json`, committed like the approval log so teammates, other machines, and CI see it, and archived with the change. IDs sort by time; a file is never rewritten. Event and request files are excluded from every digest, from `changedFiles`, and from the archive's uncommitted-path check, and nothing deterministic reads them: they never change a verdict, an approval, attention, or archive eligibility.
- Add **agent requests**: a human asks an agent from the review UI or the terminal to fix an attention item, implement a requirement, scenario, or change, address a changes-requested review, or plan a change. A request is a validated, immutable file `openspec/changes/<change>/requests/<id>.json` with its kind, target, note, the digest the human saw, and the requester. Its state (`open`, `claimed`, `done`, `declined`, `blocked`, `withdrawn`, or derived `stale`) comes from its events; the requester can withdraw it. Claiming takes the project mutation lock, so two agents never pick up the same request; an answer carries a summary, commits, and evidence IDs.
- A request **never approves or signs off**. While a request of a change is claimed, approvals and decisions that an agent records for that change (`agent-confirmed`, `mcp-ui`) are refused; a plan request can be answered `done` only when the plan awaits approval.
- **Start implementation after approving:** an approval can carry an explicit intent to start implementing, off by default, with an optional project default `agents.onPlanApproved: "ask" | "start"`. The intent is recorded in the `plan.approved` event, never in the approval itself, and it opens an `implement` request for the change, so exactly one listening agent claims the work. The feed reports whether the approval is still current, and the agent stops at the implementation review.
- **Consumers:** `stele events [--since ID] [--change ID] [--kind KIND]... [--json]`, `stele events --wait [--timeout DURATION]` (blocks until a new event, bounded, then exits with it), `stele requests` (list, create, claim, answer, withdraw); MCP tools to list events and to list, claim, and answer requests (no MCP tool creates a request); workspace host routes to list events and requests and to create and withdraw a request, plus a `startImplementation` field on the existing approval route; and the `stele-apply` skill checks events and requests and offers the next step, or starts when the event says so.
- **Renderer contract additions:** `api/approve` says whether it opened an `implement` request and its ID, `api/session` reports the project's `agents.onPlanApproved` default, `api/events` accepts `limit` (the newest N), each request the workspace routes answer carries `canWithdraw` for the viewer, and event and request files no longer make `repository.dirty` true.
- **Docs:** a guide page for working with agents, CLI and configuration reference, the routes and MCP tools, and `CHANGELOG.md`.

## Non-goals

- Running an agent. Core never starts a coding agent. A configured agent command run on events (like `advisory.command`) is a later, optional change.
- Pushing events into a running Claude Code session through MCP notifications or channels. Later.
- Deterministic jobs such as re-running evidence, verifying, or capturing UI previews from the browser. `api/run` already runs evidence; host jobs for verify and capture previews are a later change and are not agent requests.
- Requests that propose a new change that does not exist yet. A request targets an active change.
- GitHub. Mirroring events to GitHub is the `github-integration` change, which builds on this event model as a sink.

## Capabilities

### New Capabilities

- `agent-events`: the event contract and its single writer at core's decision points, committed append-only storage, isolation from every digest and verdict, the event feed on the command line (list and bounded wait), the workspace host route, the MCP tool, the start-implementation intent and its currency, and the `stele-apply` skill steps.
- `agent-requests`: the request contract and validation, immutable storage, state derived from events, claiming under the project mutation lock, answers, the rule that requests never approve, the implement request a start intent opens, and the command line, workspace host, and MCP surfaces.

### Modified Capabilities

None. The approval route's new field, the new MCP tools, the skill steps, and the exclusions are specified as added requirements of the two new capabilities, so no requirement that another active change adds or modifies is touched (the same choice `advisory-assessment` made).

## Impact

- **Go core (`internal/stele`):** new `events.go` (contract, writer, reader, validation), `events_cli.go` (`stele events`), `requests.go` (contract, state, claim, answer, guard), `requests_cli.go` (`stele requests`), `review_host_events.go` (workspace routes through `workspaceHostRoutes`), MCP tools in `mcp.go`/`mcp_schema.go`, the `agents` key of `stele.config.json`, event calls in `approve.go`, `review_record.go`, `ui_approve.go`, and `archive.go`, the `--start`/`--no-start` flags of `stele approve`, the `startImplementation` field of `api/approve`, and the shared exclusion predicate in `inputs.go`, `review_git.go`, and `archive.go`. Standard library only.
- **Embedded skills:** `stele-apply` gains its event and request steps.
- **Renderer (`stele-ui`, follow-up):** the "start implementation" choice beside plan approval, an "Ask the agent" action on attention items, requirements, scenarios, and changes-requested reviews, and a requests and activity list. The overlapping `stele-ui` changes `review-backing` and `github-backed-review` gain a Stele-owned source for decision identity: an event has a stable ID, scope, outcome, and digest (their task 1.2 contract gap).
- **Docs:** `docs/guide/agents.md`, `docs/reference/events.md`, `docs/reference/cli.md`, `docs/guide/mcp-review.md`, `CHANGELOG.md`.

## Sources

- Source: conversation 2026-10-03 planning brief from Jens Van Steen — Stele publishes what happened and accepts requests; agents act; only humans approve.
- Source: stele-ui openspec/changes/review-backing — provider-neutral backing seam; Stele owns decisions.
- Source: stele-ui openspec/changes/github-backed-review — needs recorded decisions with stable identity, scope, disposition, and digest (its task 1.2).

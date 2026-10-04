# Agent events and requests

Stele publishes what happened in a project as an append-only feed of events, and accepts requests that a person makes of a coding agent. Both live beside the change they belong to, are committed like `approval-log.json`, and never change a verdict, an approval, attention, or archive eligibility. See [Work with coding agents](/guide/agents) for the workflow.

## Events

Core writes one event at each decision point, from the service that records the decision, so the command line, the review hosts, and the MCP tools record the same events.

| Kind | Written when | `data` |
|---|---|---|
| `plan.approved` | A plan decision approved at least one entry. | `decision`, `approved`, `rejected`, `skipped`, `startImplementation: { value, source }` |
| `plan.rejected` | A plan decision rejected at least one entry. A decision that does both writes both events. | `decision`, `rejected`, `note` |
| `review.recorded` | A human review decision was recorded. | `phase`, `outcome` (`approved` or `changes-requested`), `note` |
| `ui.approved` | A UI mapping decision approved at least one scope. | `scopes` |
| `change.archived` | A change was archived. Written in the archived directory. | `archiveDir` |
| `request.created`, `request.claimed`, `request.answered`, `request.withdrawn` | A request transition. | `request`, and for an answer `state`, `summary`, `commits`, `evidence` |

Every event is one file, `openspec/changes/<change>/events/<id>.json`:

```json
{
  "schemaVersion": 1,
  "id": "20261003T104512.123Z-3f2a9c1b7d4e",
  "at": "2026-10-03T10:45:12.123Z",
  "kind": "plan.approved",
  "change": "reserve-books",
  "actor": { "via": "ui", "name": "Ada" },
  "digest": "sha256:…",
  "revision": "…",
  "data": { "decision": "sha256:…", "approved": ["scn.loans.0a1b2c3d4e5f.unit"], "startImplementation": { "value": true, "source": "decision" } }
}
```

- `id` is the time in compact form, a hyphen, and the first 12 hexadecimal characters of the SHA-256 of the canonical event without its ID, so IDs sort by time and an edited event no longer matches its ID.
- `actor.via` is the decision's provenance, `ui`, `cli`, or `agent-confirmed`, and `actor.name` the person's name; a Tailscale login is never recorded in a decision event, and events that earlier releases wrote with `local-review`, `remote-review`, or `mcp-ui` are listed as `ui` without their login. For request events, `actor.via` is where the request came from: `cli`, `mcp`, `local-review`, or `remote-review` (with `actor.login`, the Tailscale login of a remote request). See [Who decided and how](/reference/cli#who-decided-and-how).
- `digest` is the review digest the decision was made at.
- A new event's time is later than every stored event of the project, so the events one machine writes are ordered as they happened. Events written on two machines at the same time interleave by time after a merge: a `--since` cursor can miss an event that a pull brings in with an earlier time. Act on state (requests, approvals), and use events to be woken.

Files below a change's `events/` and `requests/` directories are excluded from the reviewed input digest, from `changedFiles`, and from the archive's uncommitted-path check, like `advisory/`. The three folder names are reserved below a change. Event and request files also never make `repository.dirty` true, in snapshots, reports, and the workspace host's `api/changes`: a project whose only uncommitted files are events and requests, active or archived, reads as clean, so the workspace does not say "uncommitted changes" after every request until you commit them. Stele reads Git's list of uncommitted paths and judges each on its own, relative to the project when it sits inside a larger repository; `advisory/` files still count.

### The feed

`stele events --json`, `GET api/events`, and the MCP tool `stele_list_events` return:

```json
{ "schemaVersion": 1, "events": [ … ], "cursor": "<last listed ID>", "timedOut": false, "problems": [ { "code": "EVENT_INVALID", "message": "…", "path": "…" } ] }
```

Each listed `plan.approved` event carries `approvalCurrent`: `true` while every entry it approved still has an approval that names its decision and is not stale. It is derived when listed, never stored. An event alone never stands in for an approval.

## Requests

A request is what a person asks an agent to do about an active change:

| Kind | Target |
|---|---|
| `fix-attention` | `{ "kind": "attention", "code", "subject" }`: an attention item of the change's snapshot in that phase. |
| `implement` | `{ "kind": "requirement" \| "scenario", "id" }`, or `{ "kind": "change" }`. |
| `address-review` | `{ "kind": "review", "event" }`: the `review.recorded` event of a `changes-requested` decision. |
| `plan` | `{ "kind": "change" }`. |

It is stored once, never rewritten, in `openspec/changes/<change>/requests/<id>.json` with its `kind`, `phase`, `target`, `note` (1 to 4,000 characters), the `digest` the person saw, the `requester`, and `createdAt`. Stele creates it only at the current digest and only for a target that resolves.

Its state comes from its events: `open`, `claimed` (the first claim wins; a later claim from another machine is reported as `REQUEST_CLAIM_LOST`), `done`, `declined`, or `blocked` (the claimant's answer), and `withdrawn` (the requester withdrew it while it was open, stale, or claimed). An open request is `stale` when its target no longer resolves, a newer review supersedes the one it addresses, a `plan` request's plan is already approved, or the change was archived. A changed digest alone does not make a request stale; `digestCurrent` says whether it still matches.

Requests never approve:

- No request operation writes an approval, a review decision, a UI mapping approval, or an archive.
- While a request of a change is claimed, only a human decides about that change: decisions made with `agent-confirmed`, through an MCP tool call, or from a command line without an interactive terminal, and `stele decide` without a valid proof, are refused.
- A `plan` request is answered `done` only when the proposal-stage check reports nothing but unapproved entries: planning ends at awaiting approval.

### Start implementation after approving

An approval may say that an agent may start implementing: `stele approve --start`, `startImplementation` in the review hosts' `api/approve`, or the same field of `stele_approve_plan`. Without it, `agents.onPlanApproved` in `stele.config.json` decides: `"ask"` (the default) or `"start"`. The intent is recorded only in the `plan.approved` event as `{ value, source }`, never in the plan or the approval log. When it is `true`, the same decision opens one `implement` request for the change, so exactly one listening agent claims the work, verifies `approvalCurrent`, implements, and stops at the implementation review.

```json
{ "agents": { "onPlanApproved": "start" } }
```

The workspace host reports this default in `api/session` as `agents: { "onPlanApproved": "ask" | "start" }` (left out when the configuration is invalid), so a renderer can say what an approval that does not choose would do. Its `api/approve` answers the refreshed snapshot with one more field, `implementRequest`: `{ "opened": true, "id": "…" }` when the approval opened an `implement` request, or `{ "opened": false }`.

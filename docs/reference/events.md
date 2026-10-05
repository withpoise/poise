# Agent events and annotations

Stele publishes what happened in a project as an append-only feed of events, and holds the notes a reviewer leaves for a coding agent as annotations. Events live beside the change they belong to, are committed like `approval-log.json`, and never change a verdict, an approval, attention, or archive eligibility. Annotations live outside the repository and decide nothing. See [Work with coding agents](/guide/agents) for the workflow.

## Events

Core writes one event at each decision point, from the service that records the decision, so the command line, the review hosts, and the MCP tools record the same events.

| Kind | Written when | `data` |
|---|---|---|
| `plan.approved` | A plan decision approved at least one entry. | `decision`, `approved`, `rejected`, `skipped`, `startImplementation` (`true` or `false`) |
| `plan.rejected` | A plan decision rejected at least one entry. A decision that does both writes both events. | `decision`, `rejected`, `note` |
| `review.recorded` | A human review decision was recorded. | `phase`, `outcome` (`approved` or `changes-requested`), `note` |
| `ui.approved` | A UI mapping decision approved at least one scope. | `scopes` |
| `change.archived` | A change was archived. Written in the archived directory. | `archiveDir` |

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
  "data": { "decision": "sha256:…", "approved": ["scn.loans.0a1b2c3d4e5f.unit"], "startImplementation": true }
}
```

- `id` is the time in compact form, a hyphen, and the first 12 hexadecimal characters of the SHA-256 of the canonical event without its ID, so IDs sort by time and an edited event no longer matches its ID.
- `actor.via` is the decision's provenance, `ui`, `cli`, or `agent-confirmed`, and `actor.name` the person's name; a Tailscale login is never recorded in a decision event, and events that earlier releases wrote with `local-review`, `remote-review`, or `mcp-ui` are listed as `ui` without their login. See [Who decided and how](/reference/cli#who-decided-and-how).
- An approval under the [approval policy](/reference/cli#approval-policy) has the actor `{ "via": "policy", "name": "Stele policy" }` and carries the `policy` object in `data`: the policy version and digest, the effective rating and its source, the plan content digest, the rule met, and the facts. Its `startImplementation` is resolved as for every approval, and `approvalCurrent` is `false` once the plan outgrows the policy.
- `digest` is the review digest the decision was made at.
- A new event's time is later than every stored event of the project, so the events one machine writes are ordered as they happened. Events written on two machines at the same time interleave by time after a merge: a `--since` cursor can miss an event that a pull brings in with an earlier time. Act on state (approvals), and use events to be woken.

Files below a change's `events/` directory are excluded from the reviewed input digest, from `changedFiles`, and from the archive's uncommitted-path check, like `advisory/`. The folder names `advisory/` and `events/` are reserved below a change. Event files also never make `repository.dirty` true, in snapshots, reports, and the workspace host's `api/changes`: a project whose only uncommitted files are events, active or archived, reads as clean, so the workspace does not say "uncommitted changes" after every decision until you commit them. Stele reads Git's list of uncommitted paths and judges each on its own, relative to the project when it sits inside a larger repository; `advisory/` files still count.

### The feed

`stele events --json`, `GET api/events`, and the MCP tool `stele_list_events` return:

```json
{ "schemaVersion": 1, "events": [ … ], "cursor": "<last listed ID>", "timedOut": false, "problems": [ { "code": "EVENT_INVALID", "message": "…", "path": "…" } ] }
```

Each listed `plan.approved` event carries `approvalCurrent`: `true` while every entry it approved still has an approval that names its decision and is not stale. It is derived when listed, never stored. An event alone never stands in for an approval.

### Start implementation after approving

An approval may say that an agent may start implementing: `stele approve --start`, `startImplementation` in the review hosts' `api/approve`, or the same field of `stele_approve_plan`. Without it, `agents.onPlanApproved` in `stele.config.json` decides: `"ask"` (the default) or `"start"`. The resolved intent is recorded only in the `plan.approved` event as `startImplementation: true | false`, never in the plan or the approval log, and it opens nothing. An agent that sees `true` verifies `approvalCurrent`, implements, and stops at the implementation review.

```json
{ "agents": { "onPlanApproved": "start" } }
```

The workspace host reports this default in `api/session` as `agents: { "onPlanApproved": "ask" | "start" }` (left out when the configuration is invalid), so a renderer can say what an approval that does not choose would do. Its `api/approve` answers the refreshed snapshot with one more field, `startImplementation`: the value the approval's `plan.approved` event recorded, or `false` when the approval approved no entry (a rejection alone) and so wrote none. A refused approval answers without it.

## Annotations

An annotation is a note a person leaves for a coding agent while reviewing, on a change, a requirement, a scenario, a step, or any text. It is context the agent grabs while you work with it. It is never a decision, it changes no stage, and it is not an event or a file of the project:

```json
{
  "id": "ann-3f2a9c1b7d4e5a60",
  "change": "reserve-books",
  "anchor": {
    "kind": "step",
    "id": "scn.loans.0a1b2c3d4e5f",
    "path": "openspec/changes/reserve-books/specs/loans/spec.md",
    "line": 12,
    "quote": "the copy is on loan",
    "prefix": "- **WHEN** ",
    "suffix": " and a reader asks"
  },
  "note": "Say which reader is refused.",
  "author": "Ada",
  "createdAt": "2026-10-04T09:30:00.000Z"
}
```

- `anchor.kind` is `change`, `requirement`, `scenario`, `step`, or `text`. `anchor.id` is a Verification-ID: required for `requirement` (a requirement), `scenario`, and `step` (a scenario), optional for `text`. `kind: change` needs the annotation's `change`. Creating refuses an ID that no current specification or active change declares, and a `path` that is absolute, leaves the project, or reaches outside it through a symbolic link. `line` is a positive number; `quote` holds at most 2,000 characters, `prefix` and `suffix` 500 each, the note 1 to 4,000 characters of plain text.
- `author` is the reviewer name of the surface that created it (on the remote workspace, the name the Tailscale login maps to).

### Where they are kept

One JSON document per project, `{ "schemaVersion": 1, "annotations": [ … ] }`, oldest first, in the user's state directory: `~/Library/Application Support/Stele/annotations/<sha256>.json` on macOS, `$XDG_STATE_HOME/stele/annotations/<sha256>.json` (default `~/.local/state`) on Linux, and `Stele/annotations/` below the user configuration directory elsewhere. `<sha256>` is the hexadecimal SHA-256 of the project's absolute root path with symbolic links resolved. Writes take a lock and replace the file atomically. A document that cannot be read, or has another schema version, is refused by name and never overwritten. Nothing in the project changes, so no digest, review, verdict, or exit code reads an annotation. Notes exist on the machine whose host created them.

### Where the text is now

Every listing adds `current` to each annotation, found from the working tree and never written back:

```json
"current": { "status": "matches", "path": "openspec/changes/reserve-books/specs/loans/spec.md", "line": 12, "text": "- **WHEN** the copy is on loan and a reader asks" }
```

- A requirement or scenario block is found by its Verification-ID, wherever its specification file is now. The `quote` is looked for inside that block, or in the anchor's `path` when it has no Verification-ID, counting only occurrences with the stored `prefix` before and `suffix` after. Matching is literal, against the file's text.
- `matches`: found on the stored `line`. `moved`: found elsewhere (the nearest to the stored line), with its new `line`. `text` is the quoted line or lines.
- `changed`: the quote no longer occurs. With a Verification-ID, `fallback` is `requirement` or `scenario`, `line` its heading, and `text` the block as it is now, so the agent re-reads what the note pointed at. Without one, only the file exists and `text` is empty.
- `missing`: the Verification-ID no longer resolves, or the file is gone.
- An anchor without a quote `matches` while its block or file exists.

### Routes, command, and tools

The listing document is `{ "schemaVersion": 1, "notice": "An annotation is context for an agent, never a decision. It changes no stage.", "annotations": [ … ] }`, the same from every surface.

| Surface | What |
|---|---|
| `GET api/annotations?change=` | The listing document, of one change's annotations when `change` is given. |
| `POST api/annotations` | `{ change?, anchor, note, reviewer? }` creates an annotation and answers it with its `current`. The author is the host's reviewer (a remote host's mapped name; a remote login that maps to nobody is `403`). A refused annotation is `400` `bad_request`. |
| `DELETE api/annotations?id=ID` | Removes one annotation and answers `{ "schemaVersion": 1, "cleared": [ID] }`. An unknown ID is `404`. |
| `POST api/annotations/clear` | `{ change }` or `{ ids }`, exactly one, removes a change's annotations or the named ones and answers `cleared`. |
| `stele annotations [--change ID] [--json]` | Lists them, oldest first, marking a note whose text moved, changed, or is missing; `--json` prints the listing document. |
| `stele annotations clear [--change ID \| --id ID...]` | Removes a change's annotations or the named ones. An unknown ID exits `1` and removes nothing; an invalid invocation exits `2`. |
| `stele_list_annotations` | MCP, read-only: the listing document, of an optional `change`. |
| `stele_clear_annotations` | MCP: `change` or `ids`, so an agent clears the notes it addressed. |

The writing routes apply the guards of the other mutating routes: the session token, a same-origin request (`DELETE` as well as `POST`), a JSON body for `POST`, and on a remote host a login that maps to a person. No command and no MCP tool creates an annotation: it is what a person said.

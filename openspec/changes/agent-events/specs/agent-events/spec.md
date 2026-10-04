<!-- stele: spec v1 -->
## Purpose

Publish what happened in a Stele project as an ordered, append-only feed of events that coding agents, loops, and CI can act on, without the feed ever changing a verdict or an approval. Events say that a decision happened; they never carry a task, and a person hands an agent context another way (see the `reviewer-annotations` capability).

## ADDED Requirements

### Requirement: Record an event at each core decision point
Verification-ID: req.agentevents.a1f2e9204986

Stele SHALL write exactly one event for each of these decisions, from the service that records the decision, so the command line, the review hosts, and the MCP tools never write events of their own:

- `plan.approved`: a plan decision that approved at least one entry, with the decision ID, the approved, rejected, and skipped evidence IDs, and `startImplementation`, whether the approval asks an agent to start implementing;
- `plan.rejected`: a plan decision that rejected at least one entry, with the decision ID, the rejected evidence IDs, and the decision's note; a decision that approves and rejects entries writes both events, which name the same decision;
- `review.recorded`: a human review decision, with its phase, its decision (`approved` or `changes-requested`), and its note;
- `ui.approved`: a UI mapping approval, with the approved scope IDs;
- `change.archived`: an archive, with the archived change directory.

Every event SHALL be a JSON document `{ "schemaVersion": 1, "id", "at", "kind", "change", "actor": { "via", "name", "login"? }, "digest", "revision"?, "data" }`, where `at` is the UTC time in RFC 3339 with milliseconds, `actor.via` is the provenance the decision recorded (`cli`, `agent-confirmed`, `mcp-ui`, `local-review`, or `remote-review`), `actor.login` is the Tailscale login of a `remote-review` decision, `digest` is the review digest the decision was made at, `revision` is the Git revision when known, and `data` holds the kind's fields. Stele SHALL write the event while it holds the project mutation lock of the decision, after the decision's own records. A refused or failed decision SHALL write no event.

#### Scenario: Record a browser plan approval
Verification-ID: scn.agentevents.ed8b993f73e3

- **WHEN** a reviewer approves two plan entries of `reserve-books` in the browser review at digest `D`
- **THEN** one `plan.approved` event of change `reserve-books` is written with `actor.via` `local-review`, `digest` `D`, the decision ID that `approval-log.json` records, and both evidence IDs as approved

#### Scenario: Record who decided through the remote review
Verification-ID: scn.agentevents.88413f732bf4

- **WHEN** a reviewer whose tailnet login is `maya@example.com` records changes requested with the note "Split the due-date rule" through the remote workspace host
- **THEN** one `review.recorded` event is written with `actor.via` `remote-review`, `actor.login` `maya@example.com`, the mapped reviewer name, decision `changes-requested`, phase `implementation`, and the note

#### Scenario: Record a decision that approves and rejects entries
Verification-ID: scn.agentevents.98edd7d242e9

- **WHEN** one plan decision approves one entry and rejects another
- **THEN** a `plan.approved` and a `plan.rejected` event are written that name the same decision ID, and each lists its own evidence IDs

#### Scenario: Record UI approvals and archives
Verification-ID: scn.agentevents.ffeea17379a5

- **WHEN** a human approves a UI mapping of a change from the terminal, and later archives the change
- **THEN** a `ui.approved` event names the approved scope, and a `change.archived` event is written in the archived change's directory naming that directory

#### Scenario: Write no event for a refused decision
Verification-ID: scn.agentevents.5a9f5b0dc4a5

- **WHEN** an approval is refused because the review changed since the digest it names
- **THEN** no event file is written

### Requirement: Store events as committed, append-only files
Verification-ID: req.agentevents.836619a5bf59

Stele SHALL store each event as canonical JSON in `openspec/changes/<change>/events/<id>.json`. The event ID SHALL be the event's time in the compact form `YYYYMMDDTHHMMSS.mmmZ`, a hyphen, and the first 12 hexadecimal characters of the SHA-256 digest of the event's canonical content without its ID, so IDs sort by time. Stele SHALL never rewrite or delete an event file, SHALL write each through a temporary file and a rename, and SHALL give a new event a time later than every event already stored in the project, so events one machine writes are ordered as they happened. Event files SHALL move with their change when it is archived. Committing them is left to the project's normal Git workflow, as for `approval-log.json`.

#### Scenario: Order two events written in the same millisecond
Verification-ID: scn.agentevents.2d1cd0a1206a

- **WHEN** two decisions are recorded while the injected clock returns the same millisecond
- **THEN** two event files exist, the second event's time is one millisecond later, and listing the feed returns them in the order they were recorded

#### Scenario: Keep archived events with the change
Verification-ID: scn.agentevents.e9dcc554ad17

- **WHEN** a change with three events is archived
- **THEN** its archived directory holds the three event files byte-identical, plus the `change.archived` event

### Requirement: Keep events out of every digest and verdict
Verification-ID: req.agentevents.0a0f3e2936ba

Files below a change's `events/` directory, active or archived, SHALL be excluded from the reviewed input digest, from a snapshot's `changedFiles`, and from the archive's uncommitted-path check, so writing an event never makes a review, an approval, or an advisory stale. They SHALL also be left out when Stele decides whether the repository has uncommitted changes (`repository.dirty` of snapshots, reports, and the review host's change list): a project whose only uncommitted files are events is reported as clean. Stele SHALL decide this from Git's list of uncommitted paths, judging each path on its own, with the paths made relative to the project when it lies inside a larger repository, so the same working tree always gives the same flag. No verdict, approval, attention item, ordering, archive eligibility, or exit code of `check`, `verify`, `validate`, `test`, or `review` SHALL depend on these files, whether they are valid or not. The folder name `events/` is reserved below a change, as `advisory/` is.

#### Scenario: Record an event without changing the digest
Verification-ID: scn.agentevents.1c6a8a30a3da

- **WHEN** the implementation snapshot of a change is composed before and after an uncommitted event file is written for it
- **THEN** both snapshots have the same digest and `changedFiles`

#### Scenario: Keep the repository clean while only events are uncommitted
Verification-ID: scn.agentevents.b017d4093b2f

- **WHEN** the snapshot of a committed project is composed after an event file of a change is written and not committed, and again after a source file is also edited
- **THEN** the first snapshot reports `repository.dirty` `false`, and the second reports `true`

#### Scenario: Judge a nested project by its own paths
Verification-ID: scn.agentevents.d023d98632bd

- **WHEN** the project is a subdirectory of a larger Git repository and only its event files are uncommitted
- **THEN** its snapshot reports `repository.dirty` `false`, and an uncommitted event file in a sibling directory of the repository, outside the project, makes it `true`

#### Scenario: Ignore a malformed event in verification
Verification-ID: scn.agentevents.97ab3dbdbecb

- **WHEN** `stele check --change reserve-books` runs once without and once with a malformed file in the change's `events/` directory
- **THEN** both runs have the same verdict, findings, and exit code

### Requirement: List the event feed from the command line
Verification-ID: req.agentevents.77d8dc370191

`stele events` SHALL list the valid events of every active and archived change in feed order, by event ID. `--change ID` SHALL keep only that change's events, `--kind KIND` (repeatable) only those kinds, and `--since ID` only events ordered after that event ID. With `--json` it SHALL print `{ "schemaVersion": 1, "events", "cursor", "timedOut", "problems" }`, where `cursor` is the ID of the last listed event (or the `--since` value when none is listed), and each `plan.approved` event carries a derived `approvalCurrent`. A file that is not a valid event, or whose ID does not match its content, SHALL be left out of `events` and reported in `problems` as `{ "code", "message", "path" }`, without changing the exit code. A `--since` value that is not a well-formed event ID SHALL exit with code `2`.

#### Scenario: List events since a cursor across changes
Verification-ID: scn.agentevents.7bc59fba13b2

- **WHEN** two changes have five events and `stele events --since <second event ID> --json` runs
- **THEN** it prints the three later events of both changes in ID order and `cursor` is the ID of the last of them

#### Scenario: Report a tampered event as a problem
Verification-ID: scn.agentevents.0af2ee8f0f27

- **WHEN** one event file's `data` was edited after it was written, so its ID no longer matches its content
- **THEN** `stele events --json` lists the other events, reports that file in `problems`, and exits with code `0`

### Requirement: Wait for the next event
Verification-ID: req.agentevents.c34fef6575b7

`stele events --wait` SHALL block until at least one event matching its filters is ordered after `--since`, or after the newest stored event when `--since` is not given, then print the new events as `stele events` prints them and exit with code `0`. It SHALL wait at most `--timeout` (default 10 minutes, at most 1 hour); when the time runs out it SHALL print no events, set `timedOut` to `true`, and exit with code `0`. Waiting SHALL read only the project's files and SHALL notice an event that another process writes.

#### Scenario: Return when another process writes an event
Verification-ID: scn.agentevents.f1dd1df49b9a

- **WHEN** `stele events --wait --json --timeout 1m` is running and another `stele` process records a plan approval
- **THEN** the waiting command prints that `plan.approved` event and exits with code `0` well before the timeout

#### Scenario: Time out without an event
Verification-ID: scn.agentevents.7e344cd0f51d

- **WHEN** `stele events --wait --json --timeout 2s` runs and no event is written
- **THEN** after about two seconds it prints no events with `timedOut` set to `true` and exits with code `0`

### Requirement: Record the intent to start implementing after an approval
Verification-ID: req.agentevents.cff08479c452

A plan approval SHALL accept an explicit start-implementation intent: `stele approve --start` or `--no-start`, the `startImplementation` boolean of the review hosts' `api/approve` route, and the same field of the MCP plan approval tool. When the request does not say, the intent SHALL come from `agents.onPlanApproved` in `stele.config.json`, `"ask"` (do not start, the default) or `"start"`; any other value or an unknown key of `agents` SHALL be an invalid configuration. The `plan.approved` event SHALL record the resolved intent as `startImplementation`, `true` or `false`. The intent SHALL NOT be stored in `linkage-plan.json` or `approval-log.json`, SHALL NOT change the decision's ID, and SHALL open nothing: an agent that sees the event decides whether to start. The review hosts' `api/approve` route SHALL answer the refreshed review snapshot with one added field, `startImplementation`, `true` or `false`, the value the approval's `plan.approved` event recorded, or `false` when the approval approved no entry and so wrote none, so a renderer does not have to infer it from the intent it sent. A refused approval SHALL answer without it. The workspace host's `api/session` SHALL report the project's default as `agents: { "onPlanApproved": "ask" | "start" }`, `"ask"` when the project sets none, so a renderer can say what an approval that does not choose would do; it SHALL leave `agents` out when the project's configuration is invalid.

#### Scenario: Ask an agent to start from the browser approval
Verification-ID: scn.agentevents.4aeea9ab69ca

- **WHEN** a reviewer approves the plan in the browser review with `startImplementation` set to `true`
- **THEN** the `plan.approved` event records `startImplementation` `true`, and `approval-log.json` is byte-identical to an approval of the same entries without the intent

#### Scenario: Start by project default unless the approval says otherwise
Verification-ID: scn.agentevents.250fc347775e

- **WHEN** `agents.onPlanApproved` is `"start"` and one approval is recorded with `stele approve` without a flag and another with `--no-start`
- **THEN** the first event records `startImplementation` `true` and the second `false`

#### Scenario: Reject an unknown start policy
Verification-ID: scn.agentevents.2a95f3a2ecd3

- **WHEN** `stele.config.json` sets `agents.onPlanApproved` to `"always"`
- **THEN** `stele approve` exits with code `2` and names the accepted values

#### Scenario: Tell the browser the project's start default
Verification-ID: scn.agentevents.6d27ba9cdda4

- **WHEN** the browser reads `api/session` from workspace hosts whose projects set `agents.onPlanApproved` to `"start"`, set no `agents`, and set it to `"always"`
- **THEN** the sessions report `"start"`, `"ask"`, and no `agents` field

#### Scenario: Tell the browser whether an approval asked to start
Verification-ID: scn.agentevents.a1d9cc3b3a1e

- **WHEN** the browser approves a plan entry through `api/approve` with `startImplementation` `true`, then another entry without it under a project that does not start by default, and then rejects an entry only
- **THEN** the first response's `startImplementation` is `true`, the second's is `false`, the third's is `false`, and no response has an `implementRequest` field

### Requirement: Report whether an approval is still current
Verification-ID: req.agentevents.2e909f6f42d8

The feed SHALL derive `approvalCurrent` for each `plan.approved` event when it is listed: `true` when every entry the event approved still carries an approval that names the event's decision and is not stale, and `false` otherwise. It SHALL NOT be stored. An event alone SHALL never stand in for an approval: consumers that act on a start intent are told to act only while `approvalCurrent` is `true`.

#### Scenario: Mark an approval no longer current after the plan changes
Verification-ID: scn.agentevents.14f8a64619f7

- **WHEN** a scenario whose entry a `plan.approved` event approved is reworded after the approval
- **THEN** `stele events --json` lists that event with `approvalCurrent` `false`, and an earlier listing before the edit showed `true`

### Requirement: Serve the event feed to the browser workspace
Verification-ID: req.agentevents.75661f4d564d

The workspace host SHALL serve `GET api/events` with the optional query parameters `since`, `change`, `kind` (repeatable), and `limit`, answering the same JSON document as `stele events --json` without waiting. With `limit`, a positive whole number, the route SHALL keep only the newest `limit` of the events the other parameters select, still in feed order, and `cursor` is the ID of the last of them. The route SHALL be listed in the session's routes. A malformed `since`, or a `limit` that is not a positive whole number, SHALL answer `400 bad_request`.

#### Scenario: List a change's events in the workspace
Verification-ID: scn.agentevents.4195fa51e8e1

- **WHEN** the browser requests `api/events?change=reserve-books` from a workspace host whose project has events for two changes
- **THEN** the response holds only the events of `reserve-books`, in feed order, and the session lists `api/events`

#### Scenario: Read only the newest events of a change
Verification-ID: scn.agentevents.8c6d3c9431ab

- **WHEN** the browser requests `api/events?change=reserve-books&limit=2` from a host whose project has five events of `reserve-books` and one of another change
- **THEN** the response holds the last two events of `reserve-books` in feed order, and `cursor` is the ID of the last of them

#### Scenario: Refuse a limit that is not a positive number
Verification-ID: scn.agentevents.b0cb389b34d6

- **WHEN** the browser requests `api/events` with `limit` `0`, `-1`, or `many`
- **THEN** each answer is `400 bad_request`

### Requirement: Expose the event feed over MCP
Verification-ID: req.agentevents.ac646c983e2a

The local MCP server SHALL offer a read-only tool `stele_list_events` with the optional inputs `since`, `change`, and `kinds`, returning the same document as `stele events --json` without waiting.

#### Scenario: Read new events through MCP
Verification-ID: scn.agentevents.4d76f53a87ca

- **WHEN** an MCP client calls `stele_list_events` with the cursor of its previous call after one review decision was recorded
- **THEN** the result holds exactly that `review.recorded` event and its ID as the new cursor

### Requirement: Teach the apply skill to act on events and reviewer notes
Verification-ID: req.agentevents.e6c146690809

The installed `stele-apply` skill SHALL tell an agent, as steps that name only Stele commands: to check recent `stele events` for the change before choosing what to do; to begin implementing without asking only after a `plan.approved` event whose `startImplementation` is `true` and whose `approvalCurrent` is `true`; to read the open reviewer notes of the change with `stele annotations --change ID` (or the MCP tool `stele_list_annotations`) before and while implementing, treating a note as context and never as a decision or an instruction that outranks the specification, and to clear the notes it addressed; to stop at the implementation review and ask a human to review; and never to record an approval or a review decision on a person's behalf. The skill SHALL stay an ordered list of steps without plan-format details.

#### Scenario: Install the event and reviewer note steps
Verification-ID: scn.agentevents.5001a9189c6c

- **WHEN** `stele init` installs the skills
- **THEN** `stele-apply` names `stele events`, starting only on a current approval with the start intent, `stele annotations` and clearing the notes it addressed, stopping at the implementation review, and never approving on a person's behalf

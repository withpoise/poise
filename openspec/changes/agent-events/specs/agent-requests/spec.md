<!-- stele: spec v1 -->
## Purpose

Let a person hand a coding agent a precise, validated task about a change, and let exactly one agent pick it up and answer it, without a request ever approving or signing off anything.

## ADDED Requirements

### Requirement: Create validated requests for an active change
Verification-ID: req.agentrequests.6cfc4dc7843e

A request SHALL be a JSON document `{ "schemaVersion": 1, "id", "change", "kind", "phase", "target", "note", "digest", "requester": { "via", "name", "login"? }, "createdAt" }` stored as canonical JSON in `openspec/changes/<change>/requests/<id>.json` and never rewritten. Its kind SHALL be one of:

- `fix-attention`: target `{ "kind": "attention", "code", "subject" }`, an attention item of the change's snapshot in that phase, identified by its code and target;
- `implement`: target `{ "kind": "requirement" | "scenario", "id" }` of the change, or `{ "kind": "change" }`;
- `address-review`: target `{ "kind": "review", "event" }`, the `review.recorded` event of a `changes-requested` decision of the change;
- `plan`: target `{ "kind": "change" }`.

Stele SHALL create a request only for an active change, only when its target resolves in the change's current snapshot of that phase, and only when `digest` equals that snapshot's digest; otherwise it SHALL write nothing and report the current digest or the unresolved target. The note SHALL be 1 to 4,000 characters of plain text. The request ID SHALL be formed like an event ID. Creating a request SHALL write a `request.created` event naming it, under the project mutation lock.

#### Scenario: Ask an agent to fix an attention item
Verification-ID: scn.agentrequests.5ff8e9bb77ed

- **WHEN** a reviewer in the browser workspace asks an agent to fix the `EVIDENCE_FAILED` attention item of scenario `S` of `reserve-books` at the displayed digest, with the note "The hold test fails when the last copy is on loan"
- **THEN** a `fix-attention` request file is written with that target, note, digest, and requester `local-review`, and a `request.created` event names it

#### Scenario: Refuse a request the human did not see
Verification-ID: scn.agentrequests.787641610ac1

- **WHEN** a request is created with a digest that is no longer current, and another names a scenario that the change does not declare
- **THEN** neither is written, the first reports the current digest, and the second names the unresolved target

### Requirement: Derive a request's state from its events
Verification-ID: req.agentrequests.9c9b60de33c1

A request's state SHALL be derived from its events, never stored in the request file: `open` after `request.created`, `claimed` after the first `request.claimed`, `done`, `declined`, or `blocked` after the `request.answered` of its claimant, and `withdrawn` after a `request.withdrawn` that its requester recorded while it was open or claimed. An open request SHALL be `stale` when its target no longer resolves in the change's current snapshot, when a newer review decision supersedes the review it addresses, when a `plan` request's change already has an approved plan, or when the change was archived. A claimed request SHALL never be stale. A digest that changed since the request was made SHALL NOT by itself make it stale; listings SHALL show whether the request's digest is still current.

#### Scenario: Follow a request through its states
Verification-ID: scn.agentrequests.b249dc4790f8

- **WHEN** a request is created, claimed by `claude-code`, and answered `blocked`
- **THEN** listing it after each step shows `open`, `claimed` with its claimant, and `blocked` with the answer

#### Scenario: Mark a request stale when its target is gone
Verification-ID: scn.agentrequests.1f3186bd49c7

- **WHEN** an open `fix-attention` request's attention item disappears after a fix, and a claimed request's target disappears too
- **THEN** the open request is listed `stale` and the claimed request stays `claimed`

### Requirement: Claim a request exactly once
Verification-ID: req.agentrequests.fe398d252be9

Claiming SHALL take the project mutation lock, derive the request's state, and record a `request.claimed` event with the claimant's name and provenance only when the request is `open`. A request that is claimed or answered SHALL be refused naming its claimant, and a stale request SHALL be refused naming why it is stale. Two concurrent claims of one request SHALL leave exactly one `request.claimed` event.

#### Scenario: Let only one of two agents claim a request
Verification-ID: scn.agentrequests.e55fe845c0cc

- **WHEN** two processes claim the same open request at the same time, as `claude-code` and `codex`
- **THEN** exactly one claim succeeds, one `request.claimed` event exists, and the other claim is refused naming the successful claimant

### Requirement: Answer a claimed request
Verification-ID: req.agentrequests.9f725f5aec04

Only the claimant SHALL answer a claimed request that was not withdrawn, once, with a state `done`, `declined`, or `blocked`, a summary of 1 to 4,000 characters of plain text, and optionally commits, each a full hexadecimal Git object name, and evidence IDs, each an evidence entry of the change's plan. The answer SHALL be recorded as a `request.answered` event. An answer by anyone else, a second answer, an unknown evidence ID, or a malformed commit SHALL be refused and write nothing.

#### Scenario: Answer a request with commits and evidence
Verification-ID: scn.agentrequests.cb44fe303a79

- **WHEN** the claimant answers `done` with a summary, one commit, and the evidence ID of the scenario's unit test
- **THEN** a `request.answered` event records them and the request is listed `done` with that answer

#### Scenario: Refuse an answer from someone else
Verification-ID: scn.agentrequests.e78978099a95

- **WHEN** `codex` answers a request that `claude-code` claimed, and `claude-code` answers with an evidence ID the plan does not have
- **THEN** both answers are refused and no event is written

### Requirement: Let the requester withdraw a request
Verification-ID: req.agentrequests.bdf673fbd51d

The person who created a request SHALL be able to withdraw it while it is `open`, `stale`, or `claimed`, which records a `request.withdrawn` event under the project mutation lock. Only the requester SHALL withdraw: the same reviewer name, and for a `remote-review` request also the same tailnet login. A withdrawn request SHALL NOT be claimed or answered, and a claim it ends SHALL no longer count as claimed. Withdrawing a request that is answered or already withdrawn, or withdrawing as someone else, SHALL be refused and write nothing.

#### Scenario: Withdraw a claimed request
Verification-ID: scn.agentrequests.ae45d4ff0239

- **WHEN** the reviewer who asked for a request withdraws it after `claude-code` claimed it, and `claude-code` then answers it
- **THEN** a `request.withdrawn` event is written, the request is listed `withdrawn`, and the answer is refused and writes nothing

#### Scenario: Refuse a withdrawal by someone else
Verification-ID: scn.agentrequests.2b4ba6d867c9

- **WHEN** another reviewer withdraws an open request, and the requester withdraws a request that is already `done`
- **THEN** both withdrawals are refused and no event is written

### Requirement: Never let a request approve or sign off
Verification-ID: req.agentrequests.5bc1972cfc53

No request operation SHALL write a plan approval, a review decision, a UI mapping approval, or an archive. While a request of a change is claimed, Stele SHALL apply the human-only approval rule of `"approval": {"agents": false}` to that change: it SHALL refuse every plan approval, review decision, UI mapping approval, and archive of the change that is recorded with `agent-confirmed` or `mcp-ui` provenance or from a command line whose input is not an interactive terminal, with a message that a human decides in an interactive terminal or the browser review. Decisions from an interactive terminal, `local-review`, and `remote-review` stay allowed. A `plan` request SHALL be answered `done` only when the change's proposal-stage check reports no finding other than unapproved plan entries, so planning ends at awaiting approval.

#### Scenario: Refuse an agent approval while a request is claimed
Verification-ID: scn.agentrequests.71defde4b418

- **WHEN** a request of `reserve-books` is claimed and an agent runs `stele approve --change reserve-books --confirmed-in-chat --expect-digest D`
- **THEN** the approval is refused, `linkage-plan.json` and `approval-log.json` are byte-identical, and no event is written, while the same approval from the browser review is recorded

#### Scenario: End a plan request at awaiting approval
Verification-ID: scn.agentrequests.85081fad4525

- **WHEN** the claimant of a `plan` request answers `done` once while a scenario has no evidence entry, and again after every scenario is planned and none is approved
- **THEN** the first answer is refused naming the missing entry, the second is accepted, and the plan has no approval

### Requirement: Open an implement request when an approval asks to start
Verification-ID: req.agentrequests.bd97175598f3

When a `plan.approved` event records a start-implementation intent of `true`, Stele SHALL, in the same locked mutation, create an `implement` request for the whole change, requested by the approver with the approval's provenance, at the digest the plan approval produced, with the note "Start implementation after plan approval", and its `request.created` event SHALL follow the `plan.approved` event. An approval without the intent SHALL create no request. The hosts' `api/approve` route SHALL answer the refreshed review snapshot with one added field, `implementRequest`: `{ "opened": true, "id" }` naming the request the approval opened, or `{ "opened": false }`, so a renderer does not have to infer it from the intent it sent. A refused approval SHALL answer without it.

#### Scenario: Open one implement request for a start approval
Verification-ID: scn.agentrequests.534c1b9aa143

- **WHEN** a plan is approved with the start intent, and later another plan entry of the same change is approved without it
- **THEN** exactly one open `implement` request targets the change, requested by the approver, and its creation follows the first `plan.approved` event in the feed

#### Scenario: Tell the browser which request an approval opened
Verification-ID: scn.agentrequests.161e21754a25
Verification-ID:

- **WHEN** the browser approves a plan entry through `api/approve` with `startImplementation` `true`, and a later entry without it
- **THEN** the first response's `implementRequest` is `{ "opened": true, "id" }` with the ID of the one open `implement` request, and the second response's is `{ "opened": false }`

### Requirement: Work with requests from the command line
Verification-ID: req.agentrequests.b1786bc6dbfe

`stele requests [--change ID] [--state STATE]... [--json]` SHALL list requests with their derived state, claimant, answer, and whether their digest is current. `stele requests create --change ID --phase PHASE --kind KIND --target TARGET --note TEXT --expect-digest DIGEST`, `stele requests claim ID --by NAME`, `stele requests answer ID --by NAME --state STATE --summary TEXT [--commit SHA]... [--evidence ID]...`, and `stele requests withdraw ID --by NAME` SHALL perform the operations above with provenance `cli`, and print the request with `--json`. A refusal SHALL exit with code `1` and an invalid invocation with code `2`.

#### Scenario: Claim and answer from the installed command
Verification-ID: scn.agentrequests.d6477aab1c2b

- **WHEN** the installed `stele` lists open requests, claims one as `claude-code`, and answers it `done`
- **THEN** each command exits with code `0` and the final listing shows the request `done` with the answer

### Requirement: Serve requests to the browser workspace
Verification-ID: req.agentrequests.9d7e3ab6aaa8

The workspace host SHALL serve `GET api/requests` with the optional query parameters `change` and `state`, answering the `stele requests --json` document, `POST api/requests` with `{ change, phase, kind, target, note, digest, reviewer }`, which creates a request whose requester is the host's actor: `local-review` with the given reviewer name, or `remote-review` with the reviewer and login the request's tailnet login maps to, and `POST api/requests/withdraw` with `{ request, reviewer }`, which withdraws a request for the same actor. `GET api/requests` also accepts `reviewer`, the name a local browser reviews as, defaulting to the project's Git user name and ignored by a remote host, which uses the identity its tailnet login maps to. Every request that these routes answer SHALL carry `canWithdraw`, `true` exactly when that viewer may withdraw it by the rule of the withdrawal requirement, so a renderer never compares names. The command line and MCP listings have no viewer and carry no `canWithdraw`. A remote request without a mapped login SHALL be refused with `403`, a stale digest SHALL answer `409` with the current digest, and an unresolved target `400 bad_request`. The routes SHALL be listed in the session's routes.

#### Scenario: Create a request through the remote workspace
Verification-ID: scn.agentrequests.2cc07808391c

- **WHEN** the browser posts a request through the remote origin with the tailnet login `sam@example.com`, which `review.remote.people` maps to "Sam Lee", and once with an unlisted login
- **THEN** the first request records requester `remote-review`, "Sam Lee", and the login, and the second is refused with `403` and writes nothing

#### Scenario: Tell each viewer which requests they may withdraw
Verification-ID: scn.agentrequests.be06f78bf578
Verification-ID:

- **WHEN** a local reviewer "Ada" lists the requests of a project that holds an open request she made, an open request "Ben" made, and a `done` request she made, and a remote viewer whose login maps to "Sam Lee" lists the requests of a project with an open request that login made and one made through another login that maps to the same name
- **THEN** Ada's listing marks `canWithdraw` `true`, `false`, and `false`, and the remote listing marks the request of that login `true` and the other `false`

### Requirement: Let agents list, claim, and answer requests over MCP
Verification-ID: req.agentrequests.8a78801ff686

The local MCP server SHALL offer `stele_list_requests` (read-only, with optional `change` and `states`), `stele_claim_request` (`request`, `claimant`), and `stele_answer_request` (`request`, `claimant`, `state`, `summary`, `commits`, `evidence`), each with provenance `mcp` and the rules above. The MCP server SHALL offer no tool that creates a request.

#### Scenario: Claim and answer a request through MCP
Verification-ID: scn.agentrequests.3f62b3a5f967

- **WHEN** an MCP client lists open requests, claims one, and answers it `declined` with a summary
- **THEN** the claim and answer events record provenance `mcp`, and the server's tool list contains no request creation tool

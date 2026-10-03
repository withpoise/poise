<!-- stele: spec v1 -->
# advisory-review Specification

## Purpose
Let a model-written advisory point reviewers at what deserves attention in a change, validated against a strict contract and its review snapshot, and kept out of every deterministic verdict and human decision.

## Requirements

### Requirement: Validate advisory assessments against their review snapshot
Verification-ID: req.advisoryreview.56e49150d91c

Stele SHALL accept an advisory assessment only as an AdvisoryV1 JSON document: `{ "schemaVersion": 1, "change", "phase", "inputDigest", "generatedAt", "generator": { "name", "model", "version"?, "requestedBy" }, "overview": { "summary", "focus", "impact"? }, "requirements": [{ "id", "impact", "reasons", "reviewFocus", "paths" }] }`, where `phase` is `plan` or `implementation`, `inputDigest` is the digest of the whole-change review snapshot of that phase that the assessment was produced for, and each `impact` is `high`, `moderate`, or `low`: a requirement's `impact` rates that requirement, and the optional `overview.impact` rates the change as a whole. Both are model-authored importance labels for a reviewer. Decoding SHALL be strict: an unknown field, a missing required field, or a wrong type is invalid. Stele SHALL validate that:

- `change` and `phase` name the change and phase being recorded;
- `overview.summary` is restricted Markdown version 1 (no links, images, raw HTML, tables, or footnotes) of at most 4,000 characters, and every other text (`overview.focus`, `reasons`, `reviewFocus`, and the generator fields) is a single line of plain text without control characters, within the documented limits on its length and count;
- every requirement `id` is a requirement of that snapshot and appears at most once; a requirement may be left unassessed;
- every path is repository-relative and clean, and is one of that snapshot's `changedFiles` for the implementation phase, or one of its present plan artifacts for the plan phase;
- the document is at most 256 KiB.

A validation failure SHALL list every problem as `{ "code", "message", "path"? }`, where `code` is a stable `ADVISORY_*` code, `message` is readable, and `path` is the problem's JSON location when it has one, and the assessment SHALL NOT be written.

#### Scenario: Accept a valid implementation advisory
Verification-ID: scn.advisoryreview.cf838173accd
- **WHEN** an advisory for the implementation phase of `checkout` rates one requirement of its current snapshot `high` with two reasons, a review focus, and a path among the snapshot's changed files, and leaves the other requirements unassessed
- **THEN** validation reports no problem

#### Scenario: Accept a change-level impact and reject an unknown one
Verification-ID: scn.advisoryreview.b038aed71ac3
- **WHEN** one advisory sets `overview.impact` to `moderate`, another leaves it out, and a third sets it to `critical`
- **THEN** the first two are valid, and the third is invalid with one problem at `overview.impact`

#### Scenario: Reject an advisory that does not match its snapshot or the contract
Verification-ID: scn.advisoryreview.72711f37dc9a
- **WHEN** an advisory names a requirement ID that is not in the snapshot, a path outside its changed files, a summary with a Markdown link and raw HTML, `schemaVersion` 2, an unknown field, and a reason longer than the limit
- **THEN** validation reports each problem as `{ code, message, path }` with its JSON location, and nothing is written

### Requirement: Store the latest advisory per change and phase
Verification-ID: req.advisoryreview.bb12b2919867

Stele SHALL store a recorded advisory in `openspec/changes/<change>/advisory/<phase>.json` as canonical JSON, replacing the previous advisory of that phase by writing a new file and renaming it into place, so a reader sees either the previous or the new advisory, never a partial one. Stele SHALL write only through the validation above. The advisory files SHALL move with the change when it is archived, as part of its history.

#### Scenario: Replace the previous advisory of a phase
Verification-ID: scn.advisoryreview.cae59cb56ace
- **WHEN** an implementation advisory is recorded for `checkout` that already has an implementation advisory and a plan advisory
- **THEN** `advisory/implementation.json` holds exactly the new advisory and `advisory/plan.json` is byte-identical

### Requirement: Show the advisory in review snapshots without reviewing it
Verification-ID: req.advisoryreview.7c019f15b49a

A review snapshot of a change SHALL carry the stored advisory of its phase, when one exists, as an `advisory` object, and SHALL omit the field when none exists. The object SHALL be `{ "state": "current" | "stale", ...AdvisoryV1 }`, the stored document's fields beside its state, or `{ "state": "invalid", "problems" }`. The state SHALL be `current` when the stored advisory's `inputDigest` equals the digest of the whole-change snapshot of that phase and it passes every validation against that snapshot; `stale` when it was produced for another digest and passes the validations that do not depend on a snapshot (schema, limits, text, and Markdown); and `invalid`, with the validation problems and none of the stored fields, when the stored file cannot be read or fails the validations that apply to it. A stale advisory SHALL still be shown, labelled stale. A focused snapshot SHALL carry the same advisory and state as the whole-change snapshot.

The `advisory` field SHALL be excluded from the snapshot digest. Files below a change's `advisory/` directory, active or archived, SHALL be excluded from the snapshot's reviewed input digest and from its `changedFiles`, so recording an advisory never changes the digest it is bound to. The snapshot `schemaVersion` SHALL stay `1`.

#### Scenario: Show a current advisory without changing the digest
Verification-ID: scn.advisoryreview.ec11b585655f
- **WHEN** the implementation snapshot of `checkout` is composed before and after an advisory for its digest is written to `advisory/implementation.json`, uncommitted
- **THEN** both snapshots have the same digest and `changedFiles`, and the second carries the advisory with state `current`

#### Scenario: Label an advisory stale after the change moves on
Verification-ID: scn.advisoryreview.858f23e41ef9
- **WHEN** a requirement's implementation changes after a current advisory was recorded
- **THEN** the snapshot digest changes and the snapshot still carries the advisory, with state `stale`

#### Scenario: Report an unreadable advisory as invalid
Verification-ID: scn.advisoryreview.a99a35bcf145
- **WHEN** `advisory/implementation.json` is not valid JSON, or carries the current digest and names a requirement the change does not have
- **THEN** the snapshot carries `advisory` with state `invalid` and the problems, and the rest of the snapshot is composed as without it

### Requirement: Keep advisories out of every verdict
Verification-ID: req.advisoryreview.007cb66c2a0b

An advisory is model-authored guidance for a human reviewer. It SHALL NOT change any verification result, diagnostic, exit code, review status, attention item, attention order, collection order, action, plan approval, human review state, pull request summary, or archive eligibility. An advisory file SHALL NOT count as an uncommitted path for archive eligibility. Stele SHALL run a model only through an advisory command that a person or agent explicitly invokes, and never as part of verification, review composition, or any other command.

#### Scenario: Leave verdicts unchanged by a high-impact advisory
Verification-ID: scn.advisoryreview.1fe66a0e51c0
- **WHEN** `checkout` is checked, reviewed, and assessed for archive eligibility with and without an uncommitted current advisory that rates every requirement `high`
- **THEN** the check diagnostics and exit code, the snapshot status, attention, and actions, and the archive eligibility and blockers are identical

### Requirement: Generate an advisory through a configured command
Verification-ID: req.advisoryreview.bbbd3f84f4c3

`stele.config.json` MAY declare `"advisory": { "command": [<argv>], "timeoutSeconds": <1-3600> }`, decoded strictly; the command is an argument vector run without a shell, and the timeout defaults to 300 seconds. `stele advise --change <change> --phase <phase> [--json]` SHALL compose the whole-change review snapshot of the phase, run the command from the project root with an input JSON on standard input, `{ "schemaVersion": 1, "change", "phase", "snapshot", "diffs" }`, and read an AdvisoryV1 document from standard output. For the implementation phase, `diffs` SHALL hold each changed file's unified diff against the same merge base as `changedFiles`, at most 64 KiB per file and 1 MiB in total, each marked `truncated` when cut; for the plan phase it SHALL be empty. `--print-input` SHALL print that input and run nothing.

Stele SHALL set `inputDigest` to the composed snapshot's digest, `generatedAt` to the time the command finished, and `generator.requestedBy` to `{ "via": "cli" }`, replacing any value the command wrote, then validate against the composed snapshot and store the advisory. A missing command, a command that cannot start, a non-zero exit, a timeout, more than 1 MiB of output, and output that fails validation SHALL each be reported with its reason and the end of the command's standard error, SHALL write nothing, and SHALL keep the previous advisory. Interrupting `stele advise` SHALL stop the command's process tree and write nothing. Only one advisory command SHALL run in a project at a time. Exit codes SHALL be `0` when stored, `1` when the command failed or its output was invalid, and `2` for usage errors and a missing command.

#### Scenario: Generate an advisory with a fake advisor
Verification-ID: scn.advisoryreview.9a7e88c61df3
- **WHEN** `stele advise --change checkout --phase implementation` runs a configured command that reads its input and prints an AdvisoryV1 document with a stale `inputDigest`
- **THEN** the command received the whole-change snapshot and the diffs of its changed files, and the stored advisory carries the snapshot's digest, a generation time, and `requestedBy` `cli`

#### Scenario: Report a failing, slow, or invalid advisor without writing
Verification-ID: scn.advisoryreview.88cb8719a7d7
- **WHEN** the configured command exits non-zero, outlives `timeoutSeconds`, or prints a document that names an unknown requirement, while an earlier advisory is stored
- **THEN** `stele advise` exits `1` naming the failure, the timeout, or the validation problems, the slow command's processes are stopped, and the earlier advisory is byte-identical

#### Scenario: Bound the advisor input
Verification-ID: scn.advisoryreview.05f91efabd4d
- **WHEN** a change has one changed file whose diff exceeds 64 KiB and enough other changed files to exceed 1 MiB of diffs
- **THEN** the input cuts that diff at 64 KiB, stops adding diff text at 1 MiB, and marks each cut or omitted diff `truncated`

### Requirement: Record an advisory produced elsewhere
Verification-ID: req.advisoryreview.e229d28ba99e

`stele advise --record <file> [--json]` SHALL record an AdvisoryV1 document produced outside Stele, such as by an agent from `stele advise --print-input`. Its `inputDigest` SHALL equal the current whole-change snapshot digest of its change and phase; otherwise Stele SHALL refuse it as stale and write nothing. Stele SHALL set `generatedAt` to the recording time and `generator.requestedBy` to `{ "via": "cli" }`, validate it against the current snapshot, and store it. The MCP server SHALL offer `stele_record_advisory` with `{ "change", "phase", "digest", "advisory" }`, which records the same way with `requestedBy` `{ "via": "mcp" }`, refuses a `digest` that is not current or an `advisory` whose `inputDigest` differs from it, and returns the refreshed advisory state. Recording an advisory SHALL NOT be subject to `approval.agents`, since it decides nothing.

#### Scenario: Record an agent's advisory at the current digest
Verification-ID: scn.advisoryreview.81c583302cd1
- **WHEN** an agent writes an advisory for the current implementation digest of `checkout` and runs `stele advise --record advisory.json`
- **THEN** it is stored with `requestedBy` `cli`, and the snapshot shows it as `current`

#### Scenario: Refuse a stale or invalid recorded advisory
Verification-ID: scn.advisoryreview.a77ed97c0111
- **WHEN** the recorded file names an earlier digest, or fails validation
- **THEN** `stele advise --record` exits `1` saying it is stale or listing the problems, and nothing is written

#### Scenario: Record an advisory through MCP
Verification-ID: scn.advisoryreview.804c31bb65d1
- **WHEN** an MCP client calls `stele_record_advisory` with the current digest and a valid advisory, and again with an earlier digest
- **THEN** the first call stores it with `requestedBy` `mcp` and returns state `current`, and the second fails with a stale-digest error and writes nothing

### Requirement: Serve advisories through the workspace host
Verification-ID: req.advisoryreview.9d98cccc0464

The workspace host SHALL serve `GET api/advisory?change=<change>&phase=<phase>` with the advisory object of the whole-change snapshot of that phase, exactly as the snapshot carries it, and SHALL answer `404` with code `unavailable` when the change has no stored advisory for that phase or is not an active change. It SHALL serve `POST api/advise` with the strictly decoded body `{ "change", "phase", "digest" }` by generating as `stele advise` does, recording `generator.requestedBy` as `{ "via": "local-review" }` or, for a request the host accepted as remote, `{ "via": "remote-review", "reviewer", "login" }`, and SHALL answer `200` with the stored advisory object. It SHALL answer a digest that is not current with `409` and code `stale` and the current digest; a generation already running in the project with `409` and code `busy`; no configured command, or a change that is not active, with `404` and code `unavailable`; a failing or timed-out generation with `422`, code `failed`, and the reason; and output that fails validation with `422`, code `invalid`, and its `problems`. Aborting the request SHALL stop the command and write nothing. Every refusal SHALL write nothing. Errors SHALL use the host's body `{ "error": { "code", "message" } }` with those extra fields. The routes SHALL keep every request guard of the host. The session's routes SHALL list `api/advisory`, and SHALL list `api/advise` only when an advisory command is configured. Only the workspace host serves these routes; the review host of `stele open --change` does not.

#### Scenario: Read and generate an advisory in the browser
Verification-ID: scn.advisoryreview.8696137208a6
- **WHEN** the browser posts `{ "change": "checkout", "phase": "implementation", "digest": <current digest> }` to `api/advise` on a host with a configured fake advisor, then reads `api/advisory`
- **THEN** both answer `200` with the same advisory object in state `current`, whose `requestedBy` is `local-review`, and the session lists `api/advise`

#### Scenario: Refuse stale, busy, unavailable, and failed generations
Verification-ID: scn.advisoryreview.31a82360948e
- **WHEN** the browser reads `api/advisory` for a phase without an advisory, posts an earlier digest, posts while another generation runs, posts to a host without an advisory command, or posts while the advisor exits non-zero
- **THEN** the host answers `404` `unavailable`, `409` `stale` with the current digest, `409` `busy`, `404` `unavailable` with `api/advise` absent from the session's routes, or `422` `failed`, and no advisory file changes

#### Scenario: Cancel a generation by aborting the request
Verification-ID: scn.advisoryreview.fff914192620
- **WHEN** the browser aborts a `POST api/advise` request while the advisor is still running
- **THEN** the advisor's processes stop and no advisory file changes

### Requirement: Document an example advisor without depending on a model
Verification-ID: req.advisoryreview.6287d0359205

Stele SHALL document an example advisor that runs the Claude Code CLI non-interactively (`claude -p` with a prompt file and JSON output), turns its reply into an AdvisoryV1 document, and fails with a non-zero exit and a message when the reply is not one. The example SHALL be shipped as documentation only: no Stele command, test gate, or default configuration SHALL require it, the Claude Code CLI, or any model.

#### Scenario: Run the example advisor through stele advise
Verification-ID: scn.advisoryreview.1ca678115fae
- **WHEN** the installed `stele` runs `stele advise` with the example advisor configured and a stand-in `claude` executable on `PATH` that answers with a JSON reply
- **THEN** the stand-in received the prompt file's instructions and the advisor input, and Stele stores a valid advisory

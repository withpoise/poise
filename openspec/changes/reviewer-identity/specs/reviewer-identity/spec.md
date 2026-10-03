<!-- stele: spec v1 -->
## Purpose

Let a host that is trusted by the project record a human's plan decision under that person's name, with how it was given, so that a human-only project accepts the person and still refuses agents, offline and deterministically.

## ADDED Requirements

### Requirement: Pin the hosts a project trusts
Verification-ID: req.revieweridentity.a49869a7ed5c
`stele.config.json` SHALL accept a top-level `decisionHosts` object that maps a host name to `{ "keys": [ { "id", "publicKey", "retired"? } ] }`. A host name SHALL be 1 to 63 lower-case letters, digits, and hyphens that starts with a letter. A key `id` SHALL be 1 to 63 characters of letters, digits, hyphens, and dots and SHALL be unique within its host, `publicKey` SHALL be the standard base64 encoding of a 32-byte ed25519 public key, and `retired` SHALL be a boolean that defaults to `false`. Any other shape, a host without keys, or an unknown field SHALL be a configuration error that names the host and field and exits with code `2`. A project without `decisionHosts` SHALL trust no host, and every other command SHALL behave as without the key.

#### Scenario: Reject an invalid host configuration
Verification-ID: scn.revieweridentity.f5fd77aea21e
- **WHEN** `decisionHosts` names a host with an upper-case name, a key that is not 32 bytes of base64, a duplicate key ID, or an unknown field
- **THEN** any command that reads the configuration exits with code `2` and the message names the host and the invalid field

#### Scenario: Keep projects without hosts unchanged
Verification-ID: scn.revieweridentity.fa415962d793
- **WHEN** a project has no `decisionHosts`
- **THEN** every command prints the same output and writes the same files as before this requirement, and `stele decide` refuses every statement because no host is pinned

### Requirement: Record a hosted decision from a signed statement
Verification-ID: req.revieweridentity.4c862fc4e232
`stele decide --change ID --statement FILE [--json] [--root PATH]` SHALL read an envelope `{ "statement", "signature" }` and record one plan decision with provenance `hosted`. The statement SHALL have `schemaVersion` `1`, `kind` `plan`, `host`, `keyId`, `ref` (the host's reference for this request), `person` (the host's reference for the person), `reviewer` (the person's name as one line of at most 200 characters, the Git name where the person has one), `issuedAt` (RFC 3339 in UTC), `change`, `reviewDigest` (the digest of the plan review the person saw), and the entries decided as `approve`, `reject`, and `skip` lists of evidence IDs or `all: true` to approve every pending or stale entry of that review, plus an optional `note` and an optional `startImplementation`. The `signature` SHALL be the standard base64 ed25519 signature over the canonical form of the statement, which is the statement's JSON canonicalized by RFC 8785 (JSON Canonicalization Scheme); the canonical form is recomputed from the parsed statement, so whitespace and key order in transit do not matter. The command SHALL verify the signature with a non-retired key of the pinned host, require `change` to equal `--change`, and then record the decision through the same decision service that every other surface uses, under the project mutation lock, bound to `reviewDigest`: the decision and each approval it writes SHALL record `via: hosted`, the `reviewer` as the approver, the UTC date of `issuedAt`, and a `host` object that holds the statement as signed and its signature, and its start intent and request SHALL be handled as for `stele approve`. The command SHALL need no network, no terminal, and no environment value, and the same statement over the same repository SHALL write the same bytes. It SHALL print what `stele approve` prints for a decision, or with `--json` the decision service's result, and exit `0`. An approval log that holds a `hosted` decision SHALL have `schemaVersion` `3`.

#### Scenario: Record a hosted approval
Verification-ID: scn.revieweridentity.3c493bd190db
- **WHEN** a pinned host's valid statement approves all pending entries of a change at the digest the person saw, and `stele decide` runs from a script without a terminal, once in process and once with the installed executable
- **THEN** each approved entry carries `via: hosted` and the reviewer's name, the log holds one decision whose `host` names the host, key, person, request, and signature, the log's `schemaVersion` is `3`, and the review digest printed afterwards is the digest the next review composes

#### Scenario: Record a hosted rejection and skip
Verification-ID: scn.revieweridentity.c4972f35f480
- **WHEN** a valid statement names one entry to approve, one to reject, and one to skip
- **THEN** one decision records the three outcomes, only the approved entry becomes approved, and the other two stay unapproved and are offered again

#### Scenario: Record a replayed statement once
Verification-ID: scn.revieweridentity.6e36cf59067c
- **WHEN** the same valid envelope is applied twice
- **THEN** the second run exits `0`, writes nothing, and says that the request `ref` of that host is already recorded and names the decision

### Requirement: Refuse what the statement does not prove
Verification-ID: req.revieweridentity.725566a8ba37
`stele decide` SHALL exit with code `2`, write no file, and name the reason when: the statement is malformed, has an unknown field, or has a `kind` other than `plan` (decision kinds other than plan are not supported yet); its `host` is not pinned or its `keyId` is not a key of that host or is retired; the signature is not valid for the canonical statement; `change` differs from `--change`; `reviewDigest` differs from the digest the review composes now, in which case the message SHALL name the current digest as `stele approve` does; a named entry is not a pending or stale entry of that review or is named twice; or `reviewer` is not a valid reviewer name. A project's other approval policy SHALL still apply to what is recorded, and a claimed request of the change SHALL NOT refuse a hosted decision, since a hosted decision is a person's and not an agent's.

#### Scenario: Refuse a statement the pinned key did not sign
Verification-ID: scn.revieweridentity.f2a7da1a6752
- **WHEN** a statement names a host that is not pinned, a key that is not that host's, a retired key, a valid signature from another key, or a statement altered by one character after signing
- **THEN** each exits with code `2`, writes no file, and the message names the reason

#### Scenario: Refuse a statement made at another digest
Verification-ID: scn.revieweridentity.c8810005eeb0
- **WHEN** the plan changed after the person saw the review, so the statement's `reviewDigest` is not the current digest
- **THEN** the command exits with code `2`, writes nothing, and names the current digest

#### Scenario: Refuse a decision kind that is not supported yet
Verification-ID: scn.revieweridentity.12ccc26b4ca5
- **WHEN** a correctly signed statement has `kind` `review`, `ui-mapping`, or `archive`
- **THEN** the command exits with code `2`, writes nothing, and says that only plan decisions are supported

### Requirement: Accept hosted decisions under the human-only policy and still refuse agents
Verification-ID: req.revieweridentity.a3681342f756
In a project that sets `"approval": { "agents": false }`, `stele decide` with a valid statement of a pinned host SHALL record the decision, and `stele approve --confirmed-in-chat`, a non-interactive `stele approve`, `stele ui approve`, and the MCP approval tool SHALL remain refused with their present messages. Verification of a change SHALL count a current approval recorded with `via: hosted`, in any project, only when the decision it names in the approval log beside the plan holds a statement and signature that verify against a key, retired or not, of a host pinned by the project, and whose `reviewDigest`, `reviewer`, and outcomes agree with the decision; otherwise it SHALL report `PLAN_APPROVAL_NOT_ALLOWED` and count the entry as unapproved. Verification SHALL read the log and the configuration only and use no network. The `via` value `hosted` SHALL be a valid provenance of an approval wherever the other values are.

#### Scenario: Accept a hosted decision in a human-only project
Verification-ID: scn.revieweridentity.316c3075d24f
- **WHEN** the project sets `"approval": { "agents": false }` and pins a host, and `stele decide` applies that host's valid statement, then proposal verification runs
- **THEN** the decision is recorded, the entries count as approved, and verification reports no `PLAN_UNAPPROVED` or `PLAN_APPROVAL_NOT_ALLOWED` for them

#### Scenario: Keep refusing agents in a human-only project
Verification-ID: scn.revieweridentity.8ad179733a31
- **WHEN** the project sets `"approval": { "agents": false }` and an agent runs `stele approve --confirmed-in-chat`, a non-interactive `stele approve --all --expect-digest`, or `stele decide` with a statement it signed with a key that is not pinned
- **THEN** each exits with code `2`, writes nothing, and the messages are those of the human-only policy and of the signature check

#### Scenario: Reject a hand-edited hosted approval
Verification-ID: scn.revieweridentity.32d78dbcb70c
- **WHEN** an approval in a plan is edited to `via: hosted`, or its decision in the log is edited, without a statement that verifies against a pinned key
- **THEN** verification reports `PLAN_APPROVAL_NOT_ALLOWED` for the entry and counts it as unapproved

#### Scenario: Follow key rotation
Verification-ID: scn.revieweridentity.80e5be730133
- **WHEN** a host's key is marked `retired` and a new key is added, and later the retired key is removed
- **THEN** statements signed with the retired key are refused and its earlier decisions still verify, and after the key is removed those earlier approvals are reported `PLAN_APPROVAL_NOT_ALLOWED`

### Requirement: Show how and by whom a decision was given
Verification-ID: req.revieweridentity.8f51a94c9c39
`stele approvals` and its `--json` document SHALL list a `hosted` decision with its `via`, `host` name, key ID, the host's person reference and request reference, and the reviewer, and the reviewer SHALL be the same string whichever surface recorded a person: `hosted` adds how and through which host, and never a second identity. The event a hosted decision writes SHALL have the actor `{ "via": "hosted", "name": <reviewer>, "host": <host name> }`, and event files and requests SHALL remain excluded from every digest and verdict as before. A decision's `via` and `host` SHALL be part of the content its decision ID covers, so an altered record is marked `altered`.

#### Scenario: List a hosted decision
Verification-ID: scn.revieweridentity.389a1c6e50d5
- **WHEN** `stele approvals --change ID --json` runs over a log with one hosted decision and one `local-review` decision by the same reviewer
- **THEN** both list the same reviewer name, the hosted one lists `via` `hosted` with its host, key, person, and request, and the other lists `local-review` with no host

#### Scenario: Name the host in the event
Verification-ID: scn.revieweridentity.e4fcb1955c06
- **WHEN** a hosted plan approval is recorded
- **THEN** its `plan.approved` event has the actor `via` `hosted`, the reviewer's name, and the host name, and no digest, verdict, or archive eligibility changes because of the event

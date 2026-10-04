<!-- stele: spec v1 -->
## Purpose

Record who made a decision and how in three human-facing ways, so that a person is the same reviewer in any review UI or terminal, a human-only project accepts people and refuses agents, and a service such as Stele Cloud can record a person's decision through core deterministically.

## ADDED Requirements

### Requirement: Record who decided and how with three provenance values
Verification-ID: req.revieweridentity.a280f1d17867
Every decision that Stele records, whether a plan decision, a UI mapping decision, an implementation or plan review decision, or an archive, SHALL name the person: `reviewer`, the name as one line of at most 200 characters, and, only where the surface knows them, `email` and `login`, where `login` is a GitHub login and nothing else. It SHALL record how with exactly one `via` of `ui`, `cli`, or `agent-confirmed`. `ui` SHALL mean that a person decided in a review UI: the browser review of `stele open` through its local or its remote origin, the MCP review UI, or a service that passes the person's decision to Stele. `cli` SHALL mean a decision at a terminal or by its flags, and `agent-confirmed` that an agent recorded a confirmation a human gave in conversation. The email SHALL be Git's `user.email` for a decision at a terminal or in the local browser review when `--by` or a mapped name does not replace the Git identity, the mapped person's email for a remote request when `review.remote.people` gives one, and what the statement gives for a service; it SHALL be absent when unknown. A request through the remote origin SHALL be attributed to the person that `review.remote.people` maps its Tailscale identity to, whose value is a name or `{ "name", "email"? }`; the Tailscale identity SHALL be used only for that lookup and SHALL NOT be recorded in any decision, event, or audit output. The values SHALL be defined in one list, and a value outside it SHALL be refused. An approval log that holds a decision with `email`, `requestRef`, or `proof` SHALL have `schemaVersion` `3`.

#### Scenario: Record a decision made in a review UI as ui
Verification-ID: scn.revieweridentity.85657a6f1d26
- **WHEN** a person approves plan entries in the local browser review, through the remote origin as a mapped person, and in the MCP review UI
- **THEN** each decision records `via: ui` and the person's name, the remote decision records the mapped name and email and no Tailscale identity, none records `local-review`, `remote-review`, or `mcp-ui`, and a log holding an email has `schemaVersion` `3`

#### Scenario: Keep recording cli and agent-confirmed as they are
Verification-ID: scn.revieweridentity.3c35fa57522c
- **WHEN** a person approves in a terminal and an agent records a confirmation with `--confirmed-in-chat`
- **THEN** the decisions record `via: cli` and `via: agent-confirmed` with the names they recorded before, and nothing else about the approval changes

### Requirement: Read earlier provenance values as ui
Verification-ID: req.revieweridentity.bfc7f72e8708
Wherever Stele shows, compares, or decides on a decision's `via`, that is verification, the approvals audit and its JSON, events, review and archive records, the workspace host's answers, and review snapshots, it SHALL read the stored values `local-review`, `remote-review`, and `mcp-ui` as `ui`, and it SHALL NOT present the Tailscale login that an earlier `remote-review` record stored as the person's `login`, or anywhere else. It SHALL NOT rewrite any stored file for this. A decision's ID SHALL keep covering the content as stored, so an earlier decision is not reported as altered. A review snapshot's approval records SHALL present `ui` for them, and the snapshot digest SHALL cover what the snapshot presents.

#### Scenario: Read earlier records as ui without rewriting them
Verification-ID: scn.revieweridentity.69fcba177d41
- **WHEN** a plan whose approvals and log were recorded `local-review`, `remote-review`, and `mcp-ui` is verified, audited, and reviewed
- **THEN** every surface shows `ui` and none shows a Tailscale login as a login, the files are byte-identical afterwards, and no decision is reported as altered

#### Scenario: Refuse an unknown provenance as before
Verification-ID: scn.revieweridentity.159803d3005f
- **WHEN** an approval records a `via` that is not in the list and is not one of the three earlier values
- **THEN** verification reports it as invalid evidence, as it does for a value it does not know today

### Requirement: Accept ui and cli and refuse agent-confirmed in human-only projects
Verification-ID: req.revieweridentity.c4b102a0cec0
In a project that sets `"approval": { "agents": false }`, a decision with `via: ui` or `via: cli` SHALL be accepted, and an approval with `via: agent-confirmed` SHALL still be reported `PLAN_APPROVAL_NOT_ALLOWED` and counted as unapproved. The refusals of `--confirmed-in-chat`, of a non-interactive `stele approve`, of `stele ui approve`, and of the MCP approval tool SHALL stay as they are, with their present messages, because none of those shows that a person made the call. While a request of a change is claimed, the same refusals SHALL apply to the same paths, decided by the surface and not by the `via` value.

#### Scenario: Accept ui and cli decisions in a human-only project
Verification-ID: scn.revieweridentity.5a7c8436b3eb
- **WHEN** the project sets `"approval": { "agents": false }` and a person approves in a terminal and, separately, in the browser review, then verification runs
- **THEN** both decisions are recorded, and verification reports no `PLAN_APPROVAL_NOT_ALLOWED` for them

#### Scenario: Keep refusing agent-confirmed and the MCP tool
Verification-ID: scn.revieweridentity.89243ea14fdd
- **WHEN** the project sets `"approval": { "agents": false }` and `stele approve --confirmed-in-chat` and the MCP approval tool are used
- **THEN** each approves nothing and exits or answers with the present refusal message

### Requirement: Record a service's ui decision with stele decide
Verification-ID: req.revieweridentity.a086bc7dd8dd
`stele decide --change ID --statement FILE [--json] [--root PATH]` SHALL read an envelope `{ "statement", "proof"? }` and record one plan decision with `via: ui`. The statement SHALL have `schemaVersion` `1`, `kind` `plan`, `change`, `reviewDigest` (the digest of the review the person saw), `reviewer` as `{ "name", "email"?, "login"? }`, `date` (`YYYY-MM-DD`), `requestRef` (the service's reference for this request, 1 to 200 characters), the entries decided as `approve`, `reject`, and `skip` lists of evidence IDs in ascending order, and an optional `note`, and SHALL have no other field. The command SHALL record the decision through the same decision service that every other surface uses, under the project mutation lock and bound to `reviewDigest`, with the name, email, and login as given and the `requestRef`. It SHALL need no network, no terminal, and no environment value, and the same envelope over the same repository SHALL write the same bytes. It SHALL print what `stele approve` prints for a decision, or with `--json` the decision service's result, and exit `0`. When the log already holds a decision with that `requestRef`, it SHALL write nothing, say so naming the decision, and exit `0`. It SHALL exit with code `2`, write nothing, and name the reason when the statement is malformed or has another `kind`, `change` differs from `--change`, `reviewDigest` differs from the digest the review composes now (the message naming the current digest), a named entry is not a pending or stale entry of that review or is named twice, or the reviewer name is not valid. Decision kinds other than `plan` are not supported by `stele decide` yet.

#### Scenario: Record a decision for a person without a Git account
Verification-ID: scn.revieweridentity.5d2815823b8c
- **WHEN** a statement with a name, an email, and a login, and one entry to approve, one to reject, and one to skip, is applied from a script without a terminal, in process and with the installed executable, in a project that pins no key
- **THEN** the decision records `via: ui` with that name, email, login, and request reference and the three outcomes, only the approved entry becomes approved, and the review digest printed afterwards is the digest the next review composes

#### Scenario: Record a repeated request once
Verification-ID: scn.revieweridentity.b8b7f1db5bfe
- **WHEN** the same envelope is applied twice
- **THEN** the second run exits `0`, writes nothing, and names the decision that already holds the request reference

#### Scenario: Refuse a statement that no longer applies
Verification-ID: scn.revieweridentity.6af7917f3feb
- **WHEN** the plan changed after the person saw the review, or the statement has a `kind` other than `plan`, or names an entry that is not pending
- **THEN** the command exits with code `2`, writes nothing, names the reason, and for a changed plan names the current digest

### Requirement: Accept an optional proof and require it in human-only projects
Verification-ID: req.revieweridentity.da18f5a3e03c
`stele.config.json` SHALL accept a top-level `decisionKeys` list of `{ "id", "publicKey", "retired"? }`, where `id` is 1 to 63 characters of letters, digits, hyphens, and dots and unique, `publicKey` is the standard base64 encoding of a 32-byte ed25519 public key, and `retired` is a boolean that defaults to `false`; any other shape or field SHALL be a configuration error that names the key and exits with code `2`. An envelope's `proof` SHALL be `{ "keyId", "signature" }`, where the signature is the standard base64 ed25519 signature over the RFC 8785 canonical form of the statement. A proof SHALL be valid when `keyId` names a non-retired pinned key and the signature verifies. A present proof that is not valid SHALL be refused with exit code `2` in every project. In a project that sets `"approval": { "agents": false }`, `stele decide` SHALL also refuse an envelope without a valid proof. A valid proof SHALL be recorded on the decision as `proof: { keyId, signature }`, which together with the decision's own fields (the change, the digest, the person, the date, the request reference, and the outcomes by entry) is everything needed to verify it again. The record SHALL show no other difference, and the reviewer SHALL see no proof. A project without `decisionKeys` SHALL behave as before for every command except `stele decide`.

#### Scenario: Require a valid proof in a human-only project
Verification-ID: scn.revieweridentity.00b2bc0bf4c0
- **WHEN** the project sets `"approval": { "agents": false }` and pins a key, and `stele decide` runs with no proof, a signature from another key, a retired key, an unpinned key ID, or a statement altered by one character after signing
- **THEN** each exits with code `2`, writes no file, and names the reason, while the same statement with a valid proof is recorded `via: ui` with its `proof`

#### Scenario: Refuse a wrong proof outside human-only projects too
Verification-ID: scn.revieweridentity.eb2033585e3f
- **WHEN** the project does not set `"approval": { "agents": false }` and an envelope carries a proof that does not verify
- **THEN** the command exits with code `2` and writes nothing, and the same envelope without a proof is recorded `via: ui`

#### Scenario: Reject an invalid key configuration
Verification-ID: scn.revieweridentity.07a49b322a7a
- **WHEN** `decisionKeys` has a key that is not 32 bytes of base64, a duplicate ID, an invalid ID, or an unknown field
- **THEN** any command that reads the configuration exits with code `2` and the message names the key

#### Scenario: Keep projects without keys unchanged
Verification-ID: scn.revieweridentity.0e01ef4b7d82
- **WHEN** a project has no `decisionKeys`
- **THEN** every command except `stele decide` prints the same output and writes the same files as without this requirement, and in a human-only project `stele decide` refuses every envelope for want of a proof

### Requirement: Show who decided, how, and the proof
Verification-ID: req.revieweridentity.a733ee109dcd
`stele approvals` and its `--json` document SHALL list each decision with its `reviewer`, `email` and GitHub `login` when recorded, its `via` as one of the three values, its request reference when recorded, and, when it has a `proof`, the key ID and whether the proof verifies against the project's current `decisionKeys` (`valid`, or `invalid` with the key unknown, retired, or the signature failing). The event a decision writes SHALL have an actor with the same `via`, the reviewer's name, and the GitHub login when recorded. Event files and requests SHALL remain excluded from every digest and verdict.

#### Scenario: List who decided and how with the proof
Verification-ID: scn.revieweridentity.d8c4b75083a6
- **WHEN** `stele approvals --change ID --json` runs over a log with a terminal decision, a browser decision recorded `local-review` before this change, and a service decision with a valid proof
- **THEN** the three list their reviewers, `via` `cli`, `ui`, and `ui`, and only the third lists a proof with its key ID and `valid`

#### Scenario: Name the person and how in the event
Verification-ID: scn.revieweridentity.648f9ccc19dd
- **WHEN** a service's plan approval is recorded
- **THEN** its `plan.approved` event has the actor `via` `ui`, the reviewer's name, and the GitHub login when given, and no digest, verdict, or archive eligibility changes because of the event

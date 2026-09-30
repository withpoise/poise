<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Record and enforce approvals
Verification-ID: req.verificationstrategy.c09342159cf0

An approval record SHALL hold:

- the approver, by default `git config user.name`;
- the approval date;
- a digest of the approved entry together with its whitespace-normalized scenario text;
- `via`, with the value `cli`, `agent-confirmed`, `mcp-ui`, or `local-review`;
- optionally the revision the entry was approved at.

A shared approval service SHALL validate the selected evidence entries, reviewer, current digest, and scope before writing records atomically. The `stele approve` command SHALL use that service:

- In an interactive terminal, it reviews each selected entry and asks approve, reject, or skip. For each entry it shows the scenario text, level, rationale, and advisory placement.
- `--all --yes` approves every pending entry without prompts.
- `--confirmed-in-chat` records a confirmation that a human gave in an agent conversation, with `via: agent-confirmed`.

The MCP review approval tool SHALL use the same service, require explicit selected entry IDs and the current review digest, and record `via: mcp-ui` only after a reviewer invokes an approval action. The local browser review host SHALL use the same service with the same requirements and record `via: local-review`. Proposed verification entries shown in a plan review are suggestions until that action records them. Without an interactive terminal, `--confirmed-in-chat`, `--yes`, or an explicit valid MCP or local review approval call, Stele SHALL approve nothing. Proposal and implementation verification SHALL accept an approval recorded with any of these `via` values, SHALL reject any other value, and SHALL fail for entries that are unapproved or whose digest no longer matches.

#### Scenario: Report unapproved entries
Verification-ID: scn.verificationstrategy.7efc234ae03e

- **WHEN** a v2 plan contains an evidence entry without an approval record
- **THEN** proposal verification fails with `PLAN_UNAPPROVED` naming that entry

#### Scenario: Report entries changed since approval
Verification-ID: scn.verificationstrategy.9f94fdeabd16

- **WHEN** an approved entry's level or rationale, or the wording of its scenario, changes after approval, while another scenario only changes whitespace
- **THEN** proposal verification fails with `PLAN_APPROVAL_STALE` for the first entry, and the whitespace-only change keeps its approval

#### Scenario: Approve entries from the command line
Verification-ID: scn.verificationstrategy.122427afc2f9

- **WHEN** `stele approve --change <change>` runs in an interactive terminal and the reviewer approves one entry, rejects one, and skips one
- **THEN** only the approved entry gets a record with the approver, date, digest, and `via: cli`, the other entries stay unapproved, and running the command again asks only about entries that are still pending or stale

#### Scenario: Record a confirmation given in the conversation
Verification-ID: scn.verificationstrategy.1eaf664142c0

- **WHEN** an agent runs `stele approve --change <change> --confirmed-in-chat` after the human explicitly confirmed the levels it showed
- **THEN** every pending or stale entry of the change is approved with `via: agent-confirmed`, and the output names each approved entry

#### Scenario: Record explicit MCP approval
Verification-ID: scn.verificationstrategy.2a32cdda489a

- **WHEN** the MCP review interface submits selected pending evidence IDs, a reviewer, and the current review digest after its Approve plan action
- **THEN** the shared approval service records only those entries with `via: mcp-ui` and returns their updated approval state

#### Scenario: Reject stale MCP approval atomically
Verification-ID: scn.verificationstrategy.4988ab3ffb31

- **WHEN** any selected entry or scenario changes after the displayed MCP snapshot was composed
- **THEN** no selected entry is approved and the response identifies the stale snapshot

#### Scenario: Refuse silent approval
Verification-ID: scn.verificationstrategy.4e5b236cc0c8

- **WHEN** `stele approve` runs without an interactive terminal and without `--confirmed-in-chat` or `--all --yes`
- **THEN** it approves nothing, exits with code `2`, and explains how to confirm approvals

#### Scenario: Verify approvals of every recorded provenance
Verification-ID: scn.verificationstrategy.09bee2a82cfa
- **WHEN** a plan has current approvals recorded with `via` values `cli`, `agent-confirmed`, `mcp-ui`, and `local-review`, and another plan has an approval with `via: email`
- **THEN** proposal verification of the first plan reports no `PLAN_EVIDENCE_INVALID` and no `PLAN_UNAPPROVED`, and the second fails with `PLAN_EVIDENCE_INVALID` naming the entry

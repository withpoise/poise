<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Guide planning and approval with the stele-plan skill
Verification-ID: req.verificationstrategy.ace39f5009c6

The `stele-plan` reference skill SHALL:

- define the three levels by what a test reaches;
- have the agent propose one or more levels per scenario, with a rationale that names the risk and why that level is the lowest convincing one;
- have the agent suggest advisory placement from the project's `AGENTS.md`, `CLAUDE.md`, skills, and existing layout;
- describe the v2 plan format, including targets and targeted evidence IDs;
- explain targets: that behavior differences belong in the specification, as separate scenarios narrowed with `Targets:` under one shared requirement, and testing differences belong in the plan, as evidence levels per target;
- give a short worked example of each of the three target patterns: replicas (the same behavior built for several targets, each needing its own evidence), split (requirements divided by responsibility with `Targets:`, and a contract requirement that lists both sides, each proving its own side), and journey (an end-to-end flow narrowed to a `system` target);
- name `linkage-plan.json` as the only place where the change records its evidence entries and their approval, and let `design.md` discuss verification strategy only where it explains a design decision, without a verification table, a copy of the entries, or an approval state.

It SHALL also describe the apply-time approval step:

1. Run `stele approve --show` and show every pending or stale entry (scenario, level, why, and for a stale entry what changed) in the conversation, together with the review digest it printed. For a plan of more than 20 pending or stale entries, run `stele approve --show --group requirement` instead, show its overview, every stale entry with what changed, and the digest, and offer the human the grouped terminal review (`stele approve --group requirement`) or the browser review.
2. Ask "Approve these levels and start implementing?", or for a large plan which groups to approve.
3. Only after an explicit yes, run one `stele approve --confirmed-in-chat --expect-digest <digest>` with the digest that was shown, narrowed with `--requirement`, `--capability`, `--level`, or `--target` to what the human approved, and with `--skip` for each entry they left out.
4. Ask for UI mapping approval separately: run `stele ui approve --show`, show its scopes and digest, and only after an explicit yes run `stele ui approve --confirmed-in-chat --expect-digest <digest>`.
5. When Stele refuses because the project requires a human to approve, ask the human to approve in a terminal or the browser review, wait, and check again; never work around the refusal.
6. Otherwise, revise the plan with the update-change workflow and ask again.
7. Never approve silently.

The approval step SHALL NOT ask the agent to record the approval anywhere other than through `stele approve`.

#### Scenario: Install planning guidance
Verification-ID: scn.verificationstrategy.f60e81cbfa96

- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill contains the level definitions, the per-scenario rationale rule, the instruction to read project conventions for advisory placement, and the v2 plan format

#### Scenario: Install guidance for targets
Verification-ID: scn.verificationstrategy.1ca6af4620e9
- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill explains where behavior and testing differences between targets belong, the targeted evidence ID form, and a worked example of the replica, split, and journey patterns

#### Scenario: Describe the conversational approval step
Verification-ID: scn.verificationstrategy.17786fd23375

- **WHEN** an agent reads the `stele-plan` skill at the start of applying a change
- **THEN** the skill tells it to show the pending levels from `stele approve --show`, or for a large plan the overview from `stele approve --show --group requirement`, with their digest, ask the approval question, run one `stele approve --confirmed-in-chat --expect-digest` with that digest, narrowed to the approved groups and skipping what the human left out, only after an explicit yes, ask for UI mappings separately through `stele ui approve --show` and `stele ui approve --confirmed-in-chat --expect-digest`, hand the approval to the human when the project requires human approval, revise through update-change otherwise, and never approve silently

#### Scenario: Keep project placement skills
Verification-ID: scn.verificationstrategy.9dad8263a6c0

- **WHEN** a project has its own placement skill beside `stele-plan` and `stele init` runs again
- **THEN** the project skill and the existing Stele skills are left unchanged

#### Scenario: Keep the plan out of the design
Verification-ID: scn.verificationstrategy.4377fdfc72bc
- **WHEN** `stele init` installs the `stele-plan` skill and an agent reads its plan and approval sections
- **THEN** the skill names `linkage-plan.json` as the only record of evidence entries and their approval, allows verification strategy in `design.md` only where it explains a design decision, and asks for no verification table in `design.md` and no marking of a design table as approved

### Requirement: Record and enforce approvals
Verification-ID: req.verificationstrategy.c09342159cf0

An approval record SHALL hold:

- the approver, by default `git config user.name`;
- the approval date;
- a digest of the approved entry together with its whitespace-normalized scenario text;
- `via`, with the value `cli`, `agent-confirmed`, `mcp-ui`, `local-review`, or `remote-review`;
- optionally the revision the entry was approved at.

A shared approval service SHALL validate the selected evidence entries, reviewer, current digest, and scope before writing records atomically. The `stele approve` command SHALL use that service:

- In an interactive terminal, it reviews each selected entry and asks approve, reject, or skip. For each entry it shows the scenario text, level, rationale, and advisory placement.
- `--all --yes` approves every pending entry without prompts.
- `--confirmed-in-chat --expect-digest DIGEST` records a confirmation that a human gave in an agent conversation about the entries shown with that review digest, with `via: agent-confirmed`. Without `--expect-digest`, `--confirmed-in-chat` SHALL approve nothing, exit `2`, and name `stele approve --show`, which prints the digest.

The MCP review approval tool SHALL use the same service, require explicit selected entry IDs and the current review digest, and record `via: mcp-ui` only after a reviewer invokes an approval action. The local browser review host SHALL use the same service with the same requirements and record `via: local-review`, or `via: remote-review` for a request it accepted as remote. Proposed verification entries shown in a plan review are suggestions until that action records them. Without an interactive terminal, `--confirmed-in-chat` with a digest, `--yes`, `--expect-digest`, or an explicit valid MCP or review host approval call, Stele SHALL approve nothing. Proposal and implementation verification SHALL accept an approval recorded with any of these `via` values, SHALL reject any other value, and SHALL fail for entries that are unapproved or whose digest no longer matches.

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

- **WHEN** an agent runs `stele approve --change <change> --confirmed-in-chat --expect-digest <digest>` with the digest of the summary it showed, after the human explicitly confirmed the levels
- **THEN** every pending or stale entry of the change is approved with `via: agent-confirmed`, and the output names each approved entry

#### Scenario: Refuse a conversational confirmation without the shown digest
Verification-ID: scn.verificationstrategy.e7777aae3ad8

- **WHEN** an agent runs `stele approve --change <change> --confirmed-in-chat` without `--expect-digest`
- **THEN** it approves nothing, exits with code `2`, writes no plan or log file, and names `stele approve --show` and `--expect-digest`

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

- **WHEN** `stele approve` runs without an interactive terminal and without `--confirmed-in-chat`, `--all --yes`, or `--all --expect-digest`
- **THEN** it approves nothing, exits with code `2`, and explains how to confirm approvals

#### Scenario: Verify approvals of every recorded provenance
Verification-ID: scn.verificationstrategy.09bee2a82cfa

- **WHEN** a plan has current approvals recorded with `via` values `cli`, `agent-confirmed`, `mcp-ui`, and `local-review`, and another plan has an approval with `via: email`
- **THEN** proposal verification of the first plan reports no `PLAN_EVIDENCE_INVALID` and no `PLAN_UNAPPROVED`, and the second fails with `PLAN_EVIDENCE_INVALID` naming the entry

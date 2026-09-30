<!-- stele: spec v1 -->
## Purpose

Let a human approve a whole verification plan, or any part of it, after viewing it, as one recorded and attributed decision bound to exactly what was shown, and let a project require that only humans approve.

## ADDED Requirements

### Requirement: Record every plan approval as one digest-bound decision
Verification-ID: req.planapproval.0c97d5755ec9

Every plan approval SHALL go through one shared decision service, whether it comes from `stele approve`, the MCP `stele_approve_plan` tool, or the local review host. A decision request SHALL name the scope, the optional focused selection, the digest of the review the reviewer was shown (the plan review for a change, the implementation review for the current specifications), the reviewer, the provenance (`via`), and the entries decided: explicit evidence IDs to approve, or every pending or stale entry of the shown review that its filters select, and optionally explicit IDs to reject or skip.

Under the project mutation lock, the service SHALL compose the review again and SHALL write nothing and report the current digest when that digest differs from the one shown. It SHALL write nothing when a named entry is not pending or stale in the shown review, is named twice, or is named with two outcomes. Otherwise it SHALL write, in one step:

- for each approved entry, an approval record as today, which also names the decision;
- one decision record, appended to `approval-log.json` beside the plan the entries belong to.

A decision record SHALL hold an ID that is the digest of its own content, the reviewer, the date, `via`, the revision when there is one, the scope and selection, the review digest, an optional note, and every decided entry with its outcome (`approved`, `rejected`, or `skipped`), its approval digest, and the level, target, rationale, and whitespace-normalized scenario wording the reviewer saw. Only Stele SHALL write the log; a malformed log or one with an unknown schema version SHALL make a decision fail and SHALL never be replaced. A request that decides nothing SHALL write nothing. Approval records and verification of approvals SHALL otherwise stay as they are: an approval is current while its digest matches the entry and scenario.

#### Scenario: Approve every shown entry as one decision
Verification-ID: scn.planapproval.103dceec6e3c

- **WHEN** a reviewer approves every pending and stale entry of a change's plan review with the digest of that review
- **THEN** every entry gets a current approval record naming the same decision, `approval-log.json` holds one decision with the reviewer, date, `via`, review digest, and each entry's ID, outcome `approved`, approval digest, and shown content, the decision ID matches its content, and proposal verification reports no `PLAN_UNAPPROVED`

#### Scenario: Refuse a decision on a plan that changed since it was shown
Verification-ID: scn.planapproval.16f4bd50c8df

- **WHEN** after the review was shown, one entry's rationale is edited and a new entry is added, and the reviewer then approves every shown entry with the earlier digest
- **THEN** no approval or decision is written, the refusal names the current digest, and the new entry was never approved

#### Scenario: Record decisions from every approval surface
Verification-ID: scn.planapproval.8188f186ddb0

- **WHEN** one entry is approved through `stele approve --confirmed-in-chat` and another through the MCP `stele_approve_plan` tool
- **THEN** each approval names its own decision, and the log holds one decision with `via: agent-confirmed` and one with `via: mcp-ui`, each listing only its entry

### Requirement: Summarize and approve a plan in bulk from the terminal
Verification-ID: req.planapproval.6a6a86f7f8e4

`stele approve --show` SHALL print, for the selected scope and filters, a summary of the pending and stale entries: counts by state and by level; the entries grouped by capability, requirement, and scenario, with each scenario's title and wording and each entry's ID, state, level, target, rationale, and advisory placement; the review digest; and the command that approves exactly what was shown. It SHALL write nothing and SHALL work without an interactive terminal.

`stele approve --all` in an interactive terminal SHALL print the same summary and ask once whether to approve every entry shown, and record one decision with `via: cli` only after a yes. `stele approve --all --expect-digest DIGEST` SHALL approve every entry the summary with that digest showed, with `via: cli`, without prompting. `--expect-digest` SHALL also be accepted with `--all --yes` and `--confirmed-in-chat`; without it, those modes bind the decision to the review as composed when the command starts. The interactive per-entry review SHALL record its approvals, rejections, and skips as one decision when it ends.

#### Scenario: Summarize pending entries without deciding
Verification-ID: scn.planapproval.7bfced354321

- **WHEN** `stele approve --change <change> --show` runs without an interactive terminal on a plan with unapproved and stale entries of two levels over two requirements
- **THEN** it exits `0`, prints the counts, every pending and stale entry grouped by capability, requirement, and scenario with its level, rationale, and scenario wording, the review digest, and the approving command, and no plan or log file changes

#### Scenario: Approve every shown entry after one question
Verification-ID: scn.planapproval.4bd87ef34680

- **WHEN** `stele approve --change <change> --all` runs in an interactive terminal and the reviewer answers yes after the summary
- **THEN** every entry the summary listed is approved in one decision with `via: cli`, and answering no instead approves nothing

#### Scenario: Approve exactly what the summary showed
Verification-ID: scn.planapproval.f73750782b1f

- **WHEN** the installed `stele approve --change <change> --show` prints a digest and `stele approve --change <change> --all --expect-digest <that digest>` runs next, and in a second project a scenario is reworded between the two commands
- **THEN** the first project's entries are all approved in one decision and its proposal verification reports no `PLAN_UNAPPROVED`, and in the second project the command exits `2` naming the current digest and writes nothing

### Requirement: Approve part of a plan with explicit skips
Verification-ID: req.planapproval.524b803089d8

`--skip ID` SHALL leave the named pending or stale entry out of a bulk decision and record it in the decision with outcome `skipped`; `--skip` SHALL require `--all` or `--confirmed-in-chat`, and naming an entry the decision does not select SHALL write nothing. `--requirement ID` and `--level LEVEL`, each repeatable, SHALL narrow the entries a decision selects, together with `--scenario` and `--evidence`. A skipped or rejected entry SHALL stay unapproved and SHALL be offered again by the next decision. The lifecycle stage of a change SHALL keep depending only on current approvals: a change with any skipped or rejected entry has not reached `approved`.

#### Scenario: Skip entries in a bulk decision
Verification-ID: scn.planapproval.09d62c13007f

- **WHEN** `stele approve --change <change> --all --expect-digest <digest> --skip <entry>` runs on a change of three pending entries
- **THEN** the other two entries are approved, the decision lists `<entry>` as `skipped`, proposal verification reports `PLAN_UNAPPROVED` only for `<entry>`, and the change's project stage stays `planned` with `plan-unapproved`

#### Scenario: Narrow a bulk decision by requirement and level
Verification-ID: scn.planapproval.b2814ab457bd

- **WHEN** `stele approve --change <change> --all --expect-digest <digest> --requirement <requirement> --level unit` runs on a plan with unit and e2e entries under two requirements
- **THEN** only the unit entries of that requirement's scenarios are approved and recorded, and every other entry stays pending

### Requirement: Enforce a human-only approval policy
Verification-ID: req.planapproval.acc9b136f091

`stele.config.json` SHALL accept `"approval": { "agents": false }`; any other value of `approval.agents` than a boolean, or another key under `approval`, SHALL be a configuration error. Without it, or with `true`, approval behavior SHALL stay as it is. With `false`:

- `stele approve --confirmed-in-chat` and `stele ui approve --confirmed-in-chat` SHALL approve nothing and exit `2`;
- `stele approve` and `stele ui approve` SHALL approve only in an interactive terminal, whatever other options are given; `--show` still works;
- the MCP `stele_approve_plan` tool SHALL approve nothing and return an error;
- proposal and implementation verification of a change SHALL report `PLAN_APPROVAL_NOT_ALLOWED` for each current approval recorded with `via: agent-confirmed`, and the entry SHALL count as unapproved. Approvals in archived plans, verified with `--specs`, SHALL not be reported.

Each refusal SHALL say that the project requires a human to approve and SHALL name how a human approves: `stele approve` in a terminal or the browser review. It SHALL NOT name `--confirmed-in-chat` or another command for an agent to run. The local review host SHALL keep approving with `via: local-review`.

#### Scenario: Refuse approvals recorded by an agent
Verification-ID: scn.planapproval.cbd3fdbf2fd0

- **WHEN** the project sets `"approval": { "agents": false }` and `stele approve --change <change> --confirmed-in-chat` or `stele ui approve --change <change> --confirmed-in-chat` runs
- **THEN** each exits `2`, no plan, log, or inventory file changes, and the message asks for a human approval in a terminal or the browser review without mentioning `--confirmed-in-chat`

#### Scenario: Require a terminal for bulk approval
Verification-ID: scn.planapproval.a3c1b7555041

- **WHEN** the project sets `"approval": { "agents": false }` and `stele approve --change <change> --all --yes` or `--all --expect-digest <digest>` runs without an interactive terminal, and later `--all` runs in one
- **THEN** the first two exit `2` and write nothing, and the terminal run approves after the reviewer's yes

#### Scenario: Refuse MCP plan approval
Verification-ID: scn.planapproval.fb2ae0af0b16

- **WHEN** the project sets `"approval": { "agents": false }` and a client calls `stele_approve_plan` with valid entry IDs and the current digest
- **THEN** the tool returns an error naming the human-only policy and no entry is approved

#### Scenario: Report agent-confirmed approvals in a human-only project
Verification-ID: scn.planapproval.a9372002be77

- **WHEN** the project sets `"approval": { "agents": false }` and a change's plan has a current approval with `via: agent-confirmed` and another with `via: cli`, and an archived plan has one with `via: agent-confirmed`
- **THEN** proposal verification of the change fails with `PLAN_APPROVAL_NOT_ALLOWED` for the first entry only, and verification of the current specifications reports nothing for the archived approval

### Requirement: Show what changed before re-approval
Verification-ID: req.planapproval.c1c01cb997f8

For a stale entry whose approval names a recorded decision, the summary of `stele approve --show` and `--all`, the per-entry prompt, and the entry in the plan review snapshot SHALL show what the reviewer approved: its level, target, rationale, and scenario wording, beside the current ones, marking each that changed. The terminal SHALL show changed wording as removed and added words. A stale entry whose approval names no recorded decision SHALL be shown as stale with its earlier content not recorded.

#### Scenario: Show a reworded entry before and after
Verification-ID: scn.planapproval.24f521474c42

- **WHEN** an entry approved through a recorded decision has its rationale changed and its scenario reworded, and another entry approved before decisions existed has its level changed
- **THEN** `stele approve --show` lists the first as stale with the earlier and current rationale and the removed and added words of the scenario, the plan review snapshot's entry carries the approved level, target, rationale, and wording, and the second is listed as stale with its earlier content not recorded

### Requirement: List recorded approvals
Verification-ID: req.planapproval.d432e14763ed

`stele approvals [--change ID | --specs]` SHALL list every decision of the scope's approval logs, newest first by date and then by log order, with its ID, reviewer, date, `via`, review digest, counts by outcome, and each entry with its outcome and current state: `current` when its approval still names this decision and matches, `stale`, `superseded` by a later decision, `removed` from the plan, or `not-applied` when no approval names the decision. It SHALL mark a decision whose ID no longer matches its content as `altered`. It SHALL then list current approvals that name no recorded decision, grouped by approver, date, and `via`. `--json` SHALL print the same as a versioned JSON document. Identical files SHALL give identical output. The command SHALL write nothing and exit `2` for an unknown scope or an unreadable log.

#### Scenario: List who approved what, when, and how
Verification-ID: scn.planapproval.753b8fc80ce8

- **WHEN** a change has one decision through `cli` and a later one through `local-review`, one entry of the first decision has been reworded since, and another entry carries an approval with `via: agent-confirmed` from before decisions existed
- **THEN** `stele approvals --change <change>` lists the `local-review` decision first, then the `cli` decision with the reworded entry `stale`, then the `agent-confirmed` approval as not recorded in a decision, and `--json` gives the same content byte for byte on a second run

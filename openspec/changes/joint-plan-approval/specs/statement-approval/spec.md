<!-- stele: spec v2 -->
## Purpose

Let people approve a requirement and its complete test plan together, or disapprove it with written feedback. Keep these decisions separate from test results and implementation review.
## ADDED Requirements

### Requirement: Approve a requirement and its test plan together
<!-- id: req.statementapproval.3e9fcb0ed0e5 -->

A joint approval SHALL cover one whole requirement: its title and wording, all its scenarios, and all their planned tests. We call this bundle a statement. Each test includes its ID, target, verification level and reason.

The reviewer SHALL decide the exact version they read. The decision service SHALL check it again under the project mutation lock before writing anything:

- The review digest and each statement digest SHALL match the current content.
- Each selected requirement SHALL belong to the change and appear once.
- Every scenario SHALL have a planned test.
- The request SHALL NOT mix joint decisions with evidence IDs, skips, or level, target, scenario, capability or evidence filters.

If any check fails, nothing SHALL be written. Otherwise, approving a requirement SHALL approve every planned test under it, including tests already approved or stale.

Each test's approval SHALL record its evidence digest, statement digest and shared decision ID. One log entry SHALL list every decided test and each requirement's ID, outcome, digest, title and normalized wording. The usual reviewer identity, provenance, human-only restrictions and approval policy SHALL still apply.

The statement digest SHALL use `sha256:` and include the requirement ID, title and wording; scenario IDs and wording; and test IDs, targets, levels and reasons. Runs of whitespace in text SHALL be collapsed. Advisory placement SHALL NOT affect this digest. A joint request SHALL name the displayed review digest and each selected requirement's ID, statement digest and outcome (`approved` or `rejected`).

#### Scenario: Approve one statement with all of its evidence
<!-- id: scn.statementapproval.ca11e14bea75 -->

- **WHEN** a reviewer approves a statement of a change whose requirement has two scenarios with three pending evidence entries, naming the current review digest and statement digest
- **THEN** all three entries get current approval records carrying the evidence digest, the statement digest and the same decision ID, the approval log holds one decision listing the three entries as `approved` and the statement with its digest, title and wording, the statement's state is `approved`, and proposal verification reports no `PLAN_UNAPPROVED` for those entries

#### Scenario: Refuse a joint decision on content that changed since it was shown
<!-- id: scn.statementapproval.d3f916730f03 -->

- **WHEN** after the review was shown the statement's requirement wording is edited, and the reviewer approves the statement with the earlier review digest and statement digest
- **THEN** nothing is written to the plan or the approval log, and the refusal names the current review digest

#### Scenario: Refuse a partial or mixed joint decision
<!-- id: scn.statementapproval.b05a73c73a96 -->

- **WHEN** a joint decision also names an evidence ID, a skip or a level filter, names one requirement twice, or names a requirement whose scenario has no planned evidence entry
- **THEN** each request is refused with a client error before any plan or log file changes

#### Scenario: Approve a statement whose entries were approved one by one
<!-- id: scn.statementapproval.902f5a932727 -->

- **WHEN** every entry of a statement has a current approval recorded by an earlier evidence-only decision, and the reviewer approves the statement
- **THEN** every entry's approval is rewritten with the statement digest and the new decision ID, the earlier decision stays in the log unchanged, and the statement's state changes from `test-plan-approved` to `approved`

### Requirement: Require feedback when disapproving a requirement
<!-- id: req.statementapproval.87fb56ea4d85 -->

Disapproving a requirement SHALL require written feedback. An empty reason, including spaces only, SHALL be refused without writing anything.

The decision log SHALL record the requirement, its reason and every planned test as `rejected`. Any existing approvals for those tests SHALL be removed in the same write. The tests are pending again and proposal verification SHALL report `PLAN_UNAPPROVED`.

Requirements not selected SHALL stay unchanged. An empty request SHALL write nothing. Notes SHALL remain separate: adding a note is not a decision, and a rejection reason is not automatically added as a note.

#### Scenario: Refuse a disapproval without a reason
<!-- id: scn.statementapproval.c00d5505d257 -->

- **WHEN** a reviewer rejects a statement with an empty reason and then with a reason of only spaces
- **THEN** both requests are refused with a client error and no plan or log file changes

#### Scenario: Record a disapproval with its reason
<!-- id: scn.statementapproval.39524624b650 -->

- **WHEN** a reviewer rejects a pending statement with a reason R
- **THEN** the approval log holds one decision listing the statement as `rejected` with reason R and each of its entries as `rejected`, no approval record is written, the statement's state is `rejected` with the reviewer, date and R, and no reviewer note is created

#### Scenario: Withdraw approval when an approved statement is disapproved
<!-- id: scn.statementapproval.bd80dc6ef913 -->

- **WHEN** a reviewer rejects, with a reason, a statement whose entries are all currently approved
- **THEN** the entries no longer carry approval records, proposal verification reports `PLAN_UNAPPROVED` for each, and the earlier approving decision remains in the log

#### Scenario: Leave unselected statements undecided
<!-- id: scn.statementapproval.72063414679c -->

- **WHEN** a change has statements A and B, and a decision approves only A
- **THEN** B's entries, approval records and state are unchanged and the decision record does not mention B

### Requirement: Ask for approval again when the requirement or test plan changes
<!-- id: req.statementapproval.80f14c756674 -->

A joint approval SHALL stay current only while both its evidence digest and statement digest still match.

Changing the requirement's title or wording, a scenario's wording, or the set or content of its planned tests SHALL make the requirement's joint approvals stale. Proposal verification SHALL report `PLAN_APPROVAL_STALE` for each stale approval.

Whitespace-only edits and changes to advisory placement SHALL keep approval current. Revising a rejected requirement SHALL make it pending again; its earlier rejection and feedback SHALL stay in history.

#### Scenario: Stale a joint approval when the requirement is reworded
<!-- id: scn.statementapproval.c3221504b788 -->

- **WHEN** a statement was approved and its requirement wording is then edited without changing any scenario or entry
- **THEN** the statement's state is `stale`, proposal verification reports `PLAN_APPROVAL_STALE` for each of its entries, and the review shows the wording that was approved beside the current wording

#### Scenario: Stale a joint approval when its evidence set grows
<!-- id: scn.statementapproval.76279498bf4e -->

- **WHEN** a statement was approved and an evidence entry is then added to one of its scenarios
- **THEN** the new entry is reported as `PLAN_UNAPPROVED`, every earlier entry of the statement is reported as `PLAN_APPROVAL_STALE`, and the statement's state is `stale`

#### Scenario: Keep a joint approval through whitespace and placement edits
<!-- id: scn.statementapproval.ebbeccb7ee72 -->

- **WHEN** an approved statement's requirement gains extra line breaks and one entry's placement is changed
- **THEN** the statement's state stays `approved` and proposal verification reports no finding for its entries

#### Scenario: Reopen a rejected statement after it is revised
<!-- id: scn.statementapproval.05b7fb2118cd -->

- **WHEN** a statement was rejected and its scenario wording is then edited
- **THEN** the statement's state is `pending`, the review lists the earlier rejection with its reason as history, and the statement can be approved or rejected again

### Requirement: Keep earlier test-plan approvals separate
<!-- id: req.statementapproval.248a5a5f27e5 -->

Existing evidence-only approvals SHALL keep their meaning and staleness rules. Changing requirement wording SHALL NOT invalidate them or turn them into joint approvals.

If every test is approved but at least one approval lacks the current statement digest, the requirement SHALL be shown as `test-plan-approved`, rather than `approved`.

Evidence-only decisions through the CLI, MCP, `stele decide` and hosts SHALL keep working without writing a statement digest. A log containing joint decisions SHALL use a new schema version that older Stele versions refuse to rewrite. Logs containing only evidence-only decisions SHALL keep their current version.

#### Scenario: Present earlier approvals as evidence-only
<!-- id: scn.statementapproval.67e188fb7556 -->

- **WHEN** a change's entries were all approved before joint decisions existed and the requirement wording is then edited
- **THEN** the entries stay approved with no finding, and the statement's state is `test-plan-approved`, never `approved`

#### Scenario: Version the log only when it holds a statement
<!-- id: scn.statementapproval.7acba873c806 -->

- **WHEN** one change's log receives only evidence-only decisions and another change's log receives a joint decision
- **THEN** the first log keeps its earlier schema version byte for byte apart from the appended decision, and the second log is written with the statement-aware schema version

### Requirement: Keep plan approval separate from test results and implementation review
<!-- id: req.statementapproval.4f867ecdb4e1 -->

Approving or disapproving a requirement SHALL change only the plan's approval records and decision log.

It SHALL NOT run tests, change test results, record a human review in either phase, or approve the implementation. Reviews and command output SHALL show plan approval, test execution and implementation review separately.

#### Scenario: Approve a statement without touching execution or implementation review
<!-- id: scn.statementapproval.c5aac939c6b8 -->

- **WHEN** a reviewer approves a statement of a change whose evidence has never run and whose implementation review is pending
- **THEN** no evidence runs, every execution state and the implementation review are unchanged, no human review record is written, and the snapshot reports the statement `approved` beside unchanged execution states

### Requirement: Show what was decided and who decided it
<!-- id: req.statementapproval.33508610226e -->

Plan reviews SHALL show each requirement's statement digest and state: `pending`, `approved`, `test-plan-approved`, `stale` or `rejected`.

They SHALL show the latest decision behind that state, including reviewer, date, provenance and any feedback. A stale requirement SHALL also show its previously approved title and wording. Statement state SHALL be included in the review digest.

- `stele approve --show` SHALL list each statement's state and digest.
- `stele approvals` SHALL list each decision's statement outcomes and reasons.
- Review and workspace hosts SHALL accept `POST api/approve` with `statements`: each requirement's `requirementId`, `outcome`, `statementDigest` and, for rejection, `reason`. The host SHALL pass its usual provenance to the decision service.
- `stele approve --change ID --requirement ID... --together` SHALL approve requirements and test plans together, using the existing terminal confirmation and digest rules.

#### Scenario: Report every statement state in the plan review
<!-- id: scn.statementapproval.0afa99a4693b -->

- **WHEN** a change has one pending, one approved, one stale, one rejected and one test-plan-approved statement and its plan review is composed
- **THEN** each requirement carries its statement digest and state, the deciding decision's reviewer, date, provenance and any reason, the stale one carries the approved title and wording, and the review digest changes when any of those states changes

#### Scenario: Decide statements through the workspace host
<!-- id: scn.statementapproval.b22cfc53c0bf -->

- **WHEN** the browser posts `api/approve` to the workspace host with the displayed digest and a `statements` list approving one statement and rejecting another with a reason
- **THEN** one decision with `via` recorded as for other browser decisions lists both statements, the response is the refreshed snapshot with one statement `approved` and one `rejected`, and the same request with evidence IDs added is refused with nothing written

#### Scenario: Approve a statement from the installed command line
<!-- id: scn.statementapproval.d81b9525267e -->

- **WHEN** a user runs the installed `stele approve --change C --requirement R --together --show`, then confirms with the printed digest, then runs `stele approvals --change C --json` and `stele verify --stage proposal --change C`
- **THEN** the show output lists R's statement and its entries, the approval writes one decision with R's statement, the audit lists the statement outcome, and verification reports no unapproved or stale entry for R

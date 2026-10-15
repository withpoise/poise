## Context

See proposal.md — Why. All plan approvals go through `ApprovePlanEntries` (`internal/stele/approve.go`): it recomposes the review under the project mutation lock, refuses a moved review digest, gates provenance and the approval policy, appends one decision per plan document to `approval-log.json` (written first, atomically) and then rewrites `linkage-plan.json` (atomically). An entry's approval is current while `evidenceDigest(scenario, entry)` (`plan.go`) matches; that digest omits the owning requirement. Rejections append a log decision only and need no note; already-approved entries are not selectable. The plan review (`review_plan.go`) reports per-entry `approval` and, for stale entries, `approvedAs` from the log. A requirement and all its scenarios live in one delta spec of one change, so every statement's entries live in exactly one plan document and one log.

## Goals / Non-Goals

**Goals:** a joint, digest-bound decision per requirement; required disapproval reasons; exact staleness; truthful presentation of earlier approvals; an additive host/CLI contract the UI companion can rely on.

**Non-Goals:** joint decisions through MCP, `stele decide` signed statements or Cloud's queued decisions (they stay evidence-only and their records never claim a statement); joint decisions on the current specifications (`--specs`) or in the implementation phase; requiring joint approval by configuration; changing the UI-mapping approval; removing evidence-level approval.

## Decisions

### 1. The statement is the requirement, with all its scenarios and entries

Granularity options: per scenario (scenario + owning requirement wording + its entries) or per requirement. A scenario-level joint approval would still let a reviewer approve a requirement's wording piecemeal, and the reviewer's mental unit — "this behavior and how we prove it" — is the requirement. Per requirement also maps one-to-one onto the place the UI renders the checkbox. Partial approval stays possible through the existing evidence-level path, which remains honest because it never writes a statement digest.

`statementDigest` canonical JSON: `{requirementId, title, text, scenarios:[{id, text}] sorted by id, entries:[{id, target?, level, rationale}] sorted by id}`, each text whitespace-normalized like `normalizedScenarioText`. Placement is excluded, as in `evidenceDigest`, because it is advisory.

### 2. Store the binding on each entry approval and in the log; derive state, add no new plan file

Alternatives: (a) a new top-level map in `linkage-plan.json`; (b) state derived only from the log; (c) an optional `statementDigest` on `EvidenceApproval` plus a `statements` list on `PlanDecision`. (a) changes the plan schema and an older Stele that rewrites the plan would silently drop the map. (b) makes verification depend on reading logs. (c) keeps verification local to the plan (one extra comparison), keeps evidence digests unchanged so every existing gate still works, and puts the reviewer-visible record (title, wording, reason) in the log.

`PlanDecision` gains `statements: [{requirementId, outcome, digest, title, text, reason?}]` (omitempty, so earlier decision IDs are unchanged). A log holding any decision with statements is stamped with a new `approvalLogStatementVersion = 5` through `stampLogVersion`, following the existing pattern for UI, identity and policy fields. An older Stele reads the log before writing any plan decision and refuses version 5, so it cannot rewrite a plan and drop `statementDigest`. Older verifiers that ignore `statementDigest` are less strict (they miss requirement-wording staleness) but never stricter; projects pin their Stele version.

### 3. One write per decision, log first

A joint decision touches one plan document per change, so it keeps the existing order: compose, validate everything, append the log decision atomically, then rewrite the plan atomically. A crash between the two writes leaves a logged decision whose approvals are missing, which reads as pending — conservative, never an overstated approval. Rejection rewrites the plan to remove the statement's approval records in the same step.

### 4. Approval state takes the statement into account only when the approval carries one

`approvalState(scenario, entry)` becomes a function of the entry, its scenario and its statement digest (computed once per requirement per composition). An approval with an empty `statementDigest` keeps today's rule. Proposal verification therefore emits the existing `PLAN_APPROVAL_STALE` without a new diagnostic code. Statement state precedence: a current rejection (newest statement decision for the requirement, outcome rejected, digest current) → `rejected`; any entry approval whose statement digest is not current → `stale`; all entries approved with the current statement digest → `approved`; all entries approved otherwise → `test-plan-approved`; else `pending`.

### 5. Withdraw approvals on disapproval

A disapproval of an approved statement that left the approvals in place would leave the plan reported as approved while the latest human decision says no. Withdrawing them makes `PLAN_UNAPPROVED` return. Withdrawal is recorded (the decision lists each entry `rejected`), so the audit shows what was withdrawn and by whom. An agent may already have started implementation from the earlier approval; the event stream (`plan.approved`/rejection events in `events_decisions.go`) already reports rejected entries, so listeners see the reversal.

### 6. Request shape: a separate list, never mixed

`PlanApprovalRequest` gains `Statements []StatementDecision`. Validation refuses it together with `EvidenceIDs`, `AllShown`, `Skip`, `Reject` or any filter, so one request is either evidence-level or joint and the decision record is unambiguous. `api/approve` maps a JSON `statements` array onto it; the host keeps its guards, actor mapping and stale-digest 409. CLI: `stele approve --requirement R... --together` uses the existing `--show`, `--confirmed-in-chat --expect-digest` and interactive confirmation flows; `--together` refuses `--level`, `--target`, `--evidence`, `--scenario`, `--capability`, `--skip` and `--specs`. No CLI disapproval flag is added: disapproval is made in the browser review, where the reason is written; a later change can add it. The name `--statement` is avoided because `stele decide --statement FILE` already means something else.

### 7. Snapshot additions are additive and digest-bound

`ReviewPlanRequirement` gains `statement: {digest, state, decision?: {id, reviewer, date, via, reason?}, approvedAs?: {title, text}, history?: [...]}`. It is part of the review digest so a joint decision cannot be made against an outdated state. Canonical review fixtures are regenerated through core and copied verbatim by stele-ui; older renderers ignore the field.

Evidence strategy, where it shaped the design: the digest, staleness and decision rules are pure functions over plan documents and logs, so unit tests in temporary projects prove them; the host contract gets a host-level test with a real HTTP handler; one installed-CLI journey proves the flag wiring and verification. Entries live only in `linkage-plan.json`.

## Risks / Trade-offs

- [Re-approving a statement rewrites approvals of entries that were already approved] → The earlier decision stays in the log and the audit shows both; this is the intended upgrade path from evidence-only to joint.
- [A large requirement with many target-specific entries must be approved whole] → Partial decisions remain available through the evidence-level path, honestly reported as `test-plan-approved` or `pending`.
- [Withdrawal on disapproval may surprise an agent that already started] → The rejection is recorded as an event and the decision lists withdrawn entries; implementation review remains a person's.
- [Older Stele binaries in other checkouts] → They refuse version-5 logs instead of corrupting them; they verify less strictly. Documented in the CLI reference.
- [Requirement wording edits now stale joint approvals] → Intended; whitespace-only edits do not.

## Migration Plan

No data migration. Existing approvals keep their meaning and are shown as `test-plan-approved`. Ship core with the additive snapshot field, `statements` request field and `--together` flag; regenerate canonical fixtures; release; then the UI companion consumes the field. Rollback: an older core refuses version-5 logs, so a project that recorded joint decisions should not downgrade below the release that introduced them (documented).

## Open Questions

- Whether a project should be able to require joint approval (refusing evidence-only approvals) is deferred to a later change; nothing in this design blocks it.

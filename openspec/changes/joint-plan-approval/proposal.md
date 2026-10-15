## Why

A reviewer reads a requirement and its proposed tests as one thing and wants one decision about them: "this behavior, proven this way, is right." Core approves only individual evidence entries. An entry's approval digest binds the entry and its scenario's wording but not the wording of the requirement that owns the scenario, so a checkbox placed beside a requirement and wired to today's service would claim more than core records: the requirement could be reworded afterwards and every approval would stay current. Disagreement is also weak: a rejection may be recorded without saying why, and it is visible only in the approval log.

## What Changes

- Add a **joint decision** about one requirement of a change's plan, called a statement: its title and wording, every scenario under it, and the complete set of proposed evidence entries of those scenarios. A statement digest binds all of them.
- One decision may approve or disapprove several statements. Each statement is decided whole: its evidence entries cannot be partly selected, skipped or narrowed by level or target in a joint decision.
- Approving a statement writes ordinary evidence approvals for all its entries, each also carrying the statement digest, plus one decision record listing the statements, in the existing approval log. Proposal verification keeps its existing rules; a jointly approved entry also becomes stale when its statement digest changes.
- Disapproving a statement requires a nonblank reason, records it with the decision, and withdraws any current approval of the statement's entries. Not selecting a statement decides nothing about it.
- Plan reviews report each statement's state: `pending`, `approved`, `test-plan-approved` (every entry approved by earlier evidence-only decisions), `stale` or `rejected`, with who decided, the reason, and what was approved. Earlier evidence-only approvals are never presented as joint approvals and are not invalidated.
- `POST api/approve` accepts `statements` on the review and workspace hosts; `stele approve --requirement ID --together` decides statements from a terminal; `stele approve --show` and `stele approvals` list statement decisions.
- A joint approval approves a plan. It does not record an execution result or an implementation review, and changes neither.

## Capabilities

### New Capabilities

- `statement-approval`: deciding a requirement together with its proposed evidence, its digest and staleness, required disapproval reasons, compatibility with evidence-only approvals, and how statements are reported.

### Modified Capabilities

None. The evidence-level decision service of `plan-approval` (unarchived change `approval-at-scale`) and the host route it specifies keep their behavior; this change adds a second, explicitly separate kind of request to the same service.

## Impact

`internal/stele` plan digests (`plan.go`), the decision service and its CLI (`approve.go`, `approve_cli.go`, `approve_summary.go`), the approval log and audit (`approval_log.go`, `approvals.go`), the plan review snapshot (`review_plan.go`) and both hosts' `api/approve` handling; co-located tests, CLI tests, canonical review fixtures (additive field) and CLI reference docs. The approval log gains a schema version that older Stele refuses instead of rewriting. MCP `stele_approve_plan`, `stele decide` signed statements and Cloud's queued decisions stay evidence-only in this change. The stele-ui companion `joint-plan-approval` presents inline selection and disapproval.

## Depends on

- approval-at-scale — supplies the shared decision service, approval log and `POST api/approve` that this change extends; it is implemented and approved but unarchived.
- reviewer-identity — supplies provenance (`via`) and reviewer attribution reused unchanged.
- approval-policy — supplies the policy gate a joint decision passes through unchanged.

## Sources

- Source: conversation Jens 2026-10-05 — An inline checkbox beside a specification approves the specification and its proposed test plan together; they are not separate approvals. Disapproval requires feedback; notes already provide discussion; an unchecked selection is not a rejection. Approval stays distinct from passing execution and from approving the implementation.
- Source: research openspec/investigations/workspace-ux-2026-10-05.md — Evidence approval binds scenario wording but not the owning requirement; moving the checkbox without a joint contract overstates approval; old approvals must not silently become joint.
- Source: stele internal/stele/plan.go — `evidenceDigest` covers entry ID, target, level, rationale, scenario ID and normalized scenario text only.
- Source: stele internal/stele/approve.go — One decision service; rejection writes only the log and needs no note; already-approved entries cannot be decided again.
- Source: stele internal/stele/approval_log.go — Versioned log written before plans; versions guard fields older Stele would drop.

## 1. Confirm the plan

- [x] 1.1 Present the 18 evidence entries (17 unit, 1 e2e) and the review digest from `stele approve --change joint-plan-approval --show` to Jens; record nothing until he approves them himself, then verify `stele verify --stage proposal --change joint-plan-approval` reports no `PLAN_UNAPPROVED`.

## 2. Statement digest and staleness

- [x] 2.1 Add `statementDigest` over requirement, scenarios and entries in `internal/stele/plan.go` and the optional `statementDigest` on `EvidenceApproval`; verify digest normalization, ordering and placement exclusion with `plan_test.go` (`scn.statementapproval.ebbeccb7ee72`).
- [x] 2.2 Make `approvalState` compare the statement digest only when an approval carries one, computing each requirement's digest once per composition; verify rewording, a grown evidence set and untouched evidence-only approvals (`c3221504b788`, `76279498bf4e`, `67e188fb7556`).

## 3. Joint decisions

- [x] 3.1 Add `Statements` to `PlanApprovalRequest`, refusing mixed or partial requests and blank rejection reasons before reading files; verify with table tests (`b05a73c73a96`, `c00d5505d257`).
- [x] 3.2 Decide every entry of each named statement, write approvals with both digests, withdraw approvals on rejection, and append `statements` to the decision record; verify `ca11e14bea75`, `902f5a932727`, `39524624b650`, `bd80dc6ef913`, `72063414679c`, `d3f916730f03`, `c5aac939c6b8`.
- [x] 3.3 Add `approvalLogStatementVersion = 5` through `stampLogVersion`, refuse unknown versions as today, and show statement outcomes in `stele approvals`; verify `7acba873c806` and audit output in `approvals_test.go`.

## 4. Presentation and surfaces

- [x] 4.1 Add the `statement` object to `ReviewPlanRequirement` within the review digest, including approvedAs and rejection history; regenerate canonical review fixtures through core; verify `0afa99a4693b` and `05b7fb2118cd` and the fixture provenance checks.
- [x] 4.2 Map `statements` in `POST api/approve` on both hosts with existing guards and actor mapping; verify `b22cfc53c0bf` in `review_host_test.go`.
- [x] 4.3 Add `--together` to `stele approve` with the existing show and confirmation flows, list statements in `--show`, and update `docs/reference/cli.md`; verify the installed journey `d81b9525267e` in `tests/cli.test.mts` and run `npm run docs:build`.

## 5. Gate

- [x] 5.1 Run `stele check --change joint-plan-approval` and `stele validate --change joint-plan-approval`, then `npm run verify` under the shared verify lock; report resolved anchors, passing evidence and the pending human implementation review separately.

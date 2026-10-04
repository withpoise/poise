## 1. Approval and setup

- [ ] 1.1 Show the plan with `stele approve --change approval-policy --show`, get Jens's explicit approval of the levels and answers to the open questions of design.md, and record the approval; verify `stele verify --stage proposal --change approval-policy` reports no `PLAN_UNAPPROVED`.
- [ ] 1.2 Confirm `approval-at-scale`, `agent-events`, and the reworked `reviewer-identity` are on the branch (the dependencies of the proposal) and add `policy` to their one provenance list (`ui`, `cli`, `agent-confirmed`); verify `go test ./internal/stele -run 'Approve|Policy|Event'` passes before any edit.

## 2. Core

- [ ] 2.1 Add the strict `approvalPolicy` key (`types.go`, `approval_rules.go`): rules, `never`, `allowWhenHumanOnly`, defaults and the error text naming rule and field; verify the configuration table and the unchanged-project case in `approval_rules_test.go`.
- [ ] 2.2 Add `approval_facts.go`: the canonical `PolicyFacts` from the delta specs, plan, UI plan, and targets, with no other input; verify counts, sorted lists, and byte stability in `approval_facts_test.go`.
- [ ] 2.3 Add rule evaluation: first match, `never`, per-condition limit and actual; verify order, near-miss paths, and the advisory-independence case.
- [ ] 2.4 Add `policy` provenance and the `Policy` field of `PlanDecision` (covered by the decision ID, newer log schema version), and `stele approve --policy [--expect-digest] [--start|--no-start]` (`approve.go`, `approve_cli.go`, help): all-or-nothing, the committed-policy read at `HEAD`, refusals with exit `2` and no write, and the printed digest; verify the approve and refusal scenarios in `approve_policy_test.go`.
- [ ] 2.5 Re-check current `policy` approvals in proposal and implementation verification (`approval_policy.go`, `diagnostics.go`): decision found by ID and intact, rule present with the same version and digest, facts still met, `PLAN_POLICY_NOT_MET`, entry shown pending; verify forged, edited, changed-rule, removed-rule, and outgrown-plan cases and that other approvals verify as before.
- [ ] 2.6 Apply the human-only rule and the human gates: refuse and `PLAN_APPROVAL_NOT_ALLOWED` without the opt-in, `policy` not an agent provenance, and `policy` rejected by review records, UI mapping approvals, and archive; verify the human-only and gate tests.
- [ ] 2.7 Show it: `approvals` and its JSON (`not-met`), the `--show` evaluation, the optional `policy` assessment and `planPolicy` in review snapshots (outside the digest), and the rule in the entry's approval record; verify digests with and without a policy and regenerate `fixtures/review-snapshot/v1` only if a fixture sets a policy.
- [ ] 2.8 Write the `plan.approved` event with the policy actor and object and the resolved `startImplementation` (and the same boolean in `api/approve`), opening nothing; make `approvalCurrent` follow decision 6; verify the start-by-default, `--no-start`, and not-current cases.

## 3. Skill, documentation, and installed-CLI tests

- [ ] 3.1 Add the policy steps to the embedded `stele-plan` skill template; verify the `stele init` skill-content test.
- [ ] 3.2 Document `approvalPolicy` and `stele approve --policy` in `docs/reference/cli.md`, `PLAN_POLICY_NOT_MET`, the event actor in `docs/reference/events.md`, the approval guide (what the policy does and does not prove, the committed-policy rule, and the move of the pinned core before use), and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 3.3 Add the installed-CLI tests (policy approval without a terminal; human-only opt-in path; implementation review and archive still human) to `tests/cli.test.mts`; verify they pass.

## 4. Gates

- [ ] 4.1 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change approval-policy`.

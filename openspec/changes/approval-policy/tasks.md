## 1. Approval and setup

- [ ] 1.1 Show the plan with `stele approve --change approval-policy --show`, get Jens's explicit approval of the levels and answers to the open questions of design.md, and record the approval; verify `stele verify --stage proposal --change approval-policy` reports no `PLAN_UNAPPROVED`.
- [ ] 1.2 Confirm `approval-at-scale`, `agent-events`, the reworked `reviewer-identity`, and the advisory runner are on the branch, and add `policy` to the one provenance list (`ui`, `cli`, `agent-confirmed`); verify `go test ./internal/stele -run 'Approve|Policy|Event|Advis'` passes before any edit.

## 2. Core

- [ ] 2.1 Add the strict `approvalPolicy` key (`types.go`, `approval_rules.go`): version, classifier, ratings with defaults, rules, `never`, and the error text naming the field; verify the configuration table and the unchanged-project case in `approval_rules_test.go`.
- [ ] 2.2 Add the plan content digest and the canonical `PolicyFacts` (`approval_facts.go`) and exclude `classification.json` from every digest and the archive dirty check beside the advisory predicate; verify counts, sorted lists, byte stability, that a reworded scenario changes the digest and a ticked task does not, and that recording a rating changes no digest.
- [ ] 2.3 Add `stele classify` (`approval_classify.go`, `approval_classify_cli.go`): the committed-policy read, the shared advisor runner, strict `ClassificationV1`, stamping, the effective change rating, atomic write, and failure handling; verify with stand-in commands, and that nothing else runs the classifier (marker-file test).
- [ ] 2.4 Add the rating override decision (`kind: "rating"`, newer log schema version, `ui` and `cli` only, expiry with the plan content) and the effective rating; verify the override, refusal, and expiry scenarios.
- [ ] 2.5 Add the evaluation and the master switch (`approval_policy.go`): the pure function over rating, facts, and configuration with per-condition limit and actual; verify the rating, rule-order, `never`, and unrated cases.
- [ ] 2.6 Add the `policy` provenance and the `policy` object of decisions, apply the gate to `--confirmed-in-chat`, non-interactive approve, and the MCP tool, and add `stele approve --policy [--expect-digest] [--start|--no-start]` (`approve.go`, `approve_cli.go`): all-or-nothing, committed policy at `HEAD`, refusals with exit `2` and no write; verify `approve_policy_test.go`.
- [ ] 2.7 Re-check current agent and policy approvals in proposal and implementation verification, with `PLAN_POLICY_NOT_MET` (`diagnostics.go`), and reject `policy` in review records, UI mapping approvals, overrides, and archive; verify forged, edited, outgrown, changed-policy cases and that a person's approvals verify as before.
- [ ] 2.8 Show it: `approvals` and its JSON (`not-met`, overrides), the `--show` evaluation, the optional `policy` assessment and `planApprovedBy` in review snapshots (outside the digest); verify digests with and without a policy and regenerate `fixtures/review-snapshot/v1` only if a fixture sets a policy.
- [ ] 2.9 Write the `plan.approved` event with the policy actor and object and the resolved `startImplementation` (and the same boolean in `api/approve`), opening nothing; make `approvalCurrent` follow decision 7; verify the start-by-default, `--no-start`, and not-current cases.

## 3. Skill, documentation, and installed-CLI tests

- [ ] 3.1 Add the policy steps to the embedded `stele-plan` skill template; verify the `stele init` skill-content test.
- [ ] 3.2 Document `approvalPolicy`, `stele classify`, and `stele approve --policy` in `docs/reference/cli.md`, `PLAN_POLICY_NOT_MET`, the event actor in `docs/reference/events.md`, the approval guide (what the policy does and does not prove, the committed-policy rule, the classifier contract with an example script outline, and the move of the pinned core before use), and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 3.3 Add the installed-CLI tests (classify with a stand-in command; policy approval without a terminal; implementation review and archive still human) to `tests/cli.test.mts`; verify they pass.

## 4. Gates

- [ ] 4.1 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change approval-policy`.

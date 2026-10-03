## 1. Approval and setup

- [ ] 1.1 Show the plan with `stele approve --change reviewer-identity --show`, get Jens's explicit approval of the levels and answers to the open questions of design.md, and record the approval; verify `stele verify --stage proposal --change reviewer-identity` reports no `PLAN_UNAPPROVED`.
- [ ] 1.2 Confirm `agent-events` and `approval-at-scale` are implemented on this branch (they are, on `feat/agent-events`); verify `go test ./internal/stele -run 'Approve|Policy|Event'` passes before any edit.

## 2. Core

- [ ] 2.1 Add the strict `decisionHosts` configuration key to `types.go` and its parser; verify the configuration cases (bad name, key length, duplicate ID, unknown field, no key) with `hosted_decision_test.go`.
- [ ] 2.2 Add `hosted_decision.go`: the envelope and statement types with strict decoding, the RFC 8785 canonical form, and the ed25519 check against pinned non-retired keys; verify it against committed signing test vectors (fixed seed, canonical bytes, signature) that the test derives itself.
- [ ] 2.3 Add `hosted` to `planApprovalVias` and `approvalVias`, `Host` to `PlanDecision` and `PlanApprovalRequest`, the log `schemaVersion` 3 when a hosted decision is written, and the host in `EventActor`; verify an altered `host` marks the decision `altered`, the written log and events are byte-stable, and older-version logs still read.
- [ ] 2.4 Add `stele decide --change --statement [--json] [--root]` (`decide_cli.go`, routing and help in `cli.go`): refusals with exit `2` and no writes, the replay rule, the date from `issuedAt`, and the output of `stele approve`; verify the refusal and replay scenarios and an in-process hosted approval, rejection, and skip.
- [ ] 2.5 Re-check current `hosted` approvals in proposal and implementation verification (`approval_policy.go`, the plan diagnostics): decision found by ID, intact, signature against any pinned key, agreement with the approval; verify forged, edited, rotated, and removed-key cases report `PLAN_APPROVAL_NOT_ALLOWED`, and that verification of other approvals is unchanged.
- [ ] 2.6 Accept `hosted` under `approval.agents: false` and while a request is claimed (not in the agent provenances), and show host, key, person, and request in `stele approvals` and its JSON; verify the human-only, claimed-request, and audit tests.

## 3. Documentation and installed-CLI tests

- [ ] 3.1 Document `stele decide`, `decisionHosts`, the statement and envelope (with one signed example and the test vector), the trust statement, rotation, the log version, and the `hosted` provenance in `docs/reference/cli.md`; the actor host in `docs/reference/events.md`; the human-only policy paragraphs; and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 3.2 Add the installed-CLI tests (hosted approval without a terminal; the human-only project path from refused agent flags to clean verification) to `tests/cli.test.mts`; verify they pass.

## 4. Gates

- [ ] 4.1 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change reviewer-identity`.
- [ ] 4.2 Hand the contract to the Stele Cloud `github-app` change: the statement format and test vector for its signer, the pinned-key setup for a project, and `stele decide` in place of `stele approve --by` for approvals; verify by signing the committed vector in a scratch consumer test.

## 1. Approval and setup

- [ ] 1.1 Show the plan with `stele approve --change reviewer-identity --show`, get Jens's explicit approval of the levels and answers to the open questions of design.md, and record the approval; verify `stele verify --stage proposal --change reviewer-identity` reports no `PLAN_UNAPPROVED`.
- [ ] 1.2 Confirm `agent-events` and `approval-at-scale` are implemented on this branch (they are, on `feat/agent-events`) and check whether `approval-policy` has landed (it adds `policy`); verify `go test ./internal/stele -run 'Approve|Policy|Event'` passes before any edit.

## 2. Core

- [ ] 2.1 Add the provenance table (`ui`, `cli`, `agent-confirmed`, one place) and the reader that maps `local-review`, `remote-review`, and `mcp-ui` to `ui`, and use it in plan validation, UI mapping validation, verification, the audit, review and archive records, events, and the workspace host answers; verify `provenance_test.go` (bytes unchanged, no decision `altered`, unknown value refused).
- [ ] 2.2 Make the browser hosts (local and remote) and the MCP review UI record `ui`, record `email` (Git `user.email` where the rules of requirement 1 allow, or the mapped person's), never record a Tailscale identity, accept `{ "name", "email"? }` as a `review.remote.people` value beside the plain name, and key the human-only and claimed-request gates on the surface instead of `agentDecisionVias`; verify the host, MCP, and `approve_policy_test.go` cases.
- [ ] 2.3 Add `email`, `requestRef`, and `proof` to `PlanDecision` (and `email` to review and archive records), write log `schemaVersion` 3 only when one is present, and present `ui` in the review snapshot; regenerate `fixtures/review-snapshot/v1` with `go run ./tools/reviewfixtures` and verify the fixture check, the one-time digest change on a plan with earlier approvals, and that older logs still read.
- [ ] 2.4 Add the strict `decisionKeys` configuration key and `decide_cli.go` (`stele decide --change --statement [--json] [--root]`, the statement and proof types, the RFC 8785 canonical form, the ed25519 check, the repeated-request rule, the refusals, and the human-only requirement of a proof); verify `decide_test.go` against committed signing test vectors (fixed seed, canonical bytes, signature) that the test derives itself.
- [ ] 2.5 Show reviewer, email, login, `via`, request reference, and proof state in `stele approvals` and its JSON, and the actor's GitHub login in events; verify the audit and event tests.

## 3. Documentation and installed-CLI tests

- [ ] 3.1 Document who and how (the three values, the mapping of earlier values, `email` and GitHub `login`, and that a Tailscale identity is never recorded), `stele decide` and its statement with one signed example and the test vector, `decisionKeys`, what the proof does and does not protect against, the log version, and the migration note in `docs/reference/cli.md`; the actor in `docs/reference/events.md`; the human-only paragraphs; and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 3.2 Add the installed-CLI tests (a service decision without a terminal; the human-only path from refused agent flags to a valid-proof decision and clean verification) to `tests/cli.test.mts`; verify they pass.

## 4. Gates

- [ ] 4.1 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change reviewer-identity`, and, because the snapshot changes, the renderer tests with `STELE_EMBED_REVIEW_UI=1`.
- [ ] 4.2 Hand the contract to the Stele Cloud `github-app` change: the statement format and test vector for its signer, the key pinning for a project, and `stele decide` in place of `stele approve --by`; verify by signing the committed vector in a scratch consumer test.

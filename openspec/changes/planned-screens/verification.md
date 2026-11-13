# Rebase/approval follow-up — 13 November 2026

- Rebased onto origin/main debe572, retaining the approved invalid-plan error behaviour. New HTTP regression covers both the scoped host's legacy error-string envelope and workspace host's bad_request envelope, each returning 400 and naming design.digest.
- jensvs's supplied approval was recorded through Stele's normal digest-bound approval command. Both unit evidence entries are current; see approval-records.md for the review and decision digests and the 13 November approximately 12:56 authorisation.
- npm ci, npm run lint, npm run docs:build, focused planned-screen/invalid-plan tests and stele check --change planned-screens pass on the rebased sources. The check runs 3 linked tests with 2/2 evidence entries approved.
- HOST-VALIDATION.md records the exact host commands. The normal core commit hook runs npm test before accepting the commit; normal push retains the pre-push branch checks. No hook bypass, tag, release, PR, merge or package publication is authorised here.
- Initial attempts encountered host ENOSPC and a shared lint lock. The disk recovered before successful retries; no unrelated worktrees were deleted.
- The first enabled commit hook exposed a pre-existing sentinel-isolation test race: Git detached automatic maintenance changed the sentinel after its setup commit. The sentinel now disables automatic maintenance/GC before that commit; the assertion still hashes every file and no test is skipped. This is fixture setup only, not a production Git setting. The isolation and HTTP regressions pass twice with the race detector after that setup change.
- Release handoff is in release-plan.md. Core's new-renderer pin is intentionally deferred until the private UI release's immutable archive, SHA-256 and actual manifest revision exist. All current production pins remain valid.

---

# Verification — 4 November 2026

- PASS: exact Go verifier core statement coverage, **100.0% (24,258/24,258)**. All 1,576 core tests pass across four race-enabled shards, followed by the tooling package tests.
- PASS: focused coverage/backend tests, including planned screen inventory acceptance, required/optional policy, findings, mapping approval persistence, plan and implementation snapshots, transition to a designed member, and invalid digest/unsupported version errors.
- PASS: complete `npm run verify`, including pinned Go/TypeScript lint, formatting, vet/typecheck, 100% TypeScript type coverage, race-enabled coverage, native build, Node CLI tests and the race-enabled external packed-package smoke tests. CLI results: 66 passed, 0 failed, 2 release-only renderer-archive checks skipped because that optional verified archive is absent.
- PASS: `npm run docs:build`.
- PASS: separate full `go test -race -timeout=30m ./cmd/... ./internal/... ./tools/...` run, including the unsharded core suite.
- The first enabled commit-hook attempt hit an existing fixture Git maintenance race: `maintenance.lock` disappeared while the isolation test hashed its temporary repository. The same test passed in the complete gate and full race run. Hooks remain enabled for the retry; no test is skipped or weakened.
- PASS: core OpenSpec strict validation and linkage; `stele check --change planned-screens` runs 2/2 planned tests successfully and only reports the two pending human evidence approvals. No approvals were recorded.
- Offline build input: the language archive was copied into this worktree's ignored cache and verified against the committed archive, manifest and per-file checksums. On 4 November the user explicitly authorized offline cached staging for the gate and enabled commit hook. No install, authentication change, push or publication is involved.

## Compatibility

The inventory schema already permits members without `design` or `designs`; this change documents that contract without changing its shape. Mapping syntax lives in each adapter. No pin update or fixture replacement is required. Planned-screen discovery works with the adapters' installed pinned artifact. The invalid-plan host error improvement needs this core version; UI message preservation also works with the old host's no-plan error response.

## Initial attempt

On 2 November, localhost restrictions and the absent cached release blocked complete verification. The 4 November follow-up permits localhost test servers and uses the verified local archive, with hooks enabled. Human OpenSpec approvals remain with the maintainer.

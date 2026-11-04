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

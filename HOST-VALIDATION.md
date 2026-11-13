# Host validation for issue #172

Run in a normal interactive zsh on the Mac mini. `NODE_AUTH_TOKEN`, a classic
token with `read:packages`, is loaded by `~/.zshrc`; do not print or store it.

```sh
cd ~/Projects/stele/worktrees/stele-validate-batch-172
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
git branch --show-current
npm ci
npm run lint
npm run docs:build
npm run verify:self
npm run check:changes
npm run stele -- validate --change runner-cwd-batching
```

`check:changes` and change validation require jensvs to record the OpenSpec
approvals in Codex Desktop. This implementation intentionally runs no approval
command and creates no approval log. Optional real Playwright coverage requires
`STELE_PLAYWRIGHT_BIN`; the normal gate runs the report-replay stand-in.

The initial child `gh` invocation did not inherit the interactive organization
wrapper. Its exact archive was copied from the local `stele-build-owner`
worktree cache. `npm run languages:stage` verified its committed SHA-256, manifest,
and every adapter file before staging it; no pin or authentication configuration
was changed. The interactive wrapper now selects `svc-c` for `stele-build`; child
release commands can receive that existing scoped token through
`STELE_RELEASE_TOKEN` without printing or storing its value.

After the checks, commit locally with hooks if a commit is still needed:

```sh
git status --short
git diff --cached --check
git commit -m 'feat(runners): batch selected test files by working directory (#172)'
```

The pre-commit hook runs `npm test`; together with `npm run lint` this is the
`npm run verify` gate. Never bypass hooks. Do not push or open a PR.

## Results during implementation

- Rebased `feat/validate-batch-172` onto `origin/main` at `debe572`.
- `npm ci`, lint, Go vet, TypeScript checking, 100% TypeScript type coverage,
  native build, docs build, and focused race-enabled runner tests passed.
- Local change validation: all 27 selected evidence tests passed; strict
  OpenSpec validation and linkage passed. Its remaining verdict is
  `PLAN_UNAPPROVED` for 27 entries, deliberately left for jensvs.
- The initial coverage and build attempts hit host disk exhaustion. They were
  retried after free space recovered. That coverage attempt still contained
  fixture failures from the earlier disk exhaustion; the normal commit hook
  runs the full gate again. No unrelated caches or worktrees were deleted.
- Initial `verify:self`: 491/551 passed. Early failures occurred during disk
  exhaustion; two affected core tests passed on direct rerun. The installed
  renderer test needs CI's release inputs and embedding flags. The release
  archive used to diagnose that prerequisite was independently verified against
  `internal/stele/review-ui.pin.json`.
- Initial `check:changes` stopped at the unrelated `advisory-assessment` CLI
  test. That exact Node test passed on direct rerun. No unrelated code was
  changed to alter those gate results.
- `npm run test:node`: 68 passed, 2 release-only skips, 0 failures.
- The final local commit is guarded by the normal pre-commit `npm test` hook;
  the commit is not created if any part of that gate fails.
- `npm run test:package`: passed with the race detector (207 seconds).

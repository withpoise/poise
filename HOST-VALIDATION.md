# Host validation: Stele repository owner migration

Branch: `codex/stele-build-owner`. jensvs authorized adding only the `codex` branch prefix, normal-hook commit, pushing this branch only, and opening a PR against `stele-build/stele:main` on 2026-11-09 15:30 Europe/Brussels, as relayed by Stele PM. No other naming rules were changed; no hook bypass is authorized.

## Approval

The user relayed jensvs's explicit approval from 2026-11-09 15:19 Europe/Brussels: “yes start with that”, and authorized recording it. Stele recorded the two unit evidence entries for `stele-build-owner` with `--confirmed-in-chat --by jensvs`. The existing private-distribution packed-manifest scenario changed only its repository owner; its e2e level and rationale were retained and its approval was refreshed through Stele with the same supplied authorization. Previous approval-log entries were preserved. No implementation-review or archive approval was recorded.

## Commands and results

All validation ran through interactive `zsh -ic` with `MISE_GO_VERSION=1.24.13` and `MISE_GOLANGCI_LINT_VERSION=2.13.2`.

- `npm ci`: passed. npm reported 22 dependency vulnerabilities (6 low, 13 moderate, 3 high); no dependency changes were made.
- Fresh pinned language release download from `stele-build/stele-languages` through the interactive GitHub wrapper, then `npm run languages:stage`: passed, including pinned integrity verification. The initial child-gh download failed authentication; the wrapper provided the configured organization access without changing credentials or authentication configuration.
- `npm run verify`: passed before and after the authorized `codex` prefix addition. Go core race-enabled coverage was exactly 100% (24,324/24,324 statements); lint, formatting, vet, TypeScript checking and 100% type coverage, native build, Node tests and packed-package integration tests passed.
- `npm run docs:build`: passed.
- `openspec validate stele-build-owner --strict`: passed.
- Proposal verification for `stele-build-owner`, `language-adapter-linkage` and the refreshed `private-distribution`: passed.
- `npm run stele -- validate --change stele-build-owner`: passed, both selected unit entries passed.
- `npm run verify:self`: final run passed, 551/551 selected tests (550 current passing results reused). The initial run failed one release-only test because it skipped without renderer inputs; the final run supplied the pinned verified renderer archive and embedding flags used by CI.
- `npm run check:changes`: passed all 43 active changes, with the pinned renderer checkout/browser harness and CI renderer flags enabled.
- `git diff --check`: passed. Pin versions, asset digests and manifest data are unchanged; npm lockfile, scope and registry settings are unchanged. The only retained old moved-repository reference is in an immutable historical approval snapshot.
- The initial branch-convention check rejected `codex/stele-build-owner`. After jensvs authorized the prefix addition, the branch passed; negative checks retain rejection of unknown prefixes and malformed branch names. Commit-message conventions are unchanged.

The checkout had no HOST-VALIDATION.md initially. The host handoffs in the adjacent adapter-discovery and android-instrumented worktrees were read; their relevant full-gate, docs, strict OpenSpec and Stele validation checks were covered above. Their branch-specific amend instructions were not applied to this branch.

Logs are under `/tmp/stele-build-owner-*.log`; the verified renderer asset and source harness are also under `/tmp`, outside this checkout. No generated build or evidence output is staged for commit.

## Follow-ups

- jensvs: review publishing and package-visibility access from the new organization repository to the existing user-owned GitHub Packages. `release.yml` publishing authentication still uses `GITHUB_TOKEN` unchanged.
- Review the pre-existing npm dependency audit findings separately.

Only a normal-hook commit, push of `codex/stele-build-owner`, and PR against `main` are authorized. No merge, tag, release or publication is authorized.

---

# Issue #173 host validation

Worktree: `/Users/m1/Projects/stele/worktrees/stele-validate-path-173`
Branch: `feat/validate-path-173`

Run from a normal interactive zsh on the Mac mini:

```sh
cd /Users/m1/Projects/stele/worktrees/stele-validate-path-173
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run lint
npm run docs:build
git commit -m 'feat(validate): select current capabilities with --path'
```

`npm ci` needs the existing `NODE_AUTH_TOKEN` from `~/.zshrc` (classic `read:packages`). The commit's pre-commit hook runs `npm test`; lint plus that hook completes `npm run verify`. Never bypass hooks. The user subsequently authorized pushing this branch and opening a PR.

Additional repository-wide Stele gates for CI:

```sh
npm run verify:self
npm run check:changes
npm run stele -- check --change validate-capability-paths
```

The user explicitly approved the plan and authorized pushing to a PR. Stele recorded all 30 evidence entries via agent-confirmed, attributed to jensvs, against review digest `sha256:07ab15351e932e7ebb52a31961be0f1c6792958219bdd73bffc50a83c44b191d`. The local change gate passes: strict OpenSpec validation, 8 requirements and 29 scenarios linked, 30/30 evidence entries approved, and 21/21 selected tests passed. No archive, PR merge, or release is authorized.

Implementation validation passed: lint, focused race tests, real bundled OpenSpec integration, docs build, and the normal implementation commit hook (`npm test`), including 100% Go core coverage (24,460/24,460), Node CLI tests, and packed-package integration tests. Early attempts encountered transient disk exhaustion; the final hook passed. The approval-record commit also uses the normal hooks.

---

# Host validation

Run from this worktree in interactive zsh. This session has unrestricted host access; these are also the commands for a maintainer rerun.

```sh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run lint
npm run verify
npx openspec validate archive-dirty-freshness --strict
# npm run verify includes the exact 100% core coverage and packed-package end-to-end gates.
# Commit normally: the pre-commit hook runs npm test again.
git commit -m "fix: compare archive evidence with recorded working-tree inputs"
```

Implementation review and plan approvals remain pending; no approval records may be written by this task. Do not push or publish.

Archive freshness review findings:
- `gitState` includes untracked files and excludes ignored files. The adapted patch uses tracked-only status for execution provenance; archive's all-path worktree policy is preserved.
- Recorded input hashes take precedence over revision blobs, including rc.33 records with incorrect HEAD provenance. Legacy evidence keeps blob fallback. Empty revisions still serialize without a revision field.
- Regressions cover clean/dirty run revisions, unrelated untracked/ignored output, changed/missing sources, legacy/revisionless comparison, and archive rejection. All three selected scenarios and linkage checks passed.
- Stele validation intentionally remains blocked by three `PLAN_UNAPPROVED` entries. No approval command or approval-log write was performed.
- Strict OpenSpec validation passed for this change and all 74 project items. Docs build passed.
- The first full gate failed only in the existing two-second adapter timeout test (`TestConformanceStopsAnAdapterThatDoesNotAnswer`, empty JSON under heavy concurrent host load). That test passed on its isolated race-enabled retry; the full gate was rerun without modifying it.
- The full retry reached 100% core coverage (24,336/24,336 statements) and a successful build. Two CLI compatibility snapshots then required the intended `unknown` to `unchanged` source comparison update and corresponding digest updates. Three fixture files changed; no revision field was added. The rerun CLI suite passed (68 passed, two release-only renderer checks skipped by the standard gate).
- `npm ci` passed with the existing 22 dependency audit findings; dependencies were not changed. The pinned adapter archive was fetched with the configured interactive GitHub wrapper and checksum-verified by the build, without changing authentication.
- `npm run test:package` passed after the snapshot updates. Together with the passing lint, formatting, vet, TypeScript checks, exact core coverage, build and CLI suite, all full-gate components passed. The normal commit hook reruns `npm test` on the final staged files.
- No push, PR, approval or release is authorized by this task. Logs: `/tmp/stele-archive-*.log`.

---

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
`npm run verify` gate. Never bypass hooks. The user authorized pushing this branch and PR #190; do not merge or release.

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

## PR #190 CI follow-up

GitHub reported no workflow runs while the PR conflicted with current main.
Merge `origin/main` (`7d94ccd`) without rewriting the published feature commit.
The sole conflict was this shared host handoff document; preserve both upstream
handoffs and the #172 results. No runner implementation conflict occurred.
OpenSpec approvals remain jensvs's responsibility; do not alter approval logs
or weaken gates to hide missing approvals.

## Issue #173 integration with current main

PR #191 initially reported a conflict with main at `7d94ccd`. Both host-validation sections were retained. The runner's repeated revision lookup was extracted into `executionRevision` to accommodate main's archive-freshness changes without exceeding the function-size lint limit; its behavior is unchanged. Lint and the approved change gate passed on rc.34 (21/21 tests). The merge commit uses the normal full pre-commit hook before the branch is updated, without a force push.


## PR #190 approval and integration, 2026-12-14

The user explicitly authorized recording the 27 pending OpenSpec plan approvals.
Stele recorded them by `jensvs` with `agent-confirmed` provenance, decision
`sha256:809cbc50d843a56fdeb983629701bf2c93681271da3dee6b710fb960e31c22fa`.
The plan content is unchanged apart from its generated approval fields. Proposal
verification and change validation passed, including all 27 selected tests.
Approval commit `660af22` was pushed with normal hooks passing at exactly 100%
core coverage (24,467/24,467 statements).

GitHub then reported a conflict with main at `5e51ce8`. Merge main without
rewriting history, retaining both this handoff and issue #173's handoff. Runner
code and the already shared deadline fix merged automatically. Keep the existing
approval records intact and use the normal commit hook for the merge. No
implementation-review or archive approval was recorded.

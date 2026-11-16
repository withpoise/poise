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

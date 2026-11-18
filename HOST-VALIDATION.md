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

The user explicitly approved the plan and authorized pushing to a PR. Stele recorded all 30 evidence entries via agent-confirmed, attributed to jensvs, against review digest `sha256:07ab15351e932e7ebb52a31961be0f1c6792958219bdd73bffc50a83c44b191d`. The local change gate passes: strict OpenSpec validation, 8 requirements and 29 scenarios linked, 30/30 evidence entries approved, and 21/21 selected tests passed. No archive, merge, or release is authorized.

Implementation validation passed: lint, focused race tests, real bundled OpenSpec integration, docs build, and the normal implementation commit hook (`npm test`), including 100% Go core coverage (24,460/24,460), Node CLI tests, and packed-package integration tests. Early attempts encountered transient disk exhaustion; the final hook passed. The approval-record commit also uses the normal hooks.

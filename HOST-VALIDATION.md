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

# Host validation — planned-screens

Run from this core worktree in a normal interactive zsh. Never print credentials. NODE_AUTH_TOKEN is loaded by ~/.zshrc.

```sh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run lint
npm run docs:build
./dist/stele check --change planned-screens
git add CHANGELOG.md docs/guide/mcp-review.md internal/stele/review_host_media_test.go internal/stele/gitisolation_test.go HOST-VALIDATION.md openspec/changes/planned-screens
git commit -m "docs(ui): record planned-screen approval and release sequence"
# The enabled pre-commit hook runs npm test; lint + hook completes npm run verify.
git push origin HEAD:refs/heads/feat/planned-screens
```

Push is authorised only for this task. Never use --no-verify or a force push. Do not tag, merge, open PRs or publish packages. Release-only commands are documentation for jensvs in the change's release-plan.md, not part of this gate.

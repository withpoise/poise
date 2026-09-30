## 0. Approval and baseline

- [x] 0.1 Get the maintainer's explicit approval of the verification levels in design.md (proposed, awaiting approval), the decisions, and the open questions. Only then does the maintainer run `stele approve --change pr-summary` (an agent runs it only after an explicit yes in chat, with `--confirmed-in-chat`), and the design table is marked approved. Verify that `npm run stele -- verify --stage proposal --change pr-summary` reports no `PLAN_UNAPPROVED`. Start no task in sections 1-6 before this.
- [x] 0.2 Merge `origin/main` if it moved, run `npm run stele -- ids --change pr-summary`, `npx openspec validate pr-summary --strict`, and the proposal check again; any `PLAN_APPROVAL_STALE` entry is re-approved by the maintainer.

## 1. Test environment hygiene

- [x] 1.1 Unset `GITHUB_STEP_SUMMARY` in `TestMain`, delete it in `tests/cli.test.mts` for every spawned binary unless a test sets it, and remove it from the consumer CI run in `tests/package_install_test.go`. Verify with `GITHUB_ACTIONS=true GITHUB_STEP_SUMMARY=<temp file> npm test` that the temporary file stays empty.

## 2. Options and sink

- [x] 2.1 Add `--summary-file PATH` and `--step-summary=auto|never` to `check`, `validate`, and `verify` in `cli.go`, rejecting other modes with exit code `2` before running anything, and add both to the help text. Verify the unknown-mode test (`scn.prsummary.a41d9ee95d8e.unit`) and the existing option tests pass.
- [x] 2.2 Add the summary sink in `summary.go`: created in `Run` for the three commands, fed one entry per scope where `writeReport` runs (including `--all` scopes and the `validate` inside `check`) and with `check`'s ID and annotation steps, and flushed after `routeCommand`: the file atomically (resolved from the root, directories created, a failure exits `2` naming the path), then the step summary by appending with the 1 MiB fallback and warnings. Verify `scn.prsummary.a1032664f3ea.unit`, `scn.prsummary.616f90d277e2.unit`, `scn.prsummary.b1e49f1433b5.unit`, `scn.prsummary.2d136a203996.unit`, and `scn.prsummary.6dbe24610cfc.unit` pass, and that standard output, JSON, report files, annotations, and exit codes are unchanged in the existing tests.

## 3. Summary model

- [x] 3.1 Add `summary_delta.go`: classify each change's requirements and scenarios as `+`, `~`, `=`, or `−` against the current specification by Verification-ID and text, with removed requirements resolved as `removedBehavior` does, and count per capability. Verify `scn.prsummary.e48fca9f84ce.unit` passes.
- [x] 3.2 Build the per-scope model from the entry: verdict and reasons from `humanReport`, status line, attention (breaking changes, diagnostic groups, failed tests without reasons, stale count), per-evidence status with the `classifyTests` staleness rule and `missing` for unanchored entries, plan approval per scenario, UI capture counts by state, and human review from `Stages.Review`. Verify `scn.prsummary.fcfb242e6ee7.unit`, `scn.prsummary.f561d62ea0be.unit`, `scn.prsummary.ab2dcab542ff.unit`, `scn.prsummary.53be7a503206.unit`, `scn.prsummary.8b286767c22d.unit`, and `scn.prsummary.2978c6135fe4.unit` pass.

## 4. Markdown rendering

- [x] 4.1 Add `summary_markdown.go`: the layout of design.md Decision 5 (scope table for `--all`, per-scope heading, status line, attention, capability lines, `<details>` rows, collapsed current specifications), the escaping of Decision 6, and the footer with the Stele version and revision. Add golden files under `internal/stele/testdata/summary/` with an explicit `-update` flag. Verify `scn.prsummary.1f214289c70a.unit`, `scn.prsummary.bc732f9c807a.unit`, `scn.prsummary.fcd4c194c0e0.unit`, `scn.prsummary.1a9ee35e170b.unit`, and `scn.prsummary.54064b7af02a.unit` pass.
- [x] 4.2 Add the 64,000-byte bound with the monotone search over rows, then attention entries, then capability lines, and the "not shown" lines. Verify `scn.prsummary.ba17098ae383.unit` passes and that the summary of a synthetic `--all` run of 20 large changes also stays within the bound.

## 5. End to end, CI, and documentation

- [x] 5.1 Add the e2e test to `tests/cli.test.mts`: the built CLI with `GITHUB_ACTIONS=true` and a temporary `GITHUB_STEP_SUMMARY` holding a line appends the summary, byte-identical to its `--summary-file` output. Verify `scn.prsummary.b1e49f1433b5.e2e` passes with `npm run test:node`.
- [x] 5.2 Update `docs/guide/continuous-integration.md`: `--summary-file artifacts/stele-summary.md` on the check line, the file in the uploaded artifact, `pull-requests: write`, the comment step of design.md Decision 8, a "Summary on the pull request" section (step summary, bound, what is left out and why, `--step-summary=never`, `actions/github-script` as an alternative). Update `guideCheckRun` and `guideWorkflowProblems` in `tests/workflow_test.go` to require the check line with `--summary-file`, the marker, the comment step's fork guard, and `pull-requests: write`, and `ciGateProblems` to reject `--step-summary=never` in either gate; add the matching broken-workflow cases. Verify `go test -tags integration ./tests -run 'TestContinuousIntegration'` passes and each new case fails when its line is removed.
- [x] 5.3 In `.github/workflows/ci.yml`, leave every gate step, condition, and runner unchanged; write each change's summary file from `scripts/check-changes.mjs`, upload them after the `check-changes` gate step, and add the `pr-summary` comment job of design.md Decision 9, guarded by `summaryJobProblems` in `tests/workflow_test.go` with broken-workflow cases. Verify the workflow tests pass.
- [x] 5.4 Update `docs/reference/cli.md`: both options in the synopses, `OUTPUT`, and the output options table, and a "Pull request summary" section (content, marks, bound and truncation, what is never included, step summary limit, determinism); add a CHANGELOG "Unreleased" entry. Verify `npm run docs:build` passes with no dead links.

## 6. Gate

- [x] 6.1 Add `@implements` anchors for the six requirements and `@verifies` anchors for the twenty evidence entries. Verify `npm run verify` passes with exactly 100% Go statement coverage, golangci-lint, and 100% TypeScript type coverage, and that `npm run stele -- check --change pr-summary` passes.
- [x] 6.2 Run `npm run stele -- check --change pr-summary --summary-file artifacts/stele-summary.md` and read the file: the delta shows this change's six `+` requirements and nineteen `+` scenarios, and nothing from the sentinel list of Decision 6 appears. Verify `npm run docs:build` passes.
- [x] 6.3 After pushing, check once in the `check-changes` job page of the pull request that each active change's summary renders as designed (details collapse, marks, escaped titles). Record the observation in the pull request description. Verified by the maintainer: the sticky summary comment rendered as designed on jensvansteen/stele#81 and #80.

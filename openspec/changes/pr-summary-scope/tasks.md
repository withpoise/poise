## 0. Approval and baseline

- [ ] 0.1 Get the maintainer's explicit approval of the verification levels in design.md (proposed, awaiting approval), the decisions, and the open questions. Only then does the maintainer run `stele approve --change pr-summary-scope` (an agent runs it only after an explicit yes in chat, with `--confirmed-in-chat`), and the design table is marked approved. Verify that `npm run stele -- verify --stage proposal --change pr-summary-scope` reports no `PLAN_UNAPPROVED`. Start no task in sections 1-5 before this.
- [ ] 0.2 Make sure `pr-summary` is archived before this change (in its own pull request, or first in this branch as the maintainer decides), so that `openspec/specs/pr-summary/spec.md` holds the two requirements this change modifies. Merge `origin/main`, run `npm run stele -- ids --change pr-summary-scope`, and verify that `npx openspec validate pr-summary-scope --strict` no longer reports that archive would refuse the delta and the proposal check has no finding other than approvals; any `PLAN_APPROVAL_STALE` entry is re-approved by the maintainer.

## 1. Option and changed files

- [ ] 1.1 Add `--summary-base REF` to `check`, `validate`, and `verify` in `cli.go` and the help text; an empty value is no base. Verify the existing option tests pass and `stele check --help` lists the option.
- [ ] 1.2 Add `summary_base.go`: when the sink will write a summary and `REF` is not empty, resolve the merge base of `REF` and `HEAD` and list the changed files root-relative (tracked changes against the working tree with `--relative`, and untracked files Git does not ignore) in `newSummarySink`, before `routeCommand`; record a fixed reason when Git cannot compare, never Git's own output. Verify with fixture repositories built by `fixtureGit` that a committed edit, a working-tree edit, and an untracked file are listed, an ignored file is not, and each failure mode (no work tree, unknown ref, no commit, depth-1 clone) gives its reason.
- [ ] 1.3 Classify each change scope: changed by the pull request when a changed file lies under its change directory, touched anchors when a changed file is the path of one of its resolved code or test links, with the count of such files. Verify with unit cases over given file lists, including a change directory whose name is a prefix of another's.

## 2. Layout

- [ ] 2.1 In `summary_markdown.go`, render `--all` with a base as design.md Decision 4 describes: the run's verdict line with `REF` and the abbreviated merge base, the changed changes' sections or the "changes no active change" line, the other-changes list (touched anchors first), and the collapsed current specifications; keep the other-change lines when truncating. Verify `scn.prsummary.83c423f3f24b.integration` and `scn.prsummary.7e54e08636ff.integration` pass against golden files, and the existing golden files are unchanged.
- [ ] 2.2 Render a single unchanged change as its one list line and a changed change as today; ignore the base for `--specs`. Verify `scn.prsummary.dffffe849784.integration` passes and standard output, JSON, and exit codes match the run without a base.
- [ ] 2.3 Render the fallback line and write the warning to standard error, keeping the exit code. Verify `scn.prsummary.22e65f8508d3.integration` and `scn.prsummary.07512f1df35e.integration` pass, and that the existing tests `scn.prsummary.a1032664f3ea.unit`, `scn.prsummary.bc732f9c807a.unit`, `scn.prsummary.616f90d277e2.unit`, `scn.prsummary.1a9ee35e170b.unit`, `scn.prsummary.54064b7af02a.unit`, and `scn.prsummary.fcd4c194c0e0.unit` still pass, with an escaped `REF` added to the escaping test's inputs.

## 3. CI and workflow guards

- [ ] 3.1 In `.github/workflows/ci.yml`, give the `check-changes` checkout `fetch-depth: 0`; in `scripts/check-changes.mjs`, pass `--summary-base origin/$GITHUB_BASE_REF` to each run when `GITHUB_BASE_REF` is set; in the `pr-summary` job, write the summaries with a `### ` heading first and the one-line summaries after them, keeping the marker and the 65,000-character fallback. Leave every gate `run:` line, condition, and runner unchanged.
- [ ] 3.2 Extend `tests/workflow_test.go`: problems for `check-changes` without `fetch-depth: 0`, `scripts/check-changes.mjs` without `--summary-base`, and a comment job without the heading-first ordering, each with a broken-workflow case. Verify `go test -tags integration ./tests -run 'TestContinuousIntegration'` passes and each new case fails when its line is removed.

## 4. Documentation

- [ ] 4.1 Update `docs/guide/continuous-integration.md`: `fetch-depth: 0` on the checkout, the check line of design.md Decision 6, and in "Summary on the pull request" what reviewers see with a base, why the full history is needed, and the fallback line. Update `guideCheckRun` and `guideWorkflowProblems` to require the new check line and `fetch-depth: 0`, with broken-guide cases. Verify the workflow tests pass.
- [ ] 4.2 Update `docs/reference/cli.md`: `--summary-base` in the `SUMMARY` synopsis and options table, the layout with a base, the two tiers, the Git requirements (merge base present, working tree and untracked files count, ignored files do not), the fallback, and the allow-list addition; add a CHANGELOG "Unreleased" entry. Verify `npm run docs:build` passes with no dead links.

## 5. Gate

- [ ] 5.1 Add an `@implements req.prsummary.d4a766d3c4fc` anchor and keep the existing anchors of the two modified requirements; add `@verifies` anchors for the five new integration entries. Verify `npm run verify` passes with exactly 100% Go statement coverage, golangci-lint, and 100% TypeScript type coverage, and `npm run stele -- check --change pr-summary-scope` passes.
- [ ] 5.2 Run `npm run stele -- check --all --summary-base origin/main --summary-file artifacts/stele-summary.md` on the branch and read the file: it leads with `pr-summary-scope` and lists every other active change as one line. Record the observation in the pull request description.

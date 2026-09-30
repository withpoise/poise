## Why

A pull request checked by Stele today explains itself only through workflow annotations: findings pinned to diff lines, capped by GitHub at ten errors and ten warnings per step, with no overview. A reviewer cannot see what behavior the pull request adds, changes, or removes, whether its plan is approved, which scenarios are proven at which level, or why the verdict is what it is, without downloading the report artifact or running Stele locally. Stele already computes all of this deterministically; it only lacks a reviewer-facing rendering where reviewers look.

## What Changes

- `stele check`, `stele validate`, and `stele verify` accept `--summary-file PATH` and write one GitHub-flavoured Markdown summary of the run: with `--all`, one document for every scope.
- The summary leads with the behavior delta of each change: per capability, the requirements and scenarios the change adds (`+`), modifies (`~`), or removes (`−`), derived from its delta specifications against the current specifications. Removed behavior is listed as breaking.
- Per scenario it shows the plan approval of its evidence and each evidence entry's level and status (passed, failed, stale, not run); per run the attention items (findings grouped by diagnostic code with counts, failed and stale tests), a UI capture count per UI scope (no images, no references), the human review state, and the verdict with its reasons.
- The summary is bounded to 64,000 bytes, so it fits a GitHub comment (65,536 characters) with room for a marker, and far below the 1 MiB step-summary limit. Detail sits in collapsed `<details>` sections, and when it does not fit, rows are cut deterministically and the number left out is stated.
- It is deterministic (byte-identical for identical input, no durations or timestamps) and safe to publish: only Stele's own identities, titles, states, and counts; never test output, failure reasons, UI findings or references, attachment paths, review notes, environment values, or URLs. Titles are escaped so they cannot inject HTML or mention people.
- In GitHub Actions the summary is appended to `$GITHUB_STEP_SUMMARY` automatically; `--step-summary=never` opts out, and the 1 MiB limit of the step is respected.
- The continuous integration guide adds a copyable workflow step that posts or updates one sticky pull request comment, identified by a hidden marker, with `gh`. Posting stays outside Stele: the binary gains no GitHub API client and no token handling.
- This repository's `check-changes` gate writes each active change's summary to its job's step summary through the built Stele; the gate steps and their job conditions are unchanged.

## Capabilities

### New Capabilities

- `pr-summary`: a bounded, deterministic Markdown summary of a Stele run for pull request review, led by the behavior delta, written to a file or to the GitHub Actions step summary.

### Modified Capabilities

None. The terminal report, annotations, JSON output, report and evidence files, and exit codes stay as they are.

## Impact

- Code: new summary model and renderer under `internal/stele` beside `annotations.go` and `report.go`; option parsing in `cli.go`; the check, validate, verify, and every-scope paths hand their report input to the summary, as they do for annotations. No new dependency.
- Tests: golden Markdown files under `internal/stele/testdata/summary/`; one e2e test of the built CLI; `tests/workflow_test.go` extended for the guide's comment step.
- Docs: `docs/reference/cli.md` (options, a "Pull request summary" section), `docs/guide/continuous-integration.md` (workflow with the step summary, the summary file, the comment step, and `pull-requests: write`), CHANGELOG "Unreleased".
- CI: `.github/workflows/ci.yml` comments only; `verify:self` gains the step summary once `stele-published` is a release with this change.
- No dependency on other in-flight changes; it adds a new capability only, so it has no archive-order constraint.

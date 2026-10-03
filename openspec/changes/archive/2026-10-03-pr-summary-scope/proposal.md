## Why

The first real pull request summary (the comment on jensvansteen/stele#81) led with `adapter-contracts`, a change the pull request never touched, and buried the pull request's own change, `design-coverage`, among eleven others (jensvansteen/stele#82). The summary covers every scope the run checks, and the gate checks every active change, so every pull request gets every change in full. A reviewer needs the pull request's own behavior change first, and only the verdict of the rest.

## What Changes

- `stele check`, `stele validate`, and `stele verify` accept `--summary-base REF`, the branch the pull request merges into. Stele asks Git, once and before the run, which files differ between the merge base of `REF` and `HEAD` and the working tree, plus untracked files Git does not ignore.
- A change is *changed by the pull request* when one of those files lies in its `openspec/changes/<name>/` directory. It has *touched anchors* when one of those files holds one of its resolved `@implements` or `@verifies` anchors.
- With `--all`, the summary starts with the verdict of the whole run and the base it compared with, then shows the full sections of the changed changes, then every other active change as one line with its verdict (changes with touched anchors first, with the number of such files), then the collapsed current specifications. With `--change`, an unchanged change's summary collapses to that one line; a changed one is unchanged. With `--specs`, nothing changes.
- When Git cannot compare (not a work tree, an unknown `REF`, a shallow clone without the merge base), the summary is the one without a base, preceded by a line that says so, and Stele warns on standard error. Verdicts, standard output, JSON, reports, annotations, and exit codes never depend on `--summary-base`.
- The summary stays deterministic: the same commits, working tree, and `REF` give the same bytes, whatever the run writes. The allow-list of published content gains `REF` and the abbreviated merge base commit, escaped like titles.
- The continuous integration guide checks out with `fetch-depth: 0` and passes `--summary-base "${GITHUB_BASE_REF:+origin/$GITHUB_BASE_REF}"`, which is empty, and so no base, on pushes.
- This repository's `check-changes` job checks out full history and `scripts/check-changes.mjs` passes the pull request's base to each change's run; the comment job puts the full summaries first and the one-line summaries after them. `tests/workflow_test.go` guards both and the guide's check line.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pr-summary`: adds "Lead with the changes a pull request touches" (`--summary-base`), and modifies "Write a pull request summary of a run" (the `--all` layout and the single-scope heading apply without a base; output and exit codes are the same with and without a base) and "Keep the summary deterministic and safe to publish" (the base reference and merge base commit join the allow-list, Git output does not). "Lead with the behavior delta" is unchanged: a change's section still leads with its delta; the base only decides which changes get a section.

## Impact

- Code: `internal/stele` — option parsing in `cli.go`; the summary sink resolves the base and changed files before the run; a scope's anchored files come from its report; the `--all` and single-scope layouts in `summary_markdown.go`; the Git listing is shared with `review_git.go`'s merge-base diff. No new dependency.
- Tests: fixture Git repositories through `fixtureGit`; golden files under `internal/stele/testdata/summary/`; `tests/workflow_test.go` guards for `fetch-depth: 0` in `check-changes`, the base in `scripts/check-changes.mjs`, the comment job's ordering, and the guide's check line.
- Docs: `docs/reference/cli.md` (option, layout with a base, Git requirements), `docs/guide/continuous-integration.md` (checkout depth, check line, what reviewers see), CHANGELOG "Unreleased".
- CI: `.github/workflows/ci.yml` (`check-changes` checkout depth, comment ordering); gate `run:` lines and conditions unchanged.
- Dependency: the `pr-summary` change must be archived before this change, because this change modifies requirements that exist only once `pr-summary` is merged into `openspec/specs/`. The parallel `spec-links` change edits `summaryAttention` in `internal/stele/summary.go`; the edits touch different functions.

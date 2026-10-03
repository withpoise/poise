## Context

See proposal.md for the problem. The current state that shapes the approach:

- **The summary sink.** `newSummarySink` is created in `Run` for `check`, `validate`, and `verify` before `routeCommand`, collects one `summaryScope` per scope from the same `humanReportInput` as the terminal report, and `flush` renders the document after the run. `pr-summary` Decision 4 chose to summarize the scopes the run checks and rejected a Git base as fragile; #82 shows the cost of that choice.
- **What a scope knows about its code.** A scope's `Report` has, per requirement, `CodeLinks`, and per scenario, `TestLinks`, each with a root-relative `Path` and a `State`; `resolved` links are the change's anchors. A change `MODIFIED`-ing existing behavior owns the anchors of that behavior too.
- **Git is already an input.** The report records the revision and dirtiness, and `review_git.go` lists the files changed since a merge base with `git merge-base`, `git diff --name-status -z`, and `git ls-files --others --exclude-standard -z`, using `origin/HEAD` as the base. Tests create repositories only through `fixtureGit`.
- **This repository's CI** runs `stele check --change <c>` once per active change (`scripts/check-changes.mjs`, about 13 minutes); each run writes `artifacts/pr-summary/<c>.md`, and the `pr-summary` job, on the Mac without a checkout, concatenates them in name order under a marker. `check-changes` checks out with the default depth 1. `tests/workflow_test.go` fixes the gate `run:` lines, conditions, and the comment job's permissions.
- **Consumers** use the guide's single `npx stele check --all --summary-file artifacts/stele-summary.md`, on `pull_request` and on pushes to `main`, with a depth-1 checkout.
- **Archive order.** `pr-summary` is merged but not archived, so `openspec/specs/pr-summary/` does not exist yet. OpenSpec reports that it would refuse to archive this change's `MODIFIED` requirements until it does.

## Goals / Non-Goals

**Goals:**

- The pull request's own changes lead the summary; every other checked change keeps a one-line verdict, so a red gate is always explained on the page.
- Stele decides which changes a pull request touches, deterministically from the repository and one reference, testable with fixture repositories.
- One flag in the consumer workflow, and no summary logic in shell beyond ordering files in this repository's comment job.

**Non-Goals:**

- Changing what the gate checks or any verdict: `--summary-base` shapes the summary only.
- Talking to the GitHub API to learn a pull request's files or base.
- Hunk-level precision (Decision 3), and a base for `--specs`.
- Changing the review service's own merge-base listing.

## Decisions

### 1. Stele derives the touched changes from `--summary-base REF` (option B)

`check`, `validate`, and `verify` accept `--summary-base REF`, next to `--summary-file`. Stele runs `git merge-base REF HEAD`, then lists the files that differ between that commit and the working tree (`git diff --name-only -z --no-renames --relative <merge-base> --`) and the untracked files Git does not ignore (`git ls-files --others --exclude-standard -z`), all from the project root, so paths are root-relative even when `--root` is a subdirectory of the repository. An empty `REF` is no base, so one workflow line serves pull requests and pushes.

*Why B:* the classification needs more than folder names. Only Stele knows each change's directory under the configured OpenSpec root and its resolved anchors, so the "touched anchors" tier (Decision 3) is only possible in Stele. The logic lives in Go, tested with real fixture repositories at 100% coverage, and the consumer adds one flag. A local run with `--summary-base origin/main` previews the comment, including uncommitted work.

*Alternatives:*
- **A: `--summary-changes a,b`**, computed in the workflow from `git diff --name-only $BASE...$HEAD | sed …`. Core stays free of Git, but every consumer copies a shell pipeline that must know the changes directory, and the anchor tier is impossible. Rejected.
- **A′: `--summary-changed-files FILE`**, a list the workflow writes with `git diff`. Core could classify both tiers purely, but the workflow still owns the Git invocation, the merge-base semantics, and the shallow-clone failure, and each consumer gets them slightly wrong. Rejected in favor of doing the same work in Stele once.

### 2. When and how the files are listed

The sink resolves the base and lists the files in `newSummarySink`, before `routeCommand`, only when a summary will be written and `REF` is not empty. Listing before the run keeps evidence, reports, and captures the run writes out of the set (scenario "Ignore files the run writes"); `--exclude-standard` already leaves out ignored files. The working tree and untracked files count, as in the review service, so a local preview shows uncommitted work; in CI the working tree equals `HEAD`. Git runs with `-C <root>` through the existing `reviewGitBytes` helper; a new function in `summary_base.go` owns the summary's listing, and `reviewChangedFiles` is left as it is.

*Alternative:* `git diff REF...HEAD` (committed only). Deterministic too, but a developer's preview would miss a change they have not committed yet. Rejected.

### 3. Two tiers: the change directory leads, touched anchors are a mark

A change is *changed by the pull request* when a changed file lies under its change directory: the pull request adds, edits, or plans it. Only those changes get a full section. A change whose resolved `@implements` or `@verifies` anchors sit in a changed file has *touched anchors*: its line goes first among the others and gives the number of such files, because its verdict may move with the pull request.

*Why not lead with touched anchors too:* on #81, seven active changes had an anchor in a file the pull request edited (`design-coverage` in 21 files, `mcp-review-interface` in 7, `review-contract-enrichment` and `ui-capture-preview` in 4, `adoption-feedback`, `ordered-implementation-anchors`, and `pr-summary` in 1): shared files such as `cli.go` carry anchors of many changes, and `MODIFIED` requirements carry anchors of old behavior. Leading with all seven would bring back the buried-change problem. *Alternative, deferred:* intersect diff hunks with anchor declaration spans. It needs hunk parsing and declaration ranges for every language adapter, more Git surface than this fix warrants.

### 4. The layout with a base

With `--all`:

```markdown
**FAILED** 1 of 13 scopes failed · compared with `origin/main` at `2aa8470c1d3e`

#### change `design-coverage` · PASSED
… the section as today: verdict, status, attention, behavior delta, UI …

**Other active changes**

- change `mcp-review-interface` · PASSED · anchors in 7 changed files
- change `adapter-contracts` · FAILED — test execution
- …

<details><summary>current specifications · PASSED</summary> … </details>
```

- The scope table is replaced by the other-changes list, so no verdict appears twice. The list is visible, not collapsed, so a failing unrelated change that turns the gate red is on the page.
- With no changed change, "This pull request changes no active change." takes the sections' place.
- Truncation (`pr-summary` Decision 5) is unchanged: the other-change lines, like verdict lines, are never cut; rows, attention, capability lines, and then whole sections are.

With `--change`, a changed change's summary is exactly today's. Any other change's summary is one Markdown list line, `- change \`a\` · **PASSED** · not changed by this pull request` plus ` · anchors in N changed files`, or the failed stages when it failed. With `--specs` the base is ignored and Git is not run.

### 5. When Git cannot compare: say so, fall back, keep the exit code

Outside a work tree, with an unknown `REF`, without a commit at `HEAD`, or without a merge base (a shallow clone), the summary is the one without a base, preceded by `> Stele could not determine the changes of this pull request from \`REF\`; showing every change.`, and standard error gets a warning with the same fixed reason. Git's own messages are never copied, because they can carry remote URLs. The exit code stays: the summary is a presentation, as with the step summary (`pr-summary` Decision 7), and the line keeps the misconfiguration visible on the pull request.

*Alternative:* exit with code `2`. A missing `fetch-depth: 0` would turn a passing gate red for a cosmetic output. Rejected.

### 6. The consumer workflow

The guide's checkout gets `fetch-depth: 0` and the check line becomes:

```yaml
        run: npx stele check --all --summary-file artifacts/stele-summary.md --summary-base "${GITHUB_BASE_REF:+origin/$GITHUB_BASE_REF}"
```

`GITHUB_BASE_REF` is set only for pull request events, so pushes get an empty base and the full layout. The value reaches the shell as an environment variable in quotes, never through `${{ }}` expression interpolation, so a branch name cannot inject commands. `origin/<base>` is the tip that `actions/checkout` merged the pull request into, so the merge base is the pull request's fork point.

*Alternatives:* `github.event.pull_request.base.sha` is the base when the event fired; if the base branch moved since, the diff also contains the commits merged into it, and their changes would lead. `HEAD^1` is right only for merge-commit checkouts. Rejected. `fetch-depth: 0` is documented as required; a depth-1 checkout gets the fallback line (Decision 5).

### 7. This repository's CI

- `check-changes` checks out with `fetch-depth: 0` (the repository history is about 10 MB).
- `scripts/check-changes.mjs` passes `--summary-base origin/$GITHUB_BASE_REF` to each change's run when `GITHUB_BASE_REF` is set. The gate step, its `run:` line, conditions, and runner stay exactly as `workflow_test.go` requires.
- The `pr-summary` job writes the files that hold a `### ` heading first, then the one-line summaries, then keeps its 65,000-character fallback. That split is the only summary logic in shell, and it relies on the single-scope shapes the spec fixes.
- `workflow_test.go` adds guard problems for `check-changes` without `fetch-depth: 0`, `scripts/check-changes.mjs` without `--summary-base`, a comment job without the heading-first ordering, and the guide's new `guideCheckRun` and `fetch-depth: 0`, each with a broken-workflow case.

*Alternative:* run `stele check --all` once in `check-changes` so Stele composes one document. It would also check the current specifications with the local build, about five more minutes on the longest job, and duplicate `verify:self`. Rejected.

### 8. Placement

`summary_base.go` (base resolution, changed files, classification) beside `summary.go`; the layouts in `summary_markdown.go`; `--summary-base` parsing in `cli.go`. Tests in `summary_base_test.go` with repositories built by `fixtureGit`, and golden files in `internal/stele/testdata/summary/`.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Placement (advisory) | Rationale |
|---|---|---|---|---|
| Lead with the change the pull request changes | integration | `scn.prsummary.83c423f3f24b.integration` | `internal/stele/summary_base_test.go` | Merge-base resolution, committed versus working-tree changes, root-relative paths, and the two tiers could each be wrong; only real Git in a fixture repository shows which files it reports. The golden layout is compared in the same test. |
| Say that the pull request changes no active change | integration | `scn.prsummary.7e54e08636ff.integration` | `internal/stele/summary_base_test.go` | An empty changed set could render no sections and no statement, or fall back to the full layout. Needs a real branch to produce the empty set. |
| Collapse an unchanged change to one line | integration | `scn.prsummary.dffffe849784.integration` | `internal/stele/summary_base_test.go` | The base could leak into stdout, JSON, or the exit code, or the single-scope shape could break the comment ordering. In-process `check` twice over a fixture repository. |
| Fall back when the base cannot be compared | integration | `scn.prsummary.22e65f8508d3.integration` | `internal/stele/summary_base_test.go` | Git failure modes (unknown ref, missing merge base in a shallow clone) are only real with Git; a stub would restate the parser. A `--depth 1` clone of a fixture repository. |
| Ignore files the run writes | integration | `scn.prsummary.07512f1df35e.integration` | `internal/stele/summary_base_test.go` | Listing after the run, or without `--exclude-standard`, would make the summary depend on the run's own output. Needs real ignore rules. |
| Write the summary whatever the verdict | unit | `scn.prsummary.a1032664f3ea.unit` | `internal/stele/cli_test.go` (existing test) | The requirement's text changed, its behavior without a base did not; the existing in-process comparison stays the evidence and runs again against the modified requirement. |
| Summarize every scope in one document | unit | `scn.prsummary.bc732f9c807a.unit` | `internal/stele/summary_test.go` (existing test) | Guards that the layout without a base is unchanged by the new branch in the renderer. Existing golden file. |
| Fail when the summary cannot be written | unit | `scn.prsummary.616f90d277e2.unit` | `internal/stele/cli_test.go` (existing test) | Unchanged behavior; the existing test stays the evidence. |
| Render identical summaries for identical inputs | unit | `scn.prsummary.1a9ee35e170b.unit` | `internal/stele/summary_test.go` (existing test) | The added content must not bring in order dependence; the existing shuffled-input test stays the evidence. |
| Leave out text that may carry secrets | unit | `scn.prsummary.54064b7af02a.unit` | `internal/stele/summary_test.go` (existing test) | The allow-list grew by the base reference and commit; the existing sentinel test stays the evidence, and the fallback test covers that Git output is not copied. |
| Escape titles taken from specifications | unit | `scn.prsummary.fcd4c194c0e0.unit` | `internal/stele/summary_markdown_test.go` (existing test) | The base reference goes through the same escaping function; the existing exact-string test stays the evidence. |

The workflow, `scripts/check-changes.mjs`, and the guide get no plan entries: YAML, scripts outside the verifier, and Markdown carry no anchors (`ci-gates` Decision 6). `tests/workflow_test.go` guards them (Decision 7).

## Risks / Trade-offs

- [A consumer keeps the default depth-1 checkout] → The fallback line names the base on the pull request, the warning is in the log, and the guide says `fetch-depth: 0` is required.
- [A change edited only in shared code does not lead] → It is listed first among the others with its touched-anchor count and its verdict; editing its plan or specs makes it lead.
- [The comment job's heading split in this repository is shell] → It depends only on the two single-scope shapes the spec fixes, and `workflow_test.go` guards its presence.
- [This change modifies requirements that exist only after `pr-summary` is archived] → Archive `pr-summary` first (task 0.2); until then OpenSpec reports that archive would refuse this delta, and `openspec validate --strict` still passes.
- [The parallel `spec-links` change edits `summaryAttention` in `summary.go`] → Different functions; merge `origin/main` before implementation.

## Open Questions

- Should changes with touched anchors lead with full sections too (Decision 3)? The plan says no, based on #81.
- Should `pr-summary` be archived in this change's pull request, or in its own first? Its task 6.3 (checking the rendered job page once) is still open.

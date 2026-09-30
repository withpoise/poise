## Context

See proposal.md for the problem. The current state that shapes the approach:

- **The report model.** `validate`, `verify`, and every `--all` scope build a `humanReportInput` (the `Report`, the stored or fresh `TestExecution`s, the current input digest) and turn it into `humanReport`: verdict text and reasons, check lines, diagnostic groups with meaning and first items, failed and stale tests. `annotations.go` already renders that model a second way, collected in an `annotationSink` that `Run` creates before `routeCommand` and flushes after it, so `check` (which routes `validate` internally) and every `--all` scope feed one sink.
- **What a `Report` knows.** Per requirement and scenario: ID, title, source, linkage, execution state, and under a version 2 plan each `PlannedEvidence` (level, target, approval). `Report.UI` has every UI scope with approval, verdict, and captures by state. `Stages.Review` carries the change's implementation-review status and reviewed revision (`projectReportReview`). Per-evidence outcomes and staleness come from the executions, as `classifyTests` computes them.
- **What no one computes yet: the delta.** `ParsedSpecs` keeps delta requirements with their IDs and `Removed` names, but not whether a requirement or scenario is new, changed, or unchanged. `currentRequirements` and `removedBehavior` already read a capability's current specification by capability name, and MODIFIED requirements keep their Verification-IDs (`loadBaseIdentities`), so identity comparison is available.
- **Environment seam and test hygiene.** `lookupEnv` is the seam for `GITHUB_ACTIONS`; `TestMain` unsets `GITHUB_ACTIONS` and `GITHUB_WORKSPACE`, `tests/cli.test.mts` deletes `GITHUB_ACTIONS`, and the consumer CI test in `tests/package_install_test.go` sets `GITHUB_ACTIONS=true` on purpose.
- **CI.** `ci.yml` has two gate jobs guarded by `tests/workflow_test.go`: each gate step's `run:` line is fixed, may carry no `if:` or `continue-on-error`, and the job header has exactly one trusted-PR guard. `check-changes` runs the built `dist/stele check --change <c>` once per active change; `self-verify` runs the published package. The guide's workflow must keep a line `run: npx stele check --all` (guarded) and Node 24.
- **Human review records** live in `artifacts/review.json`, which this repository's `.gitignore` excludes, so a CI checkout usually shows `not reviewed`.

## Goals / Non-Goals

**Goals:**

- A reviewer understands a pull request's behavior change, its proof, and its verdict from the pull request page alone.
- One rendering, derived from the same run as the verdict and the exit code, never a second judgment.
- Safe to post publicly on any repository, and within GitHub's size limits by construction.

**Non-Goals:**

- A GitHub API client, tokens, or network access in Stele; posting stays in the workflow.
- Deciding from Git which changes a pull request "carries" (Decision 4).
- Links to GitHub file views, images, or any URL (Decision 6).
- A summary for `stele test`, which has no linkage verdict; summaries of other CI systems' formats.
- Changing the terminal report, annotations, JSON output, or report files.

## Decisions

### 1. An output of the gate commands, not a separate `stele summary` command

`--summary-file PATH` and `--step-summary=auto|never` join `check`, `validate`, and `verify`, next to `--report-file` and `--annotations`. The summary is a third rendering of the run that produced the exit code, so it cannot disagree with it, and a CI job needs no second step to produce it.

*Alternative:* `stele summary [--change|--specs|--all]` reading the saved report and evidence. It would re-derive verdicts in a second process, could not know `check`'s ID and annotation steps, would read whatever `--evidence-file` default happens to exist, and costs every user another workflow step. Rejected.

### 2. Rendered from the run's report model plus the delta, not from `ReviewSnapshotV1`

A `summarySink`, like `annotationSink`, is created in `Run` for these three commands, receives one entry per scope from `options.writeReport`'s path (the `humanReportInput` and the built `humanReport`) and `check`'s step summaries, and is flushed after `routeCommand`. Per-evidence status is computed from the entry's executions with the same staleness rule as `classifyTests`; plan approval from `PlannedEvidence`; UI from `Report.UI`; human review from `Stages.Review`.

*Alternative:* render the implementation-phase review snapshot, which already has per-evidence execution, attention, and human review. It reads the stored evidence at the default path instead of this run's, is composed only for changes, carries excerpts and review notes that must not be published, and its attention classes differ from the terminal report's diagnostic groups. Reusing it would give the pull request a second vocabulary for the same findings. Rejected; the snapshot remains the review service's contract.

### 3. The delta by Verification-ID against the current specification

For each capability of a change, the current specification is read once (`currentRequirements`), and classification follows the spec: requirement `+` or `~` by whether its ID exists there; scenario `+`, `~`, or `=` by ID and text (`Scenario.Text`, which excludes the ID line); `−` for REMOVED requirements (resolved as `removedBehavior` does) and for current scenarios of a modified requirement that the change declares nowhere. Order is specification order, which the parser already gives.

*Alternative:* the delta section headers (`ADDED`, `MODIFIED`). They say nothing about scenarios, because a MODIFIED requirement repeats all of them, and a RENAMED requirement keeps its ID. Identity comparison is exact and reuses Stele's own rule that an ID names the behavior. Chosen.

### 4. The summary covers the scopes the run checks

With `--change`, that change; with `--all`, every active change and the current specifications. Stele does not ask Git which changes differ from the base branch.

*Why:* under "merge changes complete" (continuous-integration guide), the active changes on a pull request branch are its own. A Git-based filter depends on fetch depth and base ref naming, differs between local runs and CI, and would make the summary disagree with the gate, which checks every active change. *Alternative, rejected:* `--base REF` with a merge-base diff, as `reviewChangedFiles` does for the review service.

### 5. Bounded by one budget, truncated by a monotone search

- **Budget:** 64,000 bytes for both destinations. The guide's comment adds a 23-byte marker line; 64,023 bytes are at most 64,023 characters, below GitHub's 65,536-character comment limit. It is also 1/16 of the 1 MiB step-summary limit, so `check-changes` can append one per active change.
- **Layout:** per scope a heading with the verdict, the status line, the attention list, then per capability one count line and a `<details>` block with a table of requirement and scenario rows. `--all` adds the scope table on top and puts the current specifications in their own `<details>`.
- **Truncation:** render with all rows; if too large, find by binary search the largest number of rows *k* (counted in scope, then specification order) whose rendering fits, and add "… N requirements and M scenarios not shown; run `stele check --change <c>`" to each section that lost rows. Rendering size grows with *k*, so the search is exact and deterministic. If *k* = 0 still does not fit, the same search runs over attention entries, then capability lines. Verdict lines are never cut. The renderer only emits whole blocks, so it never ends inside a `<details>` or a table.

*Alternatives:* fixed per-list caps like the terminal report's five items (wastes the budget on small pull requests and still overflows with many capabilities); cutting the byte stream (breaks Markdown and HTML). Rejected.

### 6. An allow-list of content, and escaping for everything taken from files

The summary contains only what the spec lists. Test failure reasons and output are left out: comments posted with `gh` are not covered by GitHub's secret masking, and test output can echo tokens. UI findings, reference paths, attachment paths, and review notes are left out for the same reason and because references may become presigned URLs (the parallel `artifact-storage` change). Reviewers follow the job log or the report artifact for detail.

Escaping, one function for all titles and names: HTML-escape `&`, `<`, `>`; backslash-escape Markdown punctuation `\` `` ` `` `*` `_` `[` `]` `(` `)` `#` `|` `~` `!`; write `@` as `&#64;` so no user or team is mentioned; collapse line breaks to spaces. IDs, evidence IDs, and paths go in code spans, falling back to escaped text when they contain a backtick.

### 7. The step summary: `auto|never`, appended, and limit-aware

`auto` appends when `GITHUB_ACTIONS=true` and `GITHUB_STEP_SUMMARY` is non-empty, which GitHub, Gitea, and Forgejo runners set. There is no `github` mode as `--annotations` has: writing outside Actions is what `--summary-file` does. Appending (not replacing) matches GitHub's contract, where several commands of one step share the file, and is what lets `check-changes` add one summary per change. If the file would grow beyond 1 MiB, only the verdict lines are appended, else nothing with a warning. A write failure is a warning: a presentation output must not turn a passing gate red. `--summary-file` failures, by contrast, exit `2` like `--report-file`, because the user asked for that file.

### 8. Posting: a documented `gh` step with a hidden marker, outside the binary

The guide's workflow gains `pull-requests: write`, writes `artifacts/stele-summary.md` with `--summary-file`, uploads it with the report, and adds:

```yaml
      - name: Post the Stele summary on the pull request
        if: ${{ !cancelled() && github.event_name == 'pull_request' && github.event.pull_request.head.repo.full_name == github.repository }}
        env:
          GH_TOKEN: ${{ github.token }}
          PR: ${{ github.event.pull_request.number }}
        run: |
          test -f artifacts/stele-summary.md || exit 0
          marker='<!-- stele-summary -->'
          { echo "$marker"; cat artifacts/stele-summary.md; } > "$RUNNER_TEMP/stele-comment.md"
          id=$(gh api --paginate "repos/$GITHUB_REPOSITORY/issues/$PR/comments" \
            --jq ".[] | select(.user.login == \"github-actions[bot]\" and (.body | startswith(\"$marker\"))) | .id" | head -n 1)
          if [ -n "$id" ]; then
            gh api --method PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id" -F body=@"$RUNNER_TEMP/stele-comment.md" > /dev/null
          else
            gh pr comment "$PR" --body-file "$RUNNER_TEMP/stele-comment.md"
          fi
```

- The marker identifies the one comment; matching the bot author too keeps a user's quoted marker from being overwritten.
- Forked pull requests get a read-only token, so the step is skipped for them; the step summary still shows the result.
- `!cancelled()` posts a failing run's summary, which is when it matters most.
- The guide mentions `actions/github-script` as an equivalent for users who prefer it.

*Alternatives:* a Go GitHub client in Stele (tokens, network, and API errors in a deterministic verifier; a new dependency) and third-party sticky-comment actions (supply-chain risk for a ten-line step). Rejected. The marker is added by the step, not written by Stele, so the summary stays independent of any one posting convention.

### 9. This repository's CI

- `check-changes` runs the built Stele, so each change's summary reaches that job's step summary through `auto`, without editing the gate step; its `run:` line, job condition, and runner stay exactly as `workflow_test.go` requires. A comment in `ci.yml` says so.
- `self-verify` gets the same once `stele-published` is a release containing this change; passing a new flag to the published package earlier would fail with exit code `2`.
- `scripts/check-changes.mjs` passes `--summary-file artifacts/pr-summary/<change>.md` for every change, and a step of `check-changes` after the gate step (`if: ${{ !cancelled() && github.event_name == 'pull_request' }}`) uploads that directory with `actions/upload-artifact@v7` as `stele-pr-summary`.
- Core posts the comment (open question 1, decided by the maintainer) from a separate `pr-summary` job: `needs: check-changes`, `runs-on: [self-hosted, stele-mac]`, the trusted-PR guard plus `!cancelled()`, `github.event_name == 'pull_request'`, and no drafts, with only `permissions: contents: read, pull-requests: write`. It never receives `STELE_RELEASE_TOKEN` or any secret: it downloads the artifact with `actions/download-artifact@v8` (Node 24) by `pattern`, so a run without summaries posts nothing, and posts with `gh api` and the job token. It needs no checkout. When the per-change summaries together pass 65,000 bytes, the comment keeps each change's heading and verdict line and points to the job page.
- `ciGateProblems` additionally rejects `--step-summary=never` in either gate, and `summaryJobProblems` guards the comment job: the upload in `check-changes`, the Mac runner, `needs`, the exact guard, exactly those two permissions, no `secrets.`, the download, and the marker. `guideWorkflowProblems` requires the guide's check line with `--summary-file`, the marker, the fork guard on the comment step, and `pull-requests: write`. The constant `guideCheckRun` changes accordingly; the gate guard constants do not.

### 10. Tests must not write into a real step summary

`TestMain` also unsets `GITHUB_STEP_SUMMARY`, `tests/cli.test.mts` deletes it for every spawned binary unless a test sets it, and the consumer CI test in `tests/package_install_test.go`, which sets `GITHUB_ACTIONS=true`, removes it. Otherwise this repository's own CI would append fixture summaries to its job page.

### 11. Placement

`summary.go` (sink, model, flush, step-summary limit), `summary_delta.go` (classification), `summary_markdown.go` (layout, truncation, escaping) in `internal/stele`, beside `annotations.go`; tests beside them, with golden files in `internal/stele/testdata/summary/` compared byte for byte (regenerated only with an explicit `-update` flag, reviewed in the diff); option tests in `cli_test.go`; the e2e test in `tests/cli.test.mts`.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Placement (advisory) | Rationale |
|---|---|---|---|---|
| Write the summary whatever the verdict | unit | `scn.prsummary.a1032664f3ea.unit` | `internal/stele/cli_test.go`, beside the annotation comparison tests | A failing run could skip the file, or the flag could change stdout, JSON, or the exit code. Two in-process `check` runs with a stubbed test runner compare exactly. |
| Summarize every scope in one document | unit | `scn.prsummary.bc732f9c807a.unit` | `internal/stele/summary_test.go` | Every-scope runs could write one file per scope, overwrite earlier scopes, or misorder them. In process over a temporary project with a golden file. |
| Fail when the summary cannot be written | unit | `scn.prsummary.616f90d277e2.unit` | `internal/stele/cli_test.go` | A write error could be swallowed and the gate pass without its summary. Temporary directory as the target path. |
| Mark added, modified, unchanged, and removed behavior | unit | `scn.prsummary.e48fca9f84ce.unit` | `internal/stele/summary_delta_test.go` | Identity comparison could misclassify a changed scenario, miss a dropped one, or count requirements wrongly. Pure over temporary spec files. |
| List removed behavior as breaking | unit | `scn.prsummary.fcfb242e6ee7.unit` | `internal/stele/summary_test.go` | Removed behavior could appear only in the collapsed rows, where reviewers miss it. Rendering from a built model. |
| Show no delta for the current specifications | unit | `scn.prsummary.f561d62ea0be.unit` | `internal/stele/summary_test.go` | The specs scope could be compared with itself and show marks. Rendering from a built model. |
| Show each scenario's evidence and approval | unit | `scn.prsummary.ab2dcab542ff.unit` | `internal/stele/summary_test.go` | Stale could read as passed, or approvals be counted per scenario instead of per entry. Synthetic report and executions. |
| Explain a failed verdict | unit | `scn.prsummary.53be7a503206.unit` | `internal/stele/summary_test.go` | The summary could state other reasons than the terminal verdict. Built from the same `humanReport` input. |
| Count UI captures without media | unit | `scn.prsummary.8b286767c22d.unit` | `internal/stele/summary_test.go` | Counts by state could be wrong, or references and findings leak. Synthetic UI section. |
| Show a stale human review | unit | `scn.prsummary.2978c6135fe4.unit` | `internal/stele/summary_test.go` | The review state could be dropped or change the verdict. Temporary project with a review record, in process. |
| Collapse the rows of a small change | unit | `scn.prsummary.1f214289c70a.unit` | `internal/stele/summary_markdown_test.go` | Rows could render outside `<details>` or a spurious truncation line appear. Golden file. |
| Truncate a large change deterministically | unit | `scn.prsummary.ba17098ae383.unit` | `internal/stele/summary_markdown_test.go` | The bound could be exceeded, the count be off, or Markdown left open. Pure over 2,000 synthetic scenarios. |
| Render identical summaries for identical inputs | unit | `scn.prsummary.1a9ee35e170b.unit` | `internal/stele/summary_test.go` | Map iteration or collection order could leak into the output. Shuffled inputs, compared bytes. |
| Leave out text that may carry secrets | unit | `scn.prsummary.54064b7af02a.unit` | `internal/stele/summary_test.go` | A reason, finding, attachment, or note could reach a public comment. Synthetic inputs with sentinel strings. |
| Escape titles taken from specifications | unit | `scn.prsummary.fcd4c194c0e0.unit` | `internal/stele/summary_markdown_test.go` | A title could open HTML, a link, a mention, or break a table. Exact expected string; GitHub's renderer is not available offline. |
| Append to the step summary in GitHub Actions | unit | `scn.prsummary.b1e49f1433b5.unit` | `internal/stele/cli_test.go` | Appending could replace earlier content or differ from `--summary-file`. In process with a stubbed environment. |
| Append to the step summary in GitHub Actions | e2e | `scn.prsummary.b1e49f1433b5.e2e` | `tests/cli.test.mts`, beside the annotation tests | Distinct risk: the environment handoff and the flush at exit in the real executable, which in-process tests stub. Runs the built CLI with `GITHUB_ACTIONS=true` and a temporary `GITHUB_STEP_SUMMARY`. |
| Write the step summary only in GitHub Actions unless turned off | unit | `scn.prsummary.2d136a203996.unit` | `internal/stele/cli_test.go` | Detection could fire outside Actions or ignore `never`. Stubbed environment. |
| Reject an unknown step summary mode | unit | `scn.prsummary.a41d9ee95d8e.unit` | `internal/stele/cli_test.go`, beside the unknown annotation mode test | A typo could be accepted and silently change output. Option parsing. |
| Respect the step summary limit | unit | `scn.prsummary.6dbe24610cfc.unit` | `internal/stele/summary_test.go` | The 1 MiB limit could be exceeded, silently truncating GitHub's view, or the exit code change. Temporary files of set sizes. |

The workflow step, `ci.yml`, and the guide get no requirements and no plan entries, as in `ci-gates` Decision 6: YAML and Markdown cannot carry anchors. `tests/workflow_test.go` guards them (Decision 9).

## Risks / Trade-offs

- [GitHub's rendering differs from the escaping assumptions] → The escaping is conservative (entities and backslashes that CommonMark and GFM both honor), and the unit test pins exact output; the implementing pull request's own step summary is inspected once by hand (task 6.3).
- [Human review shows `not reviewed` in CI because `artifacts/review.json` is not committed] → The summary shows what the repository holds; the reference docs say where the state comes from. Committing review records is a separate decision.
- [Left-out failure reasons make the summary less useful for debugging] → Failed tests keep name, location, and evidence ID; the job log and the uploaded report keep reasons, under GitHub's masking.
- [`check-changes` with many active changes approaches 1 MiB] → Each summary is at most 64,000 bytes, and the limit fallback appends verdict lines only.
- [A sticky comment step with `pull-requests: write` in users' workflows] → Scoped to the job, skipped for forks, and optional in the guide; the step summary works without it.
- [Delta for a change whose capability has no current specification] → Every requirement and scenario is `+`, which is correct for a new capability.

## Migration Plan

Additive. Without GitHub Actions and without `--summary-file`, nothing changes. In GitHub Actions the job page gains a summary; `--step-summary=never` restores the previous behavior. Rollback is reverting the change.

## Open Questions

1. *Decided:* this repository posts the comment, from a separate Mac job without secrets (Decision 9).
2. *Decided:* no links to changed files for now; no URLs.

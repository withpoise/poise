<!-- stele: spec v1 -->
# pr-summary Specification

## Purpose
Let a pull request explain itself: render a Stele run as a bounded, deterministic Markdown summary for reviewers, led by the behavior the change adds, modifies, or removes, and write it where CI shows it.

## Requirements

### Requirement: Write a pull request summary of a run
Verification-ID: req.prsummary.72ec0abf573a

`stele check`, `stele validate`, and `stele verify` SHALL accept `--summary-file PATH` and write to it one GitHub-flavoured Markdown summary of the run, whatever the verdict. A relative path SHALL be resolved from the project root, and missing directories SHALL be created. For one scope, the summary SHALL start with a heading that names the scope and the verdict, unless `--summary-base` collapses it to one line or precedes it with a line, as the requirement "Lead with the changes a pull request touches" describes. With `--all` and without `--summary-base`, the file SHALL hold one document: first a table of every scope with its verdict, then one section per active change in directory order, then the current specifications in a collapsed section; with `--summary-base`, the document SHALL be laid out as that requirement describes. When the file cannot be written, the command SHALL exit with code `2` and name the path. Standard output, `--json` output, report and evidence files, annotations, and exit codes SHALL otherwise be the same with and without `--summary-file` and `--summary-base`, and `--quiet` and `--json` SHALL NOT suppress the summary.

#### Scenario: Write the summary whatever the verdict
Verification-ID: scn.prsummary.a1032664f3ea

- **WHEN** `stele check --change example --summary-file out/summary.md` runs and one evidence test fails
- **THEN** `out/summary.md` exists and starts with a heading naming the change `example` and the verdict `FAILED`, and standard output, the `--json` document, and the exit code `1` are the same as for the run without `--summary-file`

#### Scenario: Summarize every scope in one document
Verification-ID: scn.prsummary.bc732f9c807a

- **WHEN** `stele check --all --summary-file summary.md` runs over the current specifications and two active changes, and one change fails
- **THEN** the file starts with a table of the three scopes and their verdicts, followed by a section for each change in directory order and a collapsed section for the current specifications

#### Scenario: Fail when the summary cannot be written
Verification-ID: scn.prsummary.616f90d277e2

- **WHEN** `stele validate --change example --summary-file PATH` runs and `PATH` names an existing directory
- **THEN** the command exits with code `2` and its error names `PATH`

### Requirement: Lead with the behavior delta
Verification-ID: req.prsummary.8311851c796c

The section of a change SHALL show, before any evidence detail, the behavior delta of the change per capability, in specification order. Each requirement and scenario SHALL carry a mark derived from the change's delta specifications and the current specification of the same capability:

- `+` added: a requirement whose Verification-ID the current specification does not declare, every scenario of such a requirement, and a scenario whose Verification-ID the current specification does not declare;
- `~` modified: a requirement whose Verification-ID the current specification declares, and a scenario whose Verification-ID it declares with different text;
- `=` unchanged: a scenario of a modified requirement whose text is the same as in the current specification;
- `−` removed: a requirement listed under `## REMOVED Requirements`, its scenarios, and a scenario of a modified requirement that the change no longer declares anywhere.

Each capability SHALL have one line that counts its added, modified, and removed requirements and scenarios. Removed requirements and removed scenarios SHALL also be listed, with their titles, as breaking changes at the top of the section's attention list. The section of the current specifications SHALL show no delta, and SHALL give per capability the number of requirements, scenarios, and passed scenarios.

#### Scenario: Mark added, modified, unchanged, and removed behavior
Verification-ID: scn.prsummary.e48fca9f84ce

- **WHEN** a change adds requirement A with two scenarios, modifies requirement B by changing the text of one of its three scenarios and dropping another, and removes requirement C of the same capability
- **THEN** the capability's line counts one added, one modified, and one removed requirement, A is marked `+` with two `+` scenarios, B is marked `~` with one `~`, one `=`, and one `−` scenario, and C is marked `−`

#### Scenario: List removed behavior as breaking
Verification-ID: scn.prsummary.fcfb242e6ee7

- **WHEN** the change of the previous scenario is summarized
- **THEN** the attention list of its section starts with breaking changes naming requirement C and the scenario dropped from B, by title

#### Scenario: Show no delta for the current specifications
Verification-ID: scn.prsummary.f561d62ea0be

- **WHEN** `stele validate --specs --summary-file summary.md` runs
- **THEN** the summary has no `+`, `~`, `=`, or `−` marks and gives each capability's requirement, scenario, and passed scenario counts

### Requirement: Show evidence, approval, UI, review, and verdict
Verification-ID: req.prsummary.7fe609b17f0b

For every scenario of a change's delta, the summary SHALL show the plan approval of its evidence entries, as `approved`, `N of M approved`, or `stale`, and each planned evidence entry's level and status: `passed`, `failed`, `stale` when its stored run used other repository inputs, `not run`, or `missing` when no test anchor names it. The section of each scope SHALL show, in this order:

- a verdict line with the verdict and, when it failed, the stages that failed it, the same reasons the terminal verdict line gives; for `stele check`, also a failed Verification-ID or annotation step;
- a status line with the linkage, test execution, and, when the scope has a UI plan, UI verdicts, the number of approved plan entries out of all, and the human review state;
- an attention list: breaking changes, then errors and then warnings grouped by diagnostic code with the count, the one-line meaning, and at most five identities with their titles, then failed tests with their name, `path:line`, and evidence ID, then the number of stale tests;
- when the scope has a UI plan, one line per UI scope with its ID, kind, mapping approval, verdict, and the number of required captures in each state: passed, failed, stale, unavailable, and not run.

The human review state SHALL be that of the change's implementation review: `not reviewed`, `approved`, `changes requested`, or `stale`, with the reviewed revision when known. It SHALL never change a verdict.

#### Scenario: Show each scenario's evidence and approval
Verification-ID: scn.prsummary.ab2dcab542ff

- **WHEN** a modified scenario has three planned entries, two of them approved: a unit entry whose test passed, an e2e entry whose stored run is stale, and an integration entry that has not run
- **THEN** its row shows `2 of 3 approved`, `unit passed`, `e2e stale`, and `integration not run`

#### Scenario: Explain a failed verdict
Verification-ID: scn.prsummary.53be7a503206

- **WHEN** `stele validate --change example` fails with three `PLAN_UNAPPROVED` findings and one failed test
- **THEN** the verdict line says `FAILED` and names plan approval and test execution, and the attention list has a `PLAN_UNAPPROVED` group with the count 3 and its meaning, and the failed test with its name, `path:line`, and evidence ID

#### Scenario: Count UI captures without media
Verification-ID: scn.prsummary.8b286767c22d

- **WHEN** a UI scope has five required captures, three passed, one failed with a finding, and one unavailable, each with reference paths
- **THEN** the scope's line gives its ID, kind, approval, verdict, `3 passed`, `1 failed`, and `1 unavailable`, and the summary contains no reference path, image, or finding text

#### Scenario: Show a stale human review
Verification-ID: scn.prsummary.2978c6135fe4

- **WHEN** the change's implementation review decision was recorded against a snapshot that has changed since
- **THEN** the status line shows human review `stale` with the reviewed revision, and the verdict is the same as without the decision

### Requirement: Keep the summary within GitHub's limits
Verification-ID: req.prsummary.60395d06fef5

A summary SHALL NOT exceed 64,000 bytes of UTF-8, so that it fits a GitHub comment of 65,536 characters together with a marker line. The rows of each capability's requirements and scenarios SHALL sit in a collapsed `<details>` section whose `<summary>` gives the capability's delta counts. When the summary does not fit, requirement and scenario rows SHALL be left out from the end, in scope and specification order, until it fits, and each section that lost rows SHALL end with one line giving how many requirements and scenarios it leaves out and the command that shows them. When it still does not fit, attention entries and then capability lines SHALL be left out the same way, with their counts; the verdict line of every scope SHALL always remain. A summary SHALL never end inside an open `<details>` section or table.

#### Scenario: Collapse the rows of a small change
Verification-ID: scn.prsummary.1f214289c70a

- **WHEN** a change with two capabilities and six scenarios is summarized
- **THEN** each capability's rows sit in a `<details>` section whose `<summary>` gives its delta counts, and no line says that anything was left out

#### Scenario: Truncate a large change deterministically
Verification-ID: scn.prsummary.ba17098ae383

- **WHEN** a change with 2,000 scenarios is summarized twice
- **THEN** both summaries are byte-identical and at most 64,000 bytes, keep the verdict line, the status line, the attention counts, and every capability line, state the number of requirements and scenarios left out and name `stele check --change` with the change, and close every `<details>` section they open

### Requirement: Keep the summary deterministic and safe to publish
Verification-ID: req.prsummary.5cdd2bf69999

For identical inputs, the summary SHALL be byte-identical, whatever the order in which findings, capabilities, and tests were collected, and however long the run took. It SHALL contain no duration, timestamp, or progress. It SHALL contain only Stele's own verdicts, states, counts, diagnostic codes and meanings, Verification-IDs and evidence IDs, requirement and scenario titles, test names, repository paths with line numbers, the revision, the Stele version, and, with `--summary-base`, its `REF` and the abbreviated merge base commit. It SHALL NOT contain test output or failure reasons, UI findings, reference paths, or media, test attachment paths, human review notes, environment variable values, Git output other than commits, or URLs. Text taken from specifications, tests, and `--summary-base` SHALL be escaped, so that it renders as literal text: it SHALL NOT open an HTML element, break a table, form a link or an image, or mention a GitHub user or team.

#### Scenario: Render identical summaries for identical inputs
Verification-ID: scn.prsummary.1a9ee35e170b

- **WHEN** the same verification result is summarized twice, with findings and tests collected in a different order and different run durations
- **THEN** both summaries are byte-identical and contain no duration

#### Scenario: Leave out text that may carry secrets
Verification-ID: scn.prsummary.54064b7af02a

- **WHEN** a failed test's reason contains `token=abc123` and `https://example.com/x?sig=1`, a UI capture has a finding and reference paths, a test has an attachment, and the review decision has a note
- **THEN** the summary contains none of these texts, paths, or URLs, and still lists the failed test by name, location, and evidence ID

#### Scenario: Escape titles taken from specifications
Verification-ID: scn.prsummary.fcd4c194c0e0

- **WHEN** a scenario title is `Notify @team <b>now</b> | [docs](https://example.com)`
- **THEN** the summary shows the title as literal text, with no HTML element, no link, no mention of `@team`, and its table row keeps its columns

### Requirement: Write the summary to the GitHub Actions step summary
Verification-ID: req.prsummary.bf2538447e3f

`stele check`, `stele validate`, and `stele verify` SHALL accept `--step-summary=auto|never`. With `auto`, the default, when `GITHUB_ACTIONS` is `true` and `GITHUB_STEP_SUMMARY` names a file, Stele SHALL append the summary to that file after the run, keeping its existing content, with the same content as `--summary-file` writes. `never` SHALL turn this off, and any other value SHALL exit with code `2` before running anything. When appending would make the file larger than 1 MiB (1,048,576 bytes), Stele SHALL append only the verdict lines of the summary when they fit, and otherwise append nothing and write a warning to standard error. A step summary that cannot be written SHALL produce a warning on standard error and SHALL NOT change the exit code. Standard output, `--json` output, report and evidence files, and exit codes SHALL be the same whatever `--step-summary` says.

#### Scenario: Append to the step summary in GitHub Actions
Verification-ID: scn.prsummary.b1e49f1433b5

- **WHEN** `stele check --change example` runs with `GITHUB_ACTIONS=true` and `GITHUB_STEP_SUMMARY` naming a file that already holds a line from an earlier step
- **THEN** the file holds that line followed by the summary, byte-identical to what `--summary-file` writes for the same run, and standard output and the exit code are the same as without `GITHUB_ACTIONS`

#### Scenario: Write the step summary only in GitHub Actions unless turned off
Verification-ID: scn.prsummary.2d136a203996

- **WHEN** `stele validate` runs once without `GITHUB_ACTIONS` and once with `GITHUB_ACTIONS=true` and `--step-summary=never`, each with `GITHUB_STEP_SUMMARY` naming a file
- **THEN** neither run changes the file

#### Scenario: Reject an unknown step summary mode
Verification-ID: scn.prsummary.a41d9ee95d8e

- **WHEN** `stele validate --step-summary=always` runs
- **THEN** the command exits with code `2` before running anything and names the accepted values

#### Scenario: Respect the step summary limit
Verification-ID: scn.prsummary.6dbe24610cfc

- **WHEN** the step summary file already holds 1,040,000 bytes and the full summary is larger than the 8,576 bytes left, once with verdict lines that fit and once with a file of 1,048,500 bytes
- **THEN** the first run appends only the verdict lines and leaves the file at most 1,048,576 bytes, and the second appends nothing and warns on standard error, and both exit with the code of the run

### Requirement: Lead with the changes a pull request touches
Verification-ID: req.prsummary.d4a766d3c4fc

`stele check`, `stele validate`, and `stele verify` SHALL accept `--summary-base REF`, a Git revision of the branch the pull request merges into; an empty `REF` SHALL be the same as no `--summary-base`. When a summary is written and `REF` is not empty, Stele SHALL determine the changed files once, before running anything: the files that differ between the working tree and the merge base of `REF` and `HEAD`, and the untracked files that Git does not ignore, as paths relative to the project root. An active change SHALL be *changed by the pull request* when a changed file lies in its change directory, and SHALL have *touched anchors* when a changed file holds one of its resolved `@implements` or `@verifies` anchors.

- With `--all`, the summary SHALL start with the verdict line of the whole run, which also names `REF` and the abbreviated merge base commit. It SHALL then show the section of each change changed by the pull request, in directory order, or one line saying that the pull request changes no active change. Every other active change SHALL follow as one line with its verdict and, when it failed, the stages that failed it: first the changes with touched anchors, each with the number of changed files that hold its anchors, then the rest, each group in directory order. The current specifications SHALL follow last, in their collapsed section.
- With `--change`, the summary of a change changed by the pull request SHALL be the same as without `--summary-base`. The summary of any other change SHALL be one line that names the change and its verdict, with the failed stages when it failed, says that the pull request does not change it, and gives the number of changed files that hold its anchors when it has touched anchors.
- With `--specs`, `--summary-base` SHALL NOT change the summary.

When the project is not in a Git work tree, `REF` does not name a commit, `HEAD` has no commit, or `REF` and `HEAD` have no merge base, as in a shallow clone, the summary SHALL be the summary without `--summary-base`, preceded by one line saying that the changes of the pull request could not be determined from `REF`, and Stele SHALL write a warning to standard error. For the same commits, working tree, and `REF`, the summary SHALL be byte-identical, whatever files the run itself writes.

#### Scenario: Lead with the change the pull request changes
Verification-ID: scn.prsummary.83c423f3f24b

- **WHEN** `stele check --all --summary-base main --summary-file summary.md` runs on a branch with the active changes `a`, `b`, `c`, and `d`, where the branch edits a file of `openspec/changes/b/` in a commit and a source file with an `@implements` anchor of `c` in the working tree, and `a` fails
- **THEN** the summary starts with the verdict line of the whole run naming `main`, then the full section of `b`, then one line for `c` that gives one changed file holding its anchors, then one line each for `a`, with `FAILED` and its failed stages, and for `d`, then the collapsed current specifications, and it has no section for `a`, `c`, or `d`

#### Scenario: Say that the pull request changes no active change
Verification-ID: scn.prsummary.7e54e08636ff

- **WHEN** `stele check --all --summary-base main --summary-file summary.md` runs on a branch that changes only `README.md`
- **THEN** the summary says that the pull request changes no active change and lists every active change as one line with its verdict

#### Scenario: Collapse an unchanged change to one line
Verification-ID: scn.prsummary.dffffe849784

- **WHEN** `stele check --change a --summary-base main --summary-file summary.md` runs on a branch that changes no file of `a` and no file holding its anchors, and `a` passes
- **THEN** the summary is one line naming `a` and `PASSED` that says the pull request does not change it, and standard output, the `--json` document, and the exit code are the same as for the run without `--summary-base`

#### Scenario: Fall back when the base cannot be compared
Verification-ID: scn.prsummary.22e65f8508d3

- **WHEN** `stele check --all --summary-base origin/main --summary-file summary.md` runs in a clone of depth 1 that has no `origin/main`
- **THEN** the summary is the summary without `--summary-base` preceded by one line naming `origin/main` that says the changes of the pull request could not be determined, standard error has a warning, and the exit code is the same as without `--summary-base`

#### Scenario: Ignore files the run writes
Verification-ID: scn.prsummary.07512f1df35e

- **WHEN** the summary of the first scenario is written twice, and between the two runs a Git-ignored file is written into `openspec/changes/d/`
- **THEN** both summaries are byte-identical and neither shows a section for `d`

<!-- stele: spec v1 -->
## ADDED Requirements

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

## MODIFIED Requirements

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

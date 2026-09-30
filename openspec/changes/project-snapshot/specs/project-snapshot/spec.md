<!-- stele: spec v1 -->
## Purpose

Give people and tools one deterministic, versioned view of a whole Stele project: its current specifications as a readable book linked to code, tests, and evidence, and the lifecycle and attention of every active change.

## ADDED Requirements

### Requirement: Compose a canonical project snapshot
Verification-ID: req.projectsnapshot.3c595956a7a6

Stele SHALL compose a versioned `ProjectSnapshotV1` from saved repository state. The snapshot SHALL carry its schema version, the project's identity, every current capability, every active change, the project's attention, and one digest. The project identity SHALL consist of the project root's directory name, the repository revision when one is available, whether the worktree has uncommitted changes, and the repository input digest. The snapshot SHALL contain only provenance Stele reads from the local repository: it SHALL NOT contain the absolute project path, a remote, a pull request, or any hosted-review context.

Each current capability SHALL be one specification under `openspec/specs`, identified by its directory path relative to `openspec/specs` and carrying its purpose text. It SHALL present its requirements, and each requirement its scenarios, in canonical specification order, with their IDs, titles, text, scenario steps, source locations, and declared and applicable targets. A requirement SHALL carry its implementation locations with path, line, and selector and its ordered implementation flow. A scenario SHALL carry its planned evidence entries with level, approval, and test locations, and for each entry the exact stored execution status, its freshness, the revision it ran at, and whether its test sources changed since that run. A scenario SHALL carry its aggregate execution status: `passed`, `failed`, `stale`, or `not-run`. Plan approval, linkage, execution, source comparison, and human review SHALL remain distinct states, using the same vocabulary as the review snapshot. A capability SHALL list the active changes whose delta specifications modify it, and SHALL carry its counts of requirements, scenarios, and scenarios per execution status.

The digest SHALL cover every field of the complete snapshot except the digest itself, the revision, the worktree state, and the paging selection. Collections SHALL be ordered deterministically, and the same saved repository state SHALL produce byte-identical canonical JSON.

#### Scenario: Read the current specifications as a book
Verification-ID: scn.projectsnapshot.9da53b623100
- **WHEN** a project snapshot is composed for a project with two current capabilities, one of which has a requirement with an ordered implementation flow and a scenario with passing unit evidence and stale end-to-end evidence, and an active change modifying one capability
- **THEN** the snapshot lists both capabilities with their purpose, requirements, scenarios, texts, steps, implementation locations with selectors, the flow, both evidence entries with their levels, approvals, test locations, execution statuses and freshness, the scenario's aggregate execution `stale`, and the modifying change on its capability

#### Scenario: Keep the project snapshot deterministic
Verification-ID: scn.projectsnapshot.7d2788949eba
- **WHEN** the same saved repository state is composed twice
- **THEN** both snapshots have identical canonical JSON and digests and contain no response time or other volatile field

#### Scenario: Carry only local repository identity
Verification-ID: scn.projectsnapshot.e2e7b04814d9
- **WHEN** a project snapshot is composed in a repository with a commit and an uncommitted edit
- **THEN** it carries the root directory name, the commit revision, a dirty worktree, and the input digest, and contains no absolute project path, remote, pull-request, or hosted-review field

### Requirement: Derive the lifecycle stage of every active change
Verification-ID: req.projectsnapshot.fce252b417ee

The snapshot SHALL list every active change in change ID order with a lifecycle stage derived only from saved repository state. The stages SHALL form a ladder, and a change SHALL be at the highest stage whose conditions and all lower stages' conditions hold:

1. `planned`: the change exists.
2. `approved`: every planned evidence entry of the change has a current approval; a change without planned entries meets this condition.
3. `implementing`: at least one task in the change's tasks is checked, or at least one of the change's requirements or scenarios has a linked anchor.
4. `verified`: the change's tasks have at least one task and none unchecked, and the deterministic implementation verdict of the change, from its stored evidence without running tests, is `pass`. A change without delta specifications has nothing to verify: it meets this verdict condition and reports its verdicts as `none`.
5. `reviewed`: a current, not stale, implementation-phase change-level human `approved` decision exists.

Each change SHALL carry the facts its stage rests on: plan approval with approved and total entries, tasks done and total, the linkage, execution, and overall verdicts, and the human review status. It SHALL carry stable codes for every unmet condition of the stages above its current one, in ladder order, the counts of its requirements and scenarios, and its review attention total. A change whose linkage plan cannot be read, or that Stele cannot otherwise compose, SHALL remain listed at stage `planned` with the reason instead of making the snapshot fail.

#### Scenario: Place each change on the ladder
Verification-ID: scn.projectsnapshot.385cf72e1017
- **WHEN** a project has five active changes: one with an unapproved plan entry, one approved with no checked task and no anchor, one with two of four tasks checked, one with every task checked and passing current evidence, and one like the fourth with a current implementation-phase human approval
- **THEN** their stages are `planned`, `approved`, `implementing`, `verified`, and `reviewed`, and each of the first four names the codes that block its next stage

#### Scenario: Never report a stage whose conditions no longer hold
Verification-ID: scn.projectsnapshot.6e377c8ed0d3
- **WHEN** a change with every task checked and a current human approval has a test source edited so that its evidence becomes stale
- **THEN** the change is at stage `implementing`, its human review status is `stale`, and it names the stale evidence and the stale human review as blockers

#### Scenario: Keep an unreadable change visible
Verification-ID: scn.projectsnapshot.b001af4a695c
- **WHEN** one active change has a linkage plan that cannot be parsed
- **THEN** the snapshot is composed, the other changes keep their stages, and the unreadable change is listed at stage `planned` with the reason it could not be composed

### Requirement: Order project attention deterministically
Verification-ID: req.projectsnapshot.ad5d43cbe4a1

The snapshot SHALL list the items of the whole project that need attention, derived only from the snapshot's own state. It SHALL include the current specifications' failing and stale evidence, missing implementation and missing evidence, and stale or change-requesting human decisions, and for each active change one item per condition: a change that could not be composed, failing evidence, stale evidence, a stale plan approval, an unapproved plan, a stale human review, and requested changes. Items SHALL use the review snapshot's attention classes and be ordered by class, then by scope with the current specifications before changes in change ID order, then in canonical order within the scope. Each item SHALL name its scope, class, stable reason code, readable reason, and target. The snapshot SHALL list at most the first 100 items and SHALL always report the total number of items.

#### Scenario: Order attention across the project
Verification-ID: scn.projectsnapshot.ec49e6855279
- **WHEN** the current specifications have a failing scenario and a scenario without evidence, and two changes have stale evidence and an unapproved plan respectively
- **THEN** the attention list orders the failure, then the stale evidence, then the missing evidence, then the unapproved plan, each naming its scope, and reports four items in total

#### Scenario: Cap the attention list and disclose the total
Verification-ID: scn.projectsnapshot.c012ff27443e
- **WHEN** a project has 130 items that need attention
- **THEN** the snapshot lists the first 100 in canonical order and reports a total of 130

### Requirement: Summarize UI verification scopes
Verification-ID: req.projectsnapshot.cee6d4c9301c

When the current specifications or an active change have a UI verification plan, the snapshot SHALL summarize every UI scope with its owning project scope, ID, kind, title, target, linked requirements and scenarios, mapping approval, number of members, and capture verdict. Without any UI verification plan, the snapshot SHALL contain no UI section.

#### Scenario: Summarize a change's UI scope
Verification-ID: scn.projectsnapshot.00ab69838bda
- **WHEN** an active change has a UI verification plan with one flow scope linked to one of its scenarios
- **THEN** the snapshot's UI section lists that scope with the change, its kind, linked scenario, approval, member count, and capture verdict

#### Scenario: Omit the UI section without UI plans
Verification-ID: scn.projectsnapshot.0a7766c6a4c2
- **WHEN** no scope of the project has a UI verification plan
- **THEN** the snapshot contains no UI section

### Requirement: Bound the project snapshot and page it by capability
Verification-ID: req.projectsnapshot.8d8ca1f3b27f

The snapshot SHALL NOT contain source excerpts, file contents, planning artifact text, or human decision history; it SHALL carry only the current human decision of each reviewed scope, and the per-scope review snapshot remains the place for them. A snapshot request MAY select an outline or a set of capabilities. An outline SHALL list every capability with its path, purpose, active changes, and counts but without requirements. A capability selection SHALL present the selected capabilities in full and the others as in an outline. Every page SHALL contain the complete project identity, changes, attention, and UI section, SHALL name its selection, and SHALL carry the digest of the complete snapshot, so pages composed from the same repository state share one digest.

#### Scenario: Leave excerpts and history to the review snapshot
Verification-ID: scn.projectsnapshot.a8c6f9883c15
- **WHEN** a project snapshot is composed for a project with a linked source file and two human decisions on the current specifications
- **THEN** it contains the source location but no excerpt or file content, and only the newer decision without history

#### Scenario: Page a large project by capability
Verification-ID: scn.projectsnapshot.2d6473e314e0
- **WHEN** an outline and a page for one capability are composed from the same repository state as the complete snapshot
- **THEN** the outline lists every capability with counts and no requirements, the page presents that capability in full and the others as in the outline, both name their selection, and all three carry the same digest

### Requirement: Print the project snapshot from the command line
Verification-ID: req.projectsnapshot.fbb9089aee79

The `stele project` command SHALL print the canonical project snapshot as JSON to standard output, or with `--output-file PATH` write the same bytes to that file. `--json` SHALL be accepted for consistency. `--outline` SHALL select the outline, and `--capability ID`, which MAY be repeated, SHALL select capabilities by their directory path relative to `openspec/specs`. The command SHALL exit with code `2`, name the problem, and print no snapshot when a selected capability does not exist, when `--outline` is combined with `--capability`, or when `--change`, `--specs`, or `--all` is given.

#### Scenario: Print the project snapshot
Verification-ID: scn.projectsnapshot.4974c307e285
- **WHEN** `stele project --json` runs in a project with current specifications and an active change, and again with `--output-file`
- **THEN** standard output contains the canonical project snapshot, the file contains the same bytes, and both runs exit with code `0`

#### Scenario: Reject an invalid project selection
Verification-ID: scn.projectsnapshot.36a524100b37
- **WHEN** `stele project` receives an unknown capability, `--outline` with `--capability`, or `--change`
- **THEN** it prints no snapshot, names the invalid selection, and exits with code `2`

### Requirement: Serve the project snapshot over MCP
Verification-ID: req.projectsnapshot.78eb05e262d2

The local MCP server SHALL expose a read-only `stele_get_project` tool that accepts an optional outline flag and capability selection and returns the same canonical project snapshot as the command line for the configured project root. The tool SHALL be annotated as read-only, SHALL NOT write any file or run any test, and SHALL reject an unknown capability or an input field outside its schema.

#### Scenario: Fetch the project snapshot through MCP
Verification-ID: scn.projectsnapshot.0cf15a00bb1b
- **WHEN** an MCP client initializes the local server, lists its tools, and calls `stele_get_project`, once without input and once for an unknown capability
- **THEN** the tool is listed as read-only, the first call returns the same canonical snapshot as `stele project`, the second call returns an error naming the capability, and no project file changes

### Requirement: Publish canonical project snapshot fixtures
Verification-ID: req.projectsnapshot.54fad93b06e3

Stele SHALL publish canonical `ProjectSnapshotV1` fixtures composed by the real composer from a committed fixture project: a complete snapshot, an outline, and one capability page, covering a change at every lifecycle stage. A check SHALL fail when a committed fixture differs from what the composer produces. The fixtures SHALL ship in the `stele-spec` package.

#### Scenario: Keep the committed fixtures current
Verification-ID: scn.projectsnapshot.faa675e79c62
- **WHEN** the fixture generator runs twice, and then checks a copy of the fixtures in which one file was edited
- **THEN** both runs produce the committed bytes, and the check names the edited file and fails

#### Scenario: Ship the fixtures in the package
Verification-ID: scn.projectsnapshot.a54b6676bb57
- **WHEN** the packed `stele-spec` package is inspected
- **THEN** it contains the complete, outline, and capability page fixtures of `fixtures/project-snapshot/v1/`

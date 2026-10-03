<!-- stele: spec v1 -->
## Purpose

Publish Stele's verdicts and coordination events to GitHub from CI, and connect pull request review comments to the behavior they discuss, without GitHub state ever becoming a Stele decision.

## ADDED Requirements

### Requirement: Publish to GitHub only from CI with the job token
Verification-ID: req.githubintegration.9a55fd4b3661

`stele github publish --from DIR [--base REF] [--dry-run] [--output-file PATH] [--json]` SHALL publish to GitHub only when `GITHUB_ACTIONS` is `true` and `GITHUB_TOKEN`, `GITHUB_REPOSITORY`, and `GITHUB_EVENT_PATH` are set. It SHALL read the token only from the `GITHUB_TOKEN` environment variable, send it only to the API origin in `GITHUB_API_URL` (default `https://api.github.com`), which SHALL use `https` unless its host is a loopback address, and SHALL never print, log, or write the token, replacing it with `***` in any message. When a condition is missing, or the pull request's head repository differs from `GITHUB_REPOSITORY`, it SHALL send no request, write the reason to standard error, and exit with code `0`. A failed GitHub request SHALL not stop the other publications; the command SHALL report every failure and then exit with code `2`. With `--dry-run` it SHALL send no request and need no token, and SHALL print the publications it would make. With `--output-file` or `--json` it SHALL write the publication document: `{ "schemaVersion": 1, "repository", "pullRequest"?, "headSha", "skipped"?, "checkRuns", "comments", "labels", "dispatched", "failures" }`. The same inputs SHALL produce a byte-identical document.

#### Scenario: Skip publishing without a token
Verification-ID: scn.githubintegration.93597a4cdabf

- **WHEN** `stele github publish --from artifacts/stele` runs on a developer machine without `GITHUB_ACTIONS` and `GITHUB_TOKEN`
- **THEN** it sends no request, writes the reason to standard error, and exits with code `0`

#### Scenario: Never reveal the token
Verification-ID: scn.githubintegration.096f7e8490db

- **WHEN** publishing runs with a token `ghs_PLANTEDexampleTOKEN000` against a stand-in API that fails one request and echoes the authorization header in its error body
- **THEN** standard output, standard error, the output document, and every written file contain `***` and not the token, and the command exits with code `2` after making the other publications

#### Scenario: Plan the publications offline
Verification-ID: scn.githubintegration.17b1ad3977e5

- **WHEN** `stele github publish --from artifacts/stele --dry-run --json` runs twice over the same reports, events, and saved event payload, without a token or network
- **THEN** both runs print byte-identical documents listing the planned check runs, labels, and dispatches, and no request is sent

### Requirement: Post a check run per checked scope
Verification-ID: req.githubintegration.173d599ceade

For each pair of report and summary files in `--from` that one `stele check`, `validate`, or `verify` run wrote with `--report-file` and `--summary-file`, publishing SHALL create one check run on the head commit with conclusion `success` for a passed verdict and `failure` otherwise, and with the summary file's Markdown, unchanged, as its output text. Every finding of the report that has a source SHALL become an annotation at that path and line, with level `failure` for an error and `warning` for a warning and the finding's own message, sent at most 50 per request and at most 500 per check run; the number left out SHALL be recorded in the publication document. When a check run of the same name already exists on the head commit from this workflow's app, publishing SHALL update it instead of creating another. The check run's name and title SHALL be the minimal placeholders `Stele / <scope>` and the summary's first line until a design replaces them.

#### Scenario: Publish a failing change as a failed check with annotations
Verification-ID: scn.githubintegration.ccf04e052934

- **WHEN** the report of change `add-fee-types` failed with one error on line 12 of its delta specification and one warning on line 40 of a Go file
- **THEN** one check run named `Stele / add-fee-types` with conclusion `failure` is created on the head commit, its output text equals the summary file byte for byte, and it has a `failure` annotation at the specification line and a `warning` annotation at the Go line

#### Scenario: Update the check run on a re-run
Verification-ID: scn.githubintegration.c4bdc5afe255

- **WHEN** publishing runs twice for the same head commit and scope
- **THEN** the second run updates the existing check run and the commit has one check run of that name

#### Scenario: Send many annotations in batches
Verification-ID: scn.githubintegration.61c9f62241b3

- **WHEN** a report has 120 findings with sources
- **THEN** the annotations are sent in three requests of at most 50, and the check run has all 120

### Requirement: Map review comments on specification lines to Verification-IDs
Verification-ID: req.githubintegration.3bb679ca6d7d

For a pull request, publishing SHALL read the pull request's review comments through the GitHub API, at most 3,000, and mark the mapping `partial` when more exist. A reply SHALL map like the comment it replies to. A comment on a specification file (`spec.md` below `openspec/specs/` or a change's `specs/`), on the new side of the diff, at the head commit, SHALL map to the scenario whose block contains its line, otherwise to the requirement whose block contains it, otherwise to the file; a comment at an older commit or without a line SHALL be `outdated`. Blocks SHALL be the source ranges review snapshots carry. Each mapped comment SHALL be recorded in the publication document as `{ "id", "url", "author", "path", "line", "verificationId", "state" }` with `state` `mapped`, `file`, or `outdated`, and comment bodies SHALL never be copied. How the mapping is shown on GitHub is pending design; until then it SHALL appear only in the publication document.

#### Scenario: Map comments to a scenario, a requirement, and a file
Verification-ID: scn.githubintegration.d0dea53fc6ed

- **WHEN** the head commit's delta specification has review comments on a scenario's `THEN` line, on a requirement's text, and on the `## Purpose` heading, and one reply to the first
- **THEN** the first comment and its reply map to the scenario's Verification-ID, the second to the requirement's, and the third is `file` with no Verification-ID

#### Scenario: Mark comments on older commits as outdated
Verification-ID: scn.githubintegration.8bf93b2caec7

- **WHEN** a review comment was left at an earlier commit and GitHub reports it outdated
- **THEN** it is recorded `outdated` with no Verification-ID and its body appears nowhere in the output

### Requirement: Carry specification source ranges in review snapshots
Verification-ID: req.githubintegration.05472d1266f7

Every requirement and scenario a review snapshot lists SHALL carry `sourceRange: { "path", "startLine", "endLine" }`: the repository-relative specification file the snapshot read it from, the line of its heading, and the last line before the next requirement or scenario heading or the next section heading of that file, without trailing blank lines. `sourceRange` SHALL be excluded from the snapshot digest, and the snapshot `schemaVersion` SHALL stay `1`.

#### Scenario: Locate a requirement and its scenarios
Verification-ID: scn.githubintegration.21f5f02fb113

- **WHEN** the plan snapshot of a change lists a requirement with two scenarios from its delta specification
- **THEN** the requirement's range starts at its heading and ends at its last scenario's last line, each scenario's range covers its heading and `WHEN`/`THEN` lines, and the snapshot digest equals the digest computed without the ranges

### Requirement: Mirror Stele state and events to pull request labels
Verification-ID: req.githubintegration.63f3e6b7a94b

For a pull request, publishing SHALL derive the managed labels from the changes the pull request touches since its merge base with `--base` (default `origin/` plus `GITHUB_BASE_REF`), as they are at the head commit:

- `stele:plan-approved` when at least one touched change is active and every touched active change has every plan entry approved and not stale;
- `stele:start-implementation` when `stele:plan-approved` holds and a touched active change's newest `plan.approved` event records a start intent of `true`, is still current, and no implementation `review.recorded` event follows it;
- `stele:changes-requested` when a touched active change's newest implementation `review.recorded` event is `changes-requested`;
- `stele:archived` when every touched change is archived.

It SHALL add each derived label the pull request lacks, creating the label definition when the repository has none, and remove each managed label the pull request carries that is not derived, and SHALL never add, remove, or change any other label. Label descriptions and colors SHALL be placeholders pending design.

#### Scenario: Label an approval that asks to start
Verification-ID: scn.githubintegration.4c4d3c79516d

- **WHEN** a pull request touches one change whose plan a reviewer approved with the start intent, and the approval and its events are committed
- **THEN** after publishing, the pull request carries `stele:plan-approved` and `stele:start-implementation`, and its other labels are unchanged

#### Scenario: Remove a managed label that no longer holds
Verification-ID: scn.githubintegration.15fbd8a6e887

- **WHEN** the pull request carries `stele:plan-approved`, added by hand, and `needs-design`, while one plan entry of its change is unapproved
- **THEN** publishing removes `stele:plan-approved` and keeps `needs-design`

#### Scenario: Follow changes requested and archive
Verification-ID: scn.githubintegration.5d7be893b57c

- **WHEN** a reviewer records changes requested on the change's implementation, and later approves it and the change is archived in the same pull request
- **THEN** after the first publish the pull request carries `stele:changes-requested`, and after the second it carries `stele:archived` and no longer `stele:changes-requested`

### Requirement: Dispatch new events to repository workflows
Verification-ID: req.githubintegration.ecfb8d3b7a67

When `github.dispatch` is `true`, publishing SHALL send one `repository_dispatch` with the event type `stele.<kind>` and the payload `{ "change", "event", "kind", "startImplementation"?, "pullRequest"? }` for each valid event whose file the pushed commits added, between the `before` and the head commit of the workflow's event payload, in feed order. Without a `before` commit, or when dispatch is off, it SHALL send none. Consumers SHALL be told to deduplicate by event ID, since a re-run dispatches again.

#### Scenario: Dispatch the events of a push
Verification-ID: scn.githubintegration.5811ac079828

- **WHEN** a push adds a `plan.approved` event with the start intent and a `request.created` event, with dispatch on, and the same push is published once with dispatch off
- **THEN** the first publish sends `stele.plan.approved` with `startImplementation` `true` and then `stele.request.created`, and the second sends none

### Requirement: Keep GitHub state out of Stele decisions
Verification-ID: req.githubintegration.a312582cf8a9

Publishing SHALL NOT read pull request reviews, review states, or labels as Stele decisions, and SHALL NOT write any file of the repository. A GitHub approval, a label, or a comment SHALL never approve a plan entry, record a review decision, or change a verdict; labels SHALL follow only Stele's own state and events.

#### Scenario: Ignore a GitHub approval of an unapproved plan
Verification-ID: scn.githubintegration.2767fba16799

- **WHEN** a pull request is approved on GitHub and carries `stele:plan-approved`, while the plan of its change awaits approval
- **THEN** publishing posts a `failure` check run from the gate's report, removes `stele:plan-approved`, and leaves every repository file byte-identical

### Requirement: Configure what is published
Verification-ID: req.githubintegration.58786b5ac00b

`stele.config.json` MAY contain `github: { "checkRuns", "comments", "labels", "dispatch" }`, each a boolean, with the defaults `true`, `true`, `true`, and `false`. A part that is off SHALL send no request of its kind. An unknown key or a non-boolean value SHALL make `stele github publish` exit with code `2` before sending anything.

#### Scenario: Turn off labels and reject an unknown key
Verification-ID: scn.githubintegration.fbb71effe9e7

- **WHEN** `github.labels` is `false`, and in another project `github.statuses` is set
- **THEN** the first publish sends check runs but no label request, and the second exits with code `2` naming `statuses` and sends nothing

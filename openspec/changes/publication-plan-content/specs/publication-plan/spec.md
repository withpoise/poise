<!-- stele: spec v1 -->
## Purpose

Let a publisher other than Stele core send exactly what `stele github publish` would send, by carrying each check run's output text and annotations in a stable, versioned publication document.

## ADDED Requirements

### Requirement: Carry the exact check run output in the publication document
Verification-ID: req.publicationplan.be93ee47d080
`stele github publish` SHALL list, for each check run of its publication document, an `output` object with the `title`, the `summary` text, and the `annotations` list that publishing sends for that check run. The `title` SHALL equal the check run's `title`. The `summary` SHALL be the text of the summary file unchanged, and an empty string when the report has no summary file. Each annotation SHALL be `{ "path", "start_line", "end_line", "annotation_level", "message", "title" }` as GitHub's check run annotation names them, in the order publishing sends them and at most 500 per check run, and the list SHALL be an empty list, never `null`, when the check run has none. The existing `annotations` count and `annotationsLeftOut` of each check run SHALL stay and SHALL agree with the list. The document SHALL carry `output` with `--dry-run`, without a token, and after a real publication alike, and publishing SHALL send the values of `output` and no others, so that a plan and the requests of the same run cannot differ.

#### Scenario: List what a failing check run would send
Verification-ID: scn.publicationplan.4b7850222eb7
- **WHEN** `stele github publish --from DIR --dry-run --json` runs over a report with one error that has a source and one warning that has a source, and the summary file of the same name
- **THEN** the check run's `output.title` equals its `title`, its `output.summary` equals the summary file's text, and its `output.annotations` holds one `failure` and one `warning` annotation at those sources, in report order, with `annotations` equal to the length of the list

#### Scenario: Send exactly what the plan lists
Verification-ID: scn.publicationplan.ce98397a9913
- **WHEN** the same inputs are published for real against a stand-in API that records every request
- **THEN** the `output.title`, `output.summary`, and the annotations of the check run's requests, concatenated in request order, equal the plan's `output.title`, `output.summary`, and `output.annotations`

#### Scenario: List an empty output for a quiet check run
Verification-ID: scn.publicationplan.daf2f6091342
- **WHEN** a report has no findings with a source and no summary file of the same name
- **THEN** the check run's `output.summary` is an empty string and its `output.annotations` is an empty list, not `null`

### Requirement: Version the publication document and keep it stable
Verification-ID: req.publicationplan.b61365774442
The publication document's `schemaVersion` SHALL be `2`, the first version that carries `output`. Within a version, Stele SHALL NOT remove a field, change its type, or change its meaning; it MAY add optional fields, which a reader SHALL ignore when it does not know them. The document SHALL be a pure function of its inputs: the same reports, summaries, event payload, repository state, and options SHALL produce a byte-identical document, including every `output`. A committed fixture, `fixtures/github-publication/v2`, SHALL hold the inputs and the expected document of a plan that has a failing check run with annotations, a passing one without, and one without a summary, and a tool SHALL regenerate it and fail when the committed document differs from what the command prints.

#### Scenario: Mark the document as version 2
Verification-ID: scn.publicationplan.756b462620ab
- **WHEN** `stele github publish --dry-run --json` runs over any reports
- **THEN** the document's `schemaVersion` is `2` and every check run has an `output`

#### Scenario: Print byte-identical documents with their output
Verification-ID: scn.publicationplan.2d1127f6fab5
- **WHEN** the installed executable runs `stele github publish --from DIR --dry-run --json` twice over the same reports, summaries, and event payload
- **THEN** both runs print the same bytes, and the document's `output` values equal the files' contents

#### Scenario: Fail when the committed fixture drifts
Verification-ID: scn.publicationplan.c8ec1a97656b
- **WHEN** the committed expected document differs from what the command prints for the fixture's inputs
- **THEN** the fixture check fails and names the fixture

### Requirement: State the sending limits in the document
Verification-ID: req.publicationplan.d7f1b97b85d0
The publication document SHALL carry `limits: { "annotationsPerRequest", "annotationsPerCheckRun" }` with the numbers publishing uses: 50 annotations per request and 500 per check run. A publisher SHALL be able to send `output.annotations` in consecutive slices of `annotationsPerRequest`, the first with the request that creates or updates the check run and the rest with updates of it, and reach the same check run as core does.

#### Scenario: Read the limits from the document
Verification-ID: scn.publicationplan.94ff03f9bdde
- **WHEN** a plan has 120 annotations for one check run
- **THEN** the document's `limits` name 50 per request and 500 per check run, and slicing `output.annotations` by 50 gives the three requests core sends

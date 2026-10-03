## Context

See proposal.md for the reason. What exists on `feat/agent-events` (the branch of core pull request 128, which holds `github-integration`):

- `planCheckRuns` in `internal/stele/github_checks.go` reads each report and the summary of the same name and builds a `GitHubCheckRun`. Its `annotations` slice and `summary` string are unexported, so `json` never prints them; the document shows only `name`, `scope`, `conclusion`, `title`, the count `annotations`, and `annotationsLeftOut`. `publishCheckRun` reads the unexported fields to build the request body, so a dry run and a real run take the same path to the same values.
- The document is `GitHubPublication` with `schemaVersion` `1`, written with `MarshalDeterministic`, so equal inputs give equal bytes.
- The Stele Cloud service runs the plan-only mode (`--dry-run --json`) inside its sandbox without a token and sends the check runs itself with the installation token it mints. It reads `name`, `conclusion`, and `title` today and sends the summary file as `output.summary`, with no annotations.

## Goals / Non-Goals

**Goals:** one exported value that is both what the plan shows and what publishing sends; a shape another publisher can rely on across releases; no second place where annotations are derived.

**Non-Goals:** see proposal.md. In particular, no change to which requests core makes, and no schema language (a JSON Schema file) for the document: the committed fixture and the reference page are the contract.

## Decisions

### 1. Add an `output` object instead of exporting the old fields

`GitHubCheckRun` gains `Output GitHubCheckOutput` (`title`, `summary`, `annotations`), and the unexported `annotations` and `summary` fields go away. `publishCheckRun` builds each request from `Output` (the first request carries the first slice, the following updates the rest), so the requirement that publishing sends exactly the plan's values holds by construction, and a test over a stand-in API proves it.

The names inside each annotation stay GitHub's own (`start_line`, `annotation_level`), which the unexported type already uses on the wire, so the service forwards each annotation object as it is and cannot mis-map a field.

- Alternative: export `Annotations []githubAnnotation` and `Summary string` directly on the check run, next to the count. Smaller diff, but the count `annotations` and a list named `annotations` cannot share the key, so the shape needs a rename anyway; an `output` object mirrors GitHub's own `output` and makes "send the `output`" literal for a publisher. Chosen: `output`.
- Alternative: replace the count with the list (`annotations` becomes an array). A reader of the earlier document breaks. Rejected; the count and `title` stay.

### 2. `schemaVersion` 2

Adding optional fields to a version 1 document would be compatible, but a publisher then has no way to tell a plan that lacks the content (a core without this change) from one that has it, other than probing for a key. Version 2 means "complete enough to send". The service reads `schemaVersion` and falls back to its present behavior (summary file, no annotations) for 1, and treats a higher version it does not know as `skipped` with a reason, as it does for an unknown command. The stability rule is written down: within a version nothing is removed, retyped, or reinterpreted; optional fields may be added; readers ignore unknown fields.

Because core pull request 128 is unreleased, no released consumer has read version 1 (the Stele Cloud pin of `0.1.0-rc.24` has no `github` command at all). The version bump therefore costs nothing now and is what lets the contract be called stable from its first release. This is also why the change supersedes the sentence of the `github-integration` requirement that names `schemaVersion` `1`, and the cleanest landing is to merge this change into the same pull request or right after it, before a release carries version 1 (open question 1).

### 3. Limits travel with the plan

`limits` holds the two numbers core already uses (`githubAnnotationBatch` 50 and `githubAnnotationLimit` 500) so a second publisher slices the list the same way and does not hard-code constants that GitHub, and then core, may change. The document does not describe requests; the reference page states the sequence in prose (create or update with the first slice, then update with each next slice).

### 4. Size

A plan now holds each summary (at most 64,000 bytes, which `github-integration` already bounds) and up to 500 annotations per check run, for each active change of the pull request. A pull request with twenty changes could print a few megabytes. That is acceptable for a file or pipe between two local processes. If it becomes a problem, a later optional `--output-dir` could write each check run's output beside the plan; the shape above does not prevent it.

### 5. The fixture is the contract

`fixtures/github-publication/v2/` holds `input/` (two reports with their summaries, one summary missing, the saved event payload) and `expected.json`. A small tool (`tools/githubfixtures`, `--check` mode like `tools/reviewfixtures`) regenerates and verifies it, and a Go test runs the same check so `npm run verify` fails on drift. The directory is added to `package.json` `files` so a consumer such as the service can test its sender against a document that core itself wrote. The fixture uses invented generic content only: report scopes named `example-pass`, `example-fail`, and `example-quiet`.

### 6. Text exactness

JSON carries text, not bytes. The summary is the file's text as Go's `encoding/json` encodes it; core's own request body goes through the same encoder, so the value a publisher decodes from the plan and the value core would put on the wire are the same string. Stele writes the summary file as valid UTF-8, so no byte is replaced; the reference page says a publisher must send the decoded string unchanged and must not trim, re-wrap, or re-escape it. A publisher written in Go decodes and re-encodes losslessly.

### 7. Anchor placement

Requirement 1 is implemented by `planCheckRuns` and `publishCheckRun` in `github_checks.go`; requirement 2 by the document's constructor `publishToGitHub` in `github_cli.go`; requirement 3 by the same constructor (`limits`). No declaration needs more than six stacked anchors.

## Risks / Trade-offs

- [A reader of version 1 sees a different `schemaVersion`] → Nothing released reads it; the counts and `title` stay; the reference states the compatibility rule.
- [Large plans] → Bounded by existing limits; decision 4 names the escape hatch.
- [The plan and the requests drift when someone adds a field later] → Both read `Output`; the stand-in test compares them; the fixture fails on any change to the printed document.
- [Annotation wording is placeholder] → Unchanged; presentation stays pending Jens's design, and a later wording change shows up in the fixture diff as a deliberate update.

## Migration Plan

Additive for readers that ignore unknown fields, except the version number. No configuration. Rollback: revert the commit; the service falls back to version 1 behavior. The Stele Cloud `github-app` change moves its pin to a release that contains this and reads `checkRuns[].output`.

## Open Questions (for Jens)

1. **Land inside pull request 128 or as its own change?** This change edits what `github-integration` introduced and is unreleased. Folding it into 128 avoids ever releasing version 1, and keeps `github-integration`'s own requirement text true. As its own change (this plan) it can be reviewed separately and is stacked on the same branch. Recommended: keep it separate for review, merge it into the same release.
2. **Bump `schemaVersion` to 2, or stay at 1 with new optional fields?** Recommended: 2 (decision 2), because the service must tell "has content" from "has not" without probing.
3. **Inline `output` in the plan, or write each check run's output to files beside it?** Recommended: inline now (decision 4), files only if size hurts.

## Verification plan

Proposed, awaiting approval.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| List what a failing check run would send | unit | `scn.publicationplan.4b7850222eb7.unit` | `internal/stele/github_test.go`, beside the failing-change publish test | The plan is a pure function of a report, a summary, and a temporary directory; building the check run in process and decoding the printed document is enough to prove title, summary, annotation order, and the count. |
| Send exactly what the plan lists | unit | `scn.publicationplan.ce98397a9913.unit` | `internal/stele/github_test.go`, using the stand-in API its publish tests already use | The risk is a plan that differs from the requests. An in-process stand-in API that records every request body lets the test concatenate the sent slices and compare them with the plan; no real GitHub is needed. |
| List an empty output for a quiet check run | unit | `scn.publicationplan.daf2f6091342.unit` | `internal/stele/github_test.go` | The `null` versus `[]` and missing-summary cases are properties of the printed JSON of a pure function; decoding the output with a generic map shows the empty list. |
| Mark the document as version 2 | unit | `scn.publicationplan.756b462620ab.unit` | `internal/stele/github_test.go`, beside the offline plan test | The version and the presence of `output` on every check run are visible in the document the in-process command prints. |
| Print byte-identical documents with their output | e2e | `scn.publicationplan.2d1127f6fab5.e2e` | `tests/cli.test.mts`, beside the other installed-CLI checks | A service runs the installed executable and reads its standard output; only the built binary, run twice over files on disk, shows the real printed bytes, including the large summary text, are stable and equal to the files. |
| Fail when the committed fixture drifts | unit | `scn.publicationplan.c8ec1a97656b.unit` | `internal/stele/github_fixture_test.go`, running the same check as tools/githubfixtures --check | The fixture is committed data compared with the command's output for committed inputs; a test over a temporary copy with one altered byte shows the failure and the named fixture. |
| Read the limits from the document | unit | `scn.publicationplan.94ff03f9bdde.unit` | `internal/stele/github_test.go` | A 120-annotation plan built from a temporary report shows the limits and that slicing by the stated size equals the three requests the stand-in records. |

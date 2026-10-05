## Why

`stele github publish --dry-run --json` prints a publication plan so that a publisher other than Stele core can send the check runs, which is what the Stele Cloud GitHub App bridge does: it must never hold core's token inside the sandbox that runs repository-configured commands, so it runs core offline and sends the result itself. The plan lists each check run's name, conclusion, title, and a count of annotations, but the output text and the annotations themselves are unexported fields of core's check run type. The service can therefore send the summary file core wrote and no annotations, and would have to recompute annotations from the report, which duplicates a rule that belongs to core and would drift from it. The plan should carry exactly what core would send.

## What Changes

- Each check run in the publication document gains an `output` object: the `title`, the `summary` text, and the `annotations` list that publishing sends, in the order sent and in the shape of GitHub's check run annotation (`path`, `start_line`, `end_line`, `annotation_level`, `message`, `title`). A check run without findings or without a summary lists an empty summary and an empty list, never `null`.
- Publishing sends from that same exported value, so the plan and the requests cannot differ: a test compares the plan with the bodies a stand-in API receives.
- The document states the limits a publisher must honor when it sends the list (annotations per request, annotations per check run), so a second publisher does not hard-code them.
- The document's `schemaVersion` becomes `2`, the first version complete enough for another publisher to send faithfully. Version 2 is stable: fields are never removed or retyped inside it, and new fields are optional additions. The existing counts (`annotations`, `annotationsLeftOut`) and the top-level `title` stay, so a reader of the earlier shape keeps working.
- A committed fixture under `fixtures/github-publication/v2` holds the inputs (reports, summaries, event payload) and the expected document, regenerated and checked by a tool as the snapshot fixtures are, and shipped in the package so a service can test against the shape.
- Documentation: the document's shape in the CLI reference, the compatibility rule, and `CHANGELOG.md`.

## Non-goals

- Sending anything differently. Which requests core makes, the update-or-create rule, batching, and the placeholder names and titles stay as `github-integration` defines them; only what is exposed changes.
- Presentation. The summary stays today's pull request summary byte for byte; Jens designs the GitHub-facing surfaces later.
- Carrying the check run's request bodies or HTTP details. The plan is data, not a script for a client.
- Moving publishing into the service or giving core a token.

## Capabilities

### New Capabilities

- `publication-plan`: the content of the publication document's check runs (output title, summary, annotations), its version and stability rule, the stated limits, and the committed fixture.

### Modified Capabilities

None. The requirement of `github-integration` that names the document's fields and `schemaVersion` `1` is still an unarchived addition of an active change, so this change states its own requirements as added ones and says in its design which sentence of that requirement it supersedes (the same choice `github-integration` and `advisory-assessment` made).

## Impact

- **Go core (`internal/stele`):** `github_checks.go` (an exported output type replaces the unexported `annotations` and `summary` fields; `publishCheckRun` sends from it), `github_cli.go` (`schemaVersion` 2 and the limits), and their tests. Standard library only.
- **Fixtures and tools:** `fixtures/github-publication/v2/`, a regeneration tool in `tools/` in the style of `tools/reviewfixtures`, and the `files` list of `package.json`.
- **Docs:** `docs/reference/cli.md`, `CHANGELOG.md`.
- **Consumers:** the Stele Cloud `github-app` change reads `checkRuns[].output` instead of recording `annotations: planned N, sent 0`.

## Depends on

- github-integration

## Sources

- Source: conversation 2026-10-03 overnight planning brief from Jens Van Steen — plan the `publication-plan-content` gap the Stele Cloud GitHub App reported; the plan carries the exact output title, summary, and annotations in a stable, versioned JSON shape so another publisher can send them byte for byte.
- Source: stele-cloud openspec/changes/github-app design.md decision 7 and open question 2 — the service sends the summary file and no annotations until the plan carries them, and will send them as given once it does.

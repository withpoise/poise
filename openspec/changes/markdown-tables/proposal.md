## Why

The browser workspace cannot render tables in proposals, designs, READMEs, and specifications. Restricted Markdown version 1, the vocabulary review and project snapshots declare for their Markdown, puts tables outside the vocabulary, so a renderer must show them as literal pipes and dashes. Planning documents use tables for exactly the content a reviewer compares side by side: options and trade-offs, field lists, state tables.

## What Changes

- **Restricted Markdown version 2** is version 1 plus GitHub-flavoured pipe tables: a header row, a delimiter row whose cells may carry `:` alignment, and body rows, also directly below a paragraph line and inside list items and block quotes. Cells hold only version 1 inline constructs (code spans, emphasis, strong emphasis) and escaped pipes (`\|`); a cell holds no block content, and rows are padded or cut to the header's width. Lines that do not form a table stay a paragraph. Links, images, raw HTML, and footnotes stay outside the vocabulary and render as literal text, as in version 1.
- **Snapshots declare version 2 only where a table is.** A snapshot whose Markdown fields hold a table, which Stele detects lexically, declares version 2; every other snapshot declares version 1 exactly as today. `plan.markdownVersion` is `1` or `2`; implementation-phase review snapshots and the project snapshot gain a top-level `markdownVersion` that is present only as `2`. Renderers that know only version 1 therefore keep rendering every snapshot without a table. Core still preserves every source byte; only the declared vocabulary changes.
- **Advisories stay at version 1.** `AdvisoryV1`'s `overview.summary` remains restricted Markdown version 1, and its validation, which rejects a table, is unchanged.
- **Fixtures and documentation.** The checkout fixture's design gains a table, so its plan snapshots declare version 2; every other fixture keeps version 1. The restricted Markdown section of the MCP review guide defines both versions, and the project snapshot reference and the changelog follow.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-service`: `Compose a plan review as one revision-bound bundle` declares version 2; a new requirement defines restricted Markdown version 2 and keeps advisories at version 1.
- `project-snapshot` (in flight, change `project-snapshot`): a new requirement declares the version of the Markdown the project snapshot carries.

## Impact

- **Go core (`internal/stele`):** a lexical table detector, `review_plan.go` and the implementation review (`markdownVersion`), `project.go` (top-level `markdownVersion`), and doc comments in `project_folders.go` and `advisory.go`; no Markdown parser, and no new dependency.
- **JSON:** `ReviewSnapshotV1` and `ProjectSnapshotV1` keep schema version 1. `plan.markdownVersion` is `2` for a plan with a table, and the implementation review and `ProjectSnapshotV1` gain an optional top-level `markdownVersion`. Snapshots without a table are unchanged byte for byte.
- **Renderers:** `@stele/review-ui` up to `0.1.0-rc.7` renders Markdown whose declared version is not `1` as preformatted literal text (see design.md). Declaring version 2 only for snapshots with a table limits that to snapshots whose tables such a renderer would show as literal text anyway; Stele still ships with a renderer pin that renders version 2.
- **Documentation:** the MCP review guide, the project snapshot and advisory references, and the changelog.
- **Other changes:** this change modifies `req.reviewservice.09a8452b8e99`, whose current text `review-contract-enrichment` modifies, and adds a requirement to `project-snapshot`; it must be archived after both. It is stacked on `feat/cross-change-links` because both edit the project snapshot reference, its fixtures, the MCP review guide, and the changelog.

## Sources

- Source: request markdown-tables — Jens's request to render tables in the browser: restricted Markdown version 2 with pipe tables, advisories kept at version 1.

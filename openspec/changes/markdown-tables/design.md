## Context

See proposal.md. The current state that shapes the approach:

- **Core never parses Markdown for presentation.** It carries artifact, requirement, scenario, purpose, and README text byte for byte. Only `plan.markdownVersion` (`review_plan.go`) declares a vocabulary; the project snapshot and implementation-phase reviews declare none, and the guide calls their Markdown version 1.
- **Advisories are checked, not trusted.** `checkRestrictedMarkdown` (`advisory.go`) rejects constructs outside version 1 in model-written summaries, tables included.
- **Released renderers pin version 1.** In `@stele/review-ui` up to `0.1.0-rc.7`, `RestrictedMarkdown` renders `version !== 1` as one preformatted literal block (`if (version !== 1) return <pre>{text}</pre>`), and the workspace's `Prose` defaults to version 1 where a snapshot declares none. The renderer manifest declares `supportedReviewSnapshotVersions` only, not Markdown versions, so core cannot refuse a renderer that does not know version 2.
- **Byte-identity recordings.** `tests/fixtures/spec-links-compatible` and `sources-compatible` pin the implementation-phase review JSON of fixtures without the newer features; their scenarios require identical bytes.
- The CI cross-check reads only spec format v1, so the delta specs use visible `Verification-ID:` lines.

## Goals / Non-Goals

**Goals:**

- One versioned grammar for tables that every renderer implements the same way, with a deterministic fallback for anything that is not a table.
- Every snapshot that carries a table declares version 2, and every other snapshot stays exactly as it is.

**Non-Goals:**

- Parsing tables in core, normalizing them, or checking that a document's tables are well formed.
- Tables in advisories: model output stays at version 1, the smallest vocabulary.
- A Markdown version in the renderer manifest, and refusing a renderer by it (open question 1).

## Decisions

### D1. Version 2 is version 1 plus GitHub-flavoured pipe tables, with GFM's fallbacks

The grammar follows GitHub-flavoured Markdown's table extension, which authors already write: header row, delimiter row with `:` alignment, body rows ending at a blank line or a non-row line, optional outer pipes, `\|` for a literal pipe (also in code spans), short body rows padded and long ones cut. Cells hold only version 1 inline constructs, so a table adds no new way to load a resource. Anything that is not a table (no delimiter row, a delimiter row of another width) stays a paragraph, which keeps the fallback deterministic.

- *Alternative: allow block content in cells (lists, line breaks).* GFM itself does not; HTML-in-cell tricks stay outside the vocabulary.
- *Alternative: version 1 with tables, no new version.* A version is the contract renderers check; changing version 1 in place would make the same declaration mean two vocabularies.

### D2. Declare version 2 only for a snapshot that holds a table

A snapshot declares version 2 exactly when one of its Markdown fields holds a table, and version 1 otherwise. This follows the renderer team's suggestion: a renderer that knows only version 1 renders any other version as one literal block, so declaring 2 everywhere would degrade every snapshot for such a renderer, while declaring it only with a table degrades only snapshots whose tables it would show as literal text anyway. It also keeps every snapshot without a table byte-identical, including the `spec-links-compatible` and `sources-compatible` recordings.

Detection is lexical and generous: outside fenced code, after removing block-quote markers and list-item indentation, a line with an unescaped `|` followed directly by a delimiter row of as many cells. A false positive only declares version 2 for Markdown a version 2 renderer renders correctly; a false negative only leaves a table literal for a version 1 renderer. Core still neither parses nor rewrites tables.

Where the version is: `plan.markdownVersion`, always present, `1` or `2`; a top-level `markdownVersion` on implementation-phase review snapshots and on `ProjectSnapshotV1`, present only as `2`, absent meaning `1`. This is the order the renderer reads (`plan.markdownVersion`, then top-level, absent = 1). The project snapshot decides from its complete Markdown, so every page declares the same version under the same digest.

- *Alternative: always declare version 2.* Simpler, but every snapshot would render as literal text in renderers up to rc.7, and the byte-identity recordings would change.
- *Alternative: a version per field.* Exact, but adds a field to every text-bearing object for a difference a renderer can absorb per snapshot.

### D3. Advisories stay at version 1

`AdvisoryV1` is model-written, and core rejects rather than trusts constructs outside its vocabulary. A table in a summary adds little and widens what a model can make a renderer draw, so the advisory contract, its validator, and `ADVISORY_MARKDOWN` stay as they are. The validator's message keeps naming version 1.

### D4. Renderer compatibility: ship with a renderer that renders version 2

A released renderer up to rc.7 renders Markdown whose declared version is not `1` as one preformatted literal block, so its headings and lists are lost. With D2 that happens only to snapshots that hold a table. Stele still releases this change together with a `review-ui.pin.json` whose renderer renders version 2; the renderer adds version 2 in parallel. The change can merge first, because only a release embeds a renderer.

### D5. Grammar notes for renderers

The grammar is GitHub-flavoured pipe tables, including a table directly below a paragraph line (the paragraph ends above the header row), tables inside list items and block quotes, `\|` escapes also in code spans, and rows padded or cut to the header's width. Two deliberate restrictions: a cell holds only version 1 inline constructs, so links, images, raw HTML, and footnotes in a cell stay literal; and core's detection, which only decides the declared version, requires an unescaped `|` on the header line, as GFM does.

## Risks / Trade-offs

- [A Stele release ships before the renderer pin is updated] → Plan documents render as literal text; the release checklist pins the renderer first (D4).
- [Renderers implement the fallback differently] → The grammar names each fallback case, and the review fixtures include a table with alignment, an escaped pipe, a short row, and a header without a delimiter row.
- [Detection and a renderer's parser disagree on an edge case] → Only the declared version depends on detection; a version 2 renderer renders version 1 Markdown correctly, and a version 1 renderer shows a missed table as literal text.

## Migration Plan

No file changes for projects. Renderers treat `markdownVersion` `2` as version 1 plus tables; a renderer that only knows version 1 keeps its literal fallback.

## Open Questions

None.

## Follow-ups

- Declaring `supportedMarkdownVersions` in the renderer manifest, so a release build refuses to embed a renderer older than the vocabulary core declares, is left for later; until then the release checklist pins a renderer that renders version 2 (D4).

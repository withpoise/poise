## Why

A Stele specification is meant to read as "code in English", but every requirement and scenario heading is followed by a visible `Verification-ID: req.cart.2b3c4d5e6f7a` line, and every link by a visible `Relies on:` line. Rendered on GitHub, in the documentation site, or in any Markdown preview, a specification reads as prose interrupted by machine tokens. The maintainer decided on 30 September 2026 that the IDs stay in the specification Markdown, because identity must travel with the text (a separate tracking table was rejected as hard to keep in sync), but that they must be invisible when the Markdown is rendered. People see IDs and links through Stele's own surfaces: the browser review, and the editor through the language server's hovers and inlay hints.

## What Changes

- **Specification format version 2.** The first-line annotation `<!-- stele: spec v2 -->` declares a specification whose metadata is hidden: a heading's Verification-ID is an HTML comment on its own line directly below the heading, `<!-- id: req.cart.2b3c4d5e6f7a -->`, and each link of a requirement is `<!-- relies-on: <requirement-id> (<title>) -->`. A comment stands for exactly the version 1 line it replaces, so placement, text exclusion, digests, and every diagnostic are unchanged. Stele reads version 1 and version 2; a metadata line in the other version's form is a `SPEC_METADATA_FORM` error.
- **`Targets:` stays visible.** It narrows the behavior's scope, so it belongs to what a reader must see. The split (hidden identity and linking, visible scope) is stated in the design and put to the maintainer as an open question.
- **Writing.** `stele annotate`, `stele ids`, `stele init`, the `stele` schema's template, and the editor's annotation quick fix write version 2 for new specifications. A new delta spec of a capability whose current specification is still version 1 is written in version 1, so OpenSpec's archive merge never mixes forms in a file; `stele annotate --specs`, already the post-archive repair step, rewrites any metadata line whose form does not match its file.
- **Migration.** New `stele ids --migrate` converts the current specifications and the delta specs of every active change to version 2 by replacing each metadata line in place with its comment, and setting the annotation's version. It never touches archived changes, is idempotent, keeps every line number, requirement and scenario text, and ID, and so changes no approval digest, UI mapping digest, or execution freshness. `--check` and `--json` work as for `stele ids`.
- **OpenSpec compatibility.** Hidden metadata passes the bundled OpenSpec 1.13.0's strict validation and delta parsing in `ADDED`, `MODIFIED`, `REMOVED`, and `RENAMED` sections, and its archive keeps each comment below its heading, including in a replaced `MODIFIED` block and a renamed requirement (checked by hand on 30 September 2026; the plan makes it a test).
- **Editor.** The language server's hover on a requirement or scenario heading shows its ID and its links in both directions, a new inlay hint shows the ID at the end of each heading, and go to definition from an anchor still lands on the heading.
- **BREAKING (for tools that parse Stele specifications themselves):** a version 2 specification no longer has `Verification-ID:` lines. Stele's JSON outputs (index, review snapshots, reports) are unchanged apart from the new version value.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `spec-annotation`: version 2 of the annotation, the hidden metadata grammar and its equivalence with version 1, the version that annotation and ID assignment write, form normalization, and OpenSpec compatibility.
- `ids`: `stele ids` writes an ID in its file's form, and the new `--migrate` conversion.
- `language-server`: heading hover and inlay hints for IDs and links, the annotation quick fix follows the version `stele annotate` writes, and two scenarios stop using `spec v2` as the example of an unsupported version.

## Impact

- **Go core (`internal/stele`):** the specification parser and the ID scan of `openspec/` (`specs.go`, `scope.go`, `speclinks.go`, `annotation.go`), `stele annotate` and `stele ids` writers (`annotations.go`, `ids.go`), the language server (`lsp_hover.go`, `lsp_definition.go`, `lsp_codeaction.go`, a new inlay hint handler, `lsp_server.go` capabilities), the diagnostic catalogue, and the CLI. No new dependency.
- **Templates and skills:** `internal/stele/templates/openspec-extend.mjs` (annotation), `stele-plan` (the `Targets:` and links wording), and their installed copies under `.claude/skills` and `.agents/skills`.
- **Documentation:** `docs/concepts/spec-format.md`, `docs/concepts/ids-and-anchors.md`, `docs/guide/spec-links.md`, `docs/guide/targets.md`, `docs/guide/editors.md`, `docs/reference/cli.md`, the getting-started and OpenSpec guides, and `CHANGELOG.md`. The legacy `docs/.stele/config.toml` patterns accept both forms.
- **This repository's own specifications stay version 1 in this change.** CI's `verify:self` judges `openspec/specs` with the published package, which rejects version 2 as unsupported; converting them waits for a release that contains this change and a `stele-published` bump. The same holds for `stele-examples`.
- **Other repositories:** the private review renderer (`stele-ui`) shows planning artifacts' Markdown and must not display HTML comments as text; the editor extensions need to enable inlay hints. Both are follow-ups, not part of this change.
- **In-flight changes:** no requirement another active change adds or modifies is modified here. `spec-links` defines `Relies on:` lines and is still active: this change adds the version 2 form in `spec-annotation` instead of modifying `spec-links`, so they archive in any order. `ordered-implementation-anchors` adds to `language-server` without touching the two requirements modified here. `verification-plan-source`, `approval-at-scale`, and `pr-summary-scope` (all on `main` now) touch other capabilities; see the design for how a later migration commit interacts with them.

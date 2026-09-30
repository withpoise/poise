## 1. Format and parsing

- [ ] 1.1 Accept `spec v2` in the annotation classifier (`annotation.go`), keep `targets` for both versions, and report `SPEC_ANNOTATION_UNSUPPORTED` for other versions; verify the annotation tests, including the recognize scenario for both versions and the `v3` rejection.
- [ ] 1.2 Parse `<!-- id: … -->` and `<!-- relies-on: … -->` metadata comments in `specs.go`/`speclinks.go` through the same code path as `Verification-ID:` and `Relies on:` lines (placement, text exclusion, diagnostics), treat other comments as text, and read unannotated files in the form of their first metadata line; verify a table-driven test over a version 1 and a version 2 copy of one fixture yields identical requirements, texts, links, and lines.
- [ ] 1.3 Add `SPEC_METADATA_FORM` (error, fix `stele ids --migrate`) to the diagnostic catalogue and report it for a line in the other version's form while still reading it as metadata; verify the form-mismatch and malformed-comment scenarios in `specs_test.go` and `speclinks_test.go`.
- [ ] 1.4 Recognize the hidden form in `declaredIdentities` (`scope.go`), so derived IDs never collide with hidden ones; verify an `ids` test with a colliding hidden ID.

## 2. Writers

- [ ] 2.1 Make `stele annotate` choose the version from the file's metadata form, then its capability's current specification, then `v2`, and normalize lines of the other form in annotated files, leaving and reporting values containing `--`; verify the choose-version and normalize scenarios and the unchanged annotate scenarios.
- [ ] 2.2 Make `stele ids` write inserted IDs in the form of the file's (possibly just inserted) version; verify the insert and annotate-with-IDs scenarios in `ids_test.go`, including CRLF and missing final newline.
- [ ] 2.3 Add `stele ids --migrate` with `--check` and `--json`, reject `--change` with exit code `2`, convert per file atomically, and never touch `openspec/changes/archive`; verify `ids_migrate_test.go` for migrate, idempotence, left files, and check, and `cli_test.go` for flags.
- [ ] 2.4 Switch the schema template annotation in `internal/stele/templates/openspec-extend.mjs` to `<!-- stele: spec v2 -->`; verify the workflow schema integration test with the bundled OpenSpec.

## 3. OpenSpec and rendering compatibility

- [ ] 3.1 Add the integration test that validates strictly and archives a version 2 change (added with link, modified, renamed, removed, new capability) with the bundled OpenSpec, runs `stele annotate --specs --targets-from`, and asserts comment placement, the new specification's `spec v2` annotation, and a passing `stele validate --specs`.
- [ ] 3.2 Add `tests/spec-format.test.mts` rendering a version 2 specification with VitePress's Markdown renderer and asserting that no ID or link value appears in the rendered text while headings, text, and `Targets:` do; verify with `npm run test:node`.
- [ ] 3.3 Add the `tests/cli.test.mts` end-to-end test that migrates a version 1 project with an approved plan, an approved UI mapping, and a recorded passing execution, and compares `stele verify --json` and `stele index --all` before and after (versions normalized); verify it passes against `dist/stele`.

## 4. Language server

- [ ] 4.1 Add the ID and both link directions to the heading hover card in `lsp_hover.go`, and resolve a metadata comment line to its heading in `lsp_definition.go`; verify `lsp_hover_test.go` and `lsp_definition_test.go` for the version 2 scenarios.
- [ ] 4.2 Add a `textDocument/inlayHint` handler and advertise `inlayHintProvider`; verify `lsp_inlay_test.go` for labels, counts, range filtering, and headings without IDs.
- [ ] 4.3 Make the annotation quick fix use the version `stele annotate` chooses, and move the unsupported-version examples to `v3`; verify `lsp_codeaction_test.go` and `lsp_diagnostics_test.go`.

## 5. Surfaces, documentation, and traceability

- [ ] 5.1 Update the `stele-plan` skill template (`internal/stele/templates/stele-plan.md`) and its installed copies under `.claude/skills` and `.agents/skills` so `Targets:` and links are described for both versions; verify the skill template tests.
- [ ] 5.2 Update `docs/concepts/spec-format.md`, `docs/concepts/ids-and-anchors.md`, `docs/guide/spec-links.md`, `docs/guide/targets.md`, `docs/guide/editors.md`, `docs/guide/getting-started.md`, `docs/guide/openspec.md`, `docs/reference/cli.md` (`--migrate`, `SPEC_METADATA_FORM`), and `CHANGELOG.md` "Unreleased", including the migration guide, the stale review decisions of decision 6, and the renderer note, and let the legacy `docs/.stele/config.toml` patterns accept both forms; verify `npm run docs:build`.
- [ ] 5.3 Check that the review snapshot fixtures, the link index, the terminal and PR summary reports, and the MCP review tools show IDs for a version 2 project exactly as for version 1, and regenerate no fixture unless it changes; verify `npm run verify`.
- [ ] 5.4 Add `@implements` anchors for the eleven modified or added requirements and `@verifies` anchors for every planned evidence entry; verify `npm run stele -- check --change quiet-verification-ids`.
- [ ] 5.5 Keep this repository's own specifications in version 1 (design decision 8), record the follow-ups (`stele-ui` must hide HTML comments in artifact Markdown, the editor extensions enable inlay hints, migrate this repository and `stele-examples` after the release), and run `npm run verify` and `npm run docs:build`.

## 1. Anchors

- [x] 1.1 Read declarations from comment-free code, skip comment-only lines, and keep the blank-line bound; verify JSDoc, block comments, and seven blank lines.
- [x] 1.2 Resolve variable, type, interface, enum, default, generator, and abstract declarations; verify components, procedures, routes, schemas, and unresolved statements.
- [x] 1.3 Join wrapped test and describe calls with their next code line, in the default and title-path scanners; verify Node and Vitest files.
- [x] 1.4 Parse quoted test and describe titles with embedded quotes and escapes, and unescape Node TAP names; verify with the scanner and real Node and Vitest runs.

## 2. Evidence and reports

- [x] 2.1 Store whole-scope `stele test` evidence in the default file with merging; keep explicit `--evidence-file` behavior; verify `test` then `verify`.
- [x] 2.2 Count scenarios not run on the test execution line; verify the rendered line.

## 3. Runners

- [x] 3.1 Decode `env` strictly, pass it with `STELE_TEST_FILE` and `STELE_TEST_NAMES` to configured runners; verify environments and invalid names.
- [x] 3.2 Report running batches every 30 seconds without limiting how long they run; verify with a controlled ticker and a real Node test longer than several heartbeats.

## 4. Init, packaging, and approval text

- [x] 4.1 Omit an empty `change`; link skills into an existing `.claude/skills`; verify init and the OpenSpec initialization test.
- [x] 4.2 Strip development scripts from the packed manifest and restore it; verify with the packed-package test.
- [x] 4.3 Reword the approval fix texts; verify the catalogue.

## 5. Documentation and gates

- [x] 5.1 Update `docs/reference/cli.md`, `docs/concepts/ids-and-anchors.md`, and `CHANGELOG.md`; record the scoped-digest design note; verify `npm run docs:build`.
- [x] 5.2 Anchor every requirement and planned evidence entry; verify `stele check --change adoption-feedback`, `npm run verify`, `npm run check:changes`, and `npm run verify:self`.

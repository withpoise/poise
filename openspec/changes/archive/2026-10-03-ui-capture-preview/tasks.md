## 1. Service

- [x] 1.1 Add `--preview` to `stele ui capture` only; select current inventories of every approval state, skip or refuse scopes without a current inventory or with an unsafe design locator; verify selections, skips, and refusals.
- [x] 1.2 Write preview requests with `"preview": true` and the current inventory's digest under `artifacts/ui/preview/`, and merge validated previews into `artifacts/ui/preview/results.json`; verify the request, the stored results, and that nothing else is written.
- [x] 1.3 Point the refusal of an unapproved capture to `--preview`; verify the message and exit code.

## 2. Judging and review

- [x] 2.1 Judge stored previews like captures against the current inventory; verify passed, failed, and stale previews after approval, discovery, and source changes.
- [x] 2.2 Add `previewCaptures` with `member` to `UiReviewV1` and the "Preview captures" section to `stele ui show`; verify text and JSON, selections, and the plan phase.

## 3. Documentation and gates

- [x] 3.1 Update the `stele-plan` skill, `docs/guide/ui-verification.md`, `docs/reference/cli.md`, the help text, and `CHANGELOG.md`; verify `npm run docs:build`.
- [x] 3.2 Compare the rebuilt binary with the packed 0.1.0-rc.13 binary on the same fixture projects.
- [x] 3.3 Anchor the requirement and every planned evidence entry; verify `stele check --change ui-capture-preview`, `npm run verify`, `npm run check:changes`, and `npm run verify:self`.

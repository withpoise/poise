## 1. Pin and release check

- [x] 1.1 Re-pin `internal/stele/review-ui.pin.json` to `review-ui-v0.1.0-rc.4` from the release asset's own manifest and SHA-256; verify `node scripts/review-ui-release.mts download <dir>` with the release token passes against the tagged revision.
- [x] 1.2 Require exactly the `compact`, `full`, `mcp`, and `workspace` entries, the three workspace files, and only `assets/` files otherwise, in `validatePin`, and accept and require `dist/workspace/` files in `verifyArchive`; verify `scn.reviewuiembedding.cff3974e3e08.unit`.

## 2. Embedding and `stele open --workspace`

- [x] 2.1 Embed every file of the pinned workspace entry into `reviewui/dist/workspace/` in `scripts/build-go.mts`, and run the new installed workspace test among the release-only installed tests.
- [x] 2.2 Declare the embedded workspace entry beside `fullReviewRendererDir`, and give a renderer-free `--workspace` its own refusal naming `--renderer`; verify `scn.reviewuiembedding.044c138db60c.unit` and `scn.reviewuiembedding.11272fd6979e.unit`, and the existing `stele open` and workspace host tests.
- [x] 2.3 Add the installed-release workspace test; verify `scn.reviewuiembedding.026de439a264.e2e` with `STELE_EMBED_REVIEW_UI=1`.

## 3. Documentation and gates

- [x] 3.1 Document that release builds serve `stele open --workspace` from the embedded renderer and that `--renderer` is the development override, in `docs/reference/cli.md`, `docs/guide/mcp-review.md`, and `CHANGELOG.md` under Unreleased; verify `npm run docs:build`.
- [x] 3.2 Anchor the requirement and every planned evidence entry; verify `npm run verify`, the release-only renderer suite (`STELE_EMBED_REVIEW_UI=1`), and `npm run stele -- check --change embed-workspace-renderer`. (Done 2026-10-03: the requirement and all four planned entries are anchored and approved; `npm run verify` passes locally on `main` at 54ff933, and the `check-changes` CI job, which builds with the pinned renderer embedded (`STELE_EMBED_REVIEW_UI=1`), passes `stele check --change embed-workspace-renderer` with the installed release workspace test on `main`, run 37123352453. A contributor build without the renderer skips the release-only e2e entry by design.)

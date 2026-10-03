## 1. Preconditions

- [x] 1.1 Confirm that `jensvansteen/stele-languages` has published a `languages-v<version>` release with the contents listed in design Decision 1: the asset and its `.sha256`, `manifest.json` with `package` `@stele/languages`, the `stele-go` and `stele-typescript` entries whose files carry `platform` and `executable`, the four static Go binaries, the TypeScript bundle, and the license notices, a conformance run against the Stele release that freezes protocol v1, and describe output equal to the manifest. Verify by downloading it with `gh release download` and checking the manifest by hand.
- [x] 1.2 Show the verification levels and get the human's explicit approval as the `stele-plan` skill describes. Verify that the proposal-stage check passes.

## 2. Pin, download, and embed the adapters

- [x] 2.1 Add `internal/stele/languages.pin.json` for the release, and `scripts/languages-release.mts` with pin validation, a `gh release download` into the gitignored `.cache/stele-languages/<assetSha256>/`, verification of the asset SHA-256, the `.sha256` file, the manifest against the pin, and every listed file's SHA-256, selection of each adapter's executable by `platform` and `executable` (one per adapter and target, never by file name), and gzip staging by SHA-256 into `internal/stele/languages/dist/{any,<platform>}/`. Add `.cache/` and the staged files (not their placeholders) to `.gitignore`. Verify with `tests/languages-release.test.mts` (`scn.languageadapters.6e1a62b717c1.unit`): a fake `gh`, a tampered asset, a file whose SHA-256 differs, a manifest that differs from the pin, and an adapter with no executable file, or two, for one platform.
- [x] 2.2 Make `scripts/build-go.mts` stage the adapters before every build, and fail without an executable, naming the pin and how to authenticate, when staging fails. Verify that `npm run build` succeeds with access, and fails with the message when `GH_TOKEN` is invalid.
- [x] 2.3 Add `languages_embedded_<goos>_<goarch>.go` for the four platforms, with committed placeholders, so a fresh checkout compiles. Add the "built without language adapters" error. Verify that `go vet ./...` passes on a clean checkout, and that `tests/languages_builtin_test.go` (`scn.languageadapters.01c714e75a83.integration`) lists only each target's own Go adapter through `go list`.
- [ ] 2.4 Give every CI job that builds (`verify` on the Mac and on Linux, `self-verify`, `check-changes`) and the release workflow access to the release. Verify that a pushed branch passes CI. (Blocked 2026-10-03 on a Linux runner. The Mac part is done: `verify`, `self-verify`, and `check-changes` in `ci.yml` and the release workflow run on the self-hosted `stele-mac` runners with `STELE_RELEASE_TOKEN`, and pushes to `main` pass, for example run 37123352453. The Linux `verify` job no longer exists: on 2026-10-03 every job moved to the Mac and CI stopped exercising Linux. The maintainer plans a Linux VPS as a self-hosted runner; once it is registered, restore the Linux `verify` job with the same secret and check a pushed branch, then tick this task. Not worked around.)

## 3. Run the built-in adapters

- [x] 3.1 Load the built-in adapters from the embedded manifest, extract them into the SHA-256-named user cache with atomic replacement and a digest check before every run, and run an adapter whose manifest declares `runtime.node` with `node`, and any other directly. Verify with `internal/stele/language_runtime_test.go` (`scn.languageadapters.f1563d135390.unit`, `scn.languageadapters.1582bdb9d6ee.unit`).
- [x] 3.2 Add Stele's recorded cases under `fixtures/language-adapter/recorded/{go,typescript}/`, one per kept and modified `ts-anchors`, `go-support`, `verify`, `test-runners`, `link-index`, `verification-targets`, and `implementation-flow` scanning scenario. Write the sources by hand, record the expected responses with the pinned adapters, and review them against the specifications. Verify that `stele language conformance --cases fixtures/language-adapter/recorded` passes for both built-in adapters.
- [x] 3.3 Run the built-in conformance and recorded cases from `build-go.mts` after the host build. Verify that `tests/languages_builtin_test.go` (`scn.languageadapters.7c853725fcb6.integration`) passes, and fails when one recorded expectation is edited.

## 4. Configure and route

- [x] 4.1 Decode `languages` strictly in `withConfig`, alongside `runners` and `ui`. Verify with `internal/stele/language_config_test.go` (`scn.languageadapters.cd56181c0787.unit`).
- [x] 4.2 Resolve the adapter set: built-in adapters, configured additions and replacements (described through the protocol, with a name check), `enabled`, `extensions` narrowing, and extension conflicts. Verify with `scn.languageadapters.9d783d783dec.unit`, `c4d29a45a413.unit`, `832d1cdd1d60.unit`, `f4f4187cc049.unit`, `8d31422c0a50.unit`, and `f835630cac67.unit` in `internal/stele/language_config_test.go`.
- [x] 4.3 Make `discoverAnchorFiles` accept the routed extensions instead of `supportedSource`, keeping its folders and the `tests/` rule. Verify with `scn.verify.0d43596abe4a.unit` and `scn.verify.c853db214ee5.unit`.

## 5. Build anchors from the analysis

- [x] 5.1 Add `internal/stele/language_anchors.go`: one request per adapter with the four tags, strict validation, the error policy, the anchor grammar applied to annotation text, kinds from roles, and code selectors. Verify with `scn.languageadapters.ef43545fbba3.unit`, `d3f293f438c0.unit`, and `ce70589417a3.unit`.
- [x] 5.2 Compose test selectors per runner, and leave steps, templates, unknown and empty titles, and Node and Go suites unresolved. Verify with `scn.languageadapters.6220e425f50a.unit` and the four `scn.testrunners.*.unit` entries.
- [x] 5.3 Before deleting anything, add a temporary comparison of the old scanners and the adapters over core, `stele-examples`, and `stele-ui`. Record every difference in design.md under Decision 6, and fix any anchor in core that binds differently. Verify that the only differences are those the proposal lists, and that no test selector in core differs.
- [x] 5.4 Replace the scanners with the analysis in `scanAnchors` and `scanUIAnchors`. Delete the TypeScript lexer, `title_paths.go`, `goanchors.go`, and the comparison. Move the `@implements` anchors of the kept requirements to the mapping code. Verify that `go build ./...` passes and that `grep` finds no `go/parser` import in `internal/stele`.
- [x] 5.5 Move every existing `@verifies` of kept scanning scenarios from `anchors_test.go`, `goanchors_test.go`, `adoption_test.go`, and `quoted_titles_test.go` to tests over the recorded cases in `internal/stele/language_anchors_test.go`, keeping their evidence IDs. Add the modified and new `ts-anchors`, `go-support`, and `verify` scenarios. Verify that `npm run stele -- check --change` passes for every active change and `npm run verify:self` passes.
- [x] 5.6 Add the integration test in which the real built-in adapters answer core's request for a Go, TypeScript, and TSX fixture with UI anchors. Verify that `scn.languageadapters.ef43545fbba3.integration` passes.

## 6. Language server

- [x] 6.1 Replace the per-file anchor cache with the analysis cache keyed by adapter identity, path, runner, and content digest. Send only changed files, with `content` overlays for unsaved documents, and stop a superseded analysis. Verify with `internal/stele/lsp_workspace_test.go` (`scn.languageadapters.ffeb29026d1f.unit`, `14b2db005f4a.unit`) and the existing full-rebuild scenario of `language-server`.
- [x] 6.2 Report the file errors of open documents as diagnostics, and keep the other files. Verify with `scn.languageadapters.de5c86886dfa.unit`.

## 7. Evidence and staleness

- [x] 7.1 Add the adapter identity, including the configured-adapter artifact digest, to `computeInputDigest` and every caller (verify, test, index, the language server). Verify with `scn.languageadapters.205f5315b4a0.unit`.
- [x] 7.2 Write evidence schema version 4 with `languageAdapters`, and read versions 1 to 3 as stale. Verify with `scn.languageadapters.1d62c0fc9823.unit` and `scn.languageadapters.68816f943f6e.unit`, and check that `evidenceSchemaVersion` is 4.

## 8. Freeze protocol version 1

- [x] 8.1 Add `protocol: {version, status}` to the conformance result and its text output. Record the v1 schema digests in a test. Verify with `scn.languageadapters.54e4b28dd69c.unit` and `scn.languageadapters.a45835c34fa3.unit`.

## 9. Installed package

- [x] 9.1 Extend `tests/package_install_test.go`: the installed package, an empty user cache, a Go and TypeScript project with no `languages` section, and the extracted files named by SHA-256. Verify that `scn.languageadapters.561dae8a096b.e2e` passes in `npm run test:package`.

## 10. Documentation

- [x] 10.1 Update `docs/reference/language-adapters.md`: frozen status, the built-in adapters, the `languages` configuration, routing, how anchors and selectors are built, and evidence version 4. Update the CLI and configuration reference, `docs/reference/architecture.md`, and the evidence format. Add to CONTRIBUTING that building needs access to the pinned `stele-languages` release, how to authenticate, and how to bump the pin. Add a changelog entry with the breaking changes. Verify that `npm run docs:build` succeeds.

## 11. Completion

- [x] 11.1 Run `npm run verify`, `npm run check:changes`, and `npm run verify:self`. Verify that all three pass, and that `npm run stele -- validate --change language-adapter-linkage` passes with approved, anchored, passing evidence. (Checked 2026-10-03 on `main` at 54ff933: `npm run verify` passes, and `npm run stele -- validate --change language-adapter-linkage` passes with 48/48 entries approved, 47/47 scenarios linked, and 48/48 tests passing. `npm run verify:self` passes 371 of 372 locally; the one left is the release-only `TestInstalledEmbeddedReviewWorksWithoutNPMOrNetwork`, which needs the pinned renderer that only CI embeds, so `verify:self` and `check:changes` were confirmed in CI: run 37130795985 of pull request #127 passed `verify`, `self-verify`, and `check-changes`.)

## 12. Before archiving this change

The archive order of design Decision 7 binds archiving, not implementation: the four earlier changes stay active until a release lets the published Stele verify them, and this change is archived after them.

- [ ] 12.1 Archive `language-adapter-protocol`, `configurable-test-runners`, `adoption-feedback`, and `ordered-implementation-anchors`, in that order, with the `stele-archive` skill. Verify that `npx openspec validate language-adapter-linkage --strict` no longer prints "Archive would refuse this delta". (Waiting 2026-10-03: these four changes are being archived on `chore/archive-finished-changes`; run this check, and task 12.2, once that branch is merged.)
- [ ] 12.2 Compare each MODIFIED block in `specs/ts-anchors` and `specs/test-runners` with the archived text. Resynchronize it with `openspec-update-change` if the text changed. Verify that `stele verify --stage proposal --change language-adapter-linkage` reports only approval findings.

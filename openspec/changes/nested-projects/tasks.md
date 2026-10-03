## 1. Approval

- [x] 1.1 Confirm the verification levels with the human (`stele approve --change nested-projects --show`), and verify the proposal check reports no `PLAN_UNAPPROVED`

## 2. Project walks

- [x] 2.1 Recognize a nested project (a folder below the root that directly holds `stele.config.json`) and skip it in the project walks of `files.go` (`walkFiles` through `repoFiles.walk`, `rootedDiskFiles`), `xcodeProjectFolders`, and the runner folders, leaving the `openspec/`, conformance, and artifact walks unchanged; verify with `files_test.go` and `anchors_test.go`
- [x] 2.2 Skip nested projects in `tree` and `packageFiles` of `inputs.go` and in the repository input set, while `allFiles` for declared `inputs` `files` globs and adapter-resolved dependencies keep reaching them; verify with `inputs_test.go`

## 3. Configured paths

- [x] 3.1 Report `CONFIG_PATH_NESTED_PROJECT` (warning, linkage stage, with its guide entry) for each target `paths` and runner `match` pattern whose literal folder is or lies in a nested project, on `stele.config.json` at the pattern's line; verify with `targets_test.go`

## 4. Language server

- [x] 4.1 Skip nested projects in `scanLSPFiles` and `trackedPath`, and drop or rescan a folder when its `stele.config.json` is created or deleted; verify with `lsp_watch_test.go`

## 5. Documentation

- [x] 5.1 Document nested projects in the anchor discovery section of `docs/reference/language-adapters.md`, the repository input set and declared inputs sections and the diagnostic table of `docs/reference/cli.md`, and `docs/guide/targets.md`, and add the change under `## Unreleased` in `CHANGELOG.md`; verify with `npm run docs:build`

## 6. Verification

- [x] 6.1 Add the planned tests with `@verifies` anchors and `@implements` anchors (at most six per site), then run `npm run verify` and `stele check --change nested-projects` until green

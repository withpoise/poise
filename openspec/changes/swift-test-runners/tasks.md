## 1. Approval

- [ ] 1.1 Confirm the verification levels with the human (`stele approve --change swift-test-runners --show`), and verify the proposal check reports no `PLAN_UNAPPROVED`

## 2. Configuration and selectors

- [ ] 2.1 Accept `swift` and `xcodebuild` in `testrunners.go` with `target`, `scheme`, `destination`, `project`, and `workspace`, per-runner validation, and defaults; verify with `testrunners_test.go`
- [ ] 2.2 Compose Swift selectors (target and title path joined with `/`) in `language_anchors.go`; verify with `swiftrunner_test.go`

## 3. Runners

- [ ] 3.1 Add `swiftrunner.go`: plan `swift` batches per package with the exact filter and an xUnit report path, read both xUnit reports, and remove the temporary folder; verify with stubbed `swift` in `swiftrunner_test.go`
- [ ] 3.2 Plan `xcodebuild` batches per entry, scheme, and destination with `-only-testing` arguments and a result bundle, read `xcresulttool get test-results tests`, and map results to selectors; verify with stubbed programs
- [ ] 3.3 Extend batch keys, ordering, and dispatch in `batch.go`; verify with the existing batch tests
- [ ] 3.4 Add the invented SwiftPM package and macOS Xcode project under `internal/stele/testdata/swift/` and the integration tests that run them and skip without the toolchain

## 4. Folders and external imports

- [ ] 4.1 Add `Sources`, `Tests`, and Xcode project folders to the anchor and digest roots, and skip `.build`, `.swiftpm`, `DerivedData`, and bundle contents; verify with `anchors_test.go` and `files_test.go`
- [ ] 4.2 Add the Swift external rule (module list, `_` prefix, `Package.swift` and `project.pbxproj` products) and the manifest inputs in `inputs_external.go`; verify with `inputs_test.go`

## 5. Documentation

- [ ] 5.1 Document the two runners in the configuration and CLI references, Swift folders and external Swift imports in the execution and language adapter references with the module list, and the change in `CHANGELOG.md`; verify with `npm run docs:build`

## 6. Verification

- [ ] 6.1 Add the planned tests with `@verifies` anchors and `@implements` anchors (at most six per site), then run `npm run verify` and `stele check --change swift-test-runners` until green

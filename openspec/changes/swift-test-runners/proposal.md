## Why

The Swift language adapter of `stele-languages` reads Swift: it binds `@implements` and `@verifies` anchors to Swift declarations, XCTest test methods, and Swift Testing `@Test` functions. Core cannot run those tests. `stele test` knows the Go runner, the built-in Node runner, and Vitest, Jest, and Playwright, so a Swift project's evidence never runs, and the native Mac app cannot be verified end to end (jensvansteen/stele#68).

Three more gaps make Swift evidence unreliable even once it runs. Core discovers anchors and inputs only in its conventional folders (`src`, `tests`, and the like), not in SwiftPM's `Sources` and `Tests` or an Xcode project's target folders. It walks into `.build`, `.swiftpm`, and `DerivedData`, which hold build products. And it treats every Swift import that the adapter cannot resolve to a repository folder as unknown, so an `import Foundation` makes every Swift execution depend on the whole repository.

## What Changes

- **A `swift` runner.** A `runners` entry with `"runner": "swift"` runs the selected tests of each SwiftPM package in one `swift test` process, from the nearest folder with a `Package.swift`, with a `--filter` that matches exactly the selected tests and `--xunit-output` reports, from which Stele reads each test's pass, fail, or skip. Output is deterministic: tests and batches are ordered, and only reported results of selected tests count.
- **An `xcodebuild` runner.** A `runners` entry with `"runner": "xcodebuild"`, a `scheme`, an optional `project` or `workspace`, and a `destination` (by default `platform=macOS`) runs the selected tests of each scheme and destination in one `xcodebuild test` process with one `-only-testing:<target>/<suite>/<test>` per test and a `-resultBundlePath`, and reads the results with `xcrun xcresulttool get test-results tests`.
- **Swift selectors.** A Swift test is selected by its test target followed by its title path, joined with `/`: `CartTests/TotalsTests/sumsPrices()` for Swift Testing and `CartTests/CartTests/testAddsItem` for XCTest. The target is the folder below `Tests/` for `swift`, the first folder below the project's folder for `xcodebuild`, or the entry's `target`.
- **Swift folders.** `Sources/` and `Tests/` are conventional folders, and so is the folder of an `.xcodeproj` or `.xcworkspace` in the project root or one of its direct subfolders. Every scan and the input digest skip `.build`, `.swiftpm`, and `DerivedData`.
- **External Swift imports.** A Swift import is external when it names an Apple SDK or Swift toolchain module from a list Stele documents (`Foundation`, `SwiftUI`, `AppKit`, `XCTest`, `Testing`, …), a module whose name starts with `_`, or a product that the nearest `Package.swift` or an Xcode project's `project.pbxproj` names. The manifest read becomes an input, as `package.json` does for npm packages.
- Configuration stays strict: the new fields are accepted only for the runners that use them. Projects without Swift runners or Swift folders produce the same output as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-runners` (in flight, change `configurable-test-runners`): `Configure test runners strictly` accepts the `swift` and `xcodebuild` runners and their fields; new requirements name Swift tests and run them with SwiftPM and Xcode.
- `language-adapters` (in flight, change `language-adapter-linkage`): a new requirement finds Swift sources in their conventional folders and skips build folders.
- `execution` (in flight, change `scoped-staleness`): `Widen an execution the import graph cannot bound` gains the rule for external Swift imports.

## Impact

- **Go core (`internal/stele`):** `testrunners.go` (runner names, fields, validation, defaults), a new `swiftrunner.go` (planning, commands, xUnit and xcresult readers), `batch.go` (batch keys and dispatch), `language_anchors.go` (Swift selectors), `anchors.go` and `files.go` (Swift folders and skipped folders), and `inputs_external.go` (Swift externals). No new dependency: xUnit is read with `encoding/xml`, and `xcresulttool` output with `encoding/json`.
- **Fixtures:** an invented SwiftPM package and an invented macOS Xcode project under `internal/stele/testdata/` that the integration tests build and run on a Mac with Xcode; they skip where `swift` or `xcodebuild` is missing.
- **Documentation:** the test runner, configuration, and execution references, a Swift section in the language adapter guide, and the changelog.
- **Other changes:** this change modifies `req.testrunners.2aaaee13ec07`, which `configurable-test-runners` adds, and `req.execution.d85821ab7d86`, which `scoped-staleness` adds, and adds a requirement to `language-adapters`, which `language-adapter-linkage` creates. It must be archived after those three changes.

## Sources

- Source: github jensvansteen/stele#68 — Swift support: SwiftSyntax adapter, XCTest and Swift Testing, `swift test` and `xcodebuild` runners, SwiftPM dependencies.
- Source: stele-languages openspec/changes/swift-adapter/design.md — "What core still needs": the two runners, Swift folders, and external Swift imports.

## Context

See proposal.md for the problem; the request is jensvansteen/stele#68 and the "What core still needs" section of the `swift-adapter` design in `stele-languages`. The current state that shapes the approach:

- **Runners are batches of exact names.** `planTestBatches` (`batch.go`) puts each selected test in one batch keyed by path and build tags; a batch has a command, a working directory, and a reader. Go reads `go test -json` line by line; Vitest, Jest, and Playwright write a JSON report that `reportBatchReader` reads after the process ends. `testrunners.go` validates `runners` strictly and resolves `cwd` and markers.
- **Selectors come from the adapter's title paths.** `testSelectorFor` (`language_anchors.go`) joins the full title path with spaces for title-path runners and takes the last title otherwise. The Swift adapter reports Swift Testing titles as `sumsPrices()` and XCTest titles as `testAddsItem`, each test's title path starting with its enclosing suites, as both runners select them.
- **Discovery and digest roots are fixed lists.** `anchorScanRoots` and `digestScanRoots` hold `src`, `tests`, and the like; `ignoredScanDirectory` skips only `.git`, `dist`, and `node_modules`; runner and target folders add roots.
- **External imports have a rule for npm and Go only** (`inputs_external.go`); any other unresolved import widens the execution to the repository.
- This Mac has Swift 6.3.2, Xcode 26.5, and `xcresulttool` with the `get test-results` commands. CI's verify jobs run on the maintainer's Mac runners; release builds run on Linux.

## Goals / Non-Goals

**Goals:**

- `stele test` runs Swift Testing and XCTest tests of SwiftPM packages and Xcode projects exactly, in as few processes as possible, with deterministic evidence.
- Swift files are discovered where Swift projects keep them, without build products.
- `import Foundation` does not make a Swift test depend on the whole repository.

**Non-Goals:**

- XCUITest screen recordings as attachments, simulator destinations beyond passing the configured `destination` through, and parallel testing options: later, once a project needs them.
- Reading Xcode target membership from `project.pbxproj` for dependencies; the adapter resolves SwiftPM modules, and Xcode membership stays out of scope as in the adapter's design.
- Linux support for `xcodebuild`, which does not exist; `swift` works wherever a toolchain does.

## Decisions

### D1. Two runner kinds, configured like the others

`swift` and `xcodebuild` are `runners` entries with `match` globs, an optional `command`, and the usual `cwd` rules, plus `target` (both), and `scheme`, `destination`, `project`, and `workspace` (`xcodebuild`). Validation stays strict and per runner, so a field on the wrong runner is a configuration error. `swift` defaults to `cwd` `package` with the marker `Package.swift`; `xcodebuild` defaults to the folder of its project or workspace, so `xcodebuild` finds it as Xcode does.

- *Alternative: discover schemes from the project.* `xcodebuild -list` is slow and a project can have several test schemes; naming the scheme is one line of configuration.

### D2. A Swift selector is the target and the title path joined with `/`

Both SwiftPM and Xcode select a test by target, suite, and test. The selector stored in the evidence is `<target>/<title>/<title>…`: `CartTests/TotalsTests/sumsPrices()`, `CartTests/CartTests/testAddsItem`, and `CartTests/emptyCart()` for a top-level Swift Testing function. `-only-testing:` takes it unchanged. SwiftPM's identifier writes the target and the first title with `.` (`CartTests.TotalsTests/sumsPrices()`), so the `swift` filter converts the first `/` and escapes the result as an anchored regular expression. The target comes from the layout (`Tests/<target>/` for SwiftPM, the first folder below the project's folder for Xcode, which is where Xcode puts a target's files) unless the entry names it.

- *Alternative: the adapter's title path alone.* Two targets can hold the same suite name; the target keeps selectors unique and is what both tools need.

### D3. Results from report files, read after the process

`swift test --xunit-output <file>` writes, beside the given path, an xUnit report for Swift Testing (`<file>-swift-testing.xml`), which Stele reads with `encoding/xml`. XCTest writes its own xUnit report only with `--parallel`, and with it reports a test that throws `XCTSkip` as passed, so Stele reads XCTest results from XCTest's result lines instead (`Test Case '-[CartTests.CartTests testAddsItem]' passed (…)`, and the module-less form XCTest prints on Linux), which XCTest's observation API has printed in this form for every toolchain. This was found while implementing, on Swift 6.3.2, and changed the requirement's wording after its first approval. `xcodebuild` writes a result bundle; Stele runs `xcrun xcresulttool get test-results tests --path <bundle>` and reads its JSON test tree with `encoding/json`, mapping each test case node to `<target>/<suite>/<test>`. Both use the existing report reader, which decides results only after the process ends, so console output stays for the human report only. Reports and bundles go to a fresh temporary folder that Stele removes, so a run never writes into the repository.

- *Alternative: parse console output for both frameworks.* Swift Testing's console format is not stable; its xUnit report is.
- *Alternative: `--parallel` for XCTest's xUnit report.* Loses skips, and runs tests in separate processes.
- *Alternative: Swift Testing's experimental event stream (`--experimental-event-stream-output`).* It is per-event JSON and richer, but experimental; the xUnit output covers pass, fail, and skip for both frameworks.

### D4. Batches per package, and per entry, scheme, and destination

One `swift test` per package folder and one `xcodebuild test` per entry, scheme, and destination, because building is the expensive part and a filter or `-only-testing` list selects within one build. Batch keys extend the existing `path` key with the scheme and destination, and batches stay ordered by that key.

### D5. Swift folders, and build folders skipped everywhere

`Sources` and `Tests` join the conventional roots with the same rules as `src` and `tests`. An Xcode project's folder becomes a root when its `.xcodeproj` or `.xcworkspace` is in the project root or one level below, which covers the usual `App.xcodeproj` and `apps/mac/App.xcodeproj` layouts without walking the whole repository to find bundles. `.build`, `.swiftpm`, `DerivedData`, and the insides of `.xcodeproj` and `.xcworkspace` bundles are skipped everywhere, as `node_modules` is. Only files an enabled adapter handles are anchors, so a non-Swift project with these folder names changes nothing.

### D6. External Swift imports: a documented module list and declared products

A Swift import is external when its first `.`-separated element is an Apple SDK or Swift toolchain module from a list in Stele's documentation and code, or starts with `_` (`_Concurrency`, `_StringProcessing`), or when it names a product the project declares: `.product(name: "<module>"` in the nearest `Package.swift`, or `productName = <module>;` in the `project.pbxproj` of an Xcode project whose folder holds the file. Both are read lexically, never run. The manifest that made the import external, and the `Package.resolved` beside it, join the execution's inputs, so a dependency update makes the evidence stale, as `package.json` and the lock file do for npm.

- *Alternative: treat every unresolved Swift import as external.* A local module the adapter cannot resolve, such as one in an Xcode-only target, would silently stop invalidating evidence.
- *Alternative: read `Package.resolved` names.* It lists package identities, not module names, which differ (`swift-algorithms` provides `Algorithms`).

The module list is a closed, sorted list in `inputs_external.go` (Foundation, SwiftUI, AppKit, UIKit, Combine, Observation, SwiftData, XCTest, Testing, Dispatch, Darwin, os, OSLog, CoreData, CoreGraphics, CoreImage, CoreML, AVFoundation, MapKit, WebKit, Charts, CryptoKit, Network, StoreKit, WidgetKit, RegexBuilder, Synchronization, and the rest of the public SDK frameworks), documented in the execution reference. A new SDK module is a documented addition, never a guess.

### D7. Integration fixtures that run on a Mac and skip elsewhere

`internal/stele/testdata/swift/package` is an invented SwiftPM package with one XCTest class and one Swift Testing suite, one test of which fails on purpose; `testdata/swift/app` is an invented macOS app project with a unit test target holding both kinds. The integration tests copy them to a temporary folder, enable a stub Swift adapter that reports the fixture's tests, and run `stele test`; they call `t.Skip` when `swift` or `xcodebuild` is not on the path. Unit tests with stub programs cover every statement, so the coverage gate holds on machines without Xcode.

## Risks / Trade-offs

- [Swift Testing's xUnit file name or identifiers change between toolchains] → The integration test pins the behavior on the maintainer's toolchain; the reader accepts both report files present or absent and reports a selected test without a result as not run only when the process exit explains it.
- [Xcode builds are slow] → One build per batch; `stele test` already runs only selected tests.
- [The module list misses an SDK module] → The import widens to the repository, which is safe; the list is extended in a documented change.
- [`.xcodeproj` deeper than one level is not a root] → The app declares its folder as a target path or runner folder, as today.

## Migration Plan

Additive. A project adds a Swift runner entry and enables the Swift adapter. Projects without Swift folders, Swift runners, or Swift imports keep their anchors, digests, and evidence.

## Open Questions

None.

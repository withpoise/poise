<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Configure test runners strictly
Verification-ID: req.testrunners.2aaaee13ec07

`stele.config.json` MAY declare `runners`, an ordered array of test-runner entries. Each entry SHALL name its `runner`, one of `node`, `vitest`, `jest`, `playwright`, `swift`, or `xcodebuild`, and SHALL list at least one repository-relative `match` glob, where `*` matches within one path segment, `**` matches any number of segments, and `{a,b}` matches either alternative. An entry MAY set `command`, the program and leading arguments to start without a shell; `cwd`, which is `root`, `package`, or a repository-relative directory; and, only with `cwd` `package`, `markers`, the file names that identify a package directory. A `swift` or `xcodebuild` entry MAY set `target`, the test target of every file it matches. An `xcodebuild` entry SHALL set `scheme`, MAY set `destination`, a non-empty `xcodebuild` destination specifier, and MAY set either `project`, a repository-relative `.xcodeproj` path, or `workspace`, a repository-relative `.xcworkspace` path, but not both. Stele SHALL decode `runners` strictly: an unknown field, an unsupported runner, an empty `match` list, an invalid glob, an empty command, an absolute or escaping `cwd`, `project`, or `workspace`, `markers` without `cwd` `package`, `target`, `scheme`, `destination`, `project`, or `workspace` on a runner that does not use it, an empty `target`, `scheme`, or `destination`, an `xcodebuild` entry without `scheme`, or one with both `project` and `workspace` SHALL make every command exit with code `2` and an error that names the entry.

#### Scenario: Reject an invalid runner entry
Verification-ID: scn.testrunners.55900629ded0

- **WHEN** `stele.config.json` declares a runner entry with an unknown field, or a runner entry whose `runner` is `mocha`
- **THEN** every command exits with code `2` before verifying and names the entry and the problem

#### Scenario: Reject invalid Swift runner entries
Verification-ID: scn.testrunners.b9068c34e4c9

- **WHEN** `stele.config.json` declares, in turn, an `xcodebuild` entry without `scheme`, one with both `project` and `workspace`, one whose `project` is `../Other.xcodeproj`, a `swift` entry with a `scheme`, a `vitest` entry with a `target`, and an `xcodebuild` entry whose `destination` is empty
- **THEN** every command exits with code `2` before verifying, naming the entry and the problem each time

## ADDED Requirements

### Requirement: Name Swift tests by their target and title path
Verification-ID: req.testrunners.acb4004d94f9

A test that a `swift` or `xcodebuild` entry runs SHALL be selected by its test target followed by every title of its title path, joined with `/`, such as `CartTests/TotalsTests/sumsPrices()` for a Swift Testing test in the suite `TotalsTests` and `CartTests/CartTests/testAddsItem` for an XCTest method of the class `CartTests`. The target SHALL be the entry's `target` when it sets one; otherwise, for `swift`, the folder directly below `Tests/` in the file's path relative to its package folder, and for `xcodebuild`, the first folder of the file's path relative to the folder of the project or workspace. A test whose file yields no target, a step, a suite, and a test with a template, unknown, or empty title SHALL have no selector, as for other runners.

#### Scenario: Name Swift Testing and XCTest tests
Verification-ID: scn.testrunners.c04cd592ff3d

- **WHEN** a `swift` entry matches `Tests/**/*.swift` in a package, whose `Tests/CartTests/TotalsTests.swift` holds the Swift Testing tests `sumsPrices()` in the suite `TotalsTests`, `appliesCoupon()` in its nested suite `Discounts`, and the top-level `emptyCart()`, and whose `Tests/CartTests/CartTests.swift` holds the XCTest method `testAddsItem` of the class `CartTests`, and an `xcodebuild` entry with `target` `AppUITests` matches `App/AppUITests/**/*.swift`
- **THEN** the selectors are `CartTests/TotalsTests/sumsPrices()`, `CartTests/TotalsTests/Discounts/appliesCoupon()`, `CartTests/emptyCart()`, and `CartTests/CartTests/testAddsItem`, and the tests below `App/AppUITests` are named with the target `AppUITests`

### Requirement: Run Swift package tests exactly
Verification-ID: req.testrunners.7c6691271f2b

A `swift` entry SHALL support `.swift` test files. Its default command SHALL be `swift test`, its default `cwd` `package`, and its default markers `Package.swift`, so a batch runs from the folder of the test file's nearest `Package.swift`. Stele SHALL run the selected tests of one package in one process, `swift test --filter <pattern> --xunit-output <report>` with the entry's command, where the pattern matches exactly the selected tests' SwiftPM identifiers, the target and the first title joined with `.` and the remaining titles joined with `/` (`CartTests.TotalsTests/sumsPrices()`), and the report is a fresh file in a temporary folder. Stele SHALL read each selected XCTest method's result from XCTest's result line (`Test Case '-[CartTests.CartTests testAddsItem]' passed`, or `Test Case 'CartTests.testAddsItem' passed` where XCTest omits the module), the first one for each test, because XCTest writes no xUnit report without `--parallel` and reports a skipped test as passed with it. When the process has ended, Stele SHALL read each selected Swift Testing test's result from the xUnit report that `--xunit-output` writes for Swift Testing beside the given path: a test case without a failure or skip element passed, one with a `failure` or `error` element failed, and one with a `skipped` element was skipped. The batch SHALL complete when that report can be read; a selected test without a result then did not run, and otherwise failed with the batch's output. Results of tests that were not selected SHALL be ignored. Batches SHALL be ordered by package folder, and the same selection and outcomes SHALL produce the same evidence.

#### Scenario: Run selected Swift package tests in one batch
Verification-ID: scn.testrunners.1d3d712b3e04

- **WHEN** `stele test` selects two Swift Testing tests and one XCTest method of the same package, and a stubbed `swift` prints XCTest result lines and writes a Swift Testing report in which the first test passed, the second failed, the third was skipped, and an unselected test passed
- **THEN** one process runs from the package folder with a filter that matches exactly the three identifiers and a report path, the evidence records `passed`, `failed`, and a skipped result for the three tests, and nothing for the unselected test

#### Scenario: Run a real Swift package
Verification-ID: scn.testrunners.d921fd51f4e7

- **WHEN** `stele test` runs the anchored tests of an invented SwiftPM package with an XCTest class and a Swift Testing suite, one of whose tests fails, on a Mac whose toolchain provides `swift`
- **THEN** each anchored test records the result `swift test` reports for it, the failing test fails the scenario it verifies, and a second run produces the same evidence apart from timestamps; without `swift` on the path, the test is skipped

### Requirement: Run Xcode tests exactly
Verification-ID: req.testrunners.e6cd2676575a

An `xcodebuild` entry SHALL support `.swift` test files. Its default command SHALL be `xcodebuild test`, its default `cwd` the folder of its `project` or `workspace`, or the repository root without one, and its default `destination` `platform=macOS`. Stele SHALL run the selected tests of one entry, scheme, and destination in one process: the entry's command, followed by `-project <project>` or `-workspace <workspace>` when set, `-scheme <scheme>`, `-destination <destination>`, one `-only-testing:<selector>` per selected test in selector order, and `-resultBundlePath <bundle>`, a fresh path in a temporary folder. When the process has ended, Stele SHALL read the results with `xcrun xcresulttool get test-results tests --path <bundle>` and map each test case to its selector: a passed or expected-failure result passed, a failed result failed, and a skipped result was skipped. A selected test the bundle does not list did not run when the bundle exists, and failed with the batch's output otherwise. Results of tests that were not selected SHALL be ignored. Batches SHALL be ordered by entry, scheme, and destination.

#### Scenario: Run selected Xcode tests in one batch
Verification-ID: scn.testrunners.23c08d8a2d22

- **WHEN** `stele test` selects two XCTest methods of a scheme's unit test target and a stubbed `xcodebuild` and `xcresulttool` report the first as passed and the second as failed, together with an unselected test
- **THEN** one `xcodebuild test` process runs with the scheme, the destination `platform=macOS`, both `-only-testing` arguments, and a result bundle path, and the evidence records `passed` and `failed` for the two tests and nothing for the unselected test

#### Scenario: Run a real Xcode project
Verification-ID: scn.testrunners.2a47d574834c

- **WHEN** `stele test` runs the anchored XCTest and Swift Testing tests of an invented macOS Xcode project on a Mac with Xcode
- **THEN** each anchored test records the result the result bundle reports for it, and the run leaves no result bundle in the repository; without `xcodebuild`, the test is skipped

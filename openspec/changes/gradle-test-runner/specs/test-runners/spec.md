<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Configure test runners strictly
Verification-ID: req.testrunners.2aaaee13ec07

`stele.config.json` MAY declare `runners`, an ordered array of test-runner entries. Each entry SHALL name its `runner`, one of `node`, `vitest`, `jest`, `playwright`, `swift`, `xcodebuild`, or `gradle`, and SHALL list at least one repository-relative `match` glob, where `*` matches within one path segment, `**` matches any number of segments, and `{a,b}` matches either alternative. An entry MAY set `command`, the program and leading arguments to start without a shell; `cwd`, which is `root`, `package`, or a repository-relative directory; and, only with `cwd` `package`, `markers`, the file names that identify a package directory. A `swift` or `xcodebuild` entry MAY set `target`, the test target of every file it matches. An `xcodebuild` entry SHALL set `scheme`, MAY set `destination`, a non-empty `xcodebuild` destination specifier, and MAY set either `project`, a repository-relative `.xcodeproj` path, or `workspace`, a repository-relative `.xcworkspace` path, but not both. A `gradle` entry MAY set `task`, the Gradle task name that runs every file it matches, which SHALL contain no `:` and no whitespace. Stele SHALL decode `runners` strictly: an unknown field, an unsupported runner, an empty `match` list, an invalid glob, an empty command, an absolute or escaping `cwd`, `project`, or `workspace`, `markers` without `cwd` `package`, `target`, `scheme`, `destination`, `project`, `workspace`, or `task` on a runner that does not use it, an empty `target`, `scheme`, `destination`, or `task`, a `task` with `:` or whitespace, an `xcodebuild` entry without `scheme`, or one with both `project` and `workspace` SHALL make every command exit with code `2` and an error that names the entry.

#### Scenario: Reject an invalid runner entry
Verification-ID: scn.testrunners.55900629ded0

- **WHEN** `stele.config.json` declares a runner entry with an unknown field, or a runner entry whose `runner` is `mocha`
- **THEN** every command exits with code `2` before verifying and names the entry and the problem

#### Scenario: Reject invalid Swift runner entries
Verification-ID: scn.testrunners.b9068c34e4c9

- **WHEN** `stele.config.json` declares, in turn, an `xcodebuild` entry without `scheme`, one with both `project` and `workspace`, one whose `project` is `../Other.xcodeproj`, a `swift` entry with a `scheme`, a `vitest` entry with a `target`, and an `xcodebuild` entry whose `destination` is empty
- **THEN** every command exits with code `2` before verifying, naming the entry and the problem each time

#### Scenario: Reject invalid Gradle runner entries
Verification-ID: scn.testrunners.e81e6677843d

- **WHEN** `stele.config.json` declares, in turn, a `gradle` entry whose `task` is empty, one whose `task` is `:app:test`, one whose `task` contains a space, a `gradle` entry with a `target`, and a `vitest` entry with a `task`
- **THEN** every command exits with code `2` before verifying, naming the entry and the problem each time

## ADDED Requirements

### Requirement: Name Gradle tests by their project, class, and method
Verification-ID: req.testrunners.dd8693c723cd

A test that a `gradle` entry runs SHALL be selected by its Gradle project path, its fully qualified class, and its method, joined with `/`, such as `:core:session/com.example.session.SessionStoreTest/restoresSession`. The class and the method SHALL be the two titles of the test's title path, in that order; a test whose title path does not have exactly two titles, a suite, a step, and a test with a template, unknown, or empty title SHALL have no selector, as for other runners. The Gradle root SHALL be the folder the entry's working directory rules give, which for `gradle` defaults to `cwd` `package` with the markers `settings.gradle.kts` and `settings.gradle`. The project path SHALL be the folders from the Gradle root to the nearest folder at or above the test file's folder, and inside the Gradle root, that holds `build.gradle.kts` or `build.gradle`, each preceded by `:`, and `:` for the Gradle root itself. The task SHALL be the entry's `task` when it sets one; otherwise, for a file below `src/test/` of its project folder, `testDebugUnitTest` when the project's build file names an Android Gradle plugin, by containing `com.android.` or a version-catalog plugin alias with an `android` segment such as `libs.plugins.android.library`, and `test` when it does not. Without `task`, a file in another source set, such as `src/androidTest/`, SHALL have no selector.

#### Scenario: Name tests of Android and JVM modules
Verification-ID: scn.testrunners.2ca4e0a80298

- **WHEN** a `gradle` entry matches `app/**/src/test/**/*.kt` in a Gradle root `app` with `settings.gradle.kts`, the module `app/core/session` has a `build.gradle.kts` that applies `alias(libs.plugins.android.library)` and holds a test file whose title path is `[com.example.session.SessionStoreTest, restoresSession]`, the module `app/core/model` has a `build.gradle.kts` that applies `kotlin("jvm")` and holds a test `[com.example.model.PriceTest, roundsCents]`, and the module `app/feature/signin` holds a test below `src/androidTest/`
- **THEN** the selectors are `:core:session/com.example.session.SessionStoreTest/restoresSession` with the task `testDebugUnitTest` and `:core:model/com.example.model.PriceTest/roundsCents` with the task `test`, the `src/androidTest/` test has no selector, and with `task` `testReleaseUnitTest` on the entry every test of the entry runs with `testReleaseUnitTest`

### Requirement: Run Gradle tests exactly
Verification-ID: req.testrunners.68ca5fe979dd

A `gradle` entry SHALL support `.kt` test files. Its default command SHALL be `./gradlew`, resolved in the Gradle root, so a batch never uses a Gradle installation the project does not pin. Stele SHALL run the selected tests of one Gradle root and entry in one process: the entry's command, followed by `--console=plain`, `--continue`, `--init-script <script>`, and, for every project and task in order of project path, `<project>:<task>` (`:<task>` for the Gradle root's project) followed by one `--tests <class>.<method>` per selected test of that project in selector order. The init script SHALL be a fresh file in a temporary folder, and SHALL make every test task of the build write its JUnit XML reports into that folder, write no HTML report, run even when Gradle considers it up to date or could take its result from a build cache, not fail when a filter matches no test, and not fail the build when a test fails, so a run never writes reports into the repository and evidence never comes from a cached result. When the process has ended, Stele SHALL read each selected test's result from the reports of its project's task: a test case without a `failure`, `error`, or `skipped` element passed, one with `failure` or `error` failed, and one with `skipped` was skipped; test cases named after the method followed by `[` or `(`, the cases of a parameterized test, SHALL count for the method, a failure over a pass over a skip. A selected test that its task's reports do not list SHALL not have run when that task finished, and SHALL fail with the batch's output when it did not finish, such as when its sources do not compile. Results of tests that were not selected SHALL be ignored. Batches SHALL be ordered by Gradle root, and the same selection and outcomes SHALL produce the same evidence.

#### Scenario: Run selected tests of two projects in one Gradle process
Verification-ID: scn.testrunners.d17763e1a3b5

- **WHEN** `stele test` selects three tests of the project `:core:session` and one of `:feature:signin` in one Gradle root, and a stubbed `gradlew` writes reports in which the first test passed, the second failed, the third was skipped, an unselected test passed, and the fourth test passed in two parameterized cases and failed in a third
- **THEN** one process runs from the Gradle root with `--console=plain`, `--continue`, an `--init-script` in a temporary folder, `:core:session:test` with three `--tests` arguments and `:feature:signin:test` with one, the evidence records `passed`, `failed`, a skipped result, and `failed` for the four tests and nothing for the unselected test, and the repository holds no report afterwards

#### Scenario: Fail only the tests of a project that did not build
Verification-ID: scn.testrunners.0319a39ff110

- **WHEN** `stele test` selects one test in each of two projects of one Gradle root, and a stubbed `gradlew` finishes the first project's test task with a report that does not list its selected test, while the second project's task never finishes because its test sources do not compile
- **THEN** the first test is recorded as not run, the second test fails with the batch's output, and the human report shows the end of the Gradle output

#### Scenario: Run a real Gradle project
Verification-ID: scn.testrunners.8cdf09b2c446

- **WHEN** `stele test` runs the anchored JUnit tests of an invented two-module Kotlin Gradle project through its wrapper, one of whose tests fails and one of which is skipped, on a machine with `java`
- **THEN** each anchored test records the result Gradle's report gives it, the failing test fails the scenario it verifies, a second run executes the tests again and produces the same evidence apart from timestamps, and the run leaves no report outside Gradle's own `build` folders; without `java` on the path, the test is skipped

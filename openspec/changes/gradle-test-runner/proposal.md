## Why

A native Android app shares spec targets with the web and iOS apps, but `stele test` cannot run its tests: runners are a closed set (`node`, `vitest`, `jest`, `playwright`, `swift`, `xcodebuild`), and a `.kt` test file fails with `unsupported-test-extension`. Without a Gradle runner no Android scenario can produce executed evidence, even once the `stele-kotlin` language adapter reports Kotlin tests.

## What Changes

- **A `gradle` runner.** A `runners` entry with `"runner": "gradle"` accepts `.kt` test files. Its batch runs from the Gradle root, the nearest folder with `settings.gradle.kts` or `settings.gradle`, through the project's wrapper (`./gradlew`), never a global Gradle.
- **Gradle selectors.** A Kotlin test whose title path is `[<fully qualified class>, <method>]` is selected as `<Gradle project path>/<class>/<method>`, such as `:core:session/com.example.session.SessionStoreTest/restoresSession`. The project path comes from the nearest `build.gradle.kts` or `build.gradle` below the Gradle root, with folders joined by `:`.
- **Task by source set.** A test under `src/test/` runs with `testDebugUnitTest` in a module whose build file applies an Android plugin and with `test` otherwise. An entry's `task` overrides the task for every file it matches. Tests in other source sets, such as `src/androidTest/`, have no selector without `task`.
- **One Gradle process per root.** The selected tests of one Gradle root and entry run in one `./gradlew --continue` process, with one `<project>:<task>` and a `--tests <class>.<method>` per selected test. An init script that Stele writes to a temporary folder sends JUnit XML reports to that folder, always reruns the selected test tasks, and keeps a test failure or an unmatched filter from stopping the build, so Stele never writes into the repository and never reads a cached result.
- **Results from JUnit XML.** Pass, failure, error, and skip come from the reports of each project's task. A test that a finished task does not report did not run; a test whose task never finished, such as after a compilation error, fails with the batch's output.
- **Gradle output skipped.** Every anchor scan and input digest walk skips `.gradle`, `.kotlin`, and a `build` folder beside a Gradle build or settings file.
- Configuration stays strict: `task` is accepted only on `gradle` entries. Projects without a `gradle` entry or Gradle folders produce the same output as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-runners` (as modified by the in-flight change `swift-test-runners`): `Configure test runners strictly` accepts the `gradle` runner and its `task` field; new requirements name Gradle tests and run them through the Gradle wrapper.
- `language-adapters` (the requirement set that `language-adapter-linkage` creates): a new requirement skips Gradle build output in scans and the input digest.

## Impact

- **Go core (`internal/stele`):** `testrunners.go` (runner name, `task` field, validation, defaults), a new `gradlerunner.go` (Gradle root and project path, task choice, selectors, the init script, the command, and the JUnit XML reader), `batch.go` (batch key, command, and reader dispatch), `anchors.go` and `language_anchors.go` (Gradle selectors), and `files.go` (skipped Gradle folders). No new dependency: JUnit XML is read with `encoding/xml`.
- **Fixtures:** an invented two-module Kotlin JVM Gradle project with its wrapper under `internal/stele/testdata/gradle/`, run by an integration test that skips without `java`.
- **Documentation:** the test runner and configuration references in `docs/reference/cli.md`, the folders rule in the language adapter reference, and the changelog.
- **Language adapter contract:** unchanged. `stele-kotlin` reports `.kt` tests under `src/test/**` with the title path `[<fully qualified class>, <method>]`; core composes the selector.

## Depends on

- swift-test-runners — this change modifies `req.testrunners.2aaaee13ec07` as that change words it, so it is archived after it.
- language-adapter-linkage — creates the `language-adapters` requirements this change adds to.

## Sources

- Source: chat stele-kotlin handoff — Android app at `apps/community-android` with `:core:session` and `:feature:signin`, JUnit4/Robolectric unit tests via `testDebugUnitTest`, title path `[fqcn, method]`, package equals directory, one `<Subject>Test` class per file.
- Source: none instrumented tests (`src/androidTest`) and Maestro flows are left for later changes.

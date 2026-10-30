## Context

See proposal.md for the problem. The current state that shapes the approach:

- **Runners are batches of exact names** (`batch.go`). `planTestBatches` groups selected tests by a batch key; a batch has a command, a working directory, and a reader. Report runners (Vitest, Jest, Playwright, `swift`, `xcodebuild`) get a fresh temporary folder from `runCancellableBatch` and decide results in `finish()` once the process ended; console output only feeds the human report's tail.
- **Selectors are composed by core** from the adapter's title path (`testSelectorFor` in `language_anchors.go`); the Swift runners prefix a target and join with `/` (`swiftSelector`). `anchorFilesOf` (`anchors.go`) marks each file with what its runner needs.
- **Runner folders are scanned** below the literal root of every `match` glob, and `ignoredScanDirectory` (`files.go`) skips a fixed list of folder names. Files Git ignores are already left out of the repository input set, but anchor scans still walk them.
- **The Kotlin adapter** (`stele-kotlin`, built in parallel in `stele-languages`) reports `.kt` tests with the title path `[<fully qualified class>, <method>]`. The Android app follows: package equals directory, one top-level `<Subject>Test` class per file, plain camelCase `@Test` methods, tests in `src/test`.
- This Mac has Temurin 17, the Android SDK, and Gradle 9.8.0 in the wrapper cache; CI's verify jobs run on the maintainer's Mac runners. A trial with Gradle 9.8.0, Kotlin 2.4.20, JUnit 4.13.2, and the configuration cache on confirmed: per-task `--tests` filters in one invocation, JUnit XML redirected by an init script, method names with spaces, unmatched filters not failing, and up-to-date tests rerunning.

## Goals / Non-Goals

**Goals:**

- `stele test` runs JVM and Android unit tests (JUnit4, Robolectric) of a Gradle build exactly, in one Gradle process per build, with deterministic evidence.
- Stele never writes into the repository and never records a test result Gradle took from a cache.

**Non-Goals:**

- Instrumented tests (`src/androidTest`, `connected*AndroidTest`) and Maestro flows: they need a device or emulator and write results elsewhere. Follow-up changes.
- Kotlin external imports and Gradle manifests (`settings.gradle.kts`, `build.gradle.kts`, `gradle/libs.versions.toml`, `gradle.properties`, the wrapper properties) as execution inputs. They depend on how `stele-kotlin` reports dependencies, which is not settled; until then an unresolved Kotlin import widens the execution to the repository, which is safe. Follow-up change.
- Nested JUnit classes (`@Nested`, `Enclosed`), JUnit5 display names, and Gradle projects whose `projectDir` the settings file remaps.
- Composite builds: an included build's own `settings.gradle.kts` makes it a separate Gradle root, which usually has no wrapper.

## Decisions

### D1. One runner kind, configured like the others

`gradle` is a `runners` entry with `match`, an optional `command`, the usual `cwd` and `markers` rules, `env`, `exclusive`, and one new field, `task`. Defaults: command `./gradlew`, `cwd` `package`, markers `settings.gradle.kts` and `settings.gradle`, extension `.kt`. A command program starting with `./` is joined with the batch folder before it starts, because Go's `exec` resolves a relative program against Stele's own working directory, not `Cmd.Dir`. Validation stays per runner in a `gradleRunnerProblem` beside `swiftRunnerProblem`.

- *Alternative: a global `gradle` on the path.* Builds pin their Gradle version in the wrapper; a different Gradle can fail or behave differently.

### D2. Selector `<project>/<class>/<method>`

The project path makes a selector unique when two modules hold the same class name, maps directly to `<project>:<task>`, and mirrors the Swift `<target>/…` form. It is derived lexically: the nearest folder with `build.gradle.kts` or `build.gradle` from the file's folder up to the Gradle root, relative to it, `/` replaced by `:`. That equals Gradle's default project path for every `include(":a:b")` that does not remap `projectDir`. The class and method are the adapter's two titles unchanged; the `--tests` argument is `<class>.<method>`, which Gradle matches literally apart from `*` (spaces in backticked names work). A title path of any other length has no selector, so a later nested-class rule is an addition, not a change.

- *Alternative: `<class>.<method>` alone.* Ambiguous across modules, and the batch reader could not tell which project's report answers a selector.

### D3. Task by source set, with an Android check and an override

`src/test/` maps to the unit-test task. An Android module's `test` task runs every variant (debug and release), so its default is `testDebugUnitTest`; a JVM module has only `test`. Whether a module is Android is read lexically from its build file: `com.android.` (plugin ids) or a catalog alias with an `android` segment (`libs.plugins.android.library`, `libs.plugins.coloc.android.library`; `androidx` does not match). A build that hides the plugin in a convention plugin with another name sets `task` on its entry, or uses two entries with different `match` globs.

- *Alternative: ask Gradle (`./gradlew :x:tasks`).* Correct, but a configuration pass per run and per module, slower than the tests it selects.
- *Alternative: always require `task`.* One Android/JVM mix in a build would then need one entry per module kind.

### D4. One process per Gradle root and entry, filtered per task

The batch key is the Gradle root and the entry index; tests of several projects share one `./gradlew` invocation with one `<project>:<task> --tests …` group per project, ordered by project path. Configuration and the daemon start once, and no two Stele workers contend for the same build's lock. `--continue` lets other projects' tasks run after one fails to compile. `--console=plain` keeps the report's tail readable.

### D5. An init script in the temporary folder

Stele writes `stele.init.gradle` (Groovy, which Gradle compiles faster than a Kotlin script) into the batch's temporary folder. For every `Test` task in every project it sets `reports.junitXml.outputLocation` to `<tmp>/reports/<project path as folders>/<task>/`, turns off the HTML report, sets `filter.failOnNoMatchingTests = false`, `ignoreFailures = true`, `outputs.upToDateWhen { false }`, and `outputs.cacheIf { false }`, and adds a last action that writes `<that folder>/.finished`. The script holds only literal paths, so it stays compatible with the configuration cache. Gradle's own `build/` folders still receive compiled classes and binary results; those are the build's output, not Stele's.

- *Alternative: read `build/test-results/`.* Stale files from earlier runs would count, and parallel runs would race.
- *Alternative: `--rerun`.* It applies to one task on the command line and its interaction with the build cache varies by version; the init script states it once for every test task.

### D6. Results from JUnit XML, finished-ness from a marker

The reader parses every `TEST-*.xml` below a task's folder with `encoding/xml` (`<testsuite>` root, `testcase` with `classname` and `name`) and maps `classname` and `name` to `<project>/<class>/<method>`. Parameterized cases (`method[0]`, `method(int)[1]`) count for their method, the worst status winning as in the Swift reader. Because `ignoreFailures` lets the task finish after failing tests, the `.finished` marker distinguishes "ran and did not list the test" (not run) from "never ran" (a compilation or configuration error): the reader reports not-run results for selected tests of finished tasks and leaves the rest without a result, so `batchOutcome.resultOf` fails them with the batch's output. The batch is complete when every task finished.

### D7. Gradle output skipped by its context

`.gradle` and `.kotlin` (Gradle's and Kotlin's project caches) join `ignoredScanDirectory`. `build` is common outside Gradle (a `tools/build` package), so it is skipped only when its parent holds a Gradle build or settings file; the walk already lists a folder's children, so the check reads no extra file.

### D8. A real project that runs where Java does

`internal/stele/testdata/gradle/project` is an invented two-module Kotlin JVM build (`:core:pricing`, `:feature:checkout`) with the Gradle 9.8.0 wrapper (`gradlew` and `gradle-wrapper.jar`), JUnit 4, one passing, one failing, and one skipped test. The integration test copies it to a temporary folder, enables a stub Kotlin adapter that reports its tests, runs `stele test` twice, and skips when `java` is not on the path. Android task selection and the reader's edge cases are proven with stub `gradlew` scripts, which also keep the 100% coverage gate independent of Java. A real Android module (AGP, Robolectric, `testDebugUnitTest`) is not in the fixture, because it needs the Android SDK and several hundred megabytes of dependencies; it is checked once against `apps/community-android` when that app has tests.

## Risks / Trade-offs

- [The first fixture run downloads Kotlin's Gradle plugin and JUnit] → The maintainer's CI Mac has them cached; the test reports the Gradle output when the build fails.
- [JUnit4 `Parameterized` names cases `method[0]`, and Gradle's `--tests class.method` filter may not match them in every version] → The reader counts the cases when they run; the conventions use plain `@Test` methods. A missing match is recorded as not run, never as passed.
- [Android detection misses a convention plugin without `android` in its alias] → The entry's `task`; the docs show it.
- [Project path differs from the folder when settings remap `projectDir`] → Documented limitation; Gradle rejects an unknown project path, so those tests fail with the batch's output rather than passing.
- [`ignoreFailures` changes a test task's behavior] → Only inside Stele's invocation, through its init script; Stele reads results from the reports, not the exit status.

## Migration Plan

Additive. A project adds a `gradle` entry and enables the Kotlin adapter. Projects without either keep their anchors, digests, and evidence.

## Open Questions

None that change the plan. The Android check (D3) and the selector form (D2) are decisions the approval confirms.

## 1. Approval

- [ ] 1.1 Confirm the verification levels with the human (`stele approve --change gradle-test-runner --show`), and verify the proposal check reports no `PLAN_UNAPPROVED`

## 2. Configuration and selectors

- [ ] 2.1 Accept `gradle` in `testrunners.go` with its defaults (`./gradlew`, `cwd` `package`, the settings markers, `.kt`) and the `task` field with per-runner validation; verify with `testrunners_test.go`
- [ ] 2.2 Add `gradlerunner.go` with the Gradle root, the project path, the Android check, the task choice, and the `<project>/<class>/<method>` selector, and wire it through `anchors.go` and `language_anchors.go`; verify with `gradlerunner_test.go`

## 3. Runner

- [ ] 3.1 Plan one batch per Gradle root and entry in `batch.go`, build the command (`--console=plain --continue --init-script`, per-project `<project>:<task>` and `--tests`), resolve `./` programs in the batch folder, and write the init script to the batch's temporary folder; verify with stubbed `gradlew` scripts
- [ ] 3.2 Read JUnit XML per project and task, with parameterized cases, the `.finished` marker, not-run and incomplete results; verify with stubbed reports in `gradlerunner_test.go`
- [ ] 3.3 Add the invented two-module Kotlin project with its wrapper under `internal/stele/testdata/gradle/` and the integration test that runs it twice and skips without `java`

## 4. Folders

- [ ] 4.1 Skip `.gradle`, `.kotlin`, and `build` beside a Gradle build or settings file in every scan and digest walk; verify with `files_test.go` and `anchors_test.go`

## 5. Documentation

- [ ] 5.1 Document the `gradle` runner, its selector, task choice, and limits in the test runner and configuration references of `docs/reference/cli.md`, the Gradle folders in the language adapter reference, and the change in `CHANGELOG.md`; verify with `npm run docs:build`

## 6. Verification

- [ ] 6.1 Add the planned tests with `@verifies` anchors and `@implements` anchors, then run `npm run verify` and `stele check --change gradle-test-runner` until green

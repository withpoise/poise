<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Skip Gradle build output
Verification-ID: req.languageadapters.0ff3e9d526a0

Every anchor scan, every walk of the input digest, and every runner folder SHALL skip folders named `.gradle` or `.kotlin` wherever they are, and a folder named `build` whose parent folder holds `build.gradle.kts`, `build.gradle`, `settings.gradle.kts`, or `settings.gradle`. A folder named `build` anywhere else SHALL be scanned as before, and a project without these folders SHALL produce the same anchors and input digest as before.

#### Scenario: Leave out a Gradle module's build output
Verification-ID: scn.languageadapters.864e5edfaa0a

- **WHEN** a project with the Kotlin adapter enabled and a `gradle` entry holds `app/core/session/build.gradle.kts`, an anchored test `app/core/session/src/test/kotlin/SessionStoreTest.kt`, a generated `app/core/session/build/generated/Generated.kt` with an anchor, a copy below `app/.gradle`, and a source file `tools/build/Release.kt` with an anchor in a folder without a Gradle file
- **THEN** the scanner records the anchors of the test file and of `tools/build/Release.kt` and none from the generated file or the copy, and editing the generated file changes neither the anchors nor the input digest

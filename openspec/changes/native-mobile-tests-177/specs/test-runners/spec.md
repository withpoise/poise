<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Record Android instrumentation evidence
Verification-ID: req.testrunners.177a00000001

A Gradle entry SHALL select tests below a module's `src/androidTest/` using its configured task or `connectedDebugAndroidTest`. Instrumentation SHALL run separately from JVM tests without JVM `--tests` filters and SHALL collect fresh standard AGP JUnit reports, including nested managed-device reports. Only selected tests SHALL become evidence. Failed, skipped, absent and interrupted tests SHALL never count as passing.

#### Scenario: Record connected and managed-device test outcomes
Verification-ID: scn.testrunners.177a00000002

- **WHEN** a fake Gradle wrapper emits passing, failing, skipped and missing instrumentation results for connected and named managed-device tasks
- **THEN** each selected test records its own outcome, extra cases are ignored, the task receives no JVM filters, and mixed JVM/instrumentation sources use separate batches

### Requirement: Support iOS Simulator test destinations
Verification-ID: req.testrunners.177a00000003

An xcodebuild entry SHALL forward its configured Simulator destination unchanged and record XCTest and XCUITest per-test results from the result bundle using the same selectors as other Xcode destinations.

#### Scenario: Run Simulator XCTest and XCUITest fixtures
Verification-ID: scn.testrunners.177a00000004

- **WHEN** fake xcodebuild runs XCTest and XCUITest targets with a configured iOS Simulator destination and returns a fake result bundle
- **THEN** its arguments contain that destination and each selected test records the bundle's result independently

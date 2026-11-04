## Why

Android instrumentation and iOS Simulator tests need per-test execution evidence for native mobile changes (#177).

## What Changes

- Select `src/androidTest` through a separate Gradle instrumentation batch, defaulting to `connectedDebugAndroidTest`, with named connected or managed-device tasks supported.
- Read fresh Android JUnit XML without JVM-only `--tests` arguments.
- Prove existing iOS Simulator destination support, including XCUITest, with fake commands and result bundles; document real execution.
- Native UI capture production and adapter changes remain outside this change.

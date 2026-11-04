## Decisions

Infer instrumentation from the module-relative `src/androidTest/` source set. Keep instrumentation and JVM batches separate even within one runner entry so their task choices cannot overwrite each other. Instrumentation runs the configured task (default `connectedDebugAndroidTest`) without `--tests`: the task may run extra tests, but only selected selectors become evidence. Named tasks must use AGP standard JUnit output under `build/outputs/androidTest-results` (including managed devices).

Before the instrumentation task graph executes, remove old XML from those output directories. Use `--rerun-tasks --no-build-cache --no-configuration-cache` to ensure new device execution. A build-completion listener copies fresh XML into the temporary batch report directory, including nested device folders, even when tests fail. Only successful task completion writes the finished marker; partial reports still record their actual cases. No device result means no passing evidence.

Use the existing xcodebuild destination field unchanged. Fake command/result fixtures cover Simulator XCTest and XCUITest and verify exact destination forwarding and independent results. Real device/simulator execution requires a host with the relevant SDK and installed runtime; sandbox verification uses no emulator.

## Limitations

Instrumentation executes the whole selected task; it does not filter individual methods. AGP produces reports in its build directory before Stele copies them. Concurrent Stele runs against the same Android module must be avoided. Adapter discovery still needs runner match folders for deeply nested native modules.

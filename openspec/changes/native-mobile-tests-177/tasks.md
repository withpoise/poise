## 1. Implementation

- [x] 1.1 Add Android instrumentation task selection, isolated batches, fresh result collection and regression tests.
- [x] 1.2 Add iOS Simulator XCTest/XCUITest fixture coverage with per-test results.
- [x] 1.3 Document real connected/managed-device and Simulator execution and changelog.

## 2. Verification

- [x] 2.1 Run focused Go tests, lint, typecheck, docs build and npm run verify; record sandbox limitations.
- [ ] 2.2 Commit locally only after hooks pass; never push.

## Validation results

- Focused runner tests passed with `MISE_GO_VERSION=1.24.13 go test -race -timeout=30m ./internal/stele -run 'TestGradle(Tests|Roots|Build|InstrumentationTasks|InstrumentationKeeps)|TestXcodeTestsRunInOneBatch' -count=1` (writable temporary Go cache).
- Lint, formatting, Go/TypeScript typecheck, 100% TypeScript type coverage, native build, and docs build passed.
- A standalone Groovy fixture evaluated the generated instrumentation script with fake Gradle objects and real temporary XML files: stale removal, nested managed-device report collection, successful aggregate task completion, and interrupted task handling passed.
- The Gradle fake-device integration test cannot start Gradle inside this sandbox: its file-lock service requires a local socket (`java.net.SocketException: Operation not permitted`). No emulator or Simulator was started.
- `npm run verify` reached core coverage, then existing automatic-upload tests panicked because `httptest` could not bind `[::1]:0` (`operation not permitted`). Full core coverage and the remaining gate cannot be certified in this sandbox; no checks were bypassed.
- Dependencies and pinned language adapters were reused from local caches; no network downloads were performed.
- The pre-commit hook was run directly and failed at the same existing loopback `httptest` coverage tests. Changes are staged; no commit was made, and no hook was bypassed. Re-run the full gate and hook on a host that permits local sockets before committing.

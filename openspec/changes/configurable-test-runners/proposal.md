## Why

Stele runs linked TypeScript tests only through `node --test`, so a TypeScript monorepo whose packages test with Vitest, including React component tests in `.tsx` files, and whose browser journeys run on Playwright cannot produce execution evidence. The CLI reference already names the gap: TSX test execution needs a configurable runner adapter. A consumer needs to declare which runner executes which test files, keep exact-name selection and per-test outcomes, and wrap the end-to-end command in a script that prepares the running stack.

## What Changes

- Add an optional, strictly decoded `runners` array to `stele.config.json`. Each entry names a runner (`node`, `vitest`, or `playwright`), the globs of the test files it runs, and optionally its command, working directory (`root`, `package`, or a folder), and package markers. The first matching entry wins; test files that no entry matches keep today's built-in Node runner byte for byte, and Go tests keep the Go runner.
- Run Vitest batches per test file as `<command> <file> -t <exact pattern> --reporter=json --outputFile=<temporary report>` from the nearest package folder, and decide each test's outcome from the JSON report. Support `.ts`, `.mts`, and `.tsx` files.
- Run Jest batches per test file as `<command> --runTestsByPath <file> --testNamePattern <exact pattern> --json --outputFile <temporary report> --ci --watchAll=false`, for projects such as Expo apps tested with `jest-expo`.
- Run Playwright batches per test file as `<command> <file pattern> --grep <exact pattern> --reporter=json`, with `PLAYWRIGHT_JSON_OUTPUT_FILE` naming the temporary report, so a wrapper command can start the stack first. Record the repository-relative attachment files, such as videos and traces, of each execution in evidence.
- Name tests in Vitest and Playwright files by their title path, the enclosing `describe` titles and the test title joined by spaces, which is how both runners name nested tests, and let a `@verifies` anchor on a `describe(...)` or `test.describe(...)` block select every test in the block.
- Scan the folders that runner globs name, such as `apps/` and `packages/`, for anchors and include them in the input digest, without their test output folders.

## Capabilities

### New Capabilities

- `test-runners`: Configure test runners per test file, select the runner and working directory, name nested tests by their title path, and run Vitest and Playwright batches with exact selection, per-test outcomes, incomplete-batch semantics, and attachment evidence.

### Modified Capabilities

None. The execution semantics of the built-in Node and Go runners, and the anchor grammar of Node test files, are unchanged.

## Impact

- `stele.config.json` gains an optional `runners` field; an invalid value makes every command exit with code `2`.
- Evidence executions gain an optional `attachments` list; evidence without attachments is unchanged.
- The scanner and batch planner read the runner configuration; the language server caches anchors per naming mode.
- Development dependencies gain a pinned `vitest` and `jest`, used only by the integration tests that run real Vitest and Jest batches. The repository keeps its rule against depending on Playwright: the Playwright tests replay a report captured from Playwright 1.63 and can run against an installed Playwright through `STELE_PLAYWRIGHT_BIN`.
- Documentation: CLI reference, IDs and anchors, test levels, architecture, and the changelog.

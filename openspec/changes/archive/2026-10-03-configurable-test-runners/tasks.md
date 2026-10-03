## 1. Configuration

- [x] 1.1 Add the optional `runners` array to `Config`, decode it strictly in `internal/stele/testrunners.go` with per-entry errors, and stop every command with exit code `2` from `withConfig`; verify the invalid-entry table and the CLI exit code.
- [x] 1.2 Compile `match` globs with `{a,b}` alternatives on top of the target glob syntax, and select the first matching entry; verify precedence and brace expansion.

## 2. Batch planning and commands

- [x] 2.1 Plan configured files into per-file batches with the runner's command, working directory (`root`, `package` with markers, or a folder), and supported extensions; keep unmatched `.ts` and `.mts` files on the built-in Node runner with an identical command; verify commands and working directories.
- [x] 2.2 Build the Vitest command with the title-path `-t` pattern and a temporary `--outputFile`, and the Playwright command with the quoted file pattern, tag-tolerant `--grep`, and `PLAYWRIGHT_JSON_OUTPUT_FILE`; verify the wrapper arguments and environment.

## 3. Report reading

- [x] 3.1 Read Vitest and Playwright JSON reports after the process ends, match selectors by title path, aggregate outcomes, and decide completion; create and remove the report's temporary folder; verify with fixture reports, with real Vitest batches including a file that cannot load, and with a Playwright stand-in that replays a captured Playwright 1.63 report.
- [x] 3.2 Record repository-relative Playwright attachment files on executions, omitted when empty; verify body, outside, duplicate, and symlinked-root attachments.

## 3b. Jest

- [x] 3.3 Add the `jest` runner: defaults, `--runTestsByPath` command with a title-path `--testNamePattern`, JSON report reading with `testExecError` completion; verify with real Jest 29.7 batches, including a file that cannot run.

## 4. Scanner

- [x] 4.1 Count code brackets in the TypeScript lexer, track describe blocks, and name anchors in Vitest and Playwright files by their title path, including anchors on describe blocks; leave inexact blocks unresolved and Node files unchanged; cache language-server scans per naming mode.
- [x] 4.2 Scan runner folders for anchors and include them in the input digest without test output folders; verify with a temporary project.

## 5. Documentation and traceability

- [x] 5.1 Document the configuration, runner commands, title-path naming, and attachments in `docs/reference/cli.md`, `docs/concepts/ids-and-anchors.md`, `docs/concepts/test-levels.md`, `docs/reference/architecture.md`, and `CHANGELOG.md`; verify `npm run docs:build`.
- [x] 5.2 Add `@implements` anchors for every requirement and `@verifies` anchors for all 15 planned evidence entries; verify `stele check --change configurable-test-runners` with the local build.
- [x] 5.3 Run `npm run verify` and confirm lint, formatting, vet, race, 100% core coverage, native build, CLI, and package smoke tests pass.

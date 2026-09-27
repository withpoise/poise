## Context

Test execution plans every selected test into a batch (`internal/stele/batch.go`): one `go test -json` process per Go package and tag set, or one `node --test --test-reporter=tap` process per `.ts` or `.mts` file. A streaming reader decides each test's result and whether the batch completed, and an incomplete batch fails its unreported tests with `test-process-failed`. The TypeScript scanner binds a `@verifies` anchor to the next `test(...)` or `it(...)` call and uses that call's title as the selector.

A pnpm monorepo such as the Colochousing platform tests most packages with Vitest (`vitest run`, one `vitest.config.ts` per package, `*.test.ts` and `*.test.tsx`), a few with `node --test`, and browser journeys with Playwright under `e2e/`, one `playwright.config.ts` per application, launched through tooling that prepares a running stack.

## Goals / Non-Goals

**Goals:**

- Let a consumer declare which runner executes which test files, with strict decoding and clear errors.
- Keep the batch model: exact selection, per-test outcomes, completion and crash semantics, deterministic evidence.
- Keep the built-in Node runner byte-for-byte compatible for projects without the setting and for Stele's own tests.
- Name nested Vitest and Playwright tests the way their runners do, and allow a whole `describe` block as one evidence unit.

**Non-Goals:**

- Jest, Mocha, Bun, or Deno runners; a plugin interface for arbitrary runners.
- Running Vitest or Playwright batches per package or in parallel.
- Starting application stacks: a wrapper command owns that.
- Code anchors outside the conventional folders unless a runner or target names the folder.

## Decisions

### 1. An ordered `runners` array, first match wins

```json
{
  "runners": [
    { "runner": "node", "match": ["e2e/tooling/**/*.spec.ts"], "command": ["node", "--import", "tsx", "--test"], "cwd": "package" },
    { "runner": "vitest", "match": ["apps/**/*.test.{ts,tsx}", "packages/**/*.test.{ts,tsx}"], "command": ["pnpm", "exec", "vitest", "run"] },
    { "runner": "playwright", "match": ["e2e/apps/**/*.spec.ts"], "command": ["node", "e2e/tooling/stele-playwright.mts"], "cwd": "package" }
  ]
}
```

Order expresses precedence without a specificity rule to learn: the first entry whose glob matches the repository path runs the file. Unmatched `.ts` and `.mts` files use the built-in Node runner exactly as before, so the setting is purely additive. `_test.go` files always use Go; runners are a TypeScript concern. Globs reuse the target glob syntax (`*`, `**`) plus `{a,b}` alternatives, which test-file globs need for `{ts,tsx}`. The array is decoded strictly with the same policy as `ui`: an unknown field or invalid value exits with code `2`, naming `runners[i]`.

`cwd` is `root`, `package`, or a folder. `package` walks from the file's folder to the root and stops at the first folder that contains a marker. The markers default per runner: Vitest stops at a Vitest or Vite configuration or `package.json`; Playwright only at a Playwright configuration, because journey folders may have their own `package.json` without a Playwright configuration. `markers` overrides them. `command` defaults to `node --test`, `npx vitest run`, and `npx playwright test`; pnpm projects set `pnpm exec …`.

Alternatives considered: a map keyed by runner name (cannot express precedence or two Vitest entries with different commands); inferring the runner from `package.json` scripts (non-deterministic and not reviewable).

### 2. JSON report files, not streamed output

Vitest and Playwright print progress and user output to standard output, and their stable machine-readable format is the JSON report. Stele writes it to a file in a temporary folder that it removes after the batch (`--outputFile=` for Vitest, `PLAYWRIGHT_JSON_OUTPUT_FILE` for Playwright), so console output from tests can never corrupt results, and nothing lands in the repository. The streamed lines still feed the incomplete-batch tail. Results therefore appear when the batch ends rather than per line; progress still reports every test.

Completion mirrors the Node rule: a Vitest batch completes when the report lists the file without a file-level error message (a file that throws while it loads does not complete); a Playwright batch completes when the report has no error other than "No tests found", which only means the pattern selected nothing, so the tests are `test-not-executed` as in Node.

TAP (`vitest --reporter=tap`) was rejected because it interleaves console output, and Vitest's TAP names nested tests with ` > ` while its JSON gives the title path as an array.

### 3. Title paths and selector matching

Vitest names a nested test by joining the describe titles and the test title (`Checkout Cart adds an item` in its JSON `fullName`), and Playwright's `--grep` matches the space-joined title path. So in files that a Vitest or Playwright entry runs, the selector is the title path joined by single spaces. The scanner computes it with the existing comment-aware lexer, extended to count code brackets: a line that starts a `describe(...)` or `test.describe(...)` call opens a block that ends where that call closes, and a call continued by another call, as in `describe.each(rows)(…)`, stays open. A block without an exact literal title (`describe.each`, interpolated templates, variables) makes every anchor inside it unresolved, as interpolated test names already are. An untitled Playwright `test.describe(() => …)` adds nothing, as in Playwright. Node files keep the bare title so existing selectors and evidence keys do not change.

A selector matches a reported test when it equals the space-joined title path or a leading part of it. This one rule makes a `@verifies` anchor on a `describe` block select all its tests without a separate selector kind: the entry passes when at least one matched test passed and none failed, and fails with `test-skipped` when every matched test was skipped. The same rule aggregates a Playwright test over several projects.

Command patterns are deliberately broader than the reading rule, because the runner only needs to run a superset: Vitest's `-t` pattern `^ ?(?:…)(?:(?: > | ).*)?$` accepts the leading space of Vitest 1's unnamed file suite and both title separators (a space before Vitest 4, ` > ` since); Playwright's grep allows tags between titles, which Playwright inserts after a describe title that has `{ tag }`. Results are read from the report by exact title path, so a rare extra test never counts.

The Playwright file argument is the anchored absolute path, quoted as a regular expression, because Playwright treats file arguments as patterns; the path with symbolic links resolved is accepted too. Vitest's file argument is the path relative to the working directory; Stele reads only the report entry of that exact file.

### 4. One process per file

Batches stay per test file for every TypeScript runner. A per-package Vitest batch would start fewer processes, but a selector would then need its file in the result key, a file that fails to load would mark tests of other files incomplete, and `-t` would apply across files. Per-file batches keep crash isolation, the existing `batch.names()` model, and the documented equivalence with one process per test. Startup costs about half a second per Vitest file and a second per Playwright file, which is acceptable for evidence runs that select anchored tests only.

### 5. Attachments in evidence

Playwright records videos, traces, and screenshots as attachment files. Each execution records the name, content type, and repository-relative path of every attachment file below the repository root, in report order without duplicates; body attachments and files outside the repository are dropped so evidence stays deterministic and portable. The new `attachments` field is omitted when empty, so existing evidence files are unchanged.

### 6. Runner folders are scan roots and inputs

A monorepo keeps its tests in `apps/` and `packages/`, outside the conventional folders. The literal folder of every `match` glob is scanned for anchors and included in the input digest, like target folders. Folders named `test-results`, `playwright-report`, `blob-report`, and `coverage` below them are skipped, because a run writes them and would otherwise mark its own evidence stale.

### 7. Jest

The `jest` runner follows the Vitest design: one process per file, `--runTestsByPath` for an exact file argument, `--testNamePattern` matching the space-joined full name that Jest also reports as `fullName`, and `--json --outputFile` to a temporary report. `--ci --watchAll=false` keep Jest from writing snapshots or watching. Jest lists a file that could not run as failed with a message and no test results, or with `testExecError`; either makes the batch incomplete. A failure message alone is not a file error, because Jest also fills it when a test fails. The integration tests pin Jest 29.7, the version of the Expo pilot, and run JavaScript-compatible TypeScript files with `transform: {}`, so no Babel preset is needed.

## Risks / Trade-offs

- [Title literals with escaped quotes] The scanner reads titles with the existing line-based pattern → unusual titles stay unresolved or mismatch, which shows as `test-not-executed`, never as a false pass.
- [Regular-expression literals with brackets] The lexer does not recognize them → a describe block's end may be misplaced; nested anchors then report `test-not-executed` instead of passing.
- [Runner versions] The JSON report shapes are stable across Vitest 1–5 and Playwright 1.4x–1.6x; the integration tests pin Vitest 5 and were also run against Vitest 1.6.
- [No Playwright dependency] The product repository must not depend on Playwright, which its presentation boundary reserves for review renderers. Playwright evidence therefore replays a report captured from Playwright 1.63 (`internal/stele/testdata/playwright-1.63-report.json`); a report format change would go unnoticed until a maintainer runs the test with `STELE_PLAYWRIGHT_BIN` or a consumer's batch reports `test-not-executed`.
- [Development dependencies] Vitest and Playwright increase `npm ci` time; they install no browsers.

## Verification plan

Approved by Claude (agent) — pending Jens review.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Reject an invalid runner entry | unit | `scn.testrunners.55900629ded0.unit` | `internal/stele/testrunners_test.go` | Decoding and the CLI's exit code are in-process logic; a table covers every invalid form and one CLI call proves exit `2`. |
| Use the first matching entry | unit | `scn.testrunners.899405d30eff.unit` | `internal/stele/testrunners_test.go` | Precedence is decided by the planner; asserting the planned batch and its exact command needs no process. |
| Keep the built-in Node runner without configuration | unit | `scn.testrunners.282f769e4f80.unit` | `internal/stele/testrunners_test.go` | Compatibility is the exact argument list and working directory; existing Node integration tests keep proving execution. |
| Run a batch from the nearest package directory | unit | `scn.testrunners.a64bfc9970c4.unit` | `internal/stele/testrunners_test.go` | Marker lookup is file-system logic over temporary folders. |
| Name a test nested in describe blocks | unit | `scn.testrunners.e73d7c7f602e.unit` | `internal/stele/testrunners_test.go` | The scanner is pure over file text. |
| Anchor a describe block | unit | `scn.testrunners.fdbb5ad11325.unit` | `internal/stele/testrunners_test.go` | Scanner logic; the Vitest and Playwright integration tests also run a describe anchor. |
| Leave a test inside an inexact describe block unresolved | unit | `scn.testrunners.3928e42140d3.unit` | `internal/stele/testrunners_test.go` | Scanner logic. |
| Keep Node test titles | unit | `scn.testrunners.891bc7efce2d.unit` | `internal/stele/testrunners_test.go` | Scanner logic for configured and unconfigured Node files. |
| Batch the tests of one Vitest file | integration | `scn.testrunners.8e82f90ad770.integration` | `internal/stele/runner_integration_test.go` | The risk is the real Vitest CLI and report contract; only running Vitest proves the pattern and report reading. |
| Run a Vitest test in a TSX file | integration | `scn.testrunners.2eeaa8c95cda.integration` | `internal/stele/runner_integration_test.go` | TSX support depends on Vitest's transform; it needs the real tool. |
| Fail the tests of a Vitest file that cannot load | integration | `scn.testrunners.7f8f957a31af.integration` | `internal/stele/runner_integration_test.go` | The completion rule depends on the real report of a failed import. |
| Batch the tests of one Playwright file | unit | `scn.testrunners.0d3f2710fdfd.unit` | `internal/stele/runner_integration_test.go` | The repository's presentation boundary forbids a Playwright dependency, so the batch runs a stand-in process that records its arguments and replays a JSON report captured from Playwright 1.63 for the same journeys. It covers the command, working directory, and report reading end to end; `STELE_PLAYWRIGHT_BIN` runs the same test against a real Playwright. |
| Run Playwright through a wrapper command | unit | `scn.testrunners.9ad39f3ab13d.unit` | `internal/stele/testrunners_test.go` | The contract is the exact arguments and environment given to the wrapper. |
| Record Playwright attachments in evidence | unit | `scn.testrunners.93c8b324bedb.unit` | `internal/stele/testrunners_test.go` | Report parsing and path filtering over fixture reports cover body, outside, duplicate, and symlinked-root cases deterministically. |
| Find anchors in a runner folder outside the conventional folders | unit | `scn.testrunners.96344d49ff15.unit` | `internal/stele/testrunners_test.go` | Scanning and digest inputs are file-system logic over a temporary project. |
| Batch the tests of one Jest file | integration | `scn.testrunners.1a4a2a9243f5.integration` | `internal/stele/runner_integration_test.go` | The risk is the real Jest CLI flags, name filter, and report contract; a pinned Jest 29.7, the version the Expo pilot uses, runs JavaScript-compatible TypeScript tests without a transformer. |
| Fail the tests of a Jest file that cannot run | integration | `scn.testrunners.88d817ac5249.integration` | `internal/stele/runner_integration_test.go` | The completion rule depends on the real report of a file that fails to load. |

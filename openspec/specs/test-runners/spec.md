<!-- stele: spec v1 -->
# test-runners Specification

## Purpose
Run the tests that prove scenarios with the runner each project uses, and read their results exactly: which runner runs a test file, from which folder, with which environment, and how a batch's progress and results are reported.

## Requirements

### Requirement: Pass an environment to configured runners
Verification-ID: req.testrunners.0531332303eb

A `runners` entry MAY set `env`, a map of environment variable names to string values. Stele SHALL decode it strictly: a value that is not a string, or a name that is not a letter or underscore followed by letters, digits, or underscores, or that starts with `STELE_`, SHALL make every command exit with code `2` and name the entry. The process of every batch of a configured runner SHALL receive the entry's variables after the inherited environment, and `STELE_TEST_FILE`, the repository-relative test file, and `STELE_TEST_NAMES`, a JSON array of the batch's exact selectors, so a wrapper command can find the file and tests without parsing the runner's arguments. The built-in Node runner's environment SHALL be unchanged.

#### Scenario: Give a wrapper its environment
Verification-ID: scn.testrunners.11274956e5d9

- **WHEN** a `playwright` entry sets `env` to `{"E2E_STACK": "disposable"}` and a batch selects `pays` and `Wallet` in `e2e/journeys/checkout.spec.ts`
- **THEN** the batch's process has `E2E_STACK=disposable`, `STELE_TEST_FILE=e2e/journeys/checkout.spec.ts`, and `STELE_TEST_NAMES=["Wallet","pays"]`

#### Scenario: Reject an invalid environment
Verification-ID: scn.testrunners.5d7228d6822a

- **WHEN** a runner entry's `env` has the name `STELE_TEST_FILE`, the name `1BAD`, or a numeric value
- **THEN** every command exits with code `2` and names the entry

### Requirement: Report long-running batches
Verification-ID: req.testrunners.c8fee05cc23e

While a test batch's process runs, progress SHALL report the batch every 30 seconds with its label and elapsed time: as a `RUNNING <batch> (<elapsed>)` line in append-only progress, and as a redraw of the progress line on a terminal. The reports SHALL stop when the batch ends and SHALL never reach standard output, reports, or evidence. Stele SHALL NOT limit how long a batch runs, so a Node test that wraps an external end-to-end tool may take minutes.

#### Scenario: Report a batch that provisions a stack
Verification-ID: scn.testrunners.f1da8dfa3c16

- **WHEN** a Playwright batch runs for more than one heartbeat interval with append-only progress
- **THEN** progress prints a `RUNNING` line naming the batch and its elapsed time for every interval, and none after the batch ended

#### Scenario: Keep a long Node test running
Verification-ID: scn.testrunners.d4997f4ed550

- **WHEN** a linked Node test runs for longer than several heartbeat intervals
- **THEN** it is not stopped, progress prints a `RUNNING` line for each interval, and the test is recorded as passed

### Requirement: Configure test runners strictly
Verification-ID: req.testrunners.2aaaee13ec07

`stele.config.json` MAY declare `runners`, an ordered array of test-runner entries. Each entry SHALL name its `runner`, one of `node`, `vitest`, `jest`, or `playwright`, and SHALL list at least one repository-relative `match` glob, where `*` matches within one path segment, `**` matches any number of segments, and `{a,b}` matches either alternative. An entry MAY set `command`, the program and leading arguments to start without a shell; `cwd`, which is `root`, `package`, or a repository-relative directory; and, only with `cwd` `package`, `markers`, the file names that identify a package directory. Stele SHALL decode `runners` strictly: an unknown field, an unsupported runner, an empty `match` list, an invalid glob, an empty command, an absolute or escaping `cwd`, or `markers` without `cwd` `package` SHALL make every command exit with code `2` and an error that names the entry.

#### Scenario: Reject an invalid runner entry
Verification-ID: scn.testrunners.55900629ded0

- **WHEN** `stele.config.json` declares a runner entry with an unknown field, or a runner entry whose `runner` is `mocha`
- **THEN** every command exits with code `2` before verifying and names the entry and the problem

### Requirement: Select the runner of each test file
Verification-ID: req.testrunners.8872cbba3ee9

The runner of a selected TypeScript test file SHALL be the first `runners` entry, in configuration order, with a `match` glob that matches the file's repository path. A `.ts` or `.mts` test file that no entry matches SHALL run with the built-in Node runner exactly as without configuration: `node --test --test-reporter=tap --test-name-pattern='^(a|b)$' <file>` from the repository root. A `_test.go` file SHALL always run with the Go runner. A file whose extension its runner does not support SHALL fail with reason `unsupported-test-extension`: Node supports `.ts` and `.mts`, Vitest, Jest, and Playwright also support `.tsx`. The working directory of a batch SHALL be the repository root for `cwd` `root`, the named directory for a directory `cwd`, and for `cwd` `package` the nearest directory from the test file's folder up to the repository root that contains one of the entry's markers, or the repository root when none does. Without `cwd`, Node uses `root` and Vitest, Jest, and Playwright use `package`. The default markers SHALL be `package.json` for Node, the Vitest and Vite configuration files and `package.json` for Vitest, the Jest configuration files and `package.json` for Jest, and the Playwright configuration files for Playwright.

#### Scenario: Use the first matching entry
Verification-ID: scn.testrunners.899405d30eff

- **WHEN** two runner entries match one test file, a `vitest` entry listed first and a `node` entry listed second
- **THEN** the file's selected tests run in one Vitest batch

#### Scenario: Keep the built-in Node runner without configuration
Verification-ID: scn.testrunners.282f769e4f80

- **WHEN** a project without `runners` selects tests in a `.mts` file
- **THEN** the batch command and working directory are identical to those of a project before this change

#### Scenario: Run a batch from the nearest package directory
Verification-ID: scn.testrunners.a64bfc9970c4

- **WHEN** a `vitest` entry with `cwd` `package` matches `packages/cart/src/cart.test.ts`, and `packages/cart` contains `package.json` and `vitest.config.ts`
- **THEN** the batch runs from `packages/cart` with the file argument `src/cart.test.ts`

### Requirement: Name tests by their title path in Vitest, Jest, and Playwright files
Verification-ID: req.testrunners.b2de2f9c99c0

In a test file that a `vitest`, `jest`, or `playwright` entry matches, a test anchor's selector SHALL be the title path of the anchored call: the titles of the enclosing `describe(...)` or `test.describe(...)` blocks, outermost first, followed by the anchored call's own title, joined by single spaces. A `@verifies` anchor MAY bind to a `test(...)`, `it(...)`, `describe(...)`, or `test.describe(...)` call, with an optional `void` or `await` prefix; the `describe` call MAY carry the modifiers `only`, `skip`, `fixme`, `serial`, `parallel`, `concurrent`, `sequential`, or `shuffle`. A describe block without a title, such as Playwright's `test.describe(() => …)`, SHALL add nothing to the title path. An anchor inside, or on, a describe block whose title is not an exact string literal, such as `describe.each` or an interpolated template literal, SHALL have no selector. Test files that the built-in or a configured Node runner runs SHALL keep the anchored call's own title as the selector.

#### Scenario: Name a test nested in describe blocks
Verification-ID: scn.testrunners.e73d7c7f602e

- **WHEN** a Vitest file anchors `it("adds an item", …)` inside `describe("Cart", …)` inside `describe("Checkout", …)`
- **THEN** the anchor's selector is `Checkout Cart adds an item`

#### Scenario: Anchor a describe block
Verification-ID: scn.testrunners.fdbb5ad11325

- **WHEN** a Playwright file anchors `test.describe("Checkout", { tag: "@smoke" }, …)`
- **THEN** the anchor's selector is `Checkout`

#### Scenario: Leave a test inside an inexact describe block unresolved
Verification-ID: scn.testrunners.3928e42140d3

- **WHEN** a Vitest file anchors a test inside `describe.each(rows)("row %s", …)`
- **THEN** the anchor has no selector and its test is reported as not selectable

#### Scenario: Keep Node test titles
Verification-ID: scn.testrunners.891bc7efce2d

- **WHEN** a Node test file anchors `it("adds an item", …)` inside `describe("Cart", …)`
- **THEN** the anchor's selector is `adds an item`

### Requirement: Run Vitest tests exactly
Verification-ID: req.testrunners.2f5502b6599c

A Vitest batch SHALL hold the selected tests of one test file and run as `<command> <file> -t <pattern> --reporter=json --outputFile=<temporary report>`, where the file is relative to the batch's working directory and the pattern matches every full name that starts with an escaped selector, with the selector's titles joined by a space or by ` > `, and the default command is `npx vitest run`. A selector SHALL match every reported test whose title path, joined by spaces after empty titles are dropped, equals the selector or starts with it followed by further titles. A selector SHALL pass when at least one matching test passed and none failed, fail with `test-process-failed` when a matching test failed, and fail with `test-skipped` when every matching test was skipped, pending, or todo. The batch SHALL complete when the report lists the test file without a file-level error message. A test without a result in a batch that completed SHALL fail with `test-not-executed`, and in a batch that did not complete with `test-process-failed`.

#### Scenario: Batch the tests of one Vitest file
Verification-ID: scn.testrunners.8e82f90ad770

- **WHEN** scenarios link four selectors in one Vitest `.test.ts` file: a passing test nested in a describe block, a failing test, a skipped test, and a name no test has
- **THEN** one Vitest process runs, and the scenarios are recorded as passed, failed with `test-process-failed`, failed with `test-skipped`, and failed with `test-not-executed`

#### Scenario: Run a Vitest test in a TSX file
Verification-ID: scn.testrunners.2eeaa8c95cda

- **WHEN** a scenario links a passing test in a `.test.tsx` file that renders JSX
- **THEN** the Vitest batch runs it and the scenario is recorded as passed

#### Scenario: Fail the tests of a Vitest file that cannot load
Verification-ID: scn.testrunners.7f8f957a31af

- **WHEN** a linked Vitest test file throws while it is imported
- **THEN** the batch is reported as not completed and its tests fail with `test-process-failed`

### Requirement: Run Playwright tests exactly
Verification-ID: req.testrunners.a99f6574e9e0

A Playwright batch SHALL hold the selected tests of one test file and run as `<command> <file pattern> --grep <pattern> --reporter=json`, with `PLAYWRIGHT_JSON_OUTPUT_FILE` naming a temporary report, where the file pattern matches exactly the test file's absolute path, the grep pattern matches every test whose title path starts with an escaped selector and allows Playwright tags between titles, and the default command is `npx playwright test`. The configured command MAY be a wrapper that prepares the environment, such as a script that starts the application stack; it SHALL receive the arguments and environment unchanged. Selectors SHALL match reported tests by title path as for Vitest, over every project the report lists, and a test Playwright reports as `expected` or `flaky` SHALL count as passed, `unexpected` as failed, and `skipped` as skipped. The batch SHALL complete when the report has no error other than Playwright's "No tests found". Each execution SHALL record, in report order and without duplicates, the name, content type, and repository-relative path of every attachment file below the repository root that its matching tests produced; attachments without a file or outside the repository SHALL be left out, and evidence SHALL contain no attachment content.

#### Scenario: Batch the tests of one Playwright file
Verification-ID: scn.testrunners.0d3f2710fdfd

- **WHEN** scenarios link four selectors in one Playwright `.spec.ts` file: a passing test, a failing test, a skipped test, and a name no test has
- **THEN** one Playwright process runs, and the scenarios are recorded as passed, failed with `test-process-failed`, failed with `test-skipped`, and failed with `test-not-executed`

#### Scenario: Run Playwright through a wrapper command
Verification-ID: scn.testrunners.9ad39f3ab13d

- **WHEN** a `playwright` entry sets `command` to a wrapper script and its arguments
- **THEN** the batch starts the wrapper with the configured arguments followed by the file pattern, `--grep`, the pattern, and `--reporter=json`, and with `PLAYWRIGHT_JSON_OUTPUT_FILE` in its environment

#### Scenario: Record Playwright attachments in evidence
Verification-ID: scn.testrunners.93c8b324bedb

- **WHEN** a linked Playwright test attaches a file below the repository root and a text body
- **THEN** its execution lists the file's name, content type, and repository-relative path, and not the body

### Requirement: Scan the folders that runners match
Verification-ID: req.testrunners.fc38ab4709cc

Stele SHALL find anchors in the files below the literal folder of every `match` glob, like the folders of targets, and SHALL include the source files below those folders, other than the project root, in the input digest. Folders named `test-results`, `playwright-report`, `blob-report`, or `coverage` below a runner's folder SHALL be left out of both, so test output never changes the verified inputs.

#### Scenario: Find anchors in a runner folder outside the conventional folders
Verification-ID: scn.testrunners.96344d49ff15

- **WHEN** a `vitest` entry matches `apps/**/*.test.tsx`, and `apps/web/src/cart.test.tsx` holds a test anchor while `apps/web/test-results/report.json` exists
- **THEN** the scanner records the anchor, and writing another `apps/web/test-results/report.json` does not change the input digest

### Requirement: Run Jest tests exactly
Verification-ID: req.testrunners.c4fe4e659212

A Jest batch SHALL hold the selected tests of one test file and run as `<command> --runTestsByPath <file> --testNamePattern <pattern> --json --outputFile <temporary report> --ci --watchAll=false`, where the file is relative to the batch's working directory, the pattern matches every full name that equals an escaped selector or continues it with a space, and the default command is `npx jest`. Selectors SHALL match reported tests by title path as for Vitest, from Jest's `ancestorTitles` and `title`, and a test Jest reports as `passed` SHALL count as passed, `failed` as failed, and any other status, such as `pending`, `skipped`, `todo`, or `disabled`, as skipped. The batch SHALL complete when the report lists the test file without a `testExecError` and without a failure message that comes with no test results; a file that cannot run SHALL leave its tests failed with `test-process-failed`.

#### Scenario: Batch the tests of one Jest file
Verification-ID: scn.testrunners.1a4a2a9243f5

- **WHEN** scenarios link five selectors in one Jest `.test.ts` file: a passing test nested in a describe block, a failing test, a skipped test, a name no test has, and a describe block
- **THEN** one Jest process runs, and the scenarios are recorded as passed, failed with `test-process-failed`, failed with `test-skipped`, failed with `test-not-executed`, and passed

#### Scenario: Fail the tests of a Jest file that cannot run
Verification-ID: scn.testrunners.88d817ac5249

- **WHEN** a linked Jest test file throws while it is loaded
- **THEN** the batch is reported as not completed and its tests fail with `test-process-failed`

<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Configure test runners strictly
Verification-ID: req.testrunners.2aaaee13ec07

`stele.config.json` MAY declare `runners`, an ordered array of test-runner entries. Each entry SHALL name its `runner`, one of `node`, `vitest`, `jest`, `playwright`, `swift`, `xcodebuild`, or `gradle`, and SHALL list at least one repository-relative `match` glob, where `*` matches within one path segment, `**` matches any number of segments, and `{a,b}` matches either alternative. An entry MAY set `command`, the program and leading arguments to start without a shell; `cwd`, which is `root`, `package`, or a repository-relative directory; and, only with `cwd` `package`, `markers`, the file names that identify a package directory. A `swift` or `xcodebuild` entry MAY set `target`, the test target of every file it matches. An `xcodebuild` entry SHALL set `scheme`, MAY set `destination`, a non-empty `xcodebuild` destination specifier, and MAY set either `project`, a repository-relative `.xcodeproj` path, or `workspace`, a repository-relative `.xcworkspace` path, but not both. A `gradle` entry MAY set `task`, the Gradle task name that runs every file it matches, which SHALL contain no `:` and no whitespace. A `vitest`, `jest`, or `playwright` entry MAY set `batch` to `cwd`; omission keeps one process per file. An explicit null, empty or non-string value, an unsupported mode, or `batch` on any other runner SHALL be invalid. Stele SHALL decode `runners` strictly: an unknown field, an unsupported runner, an empty `match` list, an invalid glob, an empty command, an absolute or escaping `cwd`, `project`, or `workspace`, `markers` without `cwd` `package`, `target`, `scheme`, `destination`, `project`, `workspace`, or `task` on a runner that does not use it, an empty `target`, `scheme`, `destination`, or `task`, a `task` with `:` or whitespace, an `xcodebuild` entry without `scheme`, or one with both `project` and `workspace` SHALL make every command exit with code `2` and an error that names the entry.

#### Scenario: Reject an invalid runner entry
Verification-ID: scn.testrunners.55900629ded0

- **WHEN** `stele.config.json` declares a runner entry with an unknown field, or a runner entry whose `runner` is `mocha`
- **THEN** every command exits with code `2` before verifying and names the entry and the problem

#### Scenario: Reject invalid Swift runner entries
Verification-ID: scn.testrunners.b9068c34e4c9

- **WHEN** `stele.config.json` declares, in turn, an `xcodebuild` entry without `scheme`, one with both `project` and `workspace`, one whose `project` is `../Other.xcodeproj`, a `swift` entry with a `scheme`, a `vitest` entry with a `target`, and an `xcodebuild` entry whose `destination` is empty
- **THEN** every command exits with code `2` before verifying, naming the entry and the problem each time

#### Scenario: Reject invalid Gradle runner entries
Verification-ID: scn.testrunners.e81e6677843d

- **WHEN** `stele.config.json` declares, in turn, a `gradle` entry whose `task` is empty, one whose `task` is `:app:test`, one whose `task` contains a space, a `gradle` entry with a `target`, and a `vitest` entry with a `task`
- **THEN** every command exits with code `2` before verifying, naming the entry and the problem each time

### Requirement: Pass an environment to configured runners
Verification-ID: req.testrunners.0531332303eb

A `runners` entry MAY set `env`, a map of environment variable names to string values. Stele SHALL decode it strictly: a value that is not a string, or a name that is not a letter or underscore followed by letters, digits, or underscores, or that starts with `STELE_`, SHALL make every command exit with code `2` and name the entry. The process of every batch of a configured runner SHALL receive the entry's variables after the inherited environment, and, without `batch`, `STELE_TEST_FILE`, the repository-relative test file, and `STELE_TEST_NAMES`, a JSON array of the batch's exact selectors, so a wrapper command can find the file and tests without parsing the runner's arguments. For `batch` `cwd`, including when only one file is selected, the process SHALL instead receive `STELE_TEST_FILES`, a JSON array of repository-relative paths sorted without duplicates, and `STELE_TEST_SELECTIONS`, a JSON array of objects with `path` and `selectors`, in the same file order and with sorted unique selectors per file. `STELE_TEST_NAMES` SHALL contain the sorted union of selectors; `STELE_TEST_FILE` SHALL be absent, including from inherited values. The built-in Node runner's environment SHALL be unchanged.

#### Scenario: Give a wrapper its environment
Verification-ID: scn.testrunners.11274956e5d9

- **WHEN** a `playwright` entry sets `env` to `{"E2E_STACK": "disposable"}` and a batch selects `pays` and `Wallet` in `e2e/journeys/checkout.spec.ts`
- **THEN** the batch's process has `E2E_STACK=disposable`, `STELE_TEST_FILE=e2e/journeys/checkout.spec.ts`, and `STELE_TEST_NAMES=["Wallet","pays"]`

#### Scenario: Reject an invalid environment
Verification-ID: scn.testrunners.5d7228d6822a

- **WHEN** a runner entry's `env` has the name `STELE_TEST_FILE`, the name `1BAD`, or a numeric value
- **THEN** every command exits with code `2` and names the entry

### Requirement: Run Vitest tests exactly
Verification-ID: req.testrunners.2f5502b6599c

Without `batch`, a Vitest batch SHALL hold the selected tests of one test file and run as `<command> <file> -t <pattern> --reporter=json --outputFile=<temporary report>`, where the file is relative to the batch's working directory and the pattern matches every full name that starts with an escaped selector, with the selector's titles joined by a space or by ` > `, and the default command is `npx vitest run`. A selector SHALL match every reported test whose title path, joined by spaces after empty titles are dropped, equals the selector or starts with it followed by further titles. A selector SHALL pass when at least one matching test passed and none failed, fail with `test-process-failed` when a matching test failed, and fail with `test-skipped` when every matching test was skipped, pending, or todo. The batch SHALL complete when the report lists the test file without a file-level error message. A test without a result in a batch that completed SHALL fail with `test-not-executed`, and in a batch that did not complete with `test-process-failed`. With `batch` `cwd`, the command SHALL receive all selected file arguments in sorted repository-path order at the existing file argument position. Each selected file SHALL retain the completion rule above. A missing selector in a completed file SHALL fail with `test-not-executed` even if a sibling file is incomplete; an unresolved selector in an incomplete file SHALL fail with `test-process-failed`. The batch SHALL complete only when all selected files complete.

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

### Requirement: Run Jest tests exactly
Verification-ID: req.testrunners.c4fe4e659212

Without `batch`, a Jest batch SHALL hold the selected tests of one test file and run as `<command> --runTestsByPath <file> --testNamePattern <pattern> --json --outputFile <temporary report> --ci --watchAll=false`, where the file is relative to the batch's working directory, the pattern matches every full name that equals an escaped selector or continues it with a space, and the default command is `npx jest`. Selectors SHALL match reported tests by title path as for Vitest, from Jest's `ancestorTitles` and `title`, and a test Jest reports as `passed` SHALL count as passed, `failed` as failed, and any other status, such as `pending`, `skipped`, `todo`, or `disabled`, as skipped. The batch SHALL complete when the report lists the test file without a `testExecError` and without a failure message that comes with no test results; a file that cannot run SHALL leave its tests failed with `test-process-failed`. With `batch` `cwd`, the command SHALL receive all selected file arguments in sorted repository-path order at the existing file argument position. Each selected file SHALL retain the completion rule above. A missing selector in a completed file SHALL fail with `test-not-executed` even if a sibling file is incomplete; an unresolved selector in an incomplete file SHALL fail with `test-process-failed`. The batch SHALL complete only when all selected files complete.

#### Scenario: Batch the tests of one Jest file
Verification-ID: scn.testrunners.1a4a2a9243f5

- **WHEN** scenarios link five selectors in one Jest `.test.ts` file: a passing test nested in a describe block, a failing test, a skipped test, a name no test has, and a describe block
- **THEN** one Jest process runs, and the scenarios are recorded as passed, failed with `test-process-failed`, failed with `test-skipped`, failed with `test-not-executed`, and passed

#### Scenario: Fail the tests of a Jest file that cannot run
Verification-ID: scn.testrunners.88d817ac5249

- **WHEN** a linked Jest test file throws while it is loaded
- **THEN** the batch is reported as not completed and its tests fail with `test-process-failed`

### Requirement: Run Playwright tests exactly
Verification-ID: req.testrunners.a99f6574e9e0

Without `batch`, a Playwright batch SHALL hold the selected tests of one test file and run as `<command> <file pattern> --grep <pattern> --reporter=json`, with `PLAYWRIGHT_JSON_OUTPUT_FILE` naming a temporary report, where the file pattern matches exactly the test file's absolute path, the grep pattern matches every test whose title path starts with an escaped selector and allows Playwright tags between titles, and the default command is `npx playwright test`. The configured command MAY be a wrapper that prepares the environment, such as a script that starts the application stack; it SHALL receive the arguments and environment unchanged. Selectors SHALL match reported tests by title path as for Vitest, over every project the report lists, and a test Playwright reports as `expected` or `flaky` SHALL count as passed, `unexpected` as failed, and `skipped` as skipped. The batch SHALL complete when the report has no error other than Playwright's "No tests found". Each execution SHALL record, in report order and without duplicates, the name, content type, and repository-relative path of every attachment file below the repository root that its matching tests produced; attachments without a file or outside the repository SHALL be left out, and evidence SHALL contain no attachment content. With `batch` `cwd`, the command SHALL receive one exact file pattern for each selected file, followed by the same grep and reporter flags, and completion SHALL retain the same run-level rule. Tests and attachments SHALL be resolved only against their own file, aggregating its projects as before.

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

## ADDED Requirements

### Requirement: Batch selected runner files by working directory
Verification-ID: req.testrunners.8316ca8c0bfd

A `vitest`, `jest`, or `playwright` entry with `batch` `cwd` SHALL launch one runner invocation for all its selected files with the same resolved working directory. Files from different entries or working directories SHALL remain separate. The first matching entry SHALL retain precedence. File arguments and batch ordering SHALL be deterministic independent of selection order. Every selected file SHALL be passed on the same command line, without duplicates, with its entry's command prefix, working directory, and environment. Each selected file and selector pair SHALL retain its own outcome and attachments. A reported final outcome SHALL survive a nonzero exit or incomplete run; unresolved tests SHALL fail only within their own batch. A merged batch SHALL be exclusive when its entry or any selected evidence makes it exclusive. Without `batch`, existing process counts, arguments, environment, labels, and output SHALL be unchanged.

#### Scenario: Reject invalid batch configuration
Verification-ID: scn.testrunners.f95d3d33ee98

- **WHEN** a runner entry sets `batch` to null, an empty string, a non-string, an unsupported mode, or sets it on Node, Swift, Xcode, or Gradle
- **THEN** every command exits with code `2` and identifies the entry and problem

#### Scenario: Group files only within an entry and working directory
Verification-ID: scn.testrunners.7fee7c024aa7

- **WHEN** selected files use opted-in entries with matching commands but different entry indexes or resolved directories, including package markers and explicit directories
- **THEN** only files sharing both entry and directory merge, arguments are sorted without duplicates, and first-match precedence is preserved

#### Scenario: Keep file-qualified results and attachments
Verification-ID: scn.testrunners.815cf619e3d3

- **WHEN** two selected files report the same selector with opposite outcomes and different attachments
- **THEN** each selected file retains its own outcome and attachments, including after a nonzero process exit

#### Scenario: Isolate incomplete files and other batches
Verification-ID: scn.testrunners.d16b2037927c

- **WHEN** one Vitest or Jest file completes without a selected selector, a sibling cannot load, and another batch passes
- **THEN** the missing selector fails with `test-not-executed`, the incomplete file's unresolved selector fails with `test-process-failed`, reported results survive, and the other batch passes

#### Scenario: Match report files without ambiguous suffixes
Verification-ID: scn.testrunners.8c1f5ca71b25

- **WHEN** Playwright reports selected files with overlapping relative suffixes under a symlinked repository root
- **THEN** results and attachments are assigned only to the matching selected file across projects

#### Scenario: Give opted-in wrappers plural metadata
Verification-ID: scn.testrunners.33cba1b53aa1

- **WHEN** an opted-in batch selects files and selectors in unsorted order, or selects just one file, and inherits `STELE_TEST_FILE`
- **THEN** the wrapper receives sorted `STELE_TEST_FILES`, file-qualified `STELE_TEST_SELECTIONS`, the union `STELE_TEST_NAMES`, and no `STELE_TEST_FILE`

#### Scenario: Preserve default batches and exclusive scheduling
Verification-ID: scn.testrunners.f3625785bf9f

- **WHEN** files run without `batch`, and opted-in batches run with different worker counts and mixed evidence levels
- **THEN** default arguments, environment, labels and output are unchanged, merged exclusivity includes every selected group, and scheduling preserves deterministic per-file evidence

#### Scenario: Run several Playwright files in one invocation
Verification-ID: scn.testrunners.c122eff46e2e

- **WHEN** an opted-in Playwright entry selects several files with identical titles and opposite outcomes
- **THEN** one runner invocation receives every selected file pattern and records independent per-file outcomes and attachments

#### Scenario: Run several Vitest files in one invocation
Verification-ID: scn.testrunners.429e5870a427

- **WHEN** an opted-in Vitest entry selects several files with identical titles and opposite outcomes
- **THEN** one runner invocation receives every selected file and records independent per-file outcomes

#### Scenario: Run several Jest files in one invocation
Verification-ID: scn.testrunners.2c77f0628ffc

- **WHEN** an opted-in Jest entry selects several files with identical titles and opposite outcomes
- **THEN** one runner invocation receives every selected file and records independent per-file outcomes

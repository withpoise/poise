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

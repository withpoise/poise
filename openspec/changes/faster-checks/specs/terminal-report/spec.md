<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Show live progress on standard error
Verification-ID: req.terminalreport.a36aac068cc3

While a command runs, Stele SHALL write progress to standard error. It SHALL show each stage as it starts. During test execution it SHALL show:

- the number of tests run out of the total;
- the number of results kept as current;
- the current scenario and evidence level, or the number of running batches when more than one runs;
- the passed and failed counts so far;
- the elapsed time;
- once a tenth of the tests to run have finished, an estimate of the time left from the average time per finished test.

In an `--all` run, progress SHALL also show the position of the current scope among all scopes. A failed test SHALL be reported as soon as it finishes.

When standard error is a terminal and `TERM` is not `dumb`, progress SHALL update a single line in place and clear it before the report is printed. Otherwise progress SHALL be plain append-only lines without ANSI escape sequences:

- one line per stage;
- one line per test file when its tests finish;
- one line per failed test;
- one line per scope that kept results, naming how many it kept.

Progress SHALL never be written to standard output.

#### Scenario: Update one line on a terminal
Verification-ID: scn.terminalreport.a735c55107ce

- **WHEN** `stele validate` runs tests with standard error attached to a terminal
- **THEN** standard error shows one line that is updated in place with the test counter, the current scenario and level, the passed and failed counts, and the elapsed time, a failed test is printed on its own line as soon as it fails, and the progress line is cleared before the report

#### Scenario: Print plain lines without a terminal
Verification-ID: scn.terminalreport.3fc2e84a5b98

- **WHEN** `stele validate` runs with standard error redirected to a file
- **THEN** standard error contains append-only lines for each stage, each finished test file, and each failed test, and contains no ANSI escape sequences

#### Scenario: Keep standard output clean for JSON
Verification-ID: scn.terminalreport.9f3cb9c00f42

- **WHEN** `stele validate --json` runs tests
- **THEN** standard output contains exactly the JSON document, unchanged from earlier releases, and all progress appears on standard error

#### Scenario: Show the overall progress of an --all run on a terminal
Verification-ID: scn.terminalreport.2632666f1cd2

- **WHEN** `stele check --all --jobs 2` runs the second of three scopes on a terminal, after 12 of its 40 tests finished and 8 results were kept, with two batches running
- **THEN** the progress line shows the scope as 2 of 3, `12/40` tests, 8 kept, 2 running, the passed and failed counts, the elapsed time, and an estimate of the time left

#### Scenario: Name kept results without a terminal
Verification-ID: scn.terminalreport.ea0355bc3ac7

- **WHEN** `stele check --all` runs with standard error redirected to a file, and its second scope keeps 8 results
- **THEN** standard error contains a plain line for that scope that names the 8 kept results, and no ANSI escape sequences

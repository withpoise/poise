<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Batch selected tests per package and file
Verification-ID: req.execution.5aa38806b077

The runner SHALL start one test process per batch.

- A Go batch SHALL hold the selected tests of one package that need the same set of build tags. It SHALL run as `go test -json -count=1 -run '^(A|B|…)$'` with those tags.
- A Node batch SHALL hold the selected tests of one test file. It SHALL run as `node --test --test-reporter=tap --test-name-pattern='^(a|b|…)$'`.

Batches SHALL be started in order of their file path and build tags, by at most as many workers as the requirement "Run independent batches on parallel workers" allows. That is one by default, which runs the batches one at a time.

Each test's outcome SHALL come from its own result in the batch output:

- passed;
- failed with `test-process-failed`;
- failed with `test-skipped` when it was skipped (Go `t.Skip`, Node `# SKIP`);
- failed with `test-not-executed` when a batch that completed reported no result for it.

A batch completes when its test process reports the end of its run: for Go, the test binary's final `PASS` or `FAIL` line; for Node, the TAP summary with no failure of the test file itself. A batch does not complete when the process crashed, exited early, failed to build, or was killed. Then each test with a final result SHALL keep it, and every other test of the batch SHALL be recorded as failed with reason `test-process-failed`. The progress output and the human report SHALL name a batch that did not complete and its exit status.

Progress SHALL report each test's result as soon as the batch output reveals it. A failed test is therefore shown before its batch ends, and the line of a test file appears when its last test has a result.

Evidence SHALL contain no process output. For tests that neither crash nor depend on sharing their process, the evidence, report files, `--json` output, and final report SHALL be identical to those of running each test in its own process.

#### Scenario: Batch the tests of one Go package
Verification-ID: scn.execution.500afe3889f6

- **WHEN** scenarios link four names in one Go package: a passing test, a failing test, a test that calls `t.Skip`, and a name no test has
- **THEN** one `go test` process runs, and the scenarios are recorded as passed, failed with `test-process-failed`, failed with `test-skipped`, and failed with `test-not-executed`

#### Scenario: Batch the tests of one Node test file
Verification-ID: scn.execution.8653331d296a

- **WHEN** scenarios link four names in one `.mts` file: a passing test, a failing test, a skipped test, and a name no test has
- **THEN** one `node --test` process runs, and the scenarios are recorded as passed, failed with `test-process-failed`, failed with `test-skipped`, and failed with `test-not-executed`

#### Scenario: Keep different build tag sets apart
Verification-ID: scn.execution.0aa78cf92f34

- **WHEN** one Go package has selected tests in a plain file and in a file guarded by `//go:build integration`
- **THEN** the runner starts two processes for the package, only one of them with `-tags=integration`, and records every test's outcome

#### Scenario: Mark the unreported tests of a crashed batch
Verification-ID: scn.execution.aba48bf93edd

- **WHEN** a Go batch of three tests runs a test that calls `os.Exit(3)` after the first test passed, and a Node batch runs a test that calls `process.exit(3)`
- **THEN** the Go test that passed stays passed, every other test of both batches is recorded as failed with `test-process-failed`, and the report names each batch and its exit status

#### Scenario: Match the outcomes of one process per test
Verification-ID: scn.execution.e49b224babb8

- **WHEN** the same Go and Node fixtures of passing, failing, skipped, and missing tests run once in batches and once with one process per test
- **THEN** both runs record the same outcome and reason for every test, and write byte-identical evidence files and `--json` output

#### Scenario: Show failures before the batch ends
Verification-ID: scn.execution.93ab1bbe751c

- **WHEN** a Go batch of three tests runs with standard error redirected to a file, and its first test fails while the others are still running
- **THEN** the failed test's line appears on standard error before the batch ends, and the line of the test file follows once all three tests have results

## ADDED Requirements

### Requirement: Keep results that are still current
Verification-ID: req.execution.c8346f147f9f

The following runs SHALL NOT run a selected test again when its stored execution is current:

- `stele test` without positional selections;
- `stele validate`;
- `stele check`.

A stored execution is current when all of these hold:

- it passed;
- its recorded input set is the one the test would run with now, so it is not stale by the requirement "Bind evidence to verified inputs", and an anchor added to or removed from the test, which edits the test file, makes it run again.

The run SHALL read stored executions from the evidence file that it writes or merges into. It SHALL keep each current execution in the evidence it writes with its outcome, its recorded input set, its revision, and its attachments unchanged, naming the scenarios and evidence entries the test proves in the run's scope, as a new execution would. It SHALL report how many results it kept.

`--force` SHALL run every selected test, current or not. A test that a positional selection names SHALL always run. A stored execution that failed or is stale SHALL be run again.

#### Scenario: Keep a current passing result and run the rest
Verification-ID: scn.execution.31edcff8dabc

- **WHEN** stored evidence holds four executions for a change, and `stele test --change` runs:
  - test A passed, and nothing it reaches changed;
  - test B passed, but a file it imports changed since;
  - test C failed;
  - test D passed, but an anchor added an evidence entry to it since.
- **THEN** only tests B, C, and D run
- **AND** test A's stored execution is written unchanged to the evidence
- **AND** the report says that one result was kept

#### Scenario: Run every test again with --force
Verification-ID: scn.execution.9e5bff2455c9

- **WHEN** `stele test --change --force` runs over the same stored evidence, with test A's execution current and passed
- **THEN** all four tests run, and test A's execution is replaced by the new one

#### Scenario: Run a named test even when its result is current
Verification-ID: scn.execution.479c1e104077

- **WHEN** `stele test` is given test A's evidence ID as a positional selection, and test A's stored execution is current and passed
- **THEN** test A runs again

#### Scenario: Run a test once across the scopes of --all
Verification-ID: scn.execution.0bd38eebe62d

- **WHEN** two changes link the same unchanged test, which passes, and `stele check --all` runs without stored evidence
- **THEN** the test runs during the first change's scope
- **AND** the second scope keeps that result instead of running the test again
- **AND** both scopes report the test as passed

### Requirement: Run independent batches on parallel workers
Verification-ID: req.execution.a55cbd74a923

The runner SHALL run at most N batches at once.

- N SHALL come from `--jobs N`, then from `execution.jobs` in `stele.config.json`, and is `1` when neither is set.
- N SHALL be a positive integer. Any other value of the flag or the field SHALL make the command exit with code `2` before any test runs, naming the value.

A batch is exclusive when either of these holds:

- one of its tests proves an evidence entry of level `e2e`, or a scenario without a planned level;
- the runner entry that runs its file sets `exclusive: true`.

Two exclusive batches SHALL never run at the same time, and exclusive batches SHALL run in the batch order. A worker that becomes free SHALL take the next batch in order that it may start.

Every test process SHALL receive `STELE_JOBS` (N) and `STELE_WORKER_ID` (the slot of its worker, from `0` to N−1), and no two batches running at the same time SHALL share a slot.

For tests that neither crash nor depend on running alone, the evidence, report files, `--json` output, and final report SHALL be byte-identical whatever N is and whichever batch finishes first.

#### Scenario: Run independent batches at most N at a time
Verification-ID: scn.execution.25ac3b9eca64

- **WHEN** `stele test --jobs 3` runs six non-exclusive batches that each record when they start and end
- **THEN** at most three batches overlap at any moment, and more than one does
- **AND** the running batches hold distinct `STELE_WORKER_ID` values from `0` to `2`, each with `STELE_JOBS` set to `3`

#### Scenario: Keep end-to-end and exclusive batches one at a time
Verification-ID: scn.execution.e050d14646a9

- **WHEN** `--jobs 4` runs two unit batches, two batches of tests that prove `e2e` evidence, and one batch of a runner entry with `exclusive: true`
- **THEN** none of the three exclusive batches overlaps another, and they run in batch order
- **AND** the unit batches run while an exclusive batch is running

#### Scenario: Write the same evidence whatever the worker count
Verification-ID: scn.execution.62f0549acd0c

- **WHEN** the same Go and Node fixtures of passing, failing, skipped, and missing tests run once with `--jobs 1` and once with `--jobs 4`
- **THEN** both runs write byte-identical evidence files, `--json` output, and final reports

#### Scenario: Refuse an invalid worker count
Verification-ID: scn.execution.2d9ea36dc72d

- **WHEN** `stele test` runs with `--jobs 0`, then with `--jobs many`, then with `"execution": {"jobs": -2}` in `stele.config.json`
- **THEN** each command exits with code `2` before any test runs, and names the invalid value

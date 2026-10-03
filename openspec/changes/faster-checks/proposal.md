## Why

A full check runs every batch one at a time and redoes work that is already current. In the Coloc pilot, `stele check --all` took about four hours. Most of that time was unit and integration batches waiting behind end-to-end journeys that each provision a Docker stack or an iOS simulator. A test that two changes share also ran once per change (#57).

The `fast-runs` change deferred `--jobs` until a real project needed it, because concurrency changes how every project executes. Projects at the pilot's scale need it now.

Separately, core's own `internal/stele` tests take about nine minutes under the race detector. That is close to Go's ten-minute default, and on a loaded Mac a pre-commit run timed out (#87).

## What Changes

- **Keep current results.** A scope run keeps the stored result of a test when all of these hold, and does not run the test again:
  - the result passed;
  - it names the same scenarios and evidence entries;
  - its recorded inputs are unchanged.

  Such runs are `stele test` without positional selections, `stele validate`, and `stele check`. The kept execution stays in the evidence exactly as it was recorded, so a later scope of `--all` and a resumed run skip it. `--force` runs every selected test again. A test named by a positional selection always runs.
- **Run independent batches in parallel.**
  - At most N batches run at once, where N comes from `--jobs N` or `execution.jobs` in `stele.config.json`. The default is 1, so a project that sets nothing runs exactly as it does today.
  - A batch is exclusive when it proves an end-to-end evidence entry, or when its runner entry sets `exclusive: true` (simulators, shared stacks). Exclusive batches never run at the same time as each other, but they can run beside non-exclusive batches.
  - Each test process gets `STELE_WORKER_ID` (its slot, from 0 to N−1) and `STELE_JOBS`, so integration tests can isolate the databases or ports they use.
  - Evidence, report files, `--json` output, and the final report do not depend on N or on which batch finishes first.
- **Overall progress on a terminal.** The progress line adds:
  - the scope's position in an `--all` run;
  - how many results were kept;
  - how many batches are running;
  - an estimate of the time left.

  Without a terminal, progress stays plain append-only lines, and adds one line per scope that names how many results were kept.
- **Core's own test suite (#87).**
  - `tools/goquality` builds the `internal/stele` test binary once, runs its tests in shards on parallel workers, and merges their coverage profiles before the 100% check.
  - Every `go test` that `npm run verify` and the hooks start gets an explicit timeout. AGENTS.md says why.
  - On this Mac under load, the package took 756 s with `-race`, which exceeds Go's ten-minute default.

Deferred: execution groups with setup and teardown, per-group timeouts, process groups and Ctrl-C teardown, and splitting one project batch across workers (`fast-runs`, "Deferred"). Each still needs its own review.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `execution`:
  - "Batch selected tests per package and file" lets batches run on up to N workers instead of one at a time.
  - Two requirements are added: keep current results, and run independent batches in parallel.
- `terminal-report`: "Show live progress on standard error" adds the overall progress of a run and the kept results.

## Impact

- **Code:**
  - `internal/stele/runner.go` and `batch.go`: keeping results, the worker pool, and exclusivity.
  - `testrunners.go`: the `exclusive` field of a runner entry.
  - `progress.go`: the overall line.
  - `cli.go`: `--force` and `--jobs`.
  - Configuration: the `execution.jobs` field.
  - `tools/goquality`: sharding and the merged coverage.
  - `package.json`: explicit test timeouts.
- **Configuration:** `stele.config.json` gains `execution` (`{"jobs": N}`), and runner entries gain `exclusive`. Both are decoded strictly. A project that sets neither runs exactly as today, except that current results are kept.
- **Behavior change:** a full check no longer reruns a current passing test. `--force` restores the old behavior. Evidence schema 5 is unchanged.
- **Docs:** the CLI reference (`stele test`, "Batches", "Test runners", progress) and the changelog.

## Sources

- Source: github jensvansteen/stele#57 — Faster, resumable full checks: skip current results, run unit and integration batches in parallel, and show overall progress.
- Source: github jensvansteen/stele#87 — The core Go test suite runs close to Go's ten-minute default timeout.
- Source: stele openspec/changes/archive/2026-09-19-fast-runs/design.md — "Deferred (future change)": `--jobs`, execution groups, worker identity, and splitting large batches.

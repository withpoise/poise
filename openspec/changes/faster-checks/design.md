## Context

See proposal.md for the motivation (#57, #87).

The current state that shapes the approach:

- **Planning.** `runScopeTests` (`runner.go`) groups the anchors into one test group per exact test, records their input sets (`recordInputs`), and calls `executeCancellableGroups`.
- **Batches.** `executeGroupsInBatches` (`batch.go`) plans batches with `planTestBatches` and runs them in a loop, one at a time, in the order of their file path and build tags. Executions are collected in a map keyed by test, then ordered by the groups, so the order in which tests ran never reaches evidence.
- **Observers.** The progress observers are safe for concurrent use, and `progressEvent` already carries a `group` and a worker `slot` that the sequential runner leaves at `default` and 0 (`progress.go`). This was prepared by `fast-runs`.
- **Staleness.** Since `scoped-staleness`, an execution is stale exactly when the digest of its recorded input set, recomputed from today's repository, differs from the recorded one. `inputs.judge` computes that for stored evidence, and targeted runs already use it to keep the outcomes they did not run (`withStoredExecutions`).
- **`--all`.** `stele check --all` runs `validate` once per scope (`runEveryScope`). The first scope writes a fresh evidence file and later scopes merge into it. A test that two changes share runs once per scope.
- **Core's own suite.** `tools/goquality coverage` runs `go test -race -timeout=30m -coverprofile` over `./cmd/... ./internal/... ./tools/...`. The 30-minute timeout came with `scoped-staleness` (#90) and already stops the pre-commit failure of #87. The suite itself is still slow.

A profile of `go test -race -json ./internal/stele` on this Mac (10 cores) on 2026-10-03 shows where the time goes. Other agents were building at the same time, at a load average of 12 to 22, which is the condition #87 describes.

- **Totals.** 1,063 top-level tests, no `t.Parallel`. The package took 756 s of wall time, with 738 s inside tests.
- **Slowest tests.**
  - The 10 slowest take 34% of the time:
    - `TestProjectSnapshotSurvivesEveryReadFailure`, 65 s;
    - `TestConformanceReportsTheFrozenProtocol`, 34 s;
    - `TestFixtureGitNeverReachesTheInheritedRepository`, 26 s;
    - the real Swift and Xcode runner tests, 21 s and 19 s;
    - five conformance tests, about 17 s each.
  - The 100 slowest take 69%. They are mostly 4-second scoped-staleness and source tests that build fixtures and start real adapters.
- **Over the default.** That run exceeded Go's default ten-minute timeout. Only the explicit `-timeout=30m` let it pass.

## Goals / Non-Goals

**Goals:**

- Never rerun a test whose passing result is still current, so a resumed or repeated full check does only the outstanding work.
- Let unit and integration batches run beside long end-to-end batches, with a bounded number of workers, without changing any written result.
- Show where a long run stands: scope, tests, kept results, running batches, and time left.
- Bring core's own `internal/stele` suite well below Go's default timeout on a loaded machine, and make every timeout deliberate.

**Non-Goals:**

- These items from the `fast-runs` "Deferred" list stay deferred:
  - execution groups with `setup` and `teardown`;
  - per-group timeouts;
  - process groups with Ctrl-C teardown;
  - splitting one project batch across workers;
  - a per-package opt-out of batching.
- Running tests in parallel inside one process (`t.Parallel`, Node `concurrency`). Stele still passes no flag that changes this.
- Scheduling by recorded test durations. Neither the order nor the estimate of time left depends on earlier runs, so nothing new is stored.
- Making core's own `stele.config.json` parallel. Core keeps one worker: `tests/package_install_test.go` rebuilds `dist/` while `tests/cli.test.mts` runs it (`fast-runs`, Decision 6).

## Decisions

### D1. Keep a stored execution when it passed with the inputs its test has now

Before it runs anything, `runScopeTests` reads the evidence file it will write or merge into. It does this even for the first scope of `--all`, which writes a fresh file. A selected group is kept when its stored execution passed and its recorded input digest equals the digest `recordInputs` just computed for the group.

That is stricter than "not stale", and deliberately so. A recorded set is judged from its recorded seeds, while the comparison here uses the group's seeds today. A test that now proves a requirement with other implementing files gets a different set, and so runs again rather than being bound to inputs that miss those files.

- **Anchors.** An anchor added to or removed from a test edits the test file, which is in every input set, so such a test always runs again. This is why the requirement needs no separate comparison of scenario and evidence IDs.
- **What a kept execution carries.** It keeps its outcome, recorded input set, revision, and attachments. It names the group's scenarios and evidence entries, as a new execution would, so a test kept by the second scope of `--all` names that scope's scenarios.
- **Stamping and storage.** `recorded.stamp` and the attachment upload skip kept executions. Their input set is the computed one, so it is written with the evidence.
- **Progress.** Kept executions appear in progress as kept, never as started.

*Implementation note:* the plan compared the stored execution's scenario and evidence IDs with the group's. That broke keeping across `--all` scopes, where each scope names only its own scenarios. Since every anchor edit changes the digest anyway, the requirement's wording was changed to the input-set condition during implementation. No scenario's wording changed, so no approval went stale.

- **When keeping applies.** Keeping is on for scope runs: `stele test` without positional selections, `validate`, and `check`, including `--all` and `--target`. A positional selection means "run this", so it always runs. The language server and the MCP run tool name their tests, so they never keep.
- **Why only passing results.** A current failure would usually fail again. But a rerun is what a developer wants after fixing an environment, so it is not skipped.
- **`--force`** turns keeping off for one command.

Alternatives considered:

- **An opt-in `--resume`.** Rejected. A current passing result is by definition one that `stele verify` accepts as is, so running it again adds information only for tests that depend on something outside their inputs. Those are better declared with `inputs`, or run with `--force`.
- **Keeping current failures too.** Rejected, for the reason above.

### D2. A bounded worker pool with an exclusive lane

- **Configuration.** `--jobs N` overrides `execution.jobs` in `stele.config.json`, and the default is 1. With N = 1 the pool is today's loop, in today's order.
- **Workers.** `executeGroupsInBatches` starts N workers over the ordered batch list. A free worker takes the first remaining batch it may start.
- **Exclusivity.** A batch is exclusive when any of its tests proves an `e2e` evidence entry, or a scenario without a planned level, since an unknown level is treated as the cautious case. It is also exclusive when the runner entry that runs its file sets `exclusive: true`. While an exclusive batch runs, other exclusive batches wait and non-exclusive ones proceed. Exclusive batches therefore keep their relative order and never overlap, which keeps simulators and Docker stacks safe. Go and default Node batches have no runner entry, so only their evidence level can make them exclusive. A project that needs more declares a `node` runner entry with `exclusive: true` for those files.
- **Worker identity.** A worker's slot is its index. Each batch process gets `STELE_WORKER_ID` and `STELE_JOBS` beside `STELE_TEST_FILE` and `STELE_TEST_NAMES`, for every runner kind, so an integration test can derive a database name or port from it.
- **Determinism.** Results go into the shared execution map under a mutex. Evidence is assembled in group order as before, and incomplete batches are reported in batch order, not in the order they finished. The written bytes therefore do not depend on N.
- **Cancellation.** The language server's cancel context stops dispatching and cancels the running batches through `runCancellableBatch`, as today.

Why the default stays 1: concurrency can break any project whose integration tests share a database, a port, or a built artifact. The test runners cannot know that, and the `fast-runs` review deferred `--jobs` for exactly this reason. A project opts in once in `stele.config.json`.

Alternatives considered:

- **A separate exclusive worker on top of N.** Rejected. N is a budget the user sets for the machine, and an extra worker would exceed it.
- **`execution.groups` with per-group `jobs`.** Still deferred. `exclusive` is the one-slot group that the pilot needs, and full groups bring setup, teardown, and lifecycle questions that need their own review.

### D3. Progress across a run

The observer gets one more event, `kept(n)`, sent once per scope after planning.

- **On a terminal.** The line becomes, for example, `⠹ [change x 2/3] tests 12/40 · 8 kept · 2 running · 11 ✓ 1 ✗ · 3:05 · ~6 min left`.
  - The scope position comes from `runEveryScope`.
  - The estimate is the elapsed time per finished test, multiplied by the tests left. It is shown once a tenth of the tests to run have finished, and rounded to minutes above two minutes.
  - The estimate assumes the remaining tests take as long as the finished ones. That is honest enough to plan a coffee by, which is all #57 asks for.
- **Without a terminal.** Plain lines stay exactly as today, and add `[change x] kept 8 current results`, so CI logs show that work was skipped. `--json` output is untouched.

### D4. Core's own suite: one test binary, run in shards (#87)

`tools/goquality coverage` changes like this:

- **Build once.** It builds `internal/stele`'s test binary once (`go test -c -race -cover`).
- **List and shard.** It lists the tests (`-test.list .`), sorts them, and deals them round-robin into four shards, or fewer on a machine with fewer than eight cores.
- **Run.** It runs the shards in parallel from the package directory. Each shard runs with `-test.run '^(…)$'`, its own `-test.coverprofile`, and `-test.timeout=20m`.
- **Merge.** It merges the profiles by summing each block's count before the existing 100% check.
- **Other packages.** They keep one `go test` run.

The test functions do not change. Shards are separate processes, so the package-level seams that tests replace (`now`, `isTerminal`, `runTestGroups`) never race. Building once avoids compiling the race-instrumented package four times, which `fast-runs` measured as the cost of naive sharding.

The expected wall time is about the slowest shard. The 65-second snapshot test plus a quarter of the rest, about 230 s, against today's 756 s under the same load. The task records the measured time.

**Timeouts.**

- Each shard keeps its own 20-minute limit.
- `package.json`'s `test:go` and `test:package` get `-timeout=30m`.
- AGENTS.md says why: the race detector and a loaded maintainer Mac make Go's default ten minutes a source of false failures. A timeout should stop a hung test, not a slow machine.

*Measured* on 2026-10-03, on this Mac with other agents building at a load average of 9 to 20, over three `npm run verify` runs:

- The four shards took 2m11s to 4m43s each, and the slowest shard is the core's wall time.
- Before, `go test -race ./internal/stele` alone took 12m36s (756 s) under the same load.
- The whole `npm run verify` now takes 5m36s to 8m06s.

Alternative considered: `t.Parallel` in the slow tests. Rejected. Most slow tests replace package-level seams, so making them parallel means rewriting them to inject their dependencies. That is a larger and riskier change than sharding, which needs no test edits.

## Risks / Trade-offs

- **[A test depends on something outside its inputs and is kept]** For example a backend's database state or a remote service. → `--force`, the `inputs` declarations of `scoped-staleness`, and the kept count in every report, so skipped work is visible.
- **[Hidden coupling between batches surfaces with N > 1]** → The default stays 1. `exclusive` and `STELE_WORKER_ID` cover the known cases. The changelog explains how to opt in.
- **[Progress lines interleave with N > 1 outside a terminal]** → Each line names its test and file. Only the final report, which is deterministic, is meant for reading.
- **[Shards share user-level caches]** The embedded adapters' extraction folder is one example. → Extraction already writes to a temporary file and renames it, which is safe for concurrent runs (`language-adapter-linkage`). Fixture repositories are per-test temporary folders.
- **[Round-robin shards are uneven]** → The slowest test bounds the gain anyway. Weighting by recorded durations is left out (Non-Goals) until a measurement shows it is needed.

## Migration Plan

- Ship in the next release candidate, with a changelog entry for keeping results and `--force`, `--jobs` and `execution.jobs`, `exclusive`, the worker variables, and the progress line.
- Rollback: `--force --jobs 1` reproduces the old behavior without a downgrade.

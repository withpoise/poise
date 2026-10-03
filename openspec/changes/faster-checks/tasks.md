## 1. Keep current results

- [x] 1.1 In `runScopeTests`, read the stored evidence of the run's evidence file, including the first scope of `--all`. Keep each selected group whose stored execution passed, names the same scenario and evidence IDs, and is not stale. Copy it unchanged into the run, and stamp only the executions that ran. Verify: `scn.execution.31edcff8dabc.unit` and `scn.execution.479c1e104077.unit` pass.
- [x] 1.2 Add `--force` to `test`, `validate`, and `check`, and turn keeping off for positional selections, the language server, and the MCP run tool. Name the kept count in the human report. Verify: `scn.execution.9e5bff2455c9.unit` and `scn.execution.0bd38eebe62d.unit` pass.
- [x] 1.3 Add the installed-binary journey: two `stele test` runs with an edit in between, counting runs in marker files. Verify: `scn.execution.31edcff8dabc.e2e` passes in `npm run test:node`.

## 2. Parallel workers

- [x] 2.1 Decode `execution.jobs` in `stele.config.json` and `exclusive` in runner entries strictly, and add `--jobs N`. Refuse non-positive and non-integer values with exit code `2` before any test runs. Verify: `scn.execution.2d9ea36dc72d.unit` passes.
- [x] 2.2 Replace the batch loop with a pool of N workers over the ordered batches, with exclusivity from `e2e` or unplanned levels and from `exclusive` entries. Report incomplete batches in batch order. Verify: `scn.execution.25ac3b9eca64.unit` and `scn.execution.e050d14646a9.unit` pass, and the existing batch tests pass unchanged.
- [x] 2.3 Pass `STELE_WORKER_ID` and `STELE_JOBS` to every batch process, for Go, Node, and every configured runner kind. Verify: the environment assertions of `scn.execution.25ac3b9eca64.unit` pass for each runner kind's command builder.
- [x] 2.4 Run the equivalence fixtures with `--jobs 1` and `--jobs 4`. Verify: `scn.execution.62f0549acd0c.integration` passes, and so does `scn.execution.e49b224babb8.integration`.

## 3. Progress

- [x] 3.1 Add the `kept` event and the scope position. Add the kept and running counts and the estimate of time left to the terminal line, and the kept line to plain progress. Verify: `scn.terminalreport.2632666f1cd2.unit` and `scn.terminalreport.ea0355bc3ac7.unit` pass, along with the existing terminal-report tests.

## 4. Core's own suite (#87)

- [x] 4.1 In `tools/goquality coverage`:
  - build `internal/stele`'s test binary once with `-race -cover`;
  - run its sorted tests in round-robin shards (four, or fewer below eight cores), with `-test.timeout=20m` each;
  - run the other packages as before;
  - merge the profiles by summing block counts before the 100% check.

  Verify: `tools/goquality` unit tests cover shard assignment and profile merging, and `npm run test:coverage` still reports 100%.
- [x] 4.2 Give `test:go` and `test:package` an explicit `-timeout=30m`, and explain every timeout in AGENTS.md. Verify: `npm run verify` passes, and record its wall time for `test:coverage`, before and after, on this Mac.

## 5. Documentation and traceability

- [x] 5.1 Update `docs/reference/cli.md`:
  - `stele test`, for keeping results and `--force`;
  - "Batches", for `--jobs`, exclusive batches, and the worker variables;
  - "Test runners", for `exclusive`;
  - `execution.jobs`;
  - progress.

  Add the changelog entries. Verify: `npm run docs:build` passes.
- [x] 5.2 Anchor every new requirement with `@implements` and every planned entry with `@verifies`, with at most six anchors stacked on one declaration. Verify: `stele validate --change faster-checks` passes.

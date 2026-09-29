# Test runner contract (Playwright report), version 1

What Stele passes a `playwright` runner command and what it reads back, recorded by Stele's real `stele test`. A runner package, such as one that runs journeys in a disposable environment or on a simulator, proves itself against these files.

- `project/`: a project whose `stele.config.json` has a `playwright` runner entry for `e2e/**/*.spec.ts` with the placeholder command `["playwright-runner"]`, and five anchored journeys in `e2e/journeys/checkout.spec.ts`; the entry runs from `e2e`. The directory is named after the contract, not the tool, because the package ships no concrete adapter.
- `report.json`: the report Playwright 1.63 wrote for those journeys with two projects, with `{root}` for the project root. `report.schema.json` describes the part of it Stele reads.
- `invocation.json`: what Stele passed the runner for the batch: the arguments (the exact file pattern, `--grep` with the title pattern, and `--reporter=json`), the working directory, and `PLAYWRIGHT_JSON_OUTPUT_FILE`, `STELE_TEST_FILE`, and `STELE_TEST_NAMES`, with `{root}` and `{reportDir}` for the temporary paths.
- `outcomes.json`: the outcome, reason, and attachment files Stele stored for each selected test once the runner wrote `report.json` to `PLAYWRIGHT_JSON_OUTPUT_FILE` and exited with code `1`.

To prove a runner end to end, copy `project/`, replace the placeholder command with the runner, make it answer with `report.json` (with `{root}` replaced), run `stele test`, and compare the stored executions with `outcomes.json`.

Regenerate with `go run ./tools/adapterfixtures` and check with `go run ./tools/adapterfixtures --check`. See the [test runners reference](../../../docs/reference/cli.md#test-runners).

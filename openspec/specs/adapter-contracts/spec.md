<!-- stele: spec v1 -->
# adapter-contracts Specification

## Purpose
Publish the contracts that runner and UI adapters build against, as deterministic fixtures in the package, so an adapter can test itself without a concrete Stele project.

## Requirements

### Requirement: Publish the Playwright runner contract
Verification-ID: req.adaptercontracts.4cd624a56322

The package SHALL contain `fixtures/test-runner/v1/` with a JSON Schema of the Playwright report Stele reads, a fixture project whose `stele.config.json` has a `playwright` runner entry with the placeholder command `["playwright-runner"]`, the Playwright report `report.json` of its journeys with `{root}` for the project root, `invocation.json` with the arguments, working directory, and `PLAYWRIGHT_JSON_OUTPUT_FILE`, `STELE_TEST_FILE`, and `STELE_TEST_NAMES` that Stele passed the runner, with `{root}` and `{reportDir}` for the temporary paths, and `outcomes.json` with the outcome, reason, and attachments Stele stored for each selected test. `invocation.json` and `outcomes.json` SHALL be what `stele test` recorded when the fixture project ran with a runner that replays `report.json`.

#### Scenario: Record the Playwright invocation and outcomes
Verification-ID: scn.adaptercontracts.ee9e3872f10a

- **WHEN** the fixture generator runs `stele test` on the runner fixture project
- **THEN** `invocation.json` holds the exact file pattern, `--grep` title pattern, and `--reporter=json` of the batch, and `outcomes.json` holds a passed test with its attachments, failed and skipped tests with their reasons, and a test that did not run

### Requirement: Publish the UI adapter contract
Verification-ID: req.adaptercontracts.95a593eb0995

The package SHALL contain `fixtures/ui-adapter/v1/` with JSON Schemas of `UiAdapterRequestV1`, `UiAdapterInventoryV1`, and `UiAdapterResultV1`, a fixture project with one flow scope over a file design and the placeholder adapter command `["ui-adapter"]`, `members.json`, `discover-request.json` and `capture-request.json` as Stele wrote them, `inventory.json` and `result.json` as a scripted adapter wrote them, and `discover-outcomes.json` and `capture-outcomes.json` with Stele's outcomes. They SHALL be what `stele ui discover`, `stele ui approve`, and `stele ui capture` recorded on the fixture project, and one capture SHALL be a mismatch.

#### Scenario: Record the UI requests, adapter output, and outcomes
Verification-ID: scn.adaptercontracts.17575e75d615

- **WHEN** the fixture generator discovers, approves, and captures the UI fixture project's scope
- **THEN** the discovery is current, the capture request lists five captures with their digests, and Stele passes four captures and fails the mismatched one with its diff

### Requirement: Regenerate the contract fixtures deterministically
Verification-ID: req.adaptercontracts.0af29a02ffbc

`go run ./tools/adapterfixtures` SHALL regenerate every recorded file byte for byte on any machine: it SHALL commit each copied fixture project with a fixed identity and date before pointing its placeholder command at itself, and run Git without inherited `GIT_` variables and pinned to the copy's repository. `--check` SHALL exit with code `1` and name each committed file that differs, and `2` for an unknown flag or missing fixtures.

#### Scenario: Report a stale fixture
Verification-ID: scn.adaptercontracts.c7af0ba2faef

- **WHEN** a committed `outcomes.json` differs from what the generator records
- **THEN** `--check` exits with code `1` and names it, and a run without `--check` rewrites it so the next check passes

#### Scenario: Match the committed fixtures
Verification-ID: scn.adaptercontracts.8fd6f41751e4

- **WHEN** the generator runs with `--check` on the repository
- **THEN** every committed recorded file is current and it exits with code `0`

#### Scenario: Keep fixture commits out of an inherited repository
Verification-ID: scn.adaptercontracts.a36d1e99404c

- **WHEN** the generator prepares a fixture project while `GIT_DIR`, `GIT_INDEX_FILE`, and the other Git location variables name another repository
- **THEN** the commit lands in the prepared project and the other repository is byte-for-byte unchanged

### Requirement: Ship the contract fixtures
Verification-ID: req.adaptercontracts.30389b04eca2

The packed package SHALL contain both fixture directories, so adapter repositories consume them from a pinned Stele artifact.

#### Scenario: Find the contract fixtures in the package
Verification-ID: scn.adaptercontracts.8eaba3426a66

- **WHEN** the package is packed and installed
- **THEN** it contains the runner report schema and outcomes and the UI request, inventory, and result schemas and recorded files

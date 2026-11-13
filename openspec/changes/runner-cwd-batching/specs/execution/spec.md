<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Execute each linked scenario test exactly
Verification-ID: req.execution.f9056cdc6fe6

The `stele test` command SHALL run every test that a scenario anchor resolves to and, except for the opted-in union filter described below, no test that no selected anchor resolves to, count a scenario as passed only when that exact test ran and passed, and record a failure reason otherwise. A test MAY share its test process with other selected tests, as the requirement "Batch selected tests per package and file" describes, and its outcome SHALL still be decided from that test's own result.
 For a Vitest, Jest, or Playwright entry with `batch` `cwd`, a union of selected title filters MAY execute additional matching tests within the selected files. Only the selected file and selector pairs SHALL contribute evidence; a result in a different file SHALL never satisfy a selection.

#### Scenario: Select one named TypeScript test
Verification-ID: scn.execution.bce9246e1444

- **WHEN** a scenario anchor resolves to a named test in a `.mts` or `.ts` file
- **THEN** the runner executes only that test and records the scenario as passed when it passes

#### Scenario: Fail a scenario whose test did not run
Verification-ID: scn.execution.8371d74b5134

- **WHEN** the test process succeeds but the named test was not executed
- **THEN** the scenario is recorded as failed with reason `test-not-executed`

#### Scenario: Reject unsupported test files
Verification-ID: scn.execution.a9dde959cf57

- **WHEN** a scenario anchor points into a test file type without a runner
- **THEN** the scenario is recorded as failed with reason `unsupported-test-extension`

#### Scenario: Filter evidence after union selection
Verification-ID: scn.execution.cecc5bcea368

- **WHEN** an opted-in batch selects different selectors in two files and a selector for one also matches an unselected test in the other
- **THEN** extra matching tests may execute, but evidence contains only the selected file and selector pairs with their own results

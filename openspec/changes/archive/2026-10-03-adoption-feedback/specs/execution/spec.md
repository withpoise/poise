<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Store the evidence of every test run
Verification-ID: req.execution.8bd0be77daf5

Without `--evidence-file`, `stele test` SHALL merge the outcomes of the tests it ran into the stored evidence file, `artifacts/test-results.json`, whether or not it has selections, so that a later `stele verify` of the same inputs reports those outcomes. The outcomes of other tests and scopes in the file SHALL be kept as the merge of a selected run keeps them. With `--evidence-file`, a run without selections SHALL write that file as before.

#### Scenario: Verify after testing a whole change
Verification-ID: scn.execution.6ae3bce08aab

- **WHEN** `stele test --change demo` runs every test of the change without `--evidence-file`, and then `stele verify --change demo` runs with the same inputs
- **THEN** the evidence file holds every executed test, and verify reports the change's execution as passed instead of not run

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Count scenarios without evidence on the test execution line
Verification-ID: req.terminalreport.e3e3dfd49c29

When a report's test execution line counts stored test executions and some scenarios of the scope have no execution, the line SHALL add how many scenarios were not run and SHALL be marked as a warning instead of a pass, so the line never shows every test passed next to an execution verdict of not run.

#### Scenario: Show scenarios that were not run
Verification-ID: scn.terminalreport.8cdd5040b550

- **WHEN** `stele verify` reports a scope whose stored executions all passed, while two of its scenarios have no execution
- **THEN** the test execution line reads, for example, `3/3 passed · 2 scenarios not run`, with the warning mark

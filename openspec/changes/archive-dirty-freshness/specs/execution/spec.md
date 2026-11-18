<!-- stele: spec v2 -->
## ADDED Requirements

### Requirement: Compare execution sources with recorded working-tree inputs
<!-- id: req.execution.f2b867fa79b8 -->

Execution evidence SHALL label runs with tracked working-tree changes as `uncommitted`; untracked and ignored files alone SHALL NOT change execution revision provenance. Review and archive source comparison SHALL prefer the test source hash from the execution's recorded input set and SHALL fall back to committed revision blobs when that hash is absent. Missing or changed recorded test sources SHALL continue to block archive. Revision provenance and human approval SHALL remain separate from input freshness.

#### Scenario: Record clean and dirty execution provenance
<!-- id: scn.execution.5865df450ce3 -->
- **WHEN** tests run with only untracked or ignored output, then with a tracked source modification
- **THEN** the first run records HEAD and the second records `uncommitted` on the evidence and execution

#### Scenario: Compare the exact source that ran
<!-- id: scn.execution.a7d508e9a6ea -->
- **WHEN** a passing run recorded a modified test source in its input set
- **THEN** unchanged source compares as unchanged regardless of revision provenance, and a later change blocks archive as stale and deletion blocks archive as unresolved evidence

#### Scenario: Preserve legacy comparison without input hashes
<!-- id: scn.execution.b0799a623b03 -->
- **WHEN** stored evidence has no test source hash
- **THEN** source comparison uses the committed blob when available and otherwise remains unknown with no revision field

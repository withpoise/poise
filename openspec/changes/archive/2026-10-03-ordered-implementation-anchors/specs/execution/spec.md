<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Share exact tests across evidence entries
Verification-ID: req.execution.1e8a7996e277
A named test MAY carry several distinct `@verifies` anchors, including anchors for different scenarios. Stele SHALL group anchors by exact path and test selector, execute that named test once per run, and associate its outcome with every linked evidence entry. Several distinct named tests MAY carry the same evidence ID; Stele SHALL execute every distinct test and that evidence entry SHALL pass only when all of them pass. Optional anchor descriptions SHALL NOT affect grouping, selection, or outcomes.

#### Scenario: Run one test shared by several scenarios once
Verification-ID: scn.execution.d8b2e2e62d1c
- **WHEN** one named test carries planned evidence anchors for two scenarios and both scenarios are selected
- **THEN** Stele executes the test once and records its outcome for both evidence entries

#### Scenario: Require every test of one evidence entry to pass
Verification-ID: scn.execution.d87717cf8b1a
- **WHEN** two named tests carry the same evidence ID and one passes while the other fails
- **THEN** both tests execute and that evidence entry and scenario fail

#### Scenario: Ignore descriptions when grouping tests
Verification-ID: scn.execution.8d08205ef4d9
- **WHEN** stacked evidence anchors on one named test have different descriptions
- **THEN** Stele executes the test once and retains both descriptions in the index without changing either outcome

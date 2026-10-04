<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show dependencies between active changes
Verification-ID: req.projectsnapshot.784ae86aa5a5

Every change of the project snapshot SHALL carry `dependsOn` and `dependedOnBy`, as the review snapshot of that change defines them, with each other change's stage from the same snapshot. They SHALL be separate from `blockedBy`, which names stage conditions, SHALL be carried by every page, SHALL be covered by the snapshot digest, and SHALL be absent when empty. A dependency SHALL NOT change any change's stage, counts, or attention.

#### Scenario: Show which change waits for which
Verification-ID: scn.projectsnapshot.55679897ec14

- **WHEN** a project snapshot is composed for a project whose active change `downstream` relies on two requirements of the active change `upstream`, and its outline is composed from the same state
- **THEN** `downstream` carries `dependsOn` with `upstream`, the stage `upstream` has in the snapshot, and both links, `upstream` carries `dependedOnBy` with `downstream` and the same links, neither stage nor `blockedBy` differs from a project without the links, and the outline carries the same lists and the same digest

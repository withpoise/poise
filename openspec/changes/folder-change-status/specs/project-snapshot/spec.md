<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show which active changes fill in each folder
Verification-ID: req.projectsnapshot.b89e416c4958

Each entry of the project snapshot's `folders` SHALL carry `changes`: one `{ "changeId", "stage" }` for every active change whose delta specs declare a capability whose path equals the folder's path, in change ID order, with the stage that change has in the same snapshot. The root folder `.` SHALL carry no `changes`. Every page SHALL carry `changes`, the digest of the complete snapshot SHALL cover it, and it SHALL be absent when no active change declares the folder's capability. `changes` SHALL be for navigation only: it SHALL NOT make a folder a capability or change `planned`, and SHALL NOT enter verification, counts, attention, or lifecycle stages.

#### Scenario: Show the changes that fill in planned and specified folders
Verification-ID: scn.projectsnapshot.eb9008c47518

- **WHEN** a project snapshot and its outline are composed for a project with the planned folders `domain/charges/charge-types` and `domain/charges/discounts` and the specified folder `catalog`, where the active change `charges` adds `domain/charges/charge-types`, the active change `pricing` adds the same capability and modifies `catalog`, and no change touches `domain/charges/discounts` or the folder `domain/charges`
- **THEN** `domain/charges/charge-types` lists `charges` and then `pricing`, each with its stage in the snapshot, `catalog` lists `pricing`, `domain/charges/discounts`, `domain/charges`, and `.` carry no `changes`, every folder keeps its `planned` value, and the outline carries the same lists and digest

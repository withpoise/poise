<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Export implementation flows
Verification-ID: req.linkindex.81fb56580f2b
For every requirement, the deterministic link index SHALL preserve the existing `implementations` locations and MAY additionally include `implementationFlow` when at least one implementation anchor has a step or description. The flow SHALL contain numbered steps in numeric order, each contributor in path-and-line order with its selector and optional description, followed by unnumbered described contributors. Test-anchor locations SHALL include an optional description. Fields introduced by this change SHALL be absent when their value is empty, so a project using only legacy anchors keeps byte-identical index output apart from the Stele version.

#### Scenario: Index an ordered implementation flow
Verification-ID: scn.linkindex.7b14de8698a5
- **WHEN** a requirement has steps 10, 2, and 1 across several files, with two contributors at step 2
- **THEN** `stele index` emits steps 1, 2, and 10, keeps both step-2 locations in deterministic order, and retains every description

#### Scenario: Keep a legacy index compatible
Verification-ID: scn.linkindex.e48a98a1bfda
- **WHEN** `stele index` runs before and after this change on a project whose anchors have no steps or descriptions
- **THEN** its JSON bytes are identical apart from the Stele version string

#### Scenario: Describe a shared test once per evidence anchor
Verification-ID: scn.linkindex.7f4908ce90b2
- **WHEN** one named test carries described evidence anchors for two scenarios
- **THEN** both scenarios' index entries point to the same test selector and retain their respective descriptions

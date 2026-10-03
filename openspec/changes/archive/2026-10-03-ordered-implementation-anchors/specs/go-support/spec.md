<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Read ordered anchor metadata from Go comments
Verification-ID: req.gosupport.01fd44bf3077
The Go scanner SHALL read the optional implementation step and optional implementation or evidence description defined by the `implementation-flow` capability from Go comments, bind every stacked anchor to the declaration associated with that comment group, and preserve the existing build-tag and test-function behavior.

#### Scenario: Bind a Go implementation flow
Verification-ID: scn.gosupport.ed75084ae8b6
- **WHEN** a Go comment group has two ordered `@implements` anchors with descriptions before one function
- **THEN** both anchors resolve to that function with their own canonical requirement ID, step, and description

#### Scenario: Describe a Go evidence anchor
Verification-ID: scn.gosupport.11e895ce1f18
- **WHEN** a Go test function's comment carries a level-qualified `@verifies` anchor followed by a description
- **THEN** the anchor keeps the full evidence ID and the description and resolves to that test function

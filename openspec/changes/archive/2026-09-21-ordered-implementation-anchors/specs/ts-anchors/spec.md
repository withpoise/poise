<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Read ordered anchor metadata from TypeScript comments
Verification-ID: req.tsanchors.7068c98dcb76
The TypeScript scanner SHALL read the optional implementation step and optional implementation or evidence description defined by the `implementation-flow` capability only from line, block, or JSDoc comments, bind every stacked anchor to the same nearby compatible declaration when appropriate, and continue ignoring anchor-like text in string and template literals.

#### Scenario: Bind stacked flows to one declaration
Verification-ID: scn.tsanchors.273bfac7ed26
- **WHEN** two consecutive TypeScript comment lines carry ordered `@implements` anchors for different requirements and directly precede one exported function
- **THEN** both anchors resolve to that function with their own requirement ID, step, and description

#### Scenario: Ignore described anchor text in strings
Verification-ID: scn.tsanchors.f39ae9632175
- **WHEN** a TypeScript string contains an ordered or described anchor and a comment contains the same syntax before a declaration
- **THEN** only the comment produces an anchor

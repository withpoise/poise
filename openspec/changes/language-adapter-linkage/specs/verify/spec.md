<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Resolve anchors to declarations
Verification-ID: req.verify.43d1d0d9f883

The verifier SHALL find `@implements` and `@verifies` annotations in consumer sources through the language adapter that handles each file, as the `language-adapters` capability defines, and bind each one to the declaration or named test that the adapter reports it annotates. A file whose extension no enabled language adapter handles SHALL NOT be read for anchors.

#### Scenario: Bind anchors to adjacent TypeScript declarations
Verification-ID: scn.verify.36f0ef1f337f

- **WHEN** an `@implements` comment precedes a TypeScript function and an `@verifies` comment precedes a named test
- **THEN** the anchors resolve to that function name and that test title

#### Scenario: Bind anchors in JavaScript sources
Verification-ID: scn.verify.c853db214ee5

- **WHEN** an `@implements` comment precedes a function in a `.js` file and an `@verifies` comment precedes a named test in a `.test.mjs` file
- **THEN** the anchors resolve to that function name and that test title

#### Scenario: Ignore unsupported consumer languages
Verification-ID: scn.verify.0d43596abe4a

- **WHEN** an annotation appears in a Python or other source file whose extension no enabled language adapter handles
- **THEN** the verifier records no anchor for it

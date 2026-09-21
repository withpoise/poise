<!-- stele: spec v1 -->
# implementation-flow Specification

## Purpose
Expose a readable, ordered path through a requirement's implementation while keeping code structure outside the product specification and correctness in executable evidence.

## Requirements

### Requirement: Annotate an implementation flow
Verification-ID: req.implementationflow.5d7322a38baf
An `@implements` anchor MAY append `.<step>` immediately after its requirement ID, where `step` is a positive base-10 integer without a leading zero, and MAY append a whitespace-separated description on the same logical comment line. Stele SHALL retain the canonical requirement ID separately from the optional step and trimmed description. An unnumbered `@implements <requirement-id>` anchor and an anchor without a description SHALL remain valid. A numeric-looking suffix that is zero, has a leading zero, is signed, or is followed by another identity segment SHALL be reported as `ANCHOR_FLOW_INVALID` rather than silently treated as an unnumbered anchor.

A `@verifies <evidence-id>` anchor MAY append a whitespace-separated description. Its existing evidence suffix, including the optional same-level ordinal such as `.unit.2`, SHALL remain part of the evidence ID and SHALL NOT be interpreted as an implementation step.

#### Scenario: Read an ordered implementation flow
Verification-ID: scn.implementationflow.33bebf21ad25
- **WHEN** three declarations carry `@implements req.checkout.123456789abc.1 Validate basket`, `.2 Reserve inventory`, and `.3 Authorize payment`
- **THEN** all three anchors name `req.checkout.123456789abc`, with steps 1, 2, and 3 and the three descriptions

#### Scenario: Keep compatible anchors
Verification-ID: scn.implementationflow.ab225370e27e
- **WHEN** code carries an unnumbered `@implements req.checkout.123456789abc` anchor and a test carries `@verifies scn.checkout.abcdef012345.unit`
- **THEN** both anchors are read exactly as before, with no step and no description

#### Scenario: Describe an unnumbered implementation and evidence
Verification-ID: scn.implementationflow.c63091031885
- **WHEN** an unnumbered implementation anchor ends with `Coordinates checkout` and an evidence anchor ends with `Covers the declined-card case`
- **THEN** Stele retains both descriptions without changing either canonical identity

#### Scenario: Reject an ambiguous step suffix
Verification-ID: scn.implementationflow.1f06b4fc2efd
- **WHEN** implementation anchors append `.0`, `.01`, `.-1`, or `.2.extra` to a requirement ID
- **THEN** Stele reports `ANCHOR_FLOW_INVALID` at each anchor and does not reinterpret it as an unnumbered implementation anchor

### Requirement: Group implementation flow contributors
Verification-ID: req.implementationflow.ac370b30e307
For each requirement, Stele SHALL group numbered implementation anchors by ascending step. Every anchor in a step SHALL remain a distinct contributor with its location, declaration selector, and optional description. Reusing a step number in another file or declaration SHALL add a contributor to that step and SHALL NOT be an identity collision. Unnumbered anchors SHALL remain separate implementation locations outside the ordered steps.

One declaration MAY carry anchors for several requirements. Stele SHALL index every distinct physical anchor independently. The derived implementation-flow view SHALL emit an exact duplicate contributor on the same declaration only once, while legacy physical anchor arrays retain their existing behavior. Missing step numbers, repeated step numbers, and different descriptions within one step SHALL NOT fail linkage, execution, or the overall verdict.

#### Scenario: Combine several declarations in one step
Verification-ID: scn.implementationflow.00ecab045bb3
- **WHEN** a service and repository declaration both carry step 2 for the same requirement with different descriptions
- **THEN** the implementation flow contains one step 2 with both contributors in deterministic path-and-line order

#### Scenario: Link one declaration to several requirements
Verification-ID: scn.implementationflow.eeffffa1db0a
- **WHEN** one declaration has stacked ordered anchors for two different requirement IDs
- **THEN** it appears independently in both requirements' flows without an ID collision

#### Scenario: Leave numbering advisory
Verification-ID: scn.implementationflow.6a2ec64cc38c
- **WHEN** a requirement has steps 1 and 3, and two declarations share step 3
- **THEN** linkage can pass, the flow shows both numbered steps and both step-3 contributors, and Stele emits no missing-step or duplicate-step failure

### Requirement: Keep implementation narrative separate from proof
Verification-ID: req.implementationflow.f754a2504900
Implementation steps and descriptions SHALL be review and navigation metadata. They SHALL NOT create requirements, scenarios, evidence entries, approvals, or test selections; SHALL NOT change whether an `@implements` anchor satisfies requirement linkage; and SHALL NOT alter a behavioral execution outcome. Changing an anchor's step or description SHALL update the index and review presentation like any source change, while the requirement and evidence identities remain stable.

#### Scenario: Do not turn steps into specification identities
Verification-ID: scn.implementationflow.85458f0dc457
- **WHEN** a numbered implementation anchor is the only code anchor for a requirement whose approved evidence tests pass
- **THEN** the requirement is implemented under its canonical requirement ID and no `.1` requirement or evidence identity exists

#### Scenario: Do not let narrative replace tests
Verification-ID: scn.implementationflow.ac2124c8f667
- **WHEN** every implementation step is present but one approved evidence entry has no resolvable test anchor
- **THEN** implementation linkage still fails for the missing behavioral evidence

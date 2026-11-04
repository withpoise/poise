<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Retain planned screens without designs
Verification-ID: req.designcoverage.ead23c685814

Stele SHALL retain inventory members without design references in coverage, mapping approvals and review snapshots. Each applicable variant SHALL be missing-required or missing-optional according to policy. Required gaps SHALL emit UI_DESIGN_MISSING. The review host SHALL report invalid UI plan fields instead of returning an empty successful review.

#### Scenario: Review a wholly undesigned member
Verification-ID: scn.designcoverage.e445097a5d17

- **WHEN** a screen is planned with an empty design reference
- **THEN** it remains visible as missing in each applicable variant according to scope policy

#### Scenario: Explain an invalid UI plan
Verification-ID: scn.designcoverage.ea83cb60ee6a

- **WHEN** a UI plan has an invalid design.digest or unsupported version
- **THEN** the review host returns the plan diagnostic instead of a successful empty review

<!-- stele: spec v1; targets: ios, android -->
## ADDED Requirements

### Requirement: Share a list
Verification-ID: req.share.7a8b9c0d1e2f

The app SHALL share a list as plain text.

#### Scenario: Share text contains every item
Verification-ID: scn.share.8b9c0d1e2f3a

- **WHEN** the user shares a list with three items
- **THEN** the shared text lists the three items in order

#### Scenario: Share through the iOS share sheet
Verification-ID: scn.share.9c0d1e2f3a4b
Targets: ios

- **WHEN** the user taps Share
- **THEN** the system share sheet opens

<!-- stele: spec v1 -->
# safety Specification

## Purpose

Give riders tools to feel secure during a trip.

## Requirements

### Requirement: Open the safety center
Verification-ID: req.appsridersafety.8efe5abd338a

The rider app SHALL give a rider a safety center that is reachable from the account and from a running trip.

#### Scenario: Reach the safety center
Verification-ID: scn.appsridersafety.922b91c4854c

- **WHEN** a rider opens the safety center
- **THEN** the safety tools are listed

### Requirement: Manage emergency contacts
Verification-ID: req.appsridersafety.48ae3aaff1c7
Relies on: req.domainsafety.aecee982bdba (Keep emergency contacts)

The rider app SHALL let a rider keep a list of emergency contacts and call the emergency number.

#### Scenario: Call the emergency number
Verification-ID: scn.appsridersafety.5ff371d597d0

- **WHEN** a rider chooses to call the emergency number
- **THEN** the app opens the phone dialer with that number

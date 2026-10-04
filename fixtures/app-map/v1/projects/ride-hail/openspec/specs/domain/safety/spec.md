<!-- stele: spec v1 -->
# safety Specification

## Purpose

Sharing a live trip and reaching emergency contacts.

## Requirements

### Requirement: Share a live trip
Verification-ID: req.domainsafety.bf08d17a3246

A live trip SHALL be followable by a contact until the trip ends.

#### Scenario: Stop sharing at the end
Verification-ID: scn.domainsafety.675ad251c2e9

- **WHEN** a shared trip ends
- **THEN** the contact can no longer follow it

### Requirement: Keep emergency contacts
Verification-ID: req.domainsafety.aecee982bdba

A rider's emergency contacts SHALL be kept private to that rider.

#### Scenario: Keep contacts private
Verification-ID: scn.domainsafety.4cb376408b41

- **WHEN** a driver looks at a trip of a rider
- **THEN** the emergency contacts of that rider are not shown

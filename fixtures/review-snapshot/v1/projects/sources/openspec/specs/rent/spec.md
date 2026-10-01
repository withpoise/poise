<!-- stele: spec v2 -->
# rent Specification

## Purpose

Charge the rent of shared homes.

## Requirements

### Requirement: Charge rent
<!-- id: req.rent.1a2b3c4d5e6f -->
The system SHALL charge rent on the first day of each month.

#### Scenario: Charge on the first
<!-- id: scn.rent.2b3c4d5e6f7a -->
- **WHEN** a month starts
- **THEN** each home is charged its rent

<!-- stele: spec v2 -->
## ADDED Requirements

### Requirement: Split rent between tenants
<!-- id: req.rent.3c4d5e6f7a8b -->
<!-- source: legacy app/models/rent.rb#L1-L8 -->
The system SHALL split each month's rent equally between the tenants of a home.

#### Scenario: Split between two tenants
<!-- id: scn.rent.4d5e6f7a8b9c -->
<!-- source: legacy app/models/rent.rb#L10-L42 contradicts -->
- **WHEN** a rent of 1000.00 is split between two tenants
- **THEN** each tenant pays 500.00

#### Scenario: Round to the cent
<!-- id: scn.rent.5e6f7a8b9c0d -->
<!-- source: none assumption -->
- **WHEN** a rent of 1000.00 is split between three tenants
- **THEN** two tenants pay 333.33 and one pays 333.34

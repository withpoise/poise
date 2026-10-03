<!-- stele: spec v2 -->
## MODIFIED Requirements

### Requirement: Apply the surge to the fare
<!-- id: req.surge.3c4d5e6f7a8b -->
<!-- source: refactor time_band (lib/pricing/band.ts) -->
The system SHALL multiply the base fare of each trip by the surge of its pickup zone and time band.

#### Scenario: Multiply the fare
<!-- id: scn.surge.4d5e6f7a8b9c -->
<!-- source: legacy surge rule legacy:app/models/surge.rb#L10-L42 -->
- **WHEN** a trip with a base fare of 10.00 starts in a zone with a surge of 1.5
- **THEN** the rider pays 15.00

#### Scenario: Round to the cent
<!-- id: scn.surge.5e6f7a8b9c0d -->
- **WHEN** a trip with a base fare of 10.00 starts in a zone with a surge of 1.333
- **THEN** the rider pays 13.34

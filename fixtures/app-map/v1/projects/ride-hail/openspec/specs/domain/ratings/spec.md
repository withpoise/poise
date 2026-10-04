<!-- stele: spec v1 -->
# ratings Specification

## Purpose

What riders and drivers say about a finished trip.

## Requirements

### Requirement: Record a rating
Verification-ID: req.domainratings.b3259ad7f9b2

A rating SHALL belong to one finished trip and one author.

#### Scenario: Rate once
Verification-ID: scn.domainratings.538e8301f7b4

- **WHEN** a rider rates a trip twice
- **THEN** only the latest rating of that rider stays on the trip

### Requirement: Show a driver's rating
Verification-ID: req.domainratings.3d0c0b8936bf

A driver's rating SHALL be the average of the ratings of the driver's trips.

#### Scenario: Average the ratings
Verification-ID: scn.domainratings.3adbbf8a2f4d

- **WHEN** a driver has three rated trips
- **THEN** the driver's rating is the average of the three

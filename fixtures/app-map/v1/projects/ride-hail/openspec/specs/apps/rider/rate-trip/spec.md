<!-- stele: spec v1 -->
# rate-trip Specification

## Purpose

Let a rider look at a finished trip and rate the driver.

## Requirements

### Requirement: Rate a finished trip
Verification-ID: req.appsriderratetrip.1e44faf04ebb

The rider app SHALL let a rider rate the driver of a finished trip.

#### Scenario: Rate the driver
Verification-ID: scn.appsriderratetrip.b7876487765b

- **WHEN** a rider gives a rating after a trip
- **THEN** the rating is saved and the rider returns to the home screen

### Requirement: Show the trip outcome
Verification-ID: req.appsriderratetrip.518f530f955c

The rider app SHALL tell a rider when a trip has ended.

#### Scenario: Show a finished trip
Verification-ID: scn.appsriderratetrip.aa98a3a2d6a4

- **WHEN** a trip ends
- **THEN** the rider sees that the trip is complete and can open the rating

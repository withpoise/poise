<!-- stele: spec v1 -->
# trips Specification

## Purpose

The life of a trip from the request to its end.

## Requirements

### Requirement: Track the trip lifecycle
Verification-ID: req.domaintrips.42e4bd987426

A trip SHALL pass through requested, assigned, in progress, and completed, or end as cancelled.

#### Scenario: Complete a trip
Verification-ID: scn.domaintrips.9b2b99696356

- **WHEN** a driver completes an assigned trip
- **THEN** the trip is completed and no longer live

### Requirement: Keep the trip history
Verification-ID: req.domaintrips.65f23fecd125

A trip SHALL stay in the history of its rider and its driver after it ends.

#### Scenario: Find an ended trip
Verification-ID: scn.domaintrips.491dbaae96ea

- **WHEN** a trip has ended
- **THEN** the trip is listed in the history of the rider and of the driver

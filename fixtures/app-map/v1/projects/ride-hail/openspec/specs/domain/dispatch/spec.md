<!-- stele: spec v1 -->
# dispatch Specification

## Purpose

Matching trip requests with drivers.

## Requirements

### Requirement: Match a request with a driver
Verification-ID: req.domaindispatch.cb916af18e38

A trip request SHALL be offered to a nearby driver who is online.

#### Scenario: Offer a request
Verification-ID: scn.domaindispatch.6c129660aa7e

- **WHEN** a rider requests a trip and a driver A is online nearby
- **THEN** the request is offered to driver A

### Requirement: Reassign a trip
Verification-ID: req.domaindispatch.718b3d243c74

A trip SHALL be offered to another driver when its driver cannot continue.

#### Scenario: Move a stuck trip
Verification-ID: scn.domaindispatch.9e1f95337f25

- **WHEN** a stuck trip is reassigned
- **THEN** the new driver is shown on the trip and the old driver is released

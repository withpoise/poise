<!-- stele: spec v1 -->
# live-trips Specification

## Purpose

Let operators watch trips and hand stuck ones to another driver.

## Requirements

### Requirement: List live trips
Verification-ID: req.opsadminlivetrips.99b96e0522be

The operations admin SHALL list the live trips with their status and show a trip in detail.

#### Scenario: Open a live trip
Verification-ID: scn.opsadminlivetrips.22ab97fe3434

- **WHEN** an operator opens a trip from the board
- **THEN** the details of the trip are shown

### Requirement: Reassign a stuck trip
Verification-ID: req.opsadminlivetrips.c6a73e6e5df7
Relies on: req.domaindispatch.718b3d243c74 (Reassign a trip)

The operations admin SHALL let an operator reassign a stuck trip to another driver.

#### Scenario: Reassign to a driver
Verification-ID: scn.opsadminlivetrips.f46b4c69e850

- **WHEN** an operator reassigns a stuck trip to a driver C
- **THEN** the trip is offered to driver C and leaves the stuck list

<!-- stele: spec v1; targets: web, mobile -->
# book-ride Specification

## Purpose

Let a rider ask for a ride, keep the places they ride to, and follow the driver.

## Requirements

### Requirement: Book a ride
Verification-ID: req.appsriderbookride.aa5292b49211

The rider app SHALL let a rider choose a destination, pick a ride option, and confirm the pickup point.

#### Scenario: Choose a destination
Verification-ID: scn.appsriderbookride.fd42ff87c5a6

- **WHEN** a rider enters a destination A
- **THEN** the ride options for the trip from the pickup point to A are shown

#### Scenario: Confirm the pickup
Verification-ID: scn.appsriderbookride.f9ba361f84d2

- **WHEN** a rider confirms the pickup point
- **THEN** the app asks for a nearby driver and shows the driver as arriving

#### Scenario: Share the trip status
Verification-ID: scn.appsriderbookride.3c1e971f04d1
Targets: mobile

- **WHEN** a rider shares the trip from the driver screen
- **THEN** the phone's share sheet opens with a link to the live trip

### Requirement: Keep saved places
Verification-ID: req.appsriderbookride.6f82818e5b09

The rider app SHALL keep the places a rider rides to often.

#### Scenario: Save a place
Verification-ID: scn.appsriderbookride.07f312e88145

- **WHEN** a rider adds the place A to their saved places
- **THEN** the place A is offered when the rider chooses a destination

### Requirement: Notify the rider
Verification-ID: req.appsriderbookride.dc7095b0a3d4
Targets: mobile

The rider app SHALL notify a rider on the phone when the driver arrives.

#### Scenario: Notify when the driver arrives
Verification-ID: scn.appsriderbookride.cd7ab9bea0a4

- **WHEN** the driver reaches the pickup point
- **THEN** the phone shows a notification that opens the driver screen

<!-- stele: spec v1 -->
# follow-trip Specification

## Purpose

Show the rider where the driver is and let others follow the trip.

## Requirements

### Requirement: Follow the driver
Verification-ID: req.appsriderfollowtrip.66623c3cf18a

The rider app SHALL show the position of the driver and the time left until pickup.

#### Scenario: See the driver arrive
Verification-ID: scn.appsriderfollowtrip.8ba0a94feacd

- **WHEN** a driver is on the way to the pickup point
- **THEN** the rider sees the driver's position and the minutes until arrival

#### Scenario: Contact the driver
Verification-ID: scn.appsriderfollowtrip.dc6c8b631925

- **WHEN** a rider asks to contact the driver
- **THEN** the app offers to open the phone dialer

### Requirement: Share a live trip
Verification-ID: req.appsriderfollowtrip.fad1a7a39d1c
Relies on: req.domainsafety.bf08d17a3246 (Share a live trip)

The rider app SHALL let a rider share a live trip with a contact.

#### Scenario: Share with a contact
Verification-ID: scn.appsriderfollowtrip.da726fe1db0d

- **WHEN** a rider shares the trip with a contact A
- **THEN** contact A can follow the trip until it ends

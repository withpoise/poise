<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Book a ride
Verification-ID: req.appsriderbookride.8fd1998affad

The rider app SHALL let a rider choose a destination, state accessibility needs, confirm the pickup point, and then pick a ride option.

#### Scenario: Choose a destination
Verification-ID: scn.appsriderbookride.c4ba084e34fb

- **WHEN** a rider enters a destination A
- **THEN** the app asks for the accessibility needs of the trip before it shows the pickup point

#### Scenario: Confirm the pickup
Verification-ID: scn.appsriderbookride.2d5ba663b694

- **WHEN** a rider confirms the pickup point
- **THEN** the ride options that fit the stated needs are shown, and a chosen option asks for a nearby driver

## ADDED Requirements

### Requirement: Record accessibility needs
Verification-ID: req.appsriderbookride.05a4b7a8d01e

The rider app SHALL let a rider state accessibility needs for a trip and SHALL pass them on to the trip request.

#### Scenario: State accessibility needs
Verification-ID: scn.appsriderbookride.0773412f85ab

- **WHEN** a rider selects the need A and continues
- **THEN** the trip request carries the need A and only fitting ride options are offered

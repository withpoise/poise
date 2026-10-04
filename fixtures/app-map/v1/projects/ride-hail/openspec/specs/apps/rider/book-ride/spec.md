<!-- stele: spec v1 -->
# book-ride Specification

## Purpose

Let a rider ask for a ride and confirm where it starts.

## Requirements

### Requirement: Book a ride
Verification-ID: req.appsriderbookride.8fd1998affad

The rider app SHALL let a rider choose a destination, pick a ride option, and confirm the pickup point.

#### Scenario: Choose a destination
Verification-ID: scn.appsriderbookride.c4ba084e34fb

- **WHEN** a rider enters a destination A
- **THEN** the ride options for the trip from the pickup point to A are shown

#### Scenario: Confirm the pickup
Verification-ID: scn.appsriderbookride.2d5ba663b694

- **WHEN** a rider confirms the pickup point
- **THEN** the app asks for a nearby driver and shows the driver as arriving

### Requirement: Cancel before pickup
Verification-ID: req.appsriderbookride.dd5860efa9c1

The rider app SHALL let a rider cancel a ride until the driver has arrived.

#### Scenario: Cancel a ride request
Verification-ID: scn.appsriderbookride.59e0047dd655

- **WHEN** a rider cancels a ride before the driver arrives and confirms the cancellation
- **THEN** the request ends and the rider returns to the home screen

<!-- stele: spec v1 -->
# trip-history Specification

## Purpose

Let a rider look back at past trips.

## Requirements

### Requirement: List past trips
Verification-ID: req.appsridertriphistory.3dcf19a4a397

The rider app SHALL list the past trips of a rider, newest first.

#### Scenario: Open the trip history
Verification-ID: scn.appsridertriphistory.a07ec338d4cb

- **WHEN** a rider opens the history tab
- **THEN** the past trips are listed, newest first

### Requirement: Show a past trip
Verification-ID: req.appsridertriphistory.73077f60af63

The rider app SHALL show the route and the driver of a past trip.

#### Scenario: Open a past trip
Verification-ID: scn.appsridertriphistory.a8471e84f689

- **WHEN** a rider opens a trip from the history
- **THEN** the route and the driver of that trip are shown

<!-- stele: spec v1; targets: web, mobile -->
# trip-receipts Specification

## Purpose

Give a rider a record of a finished trip.

## Requirements

### Requirement: Show a trip receipt
Verification-ID: req.appsridertripreceipts.0f914d2abc42
Targets: web

The rider web app SHALL show a printable receipt for a finished trip.

#### Scenario: View a receipt after the trip
Verification-ID: scn.appsridertripreceipts.5a16a203336d

- **WHEN** a rider opens a finished trip
- **THEN** the fare, the tip, and the total are shown and the receipt can be printed

<!-- stele: spec v1 -->
# availability Specification

## Purpose

Let a driver go online and offline.

## Requirements

### Requirement: Go online and offline
Verification-ID: req.appsdriveravailability.d18429a840e7
Relies on: req.domaindriveronboarding.a686d0553e0e (Verify before going online)

The driver app SHALL let a verified driver go online to receive trip requests and go offline again.

#### Scenario: Go online
Verification-ID: scn.appsdriveravailability.84b743a733e3

- **WHEN** a verified driver goes online
- **THEN** trip requests can reach the driver

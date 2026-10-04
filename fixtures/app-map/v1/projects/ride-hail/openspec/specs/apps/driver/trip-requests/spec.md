<!-- stele: spec v1 -->
# trip-requests Specification

## Purpose

Offer trip requests to a driver and carry an accepted trip to its end.

## Requirements

### Requirement: Receive a trip request
Verification-ID: req.appsdrivertriprequests.6a3ba479ad06

The driver app SHALL show a trip request with its pickup and let a driver accept or decline it.

#### Scenario: Accept a request
Verification-ID: scn.appsdrivertriprequests.1d3f3d4c57c4

- **WHEN** a driver accepts a trip request
- **THEN** the app navigates to the pickup point

#### Scenario: Decline a request
Verification-ID: scn.appsdrivertriprequests.74bd1a9445f6

- **WHEN** a driver declines a trip request
- **THEN** the request goes to another driver

### Requirement: Complete an accepted trip
Verification-ID: req.appsdrivertriprequests.ec7722a08870

The driver app SHALL guide a driver from the pickup to the end of the trip and show a summary.

#### Scenario: Finish a trip
Verification-ID: scn.appsdrivertriprequests.9d380fa329cd

- **WHEN** a driver completes a trip
- **THEN** the trip summary is shown and the driver can go back online

<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Receive a trip request
Verification-ID: req.appsdrivertriprequests.6a3ba479ad06

The driver app SHALL show a trip request with its pickup and the accessibility needs of the trip, and let a driver accept or decline it.

#### Scenario: Accept a request
Verification-ID: scn.appsdrivertriprequests.1d3f3d4c57c4

- **WHEN** a driver accepts a trip request that states the need A
- **THEN** the app navigates to the pickup point and keeps the need A visible

#### Scenario: Decline a request
Verification-ID: scn.appsdrivertriprequests.74bd1a9445f6

- **WHEN** a driver declines a trip request
- **THEN** the request goes to another driver

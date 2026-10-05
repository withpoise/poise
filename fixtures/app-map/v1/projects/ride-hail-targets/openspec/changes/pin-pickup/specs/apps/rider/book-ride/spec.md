<!-- stele: spec v1; targets: web, mobile -->
## ADDED Requirements

### Requirement: Set the pickup with a pin
Verification-ID: req.appsriderbookride.dc66cc224b28
Targets: mobile

The rider mobile app SHALL let a rider set the pickup point by placing a pin on a map.

#### Scenario: Drop a pin on the map
Verification-ID: scn.appsriderbookride.6081b998115a

- **WHEN** a rider chooses Set on map and drags the pin to the door
- **THEN** the pickup point is the pin's place and the rider continues to the pickup confirmation

<!-- stele: spec v2 -->
## ADDED Requirements

### Requirement: First-party release repository ownership
<!-- id: req.repositoryownership.6e365191024b -->
The build SHALL accept committed first-party language and review renderer release pins only for stele-build/stele-languages and stele-build/stele-ui respectively. Pinned versions, asset digests and package identities SHALL remain unchanged by the repository transfer.

#### Scenario: Validate release repository owners
<!-- id: scn.repositoryownership.5b5d31315bbd -->
- **WHEN** the build validates a first-party release pin
- **THEN** it accepts the committed pin and rejects a pin naming a different repository owner

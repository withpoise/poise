<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Explain unresolved evidence discovery
Verification-ID: req.discoverydiagnostic.a17539da9ec1

For unresolved approved evidence in implementation verification, Stele SHALL retain LINK_EVIDENCE_MISSING and explain whether a candidate file was not discovered or was discovered without a resolvable matching test anchor. Candidate paths SHALL come from advisory placement file paths or literal evidence annotations in enabled-adapter source files within the project. Each explanation SHALL name its candidate path and an actionable fix. These hints SHALL NOT resolve evidence or change proposal verification, target selection, or successful linkage.

#### Scenario: Evidence file lies outside discovery roots
Verification-ID: scn.discoverydiagnostic.0722a5ce970a
- **WHEN** unresolved evidence names an existing adapter-supported file outside configured discovery folders
- **THEN** the missing evidence message names the file, says it was not discovered, and suggests a runner folder or target scan root

#### Scenario: Adapter or anchor is missing
Verification-ID: scn.discoverydiagnostic.356fbd311ce9
- **WHEN** a candidate file has no enabled adapter, is missing, or was discovered without a resolvable matching test anchor
- **THEN** the message distinguishes that state and suggests the corresponding adapter, path, or test annotation fix

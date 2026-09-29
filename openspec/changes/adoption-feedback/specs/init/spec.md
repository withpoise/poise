<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Omit an empty default change
Verification-ID: req.init.266aa6bd94bd

`stele init` without `--change` SHALL write `stele.config.json` without a `change` field, instead of an empty string.

#### Scenario: Write a configuration without a change
Verification-ID: scn.init.f14457cb5d02

- **WHEN** `stele init` runs without `--change` in a project without `stele.config.json`
- **THEN** the written configuration has `schemaVersion` and `adapter` and no `change` field

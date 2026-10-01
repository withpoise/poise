<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show sources and lineage in review snapshots
Verification-ID: req.reviewservice.6239c18314cc

Plan-phase and implementation-phase review snapshots of a change SHALL carry the change's change-level references as `changeSources`, and every requirement and scenario SHALL carry its own references as `sources`, in the form the project snapshot gives references. A review of the current specifications, or of a file, requirement, or scenario of them, SHALL give each requirement and scenario the `lineage` and `pending` that the project snapshot gives it. A snapshot that shows any reference SHALL carry `sourceEntries`: one entry for each source and locator it shows, ordered by source name and then locator, with the lock's title, URL, version, digest, excerpt and whether it was cut, resolution time, and drift including the observed excerpt.

A reference without a lock entry SHALL produce an attention item of class `missing` with reason code `source-unresolved`, and a reference whose entry has drift an item of class `staleness` with reason code `source-drift`, pointing to the requirement or scenario that holds the reference, or to the change for a change-level reference. A scenario-focused review SHALL keep the change's `changeSources` and the entries and items of the references within its focus. These fields SHALL be absent when empty, SHALL be part of the content that the snapshot digest covers, and SHALL never enter an approval digest.

#### Scenario: Review a change with its sources
Verification-ID: scn.reviewservice.820c891748e3

- **WHEN** a plan-phase review is composed for a change whose proposal references a Notion page whose entry has `changed` drift, and one of whose scenarios references a legacy range without a lock entry
- **THEN** the snapshot's `changeSources` holds the Notion reference, the scenario's `sources` holds the legacy reference, `sourceEntries` holds the Notion entry with its recorded and observed excerpts, the attention list holds a `source-unresolved` item for the scenario among the missing items and a `source-drift` item for the change among the staleness items, and a review focused on that scenario keeps `changeSources`, the Notion entry, and both items

#### Scenario: Review the current specifications with their lineage
Verification-ID: scn.reviewservice.b0294f873ba8

- **WHEN** an implementation-phase review of the current specifications is composed for a capability whose requirement was added by an archived change whose proposal references a Linear issue
- **THEN** the requirement's `lineage` equals the one the project snapshot gives it, and `sourceEntries` holds the Linear issue's entry with its excerpt

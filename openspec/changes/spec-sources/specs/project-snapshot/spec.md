<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Trace the lineage of current requirements and scenarios
Verification-ID: req.projectsnapshot.cba5f5edb9e9

The project snapshot SHALL give every current requirement and scenario its lineage: the archived changes that shaped it, derived only from the delta specs of the archived changes under `openspec/changes/archive/`, read in ascending order of their archive folder names, and never from Git history. Stele SHALL follow each requirement by its Verification-ID, and through a `RENAMED` pair without a requirement block by the title the requirement had after the earlier archived changes, so a renamed requirement keeps its lineage.

A requirement's `lineage` SHALL list, in archive order, every archived change that declares it under `ADDED` (kind `added`), under `MODIFIED` (kind `modified`), or only in a `RENAMED` pair (kind `renamed`), with the change ID, the archive folder as `archivedAs`, the archive date, the kind, `renamedFrom` with the earlier title when the change renamed it, and the change's resolved change-level references as `sources`. A scenario's `lineage` SHALL list the archived changes that declare it for the first time (kind `added`) or with a title or text that differs from the latest earlier declaration (kind `modified`), in the same form. A requirement or scenario SHALL also carry `pending`: the active changes that modify or rename it, or remove its requirement, in change ID order, each with its change ID, the kind `modified`, `renamed`, or `removed`, and its resolved change-level references. An archived change whose delta specs cannot be read SHALL contribute no lineage without making the snapshot fail. `lineage` and `pending` SHALL be absent when empty, and the snapshot digest SHALL cover them.

#### Scenario: Trace a requirement through two archived changes
Verification-ID: scn.projectsnapshot.069e6635f50b

- **WHEN** archived change `rent-split` adds a requirement with scenarios `S1` and `S2`, and the later archived change `rent-rounding` modifies the requirement, changes the text of `S2`, adds `S3`, and keeps `S1` unchanged, and each proposal has one change-level reference
- **THEN** the requirement's lineage is `rent-split` `added` then `rent-rounding` `modified`, each with its folder, date, and resolved reference, `S1` lists only `rent-split`, `S2` lists `rent-split` `added` and `rent-rounding` `modified`, and `S3` lists only `rent-rounding` `added`

#### Scenario: Keep the lineage of a renamed requirement
Verification-ID: scn.projectsnapshot.f0ba740e560f

- **WHEN** archived change `A` adds a requirement, archived change `B` renames it with a `RENAMED` pair and no requirement block, and archived change `C` modifies it under its new title
- **THEN** the current requirement's lineage is `A` `added`, `B` `renamed` with `renamedFrom` naming the first title, and `C` `modified`

#### Scenario: List active changes as pending
Verification-ID: scn.projectsnapshot.99447ecece53

- **WHEN** active change `D`, whose proposal has one reference, modifies a current requirement with a lineage, and active change `E` removes another current requirement
- **THEN** the first requirement's lineage lists only archived changes and its `pending` lists `D` `modified` with its resolved reference, and the second requirement's `pending` lists `E` `removed`

### Requirement: Show the resolved sources of current requirements and scenarios
Verification-ID: req.projectsnapshot.81dd0068cc8e

Every current requirement and scenario of the project snapshot SHALL carry `sources`: its own references in line order. Each reference, and each reference in `lineage` and `pending`, SHALL carry its source, its locator unless the source is `none`, its relation, and from the lock its title, URL, version, and digest, `resolved: false` when the lock has no entry for it, and its `drift` status and observation time when the entry has drift. The project snapshot SHALL carry no excerpt text; the review snapshot carries it.

The complete snapshot SHALL carry `sourceCoverage`: one entry per configured source in name order, with its adapter kind and, for a Git source, its revision, listing every locator the project references in byte order with its title, URL, digest, drift status, and whether it is resolved, and what references it: each requirement or scenario by ID with its scope, each change by ID, and whether the change is active or archived. An outline or capability page SHALL omit `sourceCoverage`, and the digest of the complete snapshot SHALL cover it. Every lock entry with drift that a reference in use points to SHALL produce one project attention item of class `staleness` with reason code `source-drift`, scoped to the current specifications or to the active change that holds the reference, and pointing to the requirement, scenario, or change that holds it, or for a reference of an archived change's proposal to the current requirements whose lineage names that change. Source drift SHALL be a warning for people only: it SHALL NOT be a failure, and SHALL NOT change any verdict or lifecycle stage. Every field SHALL be absent when the project has no references.

#### Scenario: Show an archived change's sources on the current specification
Verification-ID: scn.projectsnapshot.3299dedcca61

- **WHEN** an active change, whose proposal's `## Sources` section references a Linear issue and a Notion page and whose added scenario references `legacy app/models/rent.rb#L10-L42 contradicts`, is resolved, archived with `stele archive`, and `stele project --json` runs
- **THEN** the current requirement's lineage names the archived change, its folder, date, and both proposal references with their titles and URLs from the lock, and the scenario's `sources` lists the legacy reference with relation `contradicts`, its title, and its digest, without any excerpt text

#### Scenario: Cover the referenced locators of each source
Verification-ID: scn.projectsnapshot.1a639227cfcf

- **WHEN** two current requirements reference different ranges of `app/models/rent.rb` in the `legacy` source, an archived change's proposal references a Notion page whose entry has `changed` drift, and an active change's scenario references a Notion page without a lock entry
- **THEN** `sourceCoverage` lists `legacy` with its revision and both locators with the requirement that references each, and `notion` with the drifted page referenced by the archived change and the unresolved page referenced by the scenario, the project attention lists one `source-drift` item of class `staleness` for the drifted page, pointing to the current requirements whose lineage names the archived change, while no stage or verdict changes, and an outline composed from the same state has no `sourceCoverage`, the same attention, and the same digest

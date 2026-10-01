<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Project a change's specification changes
Verification-ID: req.reviewservice.4f2991310ce4

A review snapshot of a change SHALL carry, in both phases, `specChanges`: one entry per capability the change's delta specifications touch, in delta file order, as `{ "capability", "requirements" }`. Each requirement SHALL be `{ "id", "title", "kind", "before", "after", "renamedFrom" }`, in delta file order within its capability, where:

- `kind` is `added` for a requirement under `## ADDED Requirements`, `modified` for one under `## MODIFIED Requirements`, `removed` for one under `## REMOVED Requirements`, and `renamed` for one under `## RENAMED Requirements`, which also covers a modification of the renamed requirement in the same change;
- `before` is the requirement's Markdown block, from its heading through its last scenario, in the current specification of the snapshot's saved state, present for every kind except `added`;
- `after` is the requirement's Markdown block in the delta specification, present for `added`, `modified`, and a `renamed` requirement the change also declares;
- `renamedFrom` is the previous name of a `renamed` requirement;
- `id` is the requirement's Verification-ID, from the delta or, for removed behaviour, from the current specification.

Removed behaviour SHALL always be present with its baseline text, including its scenarios. A delta that names no current requirement SHALL keep its entry without `before`. The projection SHALL be computed by core only, SHALL be part of the snapshot digest, and SHALL be the same for a focused selection as for the whole change. A snapshot of the current specifications SHALL have no `specChanges`. The field is optional, so `schemaVersion` stays `1`.

#### Scenario: Show added and modified requirements with their baseline
Verification-ID: scn.reviewservice.ef8d65aa6641

- **WHEN** a change adds one requirement and modifies another, and its plan and implementation reviews are composed
- **THEN** both snapshots list the added requirement with `after` only and the modified one with `before` from the current specification and `after` from the delta, and editing the current text of the modified requirement changes the snapshot digest

#### Scenario: Keep removed behaviour visible
Verification-ID: scn.reviewservice.4620bf2829c0

- **WHEN** a change removes a requirement that has two scenarios
- **THEN** `specChanges` lists it as `removed` with the current Verification-ID and a `before` block holding the requirement and both scenarios, and no `after`

#### Scenario: Show a renamed requirement
Verification-ID: scn.reviewservice.035f5d2186ed

- **WHEN** a change renames a requirement and modifies it under its new name
- **THEN** `specChanges` lists one `renamed` entry with the new title, `renamedFrom` the old name, `before` from the current specification, and `after` from the delta

#### Scenario: Leave the current specifications without specification changes
Verification-ID: scn.reviewservice.91772b045396

- **WHEN** the review of the current specifications is composed
- **THEN** it has no `specChanges` and `schemaVersion` is `1`

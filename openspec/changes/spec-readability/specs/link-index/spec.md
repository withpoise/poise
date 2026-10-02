<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Export capability links
Verification-ID: req.linkindex.4887e612c684

The link index SHALL give every requirement that declares capability links, as the `spec-links` capability defines them, a `reliesOnCapabilities` list in line order, separate from its `reliesOn` list. Each entry SHALL carry the named `path` and a `status` of `linked` or `unknown`, resolved as verification resolves it. A `linked` entry SHALL also carry its `scope`, `specs` for a current capability or a planned folder and otherwise the change whose delta specs declare the capability; `planned: true` when it is a planned folder; and the target's `purpose` when it has one: for a capability, the text of the `## Purpose` section of its specification, or of the delta spec that adds it, and for a planned folder, the purpose that the project snapshot gives the folder. Plan-phase and implementation-phase review snapshots SHALL give each requirement the `reliesOnCapabilities` that the link index gives it, as part of the content that the snapshot digest covers. A requirement without capability links SHALL have no `reliesOnCapabilities` field, and `--target` SHALL NOT narrow the list. A project without capability links SHALL produce the same index and review snapshots as before this change.

#### Scenario: Index and review capability links
Verification-ID: scn.linkindex.3ebb467f1072

- **WHEN** `stele index --change <change>` runs and a plan-phase review is composed for a change whose requirement relies on the current capability `domain/billing`, whose specification has a `## Purpose` section, on the planned folder `domain/loyalty`, whose README has a paragraph, and on the path `domain/unknown`, which nothing declares
- **THEN** the requirement's `reliesOnCapabilities` lists `domain/billing` as `linked` with scope `specs` and its purpose, `domain/loyalty` as `linked` and planned with its README purpose, and `domain/unknown` as `unknown` without scope or purpose, the requirement has no `reliesOn` field, and the review snapshot gives the requirement the same list

#### Scenario: Produce identical output without the new forms
Verification-ID: scn.linkindex.032df4365423

- **WHEN** `stele validate --specs --json`, `stele index --change <change>`, and an implementation-phase `stele review --change <change>` run on a fixture project without notes, capability links, or `Depends-On:` lines, whose outputs were recorded before this change
- **THEN** the outputs, including the review snapshot digest, match the recorded ones byte for byte apart from the Stele version

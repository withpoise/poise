<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show links between active changes
Verification-ID: req.linkindex.bea15a34a2f5

A `reliesOn` entry of a change's requirement whose link resolves to another active change SHALL be `linked` with that change's ID as its `scope`, its capability path, title, and source location. The index of a change SHALL give each of its requirements a `reliedOnBy` entry for every requirement of another active change whose link names that requirement's ID and whose change does not itself declare the ID, with that change's ID as its `scope`, after the entries of the indexed scopes. Plan-phase and implementation-phase review snapshots of a change SHALL carry these entries as the index gives them, and SHALL carry `dependsOn` and `dependedOnBy`: the active changes the change depends on and that depend on it, as `Derive dependencies between active changes` defines dependencies, in ID order, each with its `changeId`, its lifecycle `stage` as the project snapshot derives it, its `links` (each link from a relying requirement to a relied-on requirement as `{ "requirement", "reliesOn" }`, ordered by the relying requirement and then the relied-on requirement), and `declared: true` when the relying change's `## Depends on` section names the other. These fields SHALL be absent when empty, so a project whose links stay within a change and the current specifications produces the same index and review snapshots as before.

#### Scenario: Index and review a dependency in both directions
Verification-ID: scn.linkindex.b1ce96f42277

- **WHEN** `stele index` runs for `admin-charges` and for `charges`, and plan-phase reviews of both are composed, where a requirement of `admin-charges` relies on a requirement that only `charges` declares and the proposal of `admin-charges` names `charges` in `## Depends on`
- **THEN** the `admin-charges` index lists the link as `linked` with scope `charges`, the `charges` index lists the `admin-charges` requirement in the relied-on requirement's `reliedOnBy` with scope `admin-charges`, the `admin-charges` review carries `dependsOn` with `charges`, its stage, the one link, and `declared: true`, and the `charges` review carries `dependedOnBy` with `admin-charges`, its stage, and the same link

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show links between active changes
Verification-ID: req.linkindex.bea15a34a2f5

A `reliesOn` entry of a change's requirement whose link resolves to another active change SHALL be `linked` with that change's ID as its `scope`, its capability path, title, and source location. The index of a change SHALL give each of its requirements a `reliedOnBy` entry for every requirement of another active change whose link names that requirement's ID and whose change does not itself declare the ID, with that change's ID as its `scope`, after the entries of the indexed scopes. Plan-phase and implementation-phase review snapshots of a change SHALL carry these entries as the index gives them, and SHALL carry `dependsOn` and `dependedOnBy`: the active changes the change depends on and that depend on it, as `Derive dependencies between active changes` defines dependencies, in ID order, each with its `changeId`, its lifecycle `stage` as the project snapshot derives it, its `links` (each link from a relying requirement to a relied-on requirement as `{ "requirement", "reliesOn" }`, ordered by the relying requirement and then the relied-on requirement), and `declared: true` when the relying change's `## Depends on` section names the other. These fields SHALL be absent when empty, so a project whose links stay within a change and the current specifications produces the same index and review snapshots as before.

#### Scenario: Index and review a dependency in both directions
Verification-ID: scn.linkindex.b1ce96f42277

- **WHEN** `stele index` runs for `downstream` and for `upstream`, and plan-phase reviews of both are composed, where a requirement of `downstream` relies on a requirement that only `upstream` declares and the proposal of `downstream` names `upstream` in `## Depends on`
- **THEN** the `downstream` index lists the link as `linked` with scope `upstream`, the `upstream` index lists the `downstream` requirement in the relied-on requirement's `reliedOnBy` with scope `downstream`, the `downstream` review carries `dependsOn` with `upstream`, its stage, the one link, and `declared: true`, and the `upstream` review carries `dependedOnBy` with `downstream`, its stage, and the same link

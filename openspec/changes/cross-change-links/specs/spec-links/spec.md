<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Resolve every link
Verification-ID: req.speclinks.aca53916780c
Stele SHALL resolve each link against the requirements that its scope declares. For the current specifications, these are the requirements under `openspec/specs`. For a change, Stele SHALL resolve a link in three layers, using a layer only when the layers before it do not declare the ID: first the change's own requirements, then every current requirement that the change does not remove, and then the requirements that the delta specs of every other active change declare. A link to a requirement that the change modifies therefore resolves to the change's version. A link that exactly one other active change declares SHALL resolve to that change's requirement, whose scope is that change's ID. Links MAY cross capabilities, including nested capability paths such as `domain/billing` and `community/rents`, and MAY cross targets: a requirement of a targeted specification may rely on a requirement of an untargeted or differently targeted specification, and Stele SHALL NOT compare their targets. Links MAY form cycles between different requirements. Verification SHALL report:

- `SPEC_LINK_UNKNOWN` as an error for a link whose ID no requirement of the scope's layers declares, naming the ID, the file, and the line; for the current specifications, when only an active change declares the ID, the message SHALL name that change;
- `SPEC_LINK_AMBIGUOUS` as an error for a link of a change whose ID neither the change nor the current requirements it keeps declare and that more than one other active change declares, naming the ID, the file, the line, and those changes in ID order;
- `SPEC_LINK_TITLE_STALE` as a warning for a link whose title differs from the relied-on requirement's title after trimming surrounding whitespace, naming the current title, also when the relied-on requirement is another active change's.

Link findings SHALL be specification findings, so `--target` never hides them.

#### Scenario: Resolve links across capabilities and targets
Verification-ID: scn.speclinks.09272a05a3d6
- **WHEN** a requirement of `community/rents`, whose specification declares `targets: community, admin`, relies on a requirement of the untargeted `domain/billing` specification, and two requirements of `domain/cash-accounts` rely on each other
- **THEN** every link resolves to its requirement with the requirement's capability path, and verification reports no link diagnostic

#### Scenario: Report a dangling link
Verification-ID: scn.speclinks.99b0f34c27a6
- **WHEN** a change's requirement relies on an ID that nothing under `openspec/` declares, and a current requirement relies on an ID that only an active change declares, and the change and the current specifications are verified
- **THEN** verification reports `SPEC_LINK_UNKNOWN` for both links with their file and line, the second message names the change that declares the ID, and both verifications fail

#### Scenario: Warn about a stale link title
Verification-ID: scn.speclinks.4d59d0b0d9e8
- **WHEN** a link carries the title `Charge rent monthly` and the relied-on requirement is titled `Charge rent on the first day of the month`
- **THEN** verification reports `SPEC_LINK_TITLE_STALE` as a warning naming the current title, and the link still resolves

#### Scenario: Rely on a requirement another active change plans
Verification-ID: scn.speclinks.acd1e2f56d6d

- **WHEN** the active change `admin-charges` adds a requirement whose links name a requirement that only the active change `charges` adds, with a title that differs from it, and a current requirement, and then `charges` is archived
- **THEN** before the archive the first link resolves to the `charges` requirement with scope `charges` and a `SPEC_LINK_TITLE_STALE` warning, the second to the current requirement, and no `SPEC_LINK_UNKNOWN` is reported, and after the archive verification of `admin-charges` resolves the first link to the current specifications with scope `specs`, without an edit to `admin-charges`

#### Scenario: Report an ambiguous link
Verification-ID: scn.speclinks.eab918f717d5

- **WHEN** a change relies on an ID that neither it nor the current specifications declare and that the active changes `charges` and `pricing` both declare, and on an ID that the current specifications and `charges` both declare
- **THEN** verification reports `SPEC_LINK_AMBIGUOUS` for the first link naming `charges` and `pricing`, resolves the second to the current requirement, and fails

## ADDED Requirements

### Requirement: Derive dependencies between active changes
Verification-ID: req.speclinks.4365d8a8947d

An active change SHALL depend on another active change when a link of one of its requirements resolves to that change, and when its proposal's `## Depends on` section names it. Dependencies SHALL be computed from saved repository state on every run and never stored. The `## Depends on` section SHALL be the lines after a level-two heading whose text is exactly `Depends on`, up to the next level-one or level-two heading. Each line of the section that is a list item, `- ` or `* ` followed by a change name, optionally in backticks, SHALL name one change; other lines SHALL be prose. A named change that is active SHALL add a dependency; one whose archived folder `openspec/changes/archive/<date>-<name>` exists SHALL be satisfied and add nothing. Verification of the change SHALL report, naming `proposal.md` and the line:

- `CHANGE_DEPENDENCY_UNKNOWN` as a warning for an entry that names the change itself, or a change that is neither active nor archived.

Verification of a change that is part of a dependency cycle, a set of active changes each of which depends, directly or through others, on every other, SHALL report `CHANGE_DEPENDENCY_CYCLE` as a warning naming the members of the cycle in ID order. Dependency findings SHALL be specification findings, SHALL NOT fail verification, and SHALL NOT make an approval, evidence, or human review stale.

#### Scenario: Depend on a change through links and the proposal
Verification-ID: scn.speclinks.415b1de3106c

- **WHEN** a requirement of `admin-charges` relies on a requirement only `charges` declares, the proposal of `admin-charges` has a `## Depends on` section holding a prose line and the items `- pricing`, ``- `billing` ``, and `- vanished`, where `pricing` is active, `billing` is archived as `2026-01-01-billing`, and `vanished` is neither
- **THEN** `admin-charges` depends on `charges` through the link and on `pricing` as declared, nothing is added for `billing`, verification reports `CHANGE_DEPENDENCY_UNKNOWN` for the `vanished` line only, as a warning, and passes

#### Scenario: Warn about a dependency cycle
Verification-ID: scn.speclinks.a09cb5794ec0

- **WHEN** a requirement of `charges` relies on a requirement only `admin-charges` declares, and a requirement of `admin-charges` relies on a requirement only `charges` declares
- **THEN** verification of either change reports one `CHANGE_DEPENDENCY_CYCLE` warning naming `admin-charges` and `charges`, and passes

### Requirement: Report edits that affect other active changes
Verification-ID: req.speclinks.741a872d9f47

When a change modifies a current requirement, as `Report the impact of changing a relied-on requirement` defines it, Stele SHALL also report one `SPEC_LINK_UPSTREAM_CHANGED` warning for each requirement of another active change that relies on it and whose change does not itself declare it, at the modified requirement's heading, naming the relying requirement's ID, title, capability path, and change. When a change removes a current requirement, Stele SHALL report one `SPEC_LINK_REMOVED_ELSEWHERE` warning for each such requirement of another active change, at the line of the removed name, naming the same, because that change will fail with `SPEC_LINK_UNKNOWN` once this one is archived. The human report SHALL group these warnings under the requirement they concern. Neither warning SHALL fail verification or make an approval, evidence, or human review stale.

#### Scenario: Warn the upstream change about dependents elsewhere
Verification-ID: scn.speclinks.107add572ddc

- **WHEN** a requirement of the active change `admin-charges` relies on two current requirements of `domain/billing`, and the change `reprice` modifies the text of the first and removes the second
- **THEN** verification of `reprice` reports `SPEC_LINK_UPSTREAM_CHANGED` at the first requirement and `SPEC_LINK_REMOVED_ELSEWHERE` at the removed name, each naming the `admin-charges` requirement, its capability, and `admin-charges`, the report groups each under its requirement, and verification passes

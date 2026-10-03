<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show specification links and upstream impact in reviews
Verification-ID: req.reviewservice.173dddbaa6c2
Plan-phase and implementation-phase review snapshots SHALL give each requirement the `reliesOn` and `reliedOnBy` links that the link index gives it, including relying requirements outside the change with their capability paths. A requirement that the change modifies, as the `spec-links` capability defines it, SHALL carry an `impact` list of the current requirements that directly rely on it and that the change does not declare: exactly the requirements that `SPEC_LINK_UPSTREAM_CHANGED` names, in the same order. Each impact entry SHALL produce one attention item of class `pending-decision` with reason code `upstream-changed`, pointing to the modified requirement and explaining which requirement in which capability relies on it. A plan-phase snapshot SHALL show each relied-on requirement's capability path as the place its behavior is proven, and SHALL list only the evidence entries of the change's own scenarios, never entries for the relied-on requirement. These fields SHALL be absent when empty, and they SHALL be part of the content that the snapshot digest covers.

#### Scenario: Review a change that modifies a relied-on requirement
Verification-ID: scn.reviewservice.eb8639ec8e30
- **WHEN** a plan-phase and an implementation-phase review are composed for a change that modifies a `domain/billing` requirement that requirements of `community/rents` and `admin/rents` rely on
- **THEN** in both snapshots the billing requirement lists both relying requirements in `reliedOnBy` and in `impact`, the attention list holds two `upstream-changed` items of class `pending-decision` after every failure, staleness, and missing item, and a scenario-focused review of a billing scenario keeps both items

#### Scenario: Show where a relied-on rule is proven
Verification-ID: scn.reviewservice.587a3db90b0e
- **WHEN** a plan-phase review is composed for a change that adds a `community/rents` requirement relying on a current `domain/billing` requirement whose scenarios have archived evidence
- **THEN** the change's requirement lists the billing requirement in `reliesOn` with scope `specs` and capability path `domain/billing`, the plan lists no evidence entry for a billing scenario, and the snapshot has no `upstream-changed` item

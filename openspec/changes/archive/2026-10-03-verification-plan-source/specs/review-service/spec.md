<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Carry each scenario's verification plan in review snapshots
Verification-ID: req.reviewservice.405e5406809a

Every evidence entry of a review snapshot SHALL carry what a client needs to present it beside its scenario, read only from the scope's `linkage-plan.json` and the approval records the approval service wrote: its evidence ID, scenario, level, rationale, advisory placement, approval state, the approval record (approver, date, `via`, and revision when recorded) once one exists, and its target when the scenario's specification declares targets. This SHALL hold for plan-phase entries and for implementation-phase evidence alike, and every scenario SHALL list the IDs of its evidence in plan order. The target SHALL be omitted for an untargeted specification, and the approval record SHALL be omitted until one exists, so existing untargeted, unapproved output keeps its fields.

A verification table in `design.md` SHALL appear only as text of the design artifact. It SHALL NOT supply, override, or annotate any entry, approval state, or attention item. The snapshot schema version SHALL remain `1`; the fields are additive.

#### Scenario: Present planned evidence without a design table
Verification-ID: scn.reviewservice.0b0ea0e12cac
- **WHEN** a plan-phase review is requested for a change of a specification with targets `ios` and `android`, whose `design.md` has no verification table and whose plan has an approved `ios` unit entry and a pending `android` e2e entry for one scenario
- **THEN** the scenario lists both evidence IDs, and each entry carries its scenario, target, level, rationale, placement, and approval state, the approved entry also carries its approver, date, and `via`, and the pending entry is marked as a suggestion without an approval record

#### Scenario: Keep a historical design table as prose
Verification-ID: scn.reviewservice.d48d9f27b11d
- **WHEN** a change's `design.md` has a verification table that marks an entry approved at another level, while the plan lists that entry pending
- **THEN** the plan-phase snapshot shows the entry pending at the plan's level with a suggestion attention item, and the table appears only in the design artifact's text

#### Scenario: Carry the plan with implementation evidence
Verification-ID: scn.reviewservice.5a08b0bb34ed
- **WHEN** an implementation-phase review is requested for a scenario with an approved targeted evidence entry, and for a scenario of an untargeted specification with an unapproved entry
- **THEN** the targeted evidence carries its target, rationale, and approval record beside its linkage and execution states, and the untargeted evidence carries its rationale with neither a target nor an approval record

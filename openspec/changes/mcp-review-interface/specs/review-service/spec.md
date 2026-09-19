<!-- stele: spec v1 -->
## Purpose

Provide one transport-neutral, revision-bound model for inspecting Stele specifications, evidence, execution, and human review across command-line, editor, conversational, and web adapters.

## ADDED Requirements

### Requirement: Compose canonical review snapshots
Verification-ID: req.reviewservice.1f30a3764a54

Stele SHALL compose a versioned review snapshot for a change, specification file, requirement, or scenario from the canonical OpenSpec content, linkage plan, resolved anchors, stored execution evidence, source excerpts, and human review records. A snapshot SHALL separate readable titles and prose from stable IDs, keep verification-plan approval, linkage, execution, freshness, and human review as distinct states, include exact server-owned run targets, and order all collections deterministically. It SHALL carry a digest of the content and state that a reviewer is seeing.

Source excerpts SHALL follow the bounded excerpt and workspace-containment rules of the shared editor review model. Unavailable content SHALL remain visible with its reason rather than making the snapshot fail.

#### Scenario: Review a scenario with its evidence
Verification-ID: scn.reviewservice.7011d5e54483
- **WHEN** a scenario has a parent implementation, planned unit and end-to-end evidence, one resolved test, one unavailable test, and stored execution outcomes
- **THEN** its snapshot contains readable requirement and scenario content, separately labelled IDs, the requirement implementation, both evidence entries with independent approval and execution state, the available excerpt, the unavailable location and reason, exact run targets, human review state, and one snapshot digest

#### Scenario: Review an entire change
Verification-ID: scn.reviewservice.cea247479790
- **WHEN** a change review is requested
- **THEN** the snapshot contains every specification, requirement, and scenario in canonical order with aggregate state that never treats linkage, passing execution, or plan approval as human review

#### Scenario: Keep snapshot output deterministic
Verification-ID: scn.reviewservice.486326f92e9b
- **WHEN** the same saved repository state and request are composed twice
- **THEN** the canonical JSON and snapshot digest are identical and contain no response time or other volatile field

### Requirement: Expose review snapshots through the command line
Verification-ID: req.reviewservice.b53b819ebbfa

The `stele review` command SHALL print the canonical review snapshot as JSON for a selected change or the current specifications. It SHALL accept an optional specification path, requirement ID, or scenario ID and SHALL reject an unknown or ambiguous selection before returning partial data. `--output-file` SHALL write the same bytes that standard output would contain.

#### Scenario: Print a focused review snapshot
Verification-ID: scn.reviewservice.efb2f357ed0c
- **WHEN** `stele review --change checkout --scenario scn.checkout.example --json` runs for a declared scenario
- **THEN** standard output contains the canonical scenario review snapshot and the command exits with code `0`

#### Scenario: Reject an invalid review selection
Verification-ID: scn.reviewservice.9d4e8e9e51da
- **WHEN** `stele review` receives an identity outside the selected scope or a path outside the project
- **THEN** it returns no snapshot, names the invalid selection, and exits with code `2`

### Requirement: Record revision-bound human review decisions
Verification-ID: req.reviewservice.958a10cbb96e

Stele SHALL record a human review decision of `approved` or `changes-requested` for a change, specification file, requirement, or scenario. A record SHALL contain the scope, reviewer, date, decision, optional note, snapshot digest, and repository revision when available. Recording a decision SHALL require the exact current snapshot digest and SHALL fail without changing state if the supplied digest is stale.

Human review records SHALL be stored separately from linkage plans and execution evidence. A current change-level approval SHALL set the report's review stage to approved. Requirement, scenario, and specification decisions SHALL remain visible but SHALL NOT satisfy change-level review. Any reviewed input change SHALL make the affected decision stale. A `changes-requested` decision SHALL never change Stele's deterministic linkage, execution, or overall verification verdict.

#### Scenario: Approve the current change snapshot
Verification-ID: scn.reviewservice.ca2ce4c5180c
- **WHEN** a reviewer approves a change with its current snapshot digest
- **THEN** Stele records the reviewer and decision, a refreshed snapshot reports current human approval, and the verification report's review stage is approved at that revision

#### Scenario: Reject a stale decision
Verification-ID: scn.reviewservice.359322ee3081
- **WHEN** repository inputs change after a snapshot is displayed and the reviewer submits a decision with the earlier digest
- **THEN** Stele records nothing and returns a conflict with the new snapshot digest

#### Scenario: Request changes on a scenario
Verification-ID: scn.reviewservice.c2aca226a7c3
- **WHEN** a reviewer records `changes-requested` with a note for one scenario
- **THEN** the scenario snapshot shows that current decision and note while the change report remains not reviewed and its deterministic verdicts are unchanged

#### Scenario: Mark an approval stale after inputs change
Verification-ID: scn.reviewservice.8edfa7db35c4
- **WHEN** a change-level human approval exists and a reviewed specification, plan, implementation, test, or execution state changes
- **THEN** the next snapshot and report show the human review as stale and retain who made the earlier decision


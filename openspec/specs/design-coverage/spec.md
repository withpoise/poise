<!-- stele: spec v1 -->
# design-coverage Specification

## Purpose
Show, for every UI verification scope, which of its members have a design for each planned variant, whether a missing design matters, and how the implementation's captures compare, so design review happens in plan review and flows are reviewed as ordered journeys.

## Requirements

### Requirement: Declare per-variant designs in adapter inventories
Verification-ID: req.designcoverage.0b41bc7979f5

A `UiAdapterInventoryV1` member MAY carry a `designs` object that maps variant keys of that member to a *design cell declaration*. A declaration SHALL be exactly one of:

- a design reference with a `locator`, an optional `selector`, a `digest` `sha256:<64 lowercase hex>`, and an optional `thumbnail` media reference;
- a `notApplicable` reason: non-empty text saying why the variant needs no dedicated design.

A declaration SHALL name only a variant that the member itself lists in its `variants`. A design reference SHALL follow the reference rules of its scope's design provider: a `file` locator SHALL be a contained workspace path whose bytes match the digest when discovery stores the inventory, and a remote locator SHALL start with an allowed prefix of the scope's provider and carry no user information, credential-bearing query, or fragment. A thumbnail SHALL be an image media reference under `artifacts/ui/` within the configured `ui.limits`, whose bytes match its digest when discovery stores the inventory.

A malformed declaration SHALL make the inventory invalid, and an unsafe locator or thumbnail SHALL be reported as `UI_REFERENCE_UNSAFE`; in both cases discovery SHALL keep the previous inventories and record the failed refresh, as for any other invalid inventory.

The `designs` object without its thumbnails SHALL be part of the member's canonical fields, so adding, removing, or changing a design reference or reason changes the inventory digest. Thumbnails SHALL NOT be part of the inventory digest or of the member comparison, and the approved inventory snapshot SHALL be written without them. An inventory without `designs` SHALL stay valid and keep exactly the digest it had before this change.

#### Scenario: Keep inventories without designs unchanged
Verification-ID: scn.designcoverage.415140a7d4b9
- **WHEN** an adapter returns an inventory whose members have no `designs` object
- **THEN** discovery accepts it, its canonical form and inventory digest equal those computed by the previous release, and an existing approval of it stays current

#### Scenario: Reject a malformed design declaration
Verification-ID: scn.designcoverage.6466d97ff123
- **WHEN** a discovered member declares a design for a variant it does not list, declares both a locator and a `notApplicable` reason for one variant, names a `file` locator whose bytes differ from its digest, or names a thumbnail under `src/`
- **THEN** discovery reports the scope's refresh as failed naming the member, variant, and field, reports `UI_REFERENCE_UNSAFE` for the thumbnail, and keeps the previous current and approved inventories

#### Scenario: Keep thumbnails out of the inventory digest
Verification-ID: scn.designcoverage.f6612f525f2a
- **WHEN** a second discovery returns the same designs with thumbnails whose bytes and digests differ from the first discovery's thumbnails
- **THEN** the inventory digest and the member delta are unchanged, and the review shows the second discovery's thumbnails

### Requirement: Derive a design coverage matrix for every UI scope
Verification-ID: req.designcoverage.5fbdc4497a24

Stele SHALL derive a design coverage matrix for every selected UI scope from stored files only, without running an adapter or making a network request. The matrix SHALL use the scope's current inventory: the latest valid discovered inventory, or else the approved snapshot. Its columns SHALL be the scope's variants in plan order. Its rows SHALL be the inventory members in canonical order: a flow's checkpoints in ascending checkpoint order, or the screens, states, components, or stories of other scopes in key order.

Each cell SHALL have exactly one state:

- `not-applicable` when the member does not list the variant, or when its declaration for the variant is a `notApplicable` reason, which the cell SHALL carry;
- `present` when the member declares a design reference for the variant; the cell SHALL carry its locator, selector, and digest, and its thumbnail reference when one is stored;
- `missing-required` when the member lists the variant, declares nothing for it, and the variant's policy is `required`;
- `missing-optional` in the same case when the policy is `optional`.

A member's member-wide `design` reference SHALL make `present` every variant cell of that member that the member lists and declares nothing for, with the reference's path as the locator and its digest; a variant's own declaration SHALL take precedence over it. The scope's own design source SHALL NOT make a cell `present`. Each row SHALL carry the member's change against the approved snapshot, `added`, `moved` with its approved position, or `changed`, when there is one. Members of the approved snapshot that the current inventory lacks SHALL follow the current rows as `removed` rows without cells, in their approved order. The matrix SHALL carry the number of cells in each state.

A flow scope SHALL add one recording row after its checkpoint rows, with one cell per variant. The cell SHALL list the checkpoints whose `recording` capture the inventory plans for that variant, SHALL carry the scope's flow design source, and SHALL be `not-applicable` when no checkpoint plans a recording for that variant.

A scope without a current inventory SHALL carry no matrix and SHALL state that coverage is unavailable until discovery runs. Remote locators SHALL be shown as text and never fetched.

#### Scenario: Classify every cell of a component set
Verification-ID: scn.designcoverage.15e776814244
- **WHEN** a component-set scope plans `light`, `dark`, and `mobile`, and its inventory has a button that declares designs for `light` and `dark` and lists `mobile` without a declaration, a dialog that does not list `mobile`, and a field whose `dark` declaration is a `notApplicable` reason
- **THEN** the matrix has rows button, dialog, and field with columns `light`, `dark`, and `mobile`, the button's `mobile` cell is missing under the scope's policy, the dialog's `mobile` cell and the field's `dark` cell are `not-applicable` with the field's reason, every declared design cell is `present` with its locator, selector, and digest, and the state counts add up to nine cells

#### Scenario: Show a flow as an ordered checkpoint strip
Verification-ID: scn.designcoverage.85c7c73cef73
- **WHEN** a flow scope with variants `desktop` and `mobile` has an approved inventory of cart, address, payment, and confirmation checkpoints, and its current inventory moves payment before address, adds a review checkpoint, drops confirmation, and plans a `recording` capture for the last checkpoint in `desktop` only
- **THEN** the checkpoint rows follow the current order with payment marked `moved` with its approved position and review marked `added`, a `removed` confirmation row without cells follows them, and the recording row's `desktop` cell names the last checkpoint and the flow's design source while its `mobile` cell is `not-applicable`

#### Scenario: Report coverage as unavailable without an inventory
Verification-ID: scn.designcoverage.962e73d50ec5
- **WHEN** a UI scope has neither a discovered inventory nor an approved snapshot
- **THEN** the scope carries no matrix and says that coverage is unavailable until `stele ui discover` runs, and no design finding is reported for it

### Requirement: Declare whether a missing design is required
Verification-ID: req.designcoverage.b9137b924c6e

The optional `designCoverage` object of the `ui` section of `stele.config.json` SHALL accept only `missing`, with the value `required` or `optional`, and SHALL be decoded strictly like the rest of the section: an unknown field or value SHALL make every command exit with code `2` naming the field. A UI scope MAY carry a `designCoverage` object with an optional `missing` value and an optional `variants` object that maps the scope's variant keys to `required` or `optional`; an unknown field, value, or variant key SHALL be reported as `UI_PLAN_INVALID`.

A variant's policy SHALL be the scope's value for that variant, else the scope's `missing`, else the project's `missing`, else `optional`.

Each `missing-required` cell SHALL be reported as the error finding `UI_DESIGN_MISSING`, naming the scope, member, and variant, in both the proposal and the implementation stage. A `missing-optional` cell SHALL be shown in the matrix and SHALL NOT produce a finding, change a verdict, or change an exit code. A project and scopes that declare no policy SHALL get no design finding.

#### Scenario: Show optional gaps without failing
Verification-ID: scn.designcoverage.e91d41ace01d
- **WHEN** a project declares no design coverage policy and a scope's inventory lists a variant without a design declaration
- **THEN** the cell is `missing-optional`, verification reports no `UI_DESIGN_MISSING`, and the linkage verdict and exit code are those of the same project before this change

#### Scenario: Require designs with a per-variant exception
Verification-ID: scn.designcoverage.d723d99d08c2
- **WHEN** the project declares `missing` `required`, a scope overrides its `dark` variant as `optional`, and two members lack a declaration for `dark` while one lacks one for `light`
- **THEN** proposal and implementation verification report exactly one `UI_DESIGN_MISSING` error naming the scope, the member, and `light`, and both `dark` cells are `missing-optional`

#### Scenario: Reject an invalid coverage policy
Verification-ID: scn.designcoverage.8740b069c049
- **WHEN** `stele.config.json` sets `ui.designCoverage.missing` to `always`, or a scope's `designCoverage.variants` names a variant the scope does not plan
- **THEN** every command exits with code `2` naming `ui.designCoverage.missing` for the configuration, and verification reports `UI_PLAN_INVALID` naming the scope and the unknown variant for the plan

### Requirement: Approve designs as part of the UI mapping
Verification-ID: req.designcoverage.613b1f4c22b9

Design coverage SHALL be approved only through UI mapping approval. Because a member's design declarations are canonical inventory fields, the inventory digest that a mapping approval binds SHALL cover them. The mapping digest SHALL also cover a scope's `designCoverage` object when the scope declares one; a scope without one SHALL keep the mapping digest it had before this change. The project's policy SHALL NOT be part of any mapping digest.

The interactive review of `stele ui approve` SHALL show each selected scope's matrix: one line per row with one state per variant, the removed rows, and every `missing-required` cell. Viewing coverage, composing a review snapshot, recording a plan-phase human review decision, and approving verification-plan entries SHALL NOT create, refresh, or remove a UI approval.

#### Scenario: Make an approval stale when a design is added
Verification-ID: scn.designcoverage.2783f32b4f10
- **WHEN** a scope is approved and a later discovery adds a design reference for one of its members' `dark` variant
- **THEN** the inventory digest changes, the scope reports `UI_MAPPING_APPROVAL_STALE`, and `stele ui approve` shows that member's row with its `dark` cell `present` and the member marked `changed`

#### Scenario: Bind a declared scope policy to the mapping
Verification-ID: scn.designcoverage.f4e84b08fe64
- **WHEN** one approved scope gains a `designCoverage` object while another approved scope declares none and the project's policy changes from `optional` to `required`
- **THEN** the first scope reports `UI_MAPPING_APPROVAL_STALE`, and the second scope keeps its approval while its gaps become `missing-required`

### Requirement: Present design coverage in UI review and verification reports
Verification-ID: req.designcoverage.b1c072b65888

`stele ui show` SHALL show each scope's matrix in both phases, after the scope's inventory summary. With `--json`, `UiReviewV1` SHALL add the optional `designCoverage` object to each scope, carrying the policy per variant, the rows, the cells, the removed rows, the recording row of a flow, and the state counts, or the reason coverage is unavailable. The human output SHALL print one line per row with a mark and state for each variant, the flow's recording row, each removed row, and one line per `missing-required` cell with its scope, member, variant, and the policy that requires it.

- **Plan phase:** cells SHALL carry designs and no capture result.
- **Implementation phase:** each cell SHALL also carry the state of every required capture of its member and variant with its expected, actual, diff, and recording references, and the recording row's cells SHALL carry the state and recording reference of each recording capture they list. Capture states SHALL be those the UI verdict uses; a cell SHALL NOT change them.

The verification report's `ui` section SHALL add the same `designCoverage` object, without thumbnails, to each scope. A scope selection, member selection, or behavior selection SHALL narrow the matrix to the selected scopes and members. Without a UI plan, none of these fields SHALL appear.

#### Scenario: Show plan coverage before approval
Verification-ID: scn.designcoverage.8b6d6fac6613
- **WHEN** `stele ui show --change checkout --phase plan --json` runs for a pending flow scope and a pending component-set scope with discovered inventories
- **THEN** each scope's `designCoverage` lists its rows, cells, removed rows, and counts, the flow adds its recording row, no cell carries a capture result, and the human output prints one line per row and one line per `missing-required` cell

#### Scenario: Show capture verdicts per cell at implementation review
Verification-ID: scn.designcoverage.e08fcffddf7c
- **WHEN** `stele ui show --change checkout --phase implementation` runs after the payment checkpoint's `mobile` render mismatched, the other renders passed, and the flow's `desktop` recording passed
- **THEN** the payment `mobile` cell shows its present design and its `failed` render with the diff reference, the other cells show their `passed` renders, the recording row's `desktop` cell shows the `passed` recording with its reference, and the UI verdict is the one the captures alone produce

#### Scenario: Carry coverage in the verification report
Verification-ID: scn.designcoverage.ecabd908a0d8
- **WHEN** `stele verify --change checkout --json` runs for a scope with one `missing-required` and one `missing-optional` cell
- **THEN** the report's `ui` scope carries `designCoverage` with both cells and their states and no thumbnail, and its diagnostics contain one `UI_DESIGN_MISSING` error

### Requirement: Carry design coverage in review snapshots
Verification-ID: req.designcoverage.c9cfcfe19184

A `ReviewSnapshotV1` of a change or the current specifications whose scope has a UI plan SHALL carry the design coverage of its UI scopes as the optional `designCoverage` list of its `plan` body in the plan phase and of its `implementation` body in the implementation phase, in plan scope order, with the same scopes, rows, cells, and states as `UiReviewV1` for that phase. Implementation-phase cells SHALL carry capture states and references; plan-phase cells SHALL NOT. A snapshot's digest SHALL cover its coverage, and the snapshot schema version SHALL stay `1`.

Every `missing-required` cell SHALL add an attention item of class `missing` with the code `design-missing`, whose target has the kind `ui-design` and the identity `<ui-id>.<member-key>.<variant>` and names the first linked requirement and scenario of the scope. A `missing-optional` cell SHALL add no attention item.

A focused review SHALL keep the coverage of the scopes that link its selected scenario, that scenario's owning requirement, its selected requirement or any of that requirement's scenarios, or behavior in its selected specification file, and the attention items of those scopes. A snapshot whose scope has no UI plan SHALL contain no `designCoverage` field.

The canonical fixture corpus SHALL add a fixture project with a UI plan that has a flow scope and a component-set scope, with present, missing-required, missing-optional, and not-applicable cells, a moved and a removed checkpoint, and stored captures, and SHALL add its plan-phase and implementation-phase change snapshots. The existing fixture snapshots SHALL remain byte-identical.

#### Scenario: Review plan coverage in the plan bundle
Verification-ID: scn.designcoverage.e4b28e7991fd
- **WHEN** a plan-phase review is requested for a change whose UI plan has a flow with a `missing-required` cell and a component set with only `missing-optional` gaps
- **THEN** the snapshot's `plan.designCoverage` lists both scopes without capture results, its attention list contains one `design-missing` item in the `missing` class pointing at the flow's cell, and its schema version is `1`

#### Scenario: Review implementation coverage with capture verdicts
Verification-ID: scn.designcoverage.29c81f77ea5e
- **WHEN** an implementation-phase review is requested for the same change after captures ran
- **THEN** the snapshot's `implementation.designCoverage` equals the implementation-phase `UiReviewV1` coverage for those scopes, and its digest changes when a capture state changes

#### Scenario: Focus coverage on linked behavior
Verification-ID: scn.designcoverage.ae3c18490107
- **WHEN** a scenario-focused review is requested for a scenario that one of the change's two UI scopes links
- **THEN** the snapshot carries only that scope's coverage and design attention items, and they equal the corresponding parts of the change snapshot

#### Scenario: Keep snapshots without a UI plan and existing fixtures unchanged
Verification-ID: scn.designcoverage.94b351106ed7
- **WHEN** the fixture corpus is regenerated after this change
- **THEN** the existing plan and implementation fixture snapshots are byte-identical, contain no `designCoverage` field, and the new fixture project's two snapshots are added beside them

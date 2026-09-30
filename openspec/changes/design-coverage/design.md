## Context

See `proposal.md` for why. Today a UI scope has one design source (`design`: provider, locator, selector, digest) and a list of variants. Its adapter inventory lists members, and each member says which variants apply to it (`variants`: variant → capture kinds) and may carry one contained `design` file reference (`UiReference`: workspace path + digest). Nothing records whether a member has a design *per variant*, and nothing in `UiReviewV1`, the verification report, or `ReviewSnapshotV1` shows it. `ReviewSnapshotV1` carries no UI data at all yet.

Constraints that shape the design:

- Stele never fetches design resources; only the external adapter does (`req.uiverification.8f771451a415`). Coverage must be computed from stored inventories.
- The inventory digest covers every canonical member field, and the mapping approval binds it (`req.uiverification.54c3d4cf9e98`).
- The MCP review output schema closes the snapshot's top level (`additionalProperties: false`) but leaves the `plan` and `implementation` bodies open.
- Human review decisions are bound to the snapshot digest.
- Three unarchived changes touch neighbouring capabilities: `ui-capture-preview` (ADDED in `ui-verification`), `review-contract-enrichment` and `mcp-review-interface` (MODIFIED/ADDED in `review-service`).

## Goals / Non-Goals

**Goals:**

- One deterministic coverage matrix per scope, shared by `stele ui show`, the report, and review snapshots.
- Flows as first-class: an ordered checkpoint strip with visible member changes, plus a recording row.
- A policy that makes gaps fail only when a project or scope asks for it.
- Fully additive contracts.

**Non-Goals:**

- Fetching designs, rendering thumbnails, or comparing designs with implementation in Stele.
- Deciding which members a change "touches" beyond the scope's inventory (see Open questions).
- Changing the Figma or Paper adapters (they live outside this repository).
- Attention items for captures in review snapshots (captures stay in `UiReviewV1`; only design gaps become attention here).

## Decisions

### 1. Per-variant designs are declared by the adapter in the inventory

A member gains an optional `designs` object: variant key → `{locator, selector?, digest, thumbnail?}` or `{notApplicable: "<reason>"}`. The adapter already resolves design selectors during discovery, so it is the only party that knows whether a dark frame exists; Stele validates and classifies.

- *Alternative: declare designs in `ui-verification-plan.json`.* Rejected: the plan is high-level on purpose (`stele-plan` forbids one entry per screen), and designs change with the design tool, which is exactly what discovery refreshes.
- *Alternative: a separate coverage file written by the adapter.* Rejected: a second artifact with its own freshness and digest, while the inventory already has refresh, delta, and approval semantics.
- *Alternative: ignore the existing member `design` reference.* Rejected by the maintainer: a member-wide `design` is the adapter saying that one design serves all of the member's variants, so it counts as `present` for every variant the member lists and declares nothing for. A variant's own declaration, a design or a `notApplicable` reason, takes precedence. The cell names the member-wide file as its design, so a reviewer sees where the design came from.

Design cells reuse the scope provider: a remote locator must start with an allowed prefix of the scope's provider; a `file` locator is contained and digest-checked at discovery only, like member references today.

### 2. Thumbnails are display-only

A thumbnail is a `UiMediaRef` image under `artifacts/ui/` (limits from `ui.limits`), checked for containment and digest when discovery stores the inventory. It is excluded from `memberFingerprint`/`uiInventoryDigest` and stripped from the approved snapshot `ui-inventories/<ui-id>.json`, so re-encoding a PNG never stales an approval and committed files never point into the ignored `artifacts/` tree. Review takes thumbnails from the current discovered inventory when the cell's design digest matches. When `artifact-storage` lands, thumbnails are ordinary artifacts that it can upload.

### 3. The matrix is a pure function of stored files

`designCoverage(scope, current, approved, policy, captures)` builds rows from the current inventory (discovered, else approved), columns from plan variants, and folds in the existing `compareInventories` delta. Removed members follow the current rows. The implementation phase joins the existing capture states by member and variant; it never recomputes them, so the UI verdict is unchanged by construction.

Flows: checkpoint rows keep ascending `order`; `moved` rows carry their approved position. The recording row is derived from the inventory's planned `recording` kinds per variant, so no contract change is needed for flow recordings. Its design is the scope's flow source (for example a prototype), which is always present.

- *Alternative: a separate flow-only view.* Rejected: one matrix type with an optional recording row keeps screens, components, and flows consistent for every renderer.

### 4. Policy: project default, scope and variant overrides, default optional

`ui.designCoverage.missing` in `stele.config.json` (strict, like `ui.limits`) and `designCoverage: {missing?, variants?}` on a scope. Resolution: scope variant → scope → project → `optional`. `UI_DESIGN_MISSING` is an error in both stages, like `UI_MAPPING_UNAPPROVED`, because a required design is a plan property, not an implementation result. `missing-optional` cells produce nothing but the cell.

- *Alternative: a warning for required gaps.* Rejected: "required" that never fails is what `optional` already means.
- *Alternative: only a project-level switch.* Rejected: a design system usually has dark designs for components but not for every flow; per-scope and per-variant exceptions are the common case.

### 5. Designs are approved with the UI mapping; no new approval

Per-cell designs are canonical inventory fields, so the inventory digest that `stele ui approve` binds already covers them; a scope's declared `designCoverage` joins the mapping digest only when present, so every existing mapping digest is unchanged. The project policy is not bound: it is project configuration, and tightening it should surface gaps, not invalidate approvals. `stele ui approve`'s interactive summary adds the matrix so the human approves what they saw.

- *Alternative: a separate `stele ui approve --designs` or per-cell approvals.* Rejected: a third approval kind with its own staleness for something the mapping approval already fingerprints.
- *Alternative: let the plan-phase human review decision or `stele approve` approve designs.* Rejected: both are forbidden from approving UI mappings by existing requirements, and the separation is deliberate.

### 6. Placement in the contracts, all additive

- `UiAdapterInventoryV1`: optional `designs` per member; `inventory.schema.json` gains it.
- `UiReviewV1` scope: optional `designCoverage` (schema version stays `1`, as for `previewCaptures`).
- Verification report `ui.scopes[]`: optional `designCoverage` without thumbnails (report version stays `2.1`; the field exists only with a UI plan).
- `ReviewSnapshotV1`: `plan.designCoverage` and `implementation.designCoverage`, not a top-level field, because the MCP output schema closes the top level while the bodies are open. Snapshot `schemaVersion` stays `1`: no field is removed, renamed, or re-typed, and a renderer that ignores the field keeps working.
- Attention: class `missing`, code `design-missing`, target kind `ui-design`, identity `<ui-id>.<member>.<variant>`. A new target kind is a new value, not a new shape.

A version bump was considered and rejected: nothing a current consumer reads changes meaning.

### 7. Spec placement: one new capability, no MODIFIED deltas

All behavior is ADDED in `design-coverage`. Modifying `req.uiverification.54c3d4cf9e98` (mapping digest) or the `review-service` snapshot requirements would pull every one of their scenarios into this change's plan and conflict with the unarchived `review-contract-enrichment` and `mcp-review-interface` deltas that MODIFY or ADD the same `review-service` requirements. The new requirements extend those contracts explicitly instead. No archive order is required; if the maintainer prefers the text folded into `ui-verification`/`review-service` later, do that after those changes are archived.

### 8. New fixture project, existing fixtures untouched

`fixtures/review-snapshot/v1/fixture.json` gains a second project entry (`projects/checkout-ui`) with a `file`-provider flow and component set, committed designs under `design/`, an approved inventory with a moved and a removed checkpoint, and stored captures written by the generator. It adds `plan-design-coverage.json` and `implementation-design-coverage.json`. The four existing snapshots staying byte-identical is the additivity proof.

### 9. Component identity may come from the provider's code mapping (direction for adapters)

Design tools increasingly own the component-to-code mapping themselves: Figma Code Connect today, and Paper is building an equivalent. For `component-set` scopes, an adapter MAY derive the inventory's members from that mapping, for example one member per Code-Connected component, with the mapped code location as the member's `implementation` reference and its per-variant frames as `designs`. This is the intended direction for first-party adapters; the core contract stays provider-neutral and gains no Code Connect or Paper field.

Stele's own mapping stays responsible for what those mappings do not cover: screens and flows to routes and journeys and their order, designs to requirements and scenarios (scope `links`), how to render each variant (variants, entrypoint, fixtures), and design currency and approval (digests, inventory delta, `stele ui approve`).

- *Alternative: Stele reads Code Connect files itself.* Rejected: it couples the core to one provider, which `req.uiverification.8f771451a415` forbids.

## Advisory placement

Following `AGENTS.md`/`CONTRIBUTING.md`: product code in `internal/stele`, co-located `*_test.go`, CLI journeys in `tests/cli.test.mts`, fixture generation in `tools/reviewfixtures`.

- `internal/stele/ui_coverage.go` (new): policy resolution, matrix derivation, human rendering; `ui_coverage_test.go` beside it.
- `ui_inventory.go`: `designs` parsing, validation, digest exclusion of thumbnails; `ui_plan.go`/`ui_config.go`: policy fields; `ui_approve.go`: mapping digest and interactive summary.
- `ui_review.go`, `ui_verdict.go`: `designCoverage` in `UiReviewV1` and the report.
- `review_plan.go`, `review_implementation.go`, `review_attention.go`: snapshot bodies and attention.

## Risks / Trade-offs

- [Snapshot digests change for changes with a UI plan] → Human review decisions on those changes show as stale once after upgrading. Called out in `CHANGELOG.md`; UI plans are new in the release candidates.
- [Adapters that start emitting `designs` stale every approval once] → Intended: the human should see the coverage they approve. Documented in the adapter guide.
- [Matrix size] → Bounded by the inventory, which `ui.limits.captures` already bounds; human output prints one line per row, not per cell.
- [Adapter can mark gaps `notApplicable` to silence a required policy] → The reason is shown in the matrix and is part of the approved inventory digest, so a human approves it.
- [Thumbnails from a stale discovery] → Shown only when the cell's design digest matches the current declaration.

## Migration Plan

No migration is required. Projects without a UI plan are byte-identical. Projects with UI plans gain `missing-optional` cells until their adapter declares `designs`; setting `ui.designCoverage.missing` to `required` is an explicit opt-in. Rollback is removing the policy; stored inventories with `designs` remain valid input for older adapters but not for older Stele releases, which reject unknown member fields.

## Open Questions

Resolved with the maintainer before implementation:

1. **Member-wide `design` references.** A member-wide `design` counts as `present` for every variant the member lists, unless the variant declares its own design or `notApplicable` reason.
2. **"Members the change touches."** Rows are the members of the scopes the change's UI plan names; there is no further narrowing.
3. **Optional gaps.** `missing-optional` cells are shown as information only and add no attention item, not even a suggestion.

Still open, as follow-ups:

4. **Figma and Paper adapters need flow mappings (follow-up, not in this change).** `@stele/ui-figma` and `@stele/ui-paper` map only screens and components today. Flow coverage is usable end to end with them only once they map a flow scope's checkpoints, for example from ordered frames in a section or from prototype connections starting at a flow's starting point, and emit per-variant `designs` for each checkpoint.
5. **Provenance of derived members.** Does the core inventory need a provider-neutral field saying a member was derived from the provider's own code mapping (for example an `origin` with an opaque reference), so review can show that a component's identity comes from Code Connect or Paper rather than from the adapter's own discovery? This change adds none; members derived that way are ordinary members.
6. **Behavior pinned to design regions (follow-up).** A browser could show which parts of a screen or checkpoint are specified if a requirement or scenario could be linked to a region of a design (a node or a rectangle, Zeplin-annotation style). Should the member contract reserve room for this, for example an optional per-member `regions` list with a key, a per-variant node reference or rectangle in design coordinates, and linked requirement or scenario IDs validated like scope links (`UI_PLAN_UNKNOWN_ID`), or should scope links carry per-link node references instead? This change reserves nothing. Adding an optional field later is additive for Stele's contracts, but because inventories are decoded strictly, an older Stele would reject inventories from an adapter that emits it, so the field should be settled before adapters depend on it.
7. **The three diffs a review needs (follow-up).** (a) *Design ↔ design*, when a design changed since the plan was approved: Stele detects it by digest (a `changed` member, `UI_RESULT_DESIGN_MISMATCH`), but shows no visual diff, and the approved snapshot keeps no design image because thumbnails are stripped from it. (b) *Implementation ↔ implementation*, between `main` and the change: `UiAdapterResultV1` has no role for a previous revision's capture; its roles are fixed (expected, actual, diff, recording, accessibility, interaction) and every media reference must be a local file under `artifacts/ui/` whose bytes match. Supporting it would need a new optional role, such as `previous` with the revision it was captured at, and an allowance for a reference that exists only remotely by digest, which the `artifact-storage` change would provide. (c) *Design ↔ implementation* conformance is today's expected, actual, and diff. Which of (a) and (b) belong in the next UI contract revision is open.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Keep inventories without designs unchanged | unit | `scn.designcoverage.415140a7d4b9.unit` | `internal/stele/ui_inventory_test.go` | Canonicalization and digest are pure; comparing with a pinned pre-change digest proves compatibility without an adapter. |
| Reject a malformed design declaration | integration | `scn.designcoverage.6466d97ff123.integration` | `internal/stele/ui_discover_test.go` | The failure must happen at the real discovery boundary: a synthetic adapter child process writes the inventory, and the preserved previous inventories and refresh record are files. |
| Keep thumbnails out of the inventory digest | unit | `scn.designcoverage.f6612f525f2a.unit` | `internal/stele/ui_inventory_test.go` | Digest and delta over two in-memory inventories are pure. |
| Classify every cell of a component set | unit | `scn.designcoverage.15e776814244.unit` | `internal/stele/ui_coverage_test.go` (new, beside `ui_coverage.go`) | Cell classification is a pure function of inventory, variants, and policy. |
| Show a flow as an ordered checkpoint strip | unit | `scn.designcoverage.85c7c73cef73.unit` | `internal/stele/ui_coverage_test.go` | Order, delta marks, removed rows, and the recording row derive from two stored inventories. |
| Report coverage as unavailable without an inventory | unit | `scn.designcoverage.962e73d50ec5.unit` | `internal/stele/ui_coverage_test.go` | The absent-inventory branch needs only a plan. |
| Show optional gaps without failing | unit | `scn.designcoverage.e91d41ace01d.unit` | `internal/stele/ui_coverage_test.go` | In-process verification of a temporary project proves no finding and an unchanged verdict and exit code. |
| Require designs with a per-variant exception | unit | `scn.designcoverage.d723d99d08c2.unit` | `internal/stele/ui_coverage_test.go` | Policy resolution and findings in both stages run in process over temporary files. |
| Reject an invalid coverage policy | unit | `scn.designcoverage.8740b069c049.unit` | `internal/stele/ui_config_test.go` (new, beside `ui_config.go`) | Strict decoding of the config and the plan, and the exit code of the in-process command, need no outside tool. |
| Make an approval stale when a design is added | unit | `scn.designcoverage.2783f32b4f10.unit` | `internal/stele/ui_approve_test.go` | Digest staleness and the rendered approval summary are computed from files, like the existing approval tests. |
| Bind a declared scope policy to the mapping | unit | `scn.designcoverage.f4e84b08fe64.unit` | `internal/stele/ui_approve_test.go` | Mapping digests of two scopes before and after edits are pure. |
| Show plan coverage before approval | unit | `scn.designcoverage.8b6d6fac6613.unit` | `internal/stele/ui_show_test.go` | Composing and rendering `UiReviewV1` from stored inventories needs no adapter. |
| Show plan coverage before approval | e2e | `scn.designcoverage.8b6d6fac6613.e2e` | `tests/cli.test.mts` | Distinct risk: only the built executable proves the journey from `ui discover` with a synthetic adapter to `ui show --phase plan --json` and its human output. |
| Show capture verdicts per cell at implementation review | integration | `scn.designcoverage.e08fcffddf7c.integration` | `internal/stele/ui_capture_test.go` | Capture results come from a real adapter child process and the stored manifest; joining them into cells must match the verdict path. |
| Carry coverage in the verification report | unit | `scn.designcoverage.ecabd908a0d8.unit` | `internal/stele/ui_coverage_test.go` | The report section and diagnostics are composed in process. |
| Review plan coverage in the plan bundle | unit | `scn.designcoverage.e4b28e7991fd.unit` | `internal/stele/review_plan_test.go` | Plan snapshot composition and attention over a temporary project are in process. |
| Review implementation coverage with capture verdicts | unit | `scn.designcoverage.29c81f77ea5e.unit` | `internal/stele/review_test.go` | Equality with `UiReviewV1` and digest sensitivity are comparisons of two in-process compositions. |
| Focus coverage on linked behavior | unit | `scn.designcoverage.ae3c18490107.unit` | `internal/stele/review_attention_test.go` | The lens is pure over the full snapshot. |
| Keep snapshots without a UI plan and existing fixtures unchanged | integration | `scn.designcoverage.94b351106ed7.integration` | `tools/reviewfixtures/main_test.go` | The generator commits fixture projects with real Git and runs the real composer; byte identity of the committed corpus is only provable there. |

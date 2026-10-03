<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Preview UI captures before approving a mapping
Verification-ID: req.uiverification.77b70cddbee6

`stele ui capture --preview` SHALL capture UI scopes whose mapping is `pending`, `stale`, or `approved`, so a human can compare the current implementation with the design before deciding on an approval that an agent must never record itself. The `--preview` option SHALL be accepted only by `stele ui capture`.

A preview SHALL cover each selected scope's current inventory: the latest discovered inventory, or else the approved snapshot. It SHALL use the core adapter service and the capture request of `stele ui capture`, which SHALL add `"preview": true`; no other request SHALL carry the field. The scope and capture `inventoryDigest` of a preview request SHALL be the current inventory's, and its request, `outputDir`, and `result` SHALL lie under `artifacts/ui/preview/`. Stele SHALL validate the result manifest exactly as for a capture and merge its entries into `artifacts/ui/preview/results.json`, keeping other previews.

A preview SHALL NOT write `artifacts/ui/results.json`, an inventory, a `ui-inventories/` snapshot, the plan, or an approval, and SHALL NOT change the UI verdict or the findings of `verify`, `validate`, `check`, `index`, or `ui show`. An unapproved scope SHALL stay `UI_MAPPING_UNAPPROVED`, and `stele ui capture` without `--preview` SHALL still refuse it with exit code `2`, pointing to `--preview`.

Without selections, a preview SHALL cover every selected scope with a current inventory and a safe design locator, and list each other scope as `skipped` with its reason. Naming a scope without a current inventory, or with an unsafe design locator, SHALL exit with code `2` before anything runs. The command SHALL exit with code `0` when every preview capture passed and `1` otherwise, like `stele ui capture`, and `--json` SHALL add `"preview": true` and the `skipped` scopes to its output.

Stele SHALL judge each stored preview like a capture, against the current inventory instead of the approved snapshot. A later discovery that changes the inventory, a mapping change, an approval, or a change of the scope's sources SHALL make a preview `stale`. In the implementation phase, `stele ui show` SHALL list a scope's previews after its members, under "Preview captures (mapping not approved)", or "(not counted in the UI verdict)" for an approved scope, and `UiReviewV1` SHALL add them as the scope's optional `previewCaptures`, whose entries name their `member`.

#### Scenario: Preview a pending mapping
Verification-ID: scn.uiverification.fd486743fca9

- **WHEN** `stele ui capture --preview --change checkout` runs for a flow scope whose discovered inventory is not approved yet
- **THEN** the adapter receives a capture request with `"preview": true` and the discovered inventory's digest that lists every capture of that inventory, the validated results are stored in `artifacts/ui/preview/results.json`, and the command exits with code `0` when they all passed

#### Scenario: Keep previews out of verdicts and approvals
Verification-ID: scn.uiverification.591571e21987

- **WHEN** a pending scope has passing previews
- **THEN** `artifacts/ui/results.json`, the inventories, the plan, and its approvals are unchanged, `stele verify` still reports `UI_MAPPING_UNAPPROVED` with the same UI verdict, and `stele ui capture` without `--preview` exits with code `2` and suggests `--preview`

#### Scenario: Show previews apart from counted captures
Verification-ID: scn.uiverification.562d488f653a

- **WHEN** `stele ui show --change checkout` runs after a preview of a pending scope
- **THEN** the scope's members show their captures as before, a "Preview captures (mapping not approved)" section lists each preview with its member, variant, kind, state, and references, and `--json` lists them under `previewCaptures`

#### Scenario: Skip scopes that cannot be previewed
Verification-ID: scn.uiverification.f86f5df31395

- **WHEN** a preview without selections runs while one scope has no current inventory
- **THEN** that scope is listed as `skipped` with the reason to run `stele ui discover` first, the other scopes are previewed, and naming the skipped scope exits with code `2` before the adapter runs

#### Scenario: Make a preview stale when its inputs change
Verification-ID: scn.uiverification.14dfab8b1532

- **WHEN** a scope's mapping is approved, its inventory changes in a later discovery, or the source carrying its `@presents` anchor changes after a passing preview
- **THEN** the preview is `stale` and not current, and its earlier references stay visible

#### Scenario: Offer a preview in the planning skill
Verification-ID: scn.uiverification.9b56cfd81246

- **WHEN** an agent follows the `stele-plan` skill for a change with UI scopes
- **THEN** the skill tells it to run `stele ui capture --preview` and point the human to the "Preview captures" section before asking for the UI mapping approval, and says that a preview never approves a mapping

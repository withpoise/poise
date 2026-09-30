## 1. Contracts and policy

- [ ] 1.1 Add the optional per-member `designs` object to `UiAdapterInventoryV1` (design reference or `notApplicable` reason per listed variant), validate it at discovery with the scope provider's reference rules, and extend `fixtures/ui-adapter/v1/inventory.schema.json`; verify with `ui_inventory_test.go` and `ui_discover_test.go` that malformed declarations fail the refresh and keep previous inventories.
- [ ] 1.2 Exclude thumbnails from the member fingerprint and inventory digest and strip them from approved snapshots; verify that an inventory without `designs` keeps its pinned pre-change digest.
- [ ] 1.3 Add `ui.designCoverage.missing` to the strict `ui` config and `designCoverage {missing, variants}` to UI scopes, with `UI_PLAN_INVALID` for unknown values or variants; verify config exit code `2` and plan findings.
- [ ] 1.4 Add a declared scope `designCoverage` to the mapping digest only when present, and show the matrix in the interactive `stele ui approve` summary; verify in `ui_approve_test.go` that undeclared scopes keep their digest.

## 2. Coverage model

- [ ] 2.1 Implement the matrix in `internal/stele/ui_coverage.go`: current inventory rows in canonical order, plan-order variant columns, cell states, change marks and removed rows from `compareInventories`, state counts, and the unavailable case; verify with `ui_coverage_test.go`.
- [ ] 2.2 Add the flow recording row from planned `recording` kinds per variant with the scope's flow design source; verify the ordered strip scenario.
- [ ] 2.3 Resolve policy per variant and report `UI_DESIGN_MISSING` errors in both stages; verify no finding and unchanged verdicts without a policy.
- [ ] 2.4 Join stored capture states and references into implementation-phase cells and recording cells without changing capture states or the UI verdict; verify with a synthetic adapter in `ui_capture_test.go`.

## 3. Presentation

- [ ] 3.1 Add `designCoverage` to `UiReviewV1` scopes and the human `stele ui show` output (one line per row, one line per required gap), honouring selections; verify with `ui_show_test.go`.
- [ ] 3.2 Add `designCoverage` without thumbnails to the report's `ui` scopes; verify the report JSON.
- [ ] 3.3 Add `plan.designCoverage` and `implementation.designCoverage` to `ReviewSnapshotV1`, the `design-missing` attention items with `ui-design` targets, and the focus lens; verify with `review_plan_test.go`, `review_test.go`, and `review_attention_test.go`.

## 4. Fixtures, documentation, and gates

- [ ] 4.1 Add the `projects/checkout-ui` fixture project and its `plan-design-coverage.json` and `implementation-design-coverage.json` snapshots to `fixtures/review-snapshot/v1/` and `tools/reviewfixtures`; verify `go run ./tools/reviewfixtures --check` and that the four existing snapshots are byte-identical.
- [ ] 4.2 Add the CLI journey from `ui discover` to `ui show --phase plan` to `tests/cli.test.mts`; verify `npm run test:node`.
- [ ] 4.3 Update `docs/guide/ui-verification.md` (design coverage, flows, adapter `designs`, policy), `docs/reference/cli.md` (config, report, diagnostics), `docs/guide/mcp-review.md` (snapshot fields), the `stele-plan` skill, and `CHANGELOG.md` (stale review decisions after upgrade); verify `npm run docs:build`.
- [ ] 4.4 Anchor every requirement and planned evidence entry; verify `npm run stele -- check --change design-coverage`, `npm run verify`, `npm run check:changes`, and `npm run verify:self`.

Status: planned. Nothing below is built or approved; the plan awaits the maintainer's review of the levels in `linkage-plan.json`.

## 1. Targets of an app

- [ ] 1.1 Derive an app's targets in `internal/stele/app_map_apps.go` from the first-line `targets` of current and delta specifications at or below its path in declared order, excluding `evidenceOnly` targets, combine them with `ui.apps.declare[].targets` (configured names first), apply untargeted specifications to every target, and add `targets` with their source, record state, and counts to `AppMapApp` and per-target record states to `AppMapRecordState`, all omitted when empty; verify the "List the targets of an app from its specifications", "Order the targets as the specifications declare them", "Split an app by target in the configuration", "Apply an untargeted specification to every target", and "Keep an untargeted project byte-identical" scenarios
- [ ] 1.2 Add `targets` to `ui.apps.declare` entries in `internal/stele/ui_config.go` with strict decoding against the configured targets (unknown, `evidenceOnly`, empty, repeated, or no configured targets is exit code `2`); verify the "Reject invalid targets in the apps configuration" scenario

## 2. Target records and checks

- [ ] 2.1 Load `record.<target>.jsonl` for the project and for each change in `internal/stele/app_map_record.go` with the header `target` rule, the target validity rule, per-target invalidity handling, and `stele ui map normalize --target`; verify the three record scenarios
- [ ] 2.2 Make `stele ui map check` check each record apart in `internal/stele/app_map_check.go` with `APP_MAP_SOURCE_OUTSIDE_TARGET`, `APP_MAP_RECORD_TARGET_MISSING`, per-target `APP_MAP_SCREEN_UNRECORDED`, and `--target`; verify the four check scenarios, including exit code `2` and that `stele verify` is unchanged
- [ ] 2.3 Accept `target` on `entry`, `journey` entries of `openspec/app-map/plan.json` in `internal/stele/app_map_plan.go` with `APP_MAP_PLAN_INVALID` rules and unchanged digests for entries without one; verify the entry approval scenario

## 3. Composition

- [ ] 3.1 Add `targets`, `spread`, and `comparison` to `AppMapScreen` in `internal/stele/app_map_screens.go` (specified-for from UI scope targets, recorded side from the target's record, design, capture, and element summaries per target); verify the three screen scenarios
- [ ] 3.2 Add `target` and `siblings`/`spread` to flows in `internal/stele/app_map_flows.go` and `target` to edges in `internal/stele/app_map_edges.go`, with the ordering keys; verify the two flow scenarios
- [ ] 3.3 Compute one skeleton per app and target in `internal/stele/app_map_skeleton.go`, including the unrecorded-target skeleton; verify the two skeleton scenarios
- [ ] 3.4 Add `forTarget` and the kinds `unrecorded-target`, `unrecorded-journey`, `recorded-not-specified` to `internal/stele/app_map_gaps.go`; verify the two gap scenarios
- [ ] 3.5 Make the overlay per app and target in `internal/stele/app_map_overlay.go`, add `touches`, the per-target record states, `scopes`, and each screen's `occurrence`; verify the three overlay scenarios and the two scope-list scenarios

## 4. Replay, routes, and configuration

- [ ] 4.1 Add `--target`, per-target storage, and the request's `target` to `internal/stele/app_map_replay.go` and `internal/stele/app_map_routes.go`, and `ui.replay.targets` and `ui.adapter.targets` to `internal/stele/ui_config.go` with strict decoding; verify the three per-target replay and routes scenarios

## 5. Surfaces, fixtures, and documentation

- [ ] 5.1 Print targets in `stele ui map` (`internal/stele/app_map_cli.go`) and keep `stele_get_app_map`, `api/app-map`, and the `map` media scope serving the new fields; verify the print scenario and update `tests/cli.test.mts`
- [ ] 5.2 Add the invented targeted ride-hail fixture project (rider app on two targets, per-target UI plans, records, route lists, replay results, and a change touching one target) and its generated map under `fixtures/app-map/v1/` through `tools/reviewfixtures`, ship it in the package, and leave the first fixture byte-identical; verify the two fixture scenarios
- [ ] 5.3 Document the targets in `docs/reference/app-map.md` (apps, target records, skeletons, screens, flows, gaps, overlays, scope list, check findings, replay and routes, configuration) and add an example of one app on two targets to `docs/guide/targets.md`; run `npm run docs:build`

## 6. Gates

- [ ] 6.1 Run `npm run verify`, `stele verify --change app-map-targets`, and `stele validate --change app-map-targets`; confirm every `@implements` and `@verifies` anchor resolves and the first fixture's digest did not change

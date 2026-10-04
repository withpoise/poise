Status: re-planned. The branch holds an implementation of the first plan (area-grouped screens, flows, gaps, catalog, surfaces, a bookshop fixture). Tasks that the new plan keeps are ticked; tasks that must change are open again and say what changes. Nothing below is approved or built by the re-plan.

## 1. Inventory fields and catalog contract

- [x] 1.1 Add the optional member fields `screen` (checkpoint, screen, and state members; canonical, omitted when empty) and `elements` (type → count, at most 50 types and 100000 each; outside the digest and member comparison, kept in approved snapshots) to `UiAdapterInventoryV1` and `fixtures/ui-adapter/v1/inventory.schema.json`; verify with `ui_inventory_test.go` and `ui_discover_test.go` that an inventory without them keeps its pinned digest, that counts do not stale an approval, that a new key does, and that malformed fields fail the refresh.
- [x] 1.2 Add the `catalog` operation to `UiAdapterRequestV1` with the deduplicated design sources of every scope and an output path under `artifacts/ui/catalog/`; add `UiDesignCatalogV1` with `fixtures/ui-adapter/v1/catalog.schema.json`, validation with provider reference, thumbnail, and element rules, a 5000-screen limit, storage, and the refresh record.
- [x] 1.3 Add `stele ui catalog [--json]` with exit codes `0`, `1`, `2`, keeping the previous catalog on failure; verify with a synthetic adapter that also exits `3`.

## 2. Apps

- [ ] 2.1 Add `ui.apps` (`root`, `declare` with `path`, `id`, `title`, and `exclude`) to `UiConfig` in `ui_config.go` with strict decoding and the problems the apps requirement lists (duplicate or invalid id, absolute or escaping path, an app below another app, an `exclude` that names no structural app) as exit code `2`; verify in `ui_config_test.go` with the "Reject an invalid apps configuration" scenario.
- [ ] 2.2 Identify apps in `internal/stele/app_map_apps.go` from the capability folders (the project snapshot's folder model plus the capability paths of active changes' delta specifications), the structural rule, and the configuration; derive id, title, source, purpose, `planned`, and the changes at or below the path with their stages; verify the structure, configuration, and planned-app scenarios.
- [ ] 2.3 Derive the app of a screen or flow from its area, and the shared domain with the apps that use each capability (through linked behavior and `Relies on` links); verify the "Find apps from the spec folders" and "Place a screen in its app" scenarios.

## 3. The record and its checks

- [ ] 3.1 Define `AppMapRecordV1` in `internal/stele/app_map_record.go`: the JSON Lines entries (`header`, `screen`, `state`, `edge` with `exit`, `flow` with `category`, `entry`, `capture`), canonical form and order, validation as `APP_MAP_RECORD_INVALID` with the line number, and `stele ui map normalize`; verify the three record scenarios.
- [ ] 3.2 Add `stele ui map check` in `internal/stele/app_map_check.go` with `APP_MAP_SOURCE_STALE`, `APP_MAP_SCREEN_UNRECORDED`, `APP_MAP_ENTRY_UNKNOWN`, `APP_MAP_FLOW_BROKEN`, `APP_MAP_FLOW_FILE_STALE`, and `APP_MAP_ROUTE_UNKNOWN`, exit codes `0`, `1`, `2`, and no change to `stele verify`; verify the check scenarios, the entry-unknown scenario, and the route-unknown scenario.
- [ ] 3.3 Add `ui.replay.command` to `ui_config.go` and `stele ui map replay` in `internal/stele/app_map_replay.go` with a synthetic runner, results and captures under `artifacts/ui/map/` with the revision, and the `matched`, `drift`, and `unavailable` outcomes; verify the three replay scenarios.
- [ ] 3.4 Add the `routes` operation to `UiAdapterRequestV1` and `stele ui map routes` in `internal/stele/app_map_routes.go` with validation, storage, and the previous list kept on failure; verify the routes scenario.
- [ ] 3.5 Add `openspec/app-map/plan.json` parsing (`app`, `journey` with `category`, and `entry` entries) and `stele ui map approve` in `internal/stele/app_map_plan.go`, mirroring `stele approve` (`--show`, `--confirmed-in-chat`, `--expect-digest`, stale on change, the approval log); verify the approval scenarios, including the entry screen.

## 4. Composition

- [ ] 4.1 Rework the composition in `internal/stele/app_map.go` (first plan: done): add apps, shared domain, element inventory, change overlays, the new bounds (100 apps, 100 overlays) and orderings, and per-app counts; keep determinism, offline, and the digest rule; re-verify the three compose scenarios.
- [ ] 4.2 Screen identity (key, design reference, member identity), occurrences with member changes, primary occurrence, and components (first plan: done; the join scenarios stay as they are).
- [ ] 4.3 Add edges from the record in `internal/stele/app_map_edges.go`: each screen's leads-to and reached-from keys, flows that walk an edge, `crossApp`; verify the edges scenario.
- [ ] 4.3b Add `internal/stele/app_map_skeleton.go`: entries (recorded, approved, proposed, inferred), depth and parent by breadth-first search in canonical edge order, edge roles, unreachable screens, exits, and journeys with category, `via`, and walked edges; verify the four skeleton scenarios and that the same input gives a byte-identical skeleton.
- [ ] 4.4 Rework screen descriptions (first plan: done): add the app, the flows each screen appears in, and its recorded route, source file, and states; keep status, linked behavior, touching changes, variants, design and capture summaries, presence, and element counts; verify the three describe scenarios.
- [ ] 4.5 Rework flows (first plan: done): add recorded flows with the journey state (`key`, `proposed`, `recorded`), order by app, add each step's screen status and linked-behavior count, keep removed steps, recordings, and the unavailable case; verify the two flow scenarios.
- [ ] 4.6 Add `internal/stele/app_map_overlay.go`: the revised-flow rule, step marks (`added`, `moved`, `changed`, `removed`) with the longest-common-subsequence tie rule, added and changed screens, added and removed edges, per-app footprints, the evidence stage, the skeleton of each touched app as the change leaves it with marked and kept removed nodes and edges, and the design and capture comparisons with their revisions and states; verify the three overlay scenarios the edge and skeleton overlay scenarios, and the three design-then-capture scenarios, including that no capture state, verdict, or approval changes.
- [ ] 4.7 Rework gaps (first plan: done): carry the app of the target; keep the four kinds, add `unrecorded-route` and `unrecorded-screen`, keep the order, and the isolation from `verify` and `validate`; verify the two gap scenarios.

## 5. Surfaces

- [ ] 5.1 Rework `stele ui map [--json] [--output-file PATH]` (first plan: done): the human summary leads with one line per app, then shared capabilities, overlays, gaps, and catalog; keep the empty map and exit code `2` for scoped options; update the journey in `tests/cli.test.mts`.
- [x] 5.2 The read-only MCP tool `stele_get_app_map` with an empty input schema.
- [x] 5.3 `GET api/app-map` in `review_host_app_map.go` through `workspaceHostRoutes`, listed in the session, with the `map` scope in `media/<hex>` and `api/media/<hex>`; the media set grows to overlay thumbnails (covered by the existing scenario).

## 6. Fixtures, documentation, and gates

- [ ] 6.1 Replace the `bookshop-ui` fixture project with the invented ride-hail project in `tools/reviewfixtures`: two apps by structure (`apps/rider`, `apps/driver`) and one by configuration (`ops/admin`), shared `domain/` specifications, flows and a surface set per app, a component set, a joined screen, element counts, a committed record with a replayable flow and captures per revision, a plan with an approved and an unapproved app and journey, a stored catalog with an unspecified screen, a scope without an inventory, stored captures, and an active change that revises a flow (adds, moves, and changes steps) and touches two apps; regenerate `fixtures/app-map/v1/app-map.json`; verify `go run ./tools/reviewfixtures --check`, that existing fixtures are byte-identical, and the package install test.
- [ ] 6.2 Rewrite `docs/reference/app-map.md` for apps, the shared domain, flows first, the element inventory, overlays, and the `ui.apps` configuration; update `docs/guide/ui-verification.md`, `docs/reference/cli.md`, `docs/guide/mcp-review.md`, the `stele-plan` skill (apps by folder; keep offering `screen` keys), and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 6.3 Anchor every requirement and planned evidence entry (new and moved ones); verify `npm run stele -- check --change app-map`, `npm run verify`, `npm run check:changes`, and `npm run verify:self`.

## 7. Later, not part of this change

- `ui-figma` and `ui-paper` emitting `screen`, `elements`, and the `catalog` operation.
- An explorer (static route analysis plus agent exploration), a route-analysis adapter for expo-router and react-navigation, and a replay runner that wraps Argent flows: programs the project configures, in `stele-adapters` or in the project.

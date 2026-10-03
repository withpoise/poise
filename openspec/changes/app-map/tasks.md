## 1. Inventory fields and catalog contract

- [ ] 1.1 Add the optional member fields `screen` (checkpoint, screen, and state members; canonical, omitted when empty) and `elements` (type → count, at most 50 types and 100000 each; outside the digest and member comparison, kept in approved snapshots) to `UiAdapterInventoryV1` and `fixtures/ui-adapter/v1/inventory.schema.json`; verify with `ui_inventory_test.go` and `ui_discover_test.go` that an inventory without them keeps its pinned digest, that counts do not stale an approval, that a new key does, and that malformed fields fail the refresh.
- [ ] 1.2 Add the `catalog` operation to `UiAdapterRequestV1` with the deduplicated design sources of every scope and an output path under `artifacts/ui/catalog/`; add `UiDesignCatalogV1` with `fixtures/ui-adapter/v1/catalog.schema.json`, validation with provider reference, thumbnail, and element rules, a 5000-screen limit, storage, and the refresh record.
- [ ] 1.3 Add `stele ui catalog [--json]` with exit codes `0`, `1`, `2`, keeping the previous catalog on failure; verify with a synthetic adapter that also exits `3`.

## 2. Composition

- [ ] 2.1 Compose `ProjectAppMapV1` in `internal/stele/app_map.go` from the implementation-phase UI reviews of the current specifications and every active change, the change stages, and the stored catalog: identity, counts, areas, ordering, bounds with totals, and the digest; verify determinism and that no file changes and no adapter runs.
- [ ] 2.2 Implement screen identity (key, design reference, member identity), occurrences with member changes, primary occurrence, and components; verify the join scenarios.
- [ ] 2.3 Describe each screen: area, status, linked behavior, touching changes with stages, variants, design summary with thumbnail, capture summary with the latest image, presence, and element counts; verify the specified and planned screen scenarios.
- [ ] 2.4 Build flows from flow scopes: ordered steps with screen keys, start, end, count, removed steps, recording per variant, and the unavailable case; verify the path and reorder scenarios.
- [ ] 2.5 Derive gaps (`unspecified-screen` with the catalog screen listed as `unspecified`, `inventory-missing`, `design-missing`, `capture-missing`) in canonical order; verify that `verify` and `validate` output and exit codes are unchanged.

## 3. Surfaces

- [ ] 3.1 Add `stele ui map [--json] [--output-file PATH]` with the human summary, the empty map, and exit code `2` for scoped options and selections; add the journey to `tests/cli.test.mts`.
- [ ] 3.2 Add the read-only MCP tool `stele_get_app_map` with an empty input schema.
- [ ] 3.3 Add `GET api/app-map` in `review_host_app_map.go` through `workspaceHostRoutes`, list it in the session, and accept the `map` scope in `media/<hex>` and `api/media/<hex>`; verify with `review_host_app_map_test.go`.

## 4. Fixtures, documentation, and gates

- [ ] 4.1 Add the invented `bookshop-ui` fixture project (current-specification browse flow and book screens surface set, change `reading-list` with a reordered flow and a new screen, a component set, element counts, a stored catalog with an author profile screen, a scope without an inventory, stored captures) and `fixtures/app-map/v1/app-map.json` to `tools/reviewfixtures`, `package.json` `files`, and the package install test; verify `go run ./tools/reviewfixtures --check` and that existing fixtures are byte-identical.
- [ ] 4.2 Write `docs/reference/app-map.md`, add the app map and catalog to `docs/guide/ui-verification.md` (including the adapter fields and operation), and update `docs/reference/cli.md`, `docs/guide/mcp-review.md`, the `stele-plan` skill (offer `screen` keys when planning UI scopes), and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 4.3 Anchor every requirement and planned evidence entry; verify `npm run stele -- check --change app-map`, `npm run verify`, `npm run check:changes`, and `npm run verify:self`.

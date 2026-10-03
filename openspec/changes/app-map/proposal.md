## Why

Stele can show one UI scope at a time: `stele ui show` and `UiReviewV1` give a change's or the current specifications' flows, surface sets, and component sets with their members, designs, and captures, and `ProjectSnapshotV1` summarizes every scope in one line with counts. Nothing answers the questions a person asks about the whole app: which screens exist, how the flows walk through them, which requirement each screen presents, which changes are about to alter which screens, and which designed screens no specification covers yet. A browser that wanted to show that today would have to fetch every scope's review, decide on its own that a flow checkpoint and a surface-set screen are the same screen, and invent its own gap rules, which is exactly the second source of truth Stele must not have. The app map is the visual lens of the project; core has to compose it, deterministically, from the artifacts it already owns.

## What Changes

- Add a transport-neutral `ProjectAppMapV1` contract composed from saved repository state only: project identity, one digest, counts (screens, flows, components, elements, unspecified screens), functional areas, screens, flows, components, and gaps.
  - **Screens** are merged across every UI scope of the current specifications and of every active change: a screen's identity is the inventory member's optional project-wide `screen` key, else its design reference, else its scope member identity. Each screen carries its area (the capability of its first linked behavior), title, linked requirements and scenarios with titles, its occurrences (project scope, UI scope, member, kind, approval, change against the approved inventory), a status (`specified`, `planned`, or `unspecified`), the active changes that touch it with their lifecycle stage, its variants, a design summary with a thumbnail reference, a capture summary with the latest capture media reference and state, and its element counts when known.
  - **Flows** are the flow scopes as ordered paths of screen references, with start and end, step count, linked scenarios and requirements, owning project scope, approval, capture verdict, member changes, and the recording capture when one exists.
  - **Components** are the members of component-set scopes, listed apart from screens.
  - **Gaps** are informational: designed screens that no UI scope presents (`unspecified-screen`), scopes without an inventory, member variants without a design, and approved members whose captures never ran. They never produce a finding, change a verdict, or change an exit code.
- Let an adapter inventory member declare two optional, additive fields: `screen`, a project-wide screen key that joins the same screen across scopes (canonical: part of the inventory digest when present), and `elements`, display-only counts of design elements by type (outside the inventory digest, like thumbnails). Inventories without them keep their digest.
- Add an optional design **catalog**: a new adapter operation `catalog` and the command `stele ui catalog`, which asks the adapter to list every screen of the project's design sources and stores the validated result under `artifacts/ui/catalog/`. The catalog only feeds the app map's unspecified screens; it never affects verification. Adapters that do not support it answer unavailable, and the map says the catalog is absent.
- Add `stele ui map [--json] [--output-file PATH]`, the read-only MCP tool `stele_get_app_map`, and the workspace host route `GET api/app-map`; the host's media route accepts `map` as a scope so every thumbnail and capture the map references can be served by digest.
- Publish canonical fixtures under `fixtures/app-map/v1/`, composed from a committed invented bookshop project, and ship them in the `stele-spec` package.
- Document the contract in `docs/reference/app-map.md` and the guide.

## Capabilities

### New Capabilities

- `app-map`: Compose a deterministic, project-wide map of the app's screens, flows, components, and gaps from UI verification plans, inventories, captures, and an optional design catalog; the additive inventory fields `screen` and `elements`; the `catalog` adapter operation; and the command line, MCP, host, and fixture surfaces.

### Modified Capabilities

None. The inventory fields, the adapter operation, the MCP tool, and the host route are specified in `app-map`, so the unarchived `design-coverage`, `ui-capture-preview`, `project-snapshot`, and `browser-workspace-host` deltas are not touched.

## Impact

- New `internal/stele/app_map*.go` (composition, screen identity, gaps, catalog storage, CLI), a route file `review_host_app_map.go` registered through `workspaceHostRoutes`, a read tool in `mcp.go`, and the `map` media scope in `review_host_media.go`. Inventory parsing (`ui_inventory.go`) learns `screen` and `elements`; the adapter request (`ui_adapter.go`) learns the `catalog` operation.
- Contracts: additive optional fields in `UiAdapterInventoryV1` and `fixtures/ui-adapter/v1/inventory.schema.json`; a new `fixtures/ui-adapter/v1/catalog.schema.json`; a new `ProjectAppMapV1` with fixtures under `fixtures/app-map/v1/`, generated by `tools/reviewfixtures`. `ProjectSnapshotV1`, `ReviewSnapshotV1`, `UiReviewV1`, and their fixtures do not change.
- First-party adapters live in `stele-adapters`: `ui-figma` and `ui-paper` need follow-up changes to emit `screen`, `elements`, and the `catalog` operation. Until then the map works from plans, inventories, and captures alone.
- The renderer lives in `stele-ui` (change `app-map` there). Runtime-discovered screens from capture adapters are a later, informational source and are not part of this change.
- No new dependency; no network access; no adapter runs while composing the map.

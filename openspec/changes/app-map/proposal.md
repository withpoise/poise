## Why

Stele can show one UI scope at a time: `stele ui show` and `UiReviewV1` give a change's or the current specifications' flows, surface sets, and component sets with their members, designs, and captures, and `ProjectSnapshotV1` summarizes every scope in one line with counts. Nothing answers the questions a person asks about the whole product: which apps does this project have, how does a person move through each one, which requirement does each screen present, and, during a review, where in the app does this change add or alter UI. A browser that wanted to show that today would have to fetch every scope's review, decide on its own that a flow checkpoint and a surface-set screen are the same screen, group them, and invent its own gap rules, which is exactly the second source of truth Stele must not have.

The first plan for this change composed one area-grouped grid of screens with status badges. It answered "which screens exist" but not "what does the app do", and it had no notion of an app: a project with a rider app, a driver app, and an operations admin, plus domain specifications that belong to none of them, came out as one list of screens grouped by capability. The map is now flows first (each key journey as a numbered row of screens, then a screen inventory and an element inventory, as in https://revyl.com/atlas/airbnb/), organized by apps, and it is a review tool as well as documentation: it overlays an active change on the app's skeleton as a diff, with the design files first and the captures after.

## What Changes

- Add a transport-neutral `ProjectAppMapV1` contract composed from saved repository state only: project identity, one digest, counts, **apps**, the **shared domain**, **flows**, screens (with route, source file, and states), **edges** with their triggering action, components, an **element inventory**, **change overlays**, gaps, and the state of the recorded map and the design catalog.
  - **Apps are first-class and come from the specification folders.** An app is a capability folder, the same thing as a folder page in the project snapshot: by structure every direct child of the apps root (`openspec/specs/apps/` by default) is an app, `ui.apps` in `stele.config.json` declares, retitles, re-roots, or excludes apps, and approved plan entries do the same. Domain capabilities that lie in no app are the shared domain, with the apps that use them.
  - **Flows are the key journeys of an app**: ordered paths of screens, each step carrying its screen's specification status, ordered by app. Flow scopes (design-linked) and recorded flows both appear.
  - **Change overlays** show, per active change, which apps it touches and where in their flows it adds screens, moves steps, changes screens, or drops steps, as a diff against the current specifications: the design files first in the plan review, the recorded skeleton and captures in the implementation review.
  - **Gaps** stay informational and never produce a finding, change a verdict, or change an exit code.
- **Nobody writes the app map by hand.** Add a versioned **record**, a JSON Lines file (`openspec/app-map/record.jsonl`, and one per change that alters the app) in Stele's own format that an explorer produces: screens with route and source file, states such as modals and sheets, edges with the action that triggers them, flows as ordered steps, and captures per revision. Static route analysis from code and agent exploration of what routes do not reach are the explorer's job; Stele never runs an agent.
- **A real map per app.** The record names each app's entry screens (an explorer records them, a human approves changes to them) and journeys may carry a category. The composed map gives each app a navigation skeleton (entries, depth and parent of each screen, edge roles, exits, journeys with categories and walked edges), from which a renderer computes a deterministic top-down site map and highlights a journey's path; a change's overlay carries the skeleton as the change leaves it, with added and removed screens and edges marked.
- **Make the recording deterministically re-checkable.** `stele ui map check` verifies the record against the specifications from the repository alone; `stele ui map replay` replays recorded flows through a configured deterministic runner (Argent flows are the reference); `stele ui map routes` stores the routes that code declares; `stele ui map normalize` writes the canonical form.
- **Agents propose, humans approve.** `openspec/app-map/plan.json` holds proposed apps and key journeys; `stele ui map approve` records a human's approval like plan entries.
- Keep the optional inventory fields `screen` and `elements`, and the optional design **catalog** (`stele ui catalog`) that feeds the unspecified screens.
- Add `stele ui map [--json] [--output-file PATH]`, the read-only MCP tool `stele_get_app_map`, and the workspace host route `GET api/app-map`; the host's media route accepts `map` as a scope.
- Publish canonical fixtures under `fixtures/app-map/v1/`, composed from a committed invented ride-hail project (rider, driver, and operations admin apps with shared domain specifications and a record), and ship them in the `stele-spec` package.
- Document the contract in `docs/reference/app-map.md` and the guide.

Screenmap (https://github.com/aleqsio/screenmap) and Revyl Atlas are inspiration only: the record and the map are Stele's own structure in the existing snapshot and fixture conventions, versioned like Stele's other contracts, and no outside bundle format is read, written, or planned as an adapter.

## Capabilities

### New Capabilities

- `app-map`: Compose a deterministic, project-wide map of the project's apps, their key flows, screens, components, element inventory, change overlays, and gaps from specification folders, UI verification plans, inventories, captures, and an optional design catalog; the additive inventory fields `screen` and `elements`; the `catalog` adapter operation; the `ui.apps` configuration; and the command line, MCP, host, and fixture surfaces.

### Modified Capabilities

None. The inventory fields, the adapter operation, the configuration, the MCP tool, and the host route are specified in `app-map`, so the unarchived `design-coverage`, `ui-capture-preview`, `project-snapshot`, and `browser-workspace-host` deltas are not touched.

## Impact

- New `internal/stele/app_map*.go` (composition, apps, screen identity, flows, overlay, gaps, catalog storage, CLI), a route file `review_host_app_map.go` registered through `workspaceHostRoutes`, a read tool in `mcp.go`, and the `map` media scope in `review_host_media.go`. Inventory parsing (`ui_inventory.go`) learns `screen` and `elements`; the adapter request (`ui_adapter.go`) learns the `catalog` operation; `ui_config.go` learns `ui.apps`.
- Contracts: additive optional fields in `UiAdapterInventoryV1` and `fixtures/ui-adapter/v1/inventory.schema.json`; a new `fixtures/ui-adapter/v1/catalog.schema.json`; a new `ProjectAppMapV1` with fixtures under `fixtures/app-map/v1/`, generated by `tools/reviewfixtures`. `ProjectSnapshotV1`, `ReviewSnapshotV1`, `UiReviewV1`, and their fixtures do not change.
- The branch already holds an implementation of the first plan (areas, screens, flows, gaps, catalog, surfaces, and a bookshop fixture). Much of it carries over; the tasks mark what must change.
- First-party adapters live in `stele-adapters`: `ui-figma` and `ui-paper` need follow-up changes to emit `screen`, `elements`, and the `catalog` operation. Until then the map works from plans, inventories, and captures alone.
- The renderer lives in `stele-ui` (change `app-map` there). Explorers, flow runners, and route analyzers are programs the project configures, not part of Stele.
- No new dependency; no network access; no adapter runs while composing the map.

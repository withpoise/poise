## Context

See `proposal.md` for why. What exists today, and what this change builds on:

- **Project-level UI data stops at scope counts.** `ProjectSnapshotV1.ui.scopes` (`project.go`, `projectUiScopes`) lists every UI scope of the current specifications and of every active change with its links, approval, member count, capture verdict, and design coverage counts. It has no members, screens, flow steps, thumbnails, or capture media.
- **Full UI data exists per project scope.** `composeUIReview` (`ui_review.go`) builds `UiReviewV1` for one change or for the current specifications, with members, captures and their media, and the design coverage matrix with thumbnails (`ui_coverage.go`). The host serves it per scope (`api/ui?change=` or `?specs`).
- **Archived UI plans are already project state.** `uiPlanPaths` (`ui_scope.go`) reads every archived `ui-verification-plan.json` and its committed `ui-inventories/` snapshots in the current-specifications scope, so "the app as specified" is the specifications' UI model, and "the app as planned" is each active change's model.
- **Screen identity is scope-local.** Inventory member keys are unique only within a scope (`<ui-id>.<member>`). The Figma and Paper adapters key members from a project-owned mapping (screens by mapping key, checkpoints by frame name slug, stories by story ID), so the same screen in a flow and in a surface set has two unrelated keys.
- **No adapter lists a design file.** The protocol has two operations, `discover` and `capture`, both per scope. Figma reads full node documents (types and children) and Paper offers a tree summary, but neither reports element counts. Figma prototype connections are used only to order checkpoints.
- **Media is served per scope.** `ReviewMedia` (`review_host_media.go`) serves a digest only when the requested scope's review references it.
- `runner-maestro` is a test runner without screen identity, and `web-capture` never crawls routes; nothing discovers screens at runtime.

So there is no project-level view of the UI today beyond scope summaries, and three things are missing to compose an app map deterministically: a cross-scope screen identity, a source of designed screens that no scope presents yet, and a composer with its own contract and media scope.

## Goals / Non-Goals

**Goals:**

- One deterministic, versioned map of screens, flows, components, and gaps that any renderer can draw without joining or classifying anything itself.
- Join screens across scopes with an explicit, reviewable key, and degrade gracefully without one.
- Show designed screens that no specification covers, as a prompt to write a spec.
- Purely additive contracts: no existing digest, fixture, verdict, or exit code changes.

**Non-Goals:**

- Runtime discovery of screens or transitions (crawling a web app, reading Maestro screenshots). A later change may add a "discovered" source with the catalog's shape; it would be informational only, exactly like the catalog.
- Flow graphs with branches or edges between flows. Flows stay the ordered checkpoint lists of flow scopes.
- Any verdict, finding, attention item, or approval derived from the map.
- Changing the Figma or Paper adapters (follow-up changes in `stele-adapters`).
- A visual design for the page (the renderer is the `stele-ui` change `app-map`).

## Decisions

### 1. A separate contract, not a larger project snapshot

`ProjectAppMapV1` is its own document, served by `stele ui map`, `stele_get_app_map`, and `api/app-map`, with its own digest.

- *Alternative: extend `ProjectSnapshotV1.ui` with members and media.* Rejected: the project snapshot is the bounded, paged book of behavior; screens, occurrences, and media references would multiply its size, change its digest and fixtures, and make every book page carry the visual lens. The map changes for reasons the book does not (a new discovery or catalog), so it should not move the book's digest.
- *Alternative: let the renderer call `api/ui` once per scope and join.* Rejected: screen identity, statuses, presence, and gaps would be decided in the client, which `stele-ui`'s AGENTS.md forbids and which would make the browser a second source of truth.

The project identity, the change lifecycle stages, and the design coverage cells are reused from the existing composers (`ComposeProjectSnapshot` stage derivation, `composeUIReview`, `ui_coverage.go`); the map composes the implementation-phase UI review of the current specifications and of each active change once, and projects from them.

### 2. Screen identity: explicit key, then design reference, then member identity

An inventory member may declare `screen`. Without it, the first design reference stands in, and without that the member identity.

- The explicit key is what a project means by "the same screen"; adapters can take it from their existing mapping (a `screens` mapping key, a flow checkpoint entry's key, or a route), so a later adapter change needs no new project input.
- The design-reference fallback joins the common case for free: a flow checkpoint and a surface-set screen that point at the same Figma or Paper node. It is exact string equality on locator and selector, never fuzzy.
- `screen` is canonical (in the inventory digest) because it decides which requirements a screen shows; a human approves it with the mapping. An inventory without it keeps its digest (the field is omitted), so no approval becomes stale on upgrade.
- *Alternative: join on titles or routes.* Rejected: titles collide and drift; routes exist only for web entry points.
- *Alternative: a project-level `screens.json` registry.* Rejected for now: a second file to keep in step with designs and plans, while the adapter already knows the identity. It stays an option if adapters cannot supply keys.
- *Alternative: union-find over shared design references across variants.* Rejected: transitive joins are hard to explain in review; one rule per occurrence is predictable.

### 3. Area is the capability of the first linked behavior

A screen's or flow's functional area is the capability path of the first requirement or scenario its (primary) scope links. This is deterministic, needs no new metadata, and groups screens the way the specifications are organized (the Specifications tree in the browser uses the same paths). Catalog-only screens have no area and carry the catalog's design group instead, so the renderer can show them under "not in any specification".

- *Alternative: an `area` field in the UI plan.* Rejected: it would duplicate the capability structure and drift from it.

### 4. A design catalog as an optional, informational adapter operation

`stele ui catalog` asks the adapter for every designed screen of the design sources the plans already name (deduplicated provider, locator, selector). The result, `UiDesignCatalogV1`, is validated like an inventory (key pattern, provider prefixes, contained thumbnails with digests, element limits) and stored at `artifacts/ui/catalog/catalog.json` with a refresh record beside it, like discovered inventories. The map compares catalog entries with occurrences by screen key or by exact design locator and selector; the rest are `unspecified` screens and gaps.

- The catalog is local, ignored state, like discovered inventories: a fresh clone shows `catalog: absent` until someone runs the command. It never feeds verification, so it needs no approval and no commit.
- *Alternative: commit the catalog.* Possible later (open question 1); it would make unspecified screens visible in CI and on a fresh clone, at the cost of churn on every design edit.
- *Alternative: no catalog in this change.* Without it, "unspecified" can only mean "linked to nothing", which never happens because every scope links behavior, so the map's main prompt ("write a spec for this screen") would be empty.
- *Alternative: runtime discovery as the source of unspecified screens.* Deferred; it depends on stable screen identity on mobile and on how complete the runs are.

Adapters that do not know `catalog` exit with code `3` or reject the request; Stele records the refresh as unavailable and keeps any earlier catalog.

### 5. Element counts are display-only

`elements` (type → count) is outside the inventory digest and the member comparison, and kept in approved snapshots because it references no media. Element counts change with every design edit and verify nothing; binding them would make approvals stale for noise. The adapter chooses the type vocabulary (for example `button`, `text`, `image`, `input`, `icon`); Stele only checks the key pattern and the limits. The map reports the primary occurrence's counts per screen and sums them, in total for the header ("229 elements") and by type for an element inventory, so the renderer only sorts and displays numbers core computed.

- *Alternative: counts per variant.* Deferred (open question 3); per member keeps the contract small and is what the header and density ranking need.

### 6. Statuses and presence are derived in core

The map states, per screen, `status` (`specified` / `planned` / `unspecified`), the touching changes with stage and member change, the aggregate capture state, and `presence` (`designed-and-captured` / `design-only` / `captured-only` / `none`). The renderer turns them into badges and filters ("planned in change X", "design only", "captured") without deciding anything.

### 7. Gaps are a list, never findings

Gap kinds: `unspecified-screen`, `inventory-missing`, `design-missing` (required or optional), `capture-missing`. `design-missing` with `required` already is a `UI_DESIGN_MISSING` finding in change verification; the map repeats it as information and adds nothing to diagnostics, attention, or exit codes. This keeps the boundary: runtime-inferred or catalog-inferred data may inform, never pass or fail.

### 8. Media through a `map` scope

The media routes accept `?map`: the host composes the map's references (thumbnails of design cells and catalog entries, capture images, and recordings) and serves a digest only if the map references it, through the existing local-then-storage verification (`reviewMediaMatch`). Each reference in the map also names its project scope, so a renderer that already has a scope-specific URL can keep using it.

- *Alternative: only per-scope URLs.* Rejected: catalog thumbnails belong to no project scope.

### 9. Bounds

At most 2000 screens, 500 flows, 2000 components, and 500 gaps are listed, with totals always reported; the digest covers the complete map. A catalog accepts at most 5000 screens. These match the scale of the inspiring app maps (tens to a few hundred screens) with a wide margin, and keep the JSON within a few megabytes.

### Advisory placement

Following this repository's layout (AGENTS.md: implementation in `internal/stele`, co-located `*_test.go`): `internal/stele/app_map.go` (contract, composition, ordering, digest), `app_map_screens.go` (identity, description, flows, components), `app_map_gaps.go`, `app_map_catalog.go` (`stele ui catalog`, validation, storage), `app_map_cli.go`, `review_host_app_map.go` (route registered through `workspaceHostRoutes`, like `review_host_advisory.go`), the `map` scope in `review_host_media.go`, a read tool in `mcp.go`, inventory fields in `ui_inventory.go`, the operation in `ui_adapter.go`; tests beside each; the fixture project under `fixtures/app-map/v1/projects/bookshop-ui/` generated by `tools/reviewfixtures`; CLI journeys in `tests/cli.test.mts`. Keep at most six stacked anchors on one declaration. This placement is advisory and never checked.

## Risks / Trade-offs

- **Joins depend on adapters.** Until `ui-figma` and `ui-paper` emit `screen`, joins rely on shared design references, and checkpoints that are not mapped to a node stay separate screens. → The map is still correct per occurrence; the adapter follow-up is small (they already have the keys).
- **The catalog is local.** Two people can see different unspecified screens. → The map states the catalog's provider, revision, and last refresh; committing it is open question 1.
- **Double counting in the header.** A specified screen that a change alters is one screen with two occurrences, but a change that introduces a new flow scope over existing screens without keys creates new screens. → Documented; keys fix it.
- **Map composition cost.** It composes one UI review per project scope. → The same work `ProjectSnapshotV1` already does for its UI section; no capture or adapter runs.

## Migration Plan

Additive only. Existing inventories, approvals, plans, snapshots, and fixtures keep their bytes and digests. Projects without a UI plan get an empty map.

## Open Questions

1. Should the design catalog be committable (for example `openspec/ui-catalog.json`) so CI and fresh clones show unspecified screens, or stay local like discovered inventories?
2. Should a project be able to mark a catalog screen as intentionally unspecified (for example a marketing page), so it leaves the gap list? That would be a new committed decision file and is out of this change.
3. Element counts per member or per variant?
4. Should `ProjectSnapshotV1` later carry the map's counts and digest, so the browser can badge the sidebar from the outline it already polls, or should the renderer fetch `api/app-map` for that?
5. Is `stele ui map` the right command, or `stele project --map`? The `ui` group keeps all UI verification commands together.

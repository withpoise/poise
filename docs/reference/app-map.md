# App map

`ProjectAppMapV1` is one deterministic JSON document that describes the visual side of a whole project: every screen and flow its UI verification plans present, how they link to requirements and scenarios, which active changes alter them, what their designs and captures look like, and which designed screens no specification covers yet. A browser renders it without joining or classifying anything itself, so the specifications stay the single source of truth and the map is a lens over them.

```bash
npx stele ui map                              # a summary: counts, one line per area, gaps, catalog
npx stele ui map --json                       # the canonical map
npx stele ui map --json --output-file map.json
npx stele ui catalog                          # optional: list the designed screens of your design sources
```

Over MCP, the read-only tool `stele_get_app_map` takes no input and returns the same map. The [workspace host](/guide/mcp-review#the-browser-workspace) serves it at `GET api/app-map` and serves every thumbnail and capture it references through the `map` scope of its media routes.

The map is composed from saved repository state only: the UI verification plans of the current specifications and of every active change, each UI scope's current inventory (the latest valid discovered inventory, or else the approved snapshot), the stored capture results, and the stored [design catalog](#the-design-catalog). Composing it never runs an adapter or a test, makes no network request, and writes no file. Identical saved state gives identical bytes. A project without a UI verification plan or a stored catalog gets an empty map with zero counts.

The map is information, never a verdict. Its [gaps](#gaps) never produce a finding, change a UI verdict, or change an exit code of `stele verify`, `validate`, or `check`.

## Document

```json
{
  "schemaVersion": 1,
  "project": { "name": "bookshop-ui" },
  "revision": "5ad3ff0e…",
  "repository": { "dirty": false },
  "digest": "sha256:096e1afe…",
  "counts": { … },
  "totals": { … },
  "catalog": { … },
  "areas": [ … ],
  "screens": [ … ],
  "flows": [ … ],
  "components": [ … ],
  "gaps": [ … ]
}
```

| Field | Meaning |
|---|---|
| `project.name` | The project root's directory name, never its absolute path. |
| `revision`, `repository.dirty` | The commit at `HEAD` and whether the worktree has uncommitted changes. No remote, pull request, or hosted-review context is ever included. |
| `digest` | A hash of every field except the digest, the revision, and the worktree state, over the **complete** map, including what the bounds leave out of the lists. |
| `counts` | `screens`, `specified`, `planned`, `unspecified`, `flows`, `components`, and `elements`: the sum of the known element counts, `total` and `byType`, with the number of `screens` that have counts. |
| `totals` | The complete size of each list, `screens`, `flows`, `components`, and `gaps`, and `gapsByKind`. Lists are cut at [bounds](#bounds); totals never are. |
| `catalog` | The state of the [design catalog](#the-design-catalog). |
| `areas` | The distinct functional areas of the screens and flows, by capability path: `path`, the `purpose` of that capability when it is a current specification, and its numbers of `screens` and `flows`. |

## Screens

A screen is what a person sees. Every flow checkpoint and every screen or state member of a surface set in a current inventory is an **occurrence** of exactly one screen, and occurrences with the same **screen key** are one screen. The key is, in this order:

1. the member's own `screen` key, when its adapter declares one;
2. `design:` followed by its first design reference: the path of its member-wide design, or else the locator and, after `#`, the selector of its first per-variant design in the scope's variant order;
3. its member identity, `<ui-id>.<member-key>`.

The key is explicit and reviewable: it is part of the [inventory digest](/guide/ui-verification#screen-keys-and-element-counts), so a human approves it with the mapping. The design reference is exact string equality on locator and selector, never fuzzy. Members of component-set scopes are [components](#components), never screens.

Screens are ordered by area, then title, then key, with screens that have no area last.

| Field | Meaning |
|---|---|
| `key`, `title` | The screen key, and the title of its primary occurrence's member. The **primary occurrence** is the first occurrence in a current inventory, in this order: current specifications before active changes in change ID order, then plan scope order, then canonical member order. |
| `area` | The capability path of the first requirement or scenario that the primary occurrence's UI scope links, in link order, resolved in the occurrence's project scope. Absent when the links resolve to no capability. |
| `status` | `specified` when an occurrence belongs to the current specifications, `planned` when all of them belong to active changes, `unspecified` when the screen exists only in the design catalog. |
| `group` | The catalog's group of an unspecified screen, such as a design page. |
| `behavior` | The union of the requirements and scenarios the occurrences' scopes link, each with `id`, `kind`, `title`, and the project `scope` it was resolved in. |
| `occurrences` | Each with its project `scope`, `uiScope`, `uiKind`, `member`, `memberKind`, flow `order`, `state`, the scope's mapping `approval`, and its `change` against the approved inventory: `added`, `moved`, `changed`, or `removed` for an approved member the current inventory lacks; absent when unchanged. A member without an approved inventory to compare with is unchanged. A screen that only removed members present is left out of the map and stays visible as a removed step of its flow. |
| `changes` | The active changes with an occurrence, each with its lifecycle `stage` as the [project snapshot](/reference/project-snapshot#changes) derives it and the occurrence's `memberChange`, or `unchanged`. |
| `variants` | The distinct variants of the occurrences with their `key` and `environment`. |
| `design` | `cells`: the occurrences' design coverage cells counted by `present`, `missingRequired`, `missingOptional`, and `notApplicable`; `thumbnail`: the first stored thumbnail of the primary occurrence in variant order, with the project `scope` that references it. An unspecified screen carries the catalog's design `reference` (`locator`, `selector`, `digest`) and one present cell. |
| `capture` | `state`: the aggregate state of the required captures of the occurrences in approved scopes, in the UI verdict's order (`failed`, `stale`, `unavailable`, `not-run`, `passed`), or `none`; `image`: the latest image, the actual image of the primary occurrence's first render capture that has one, else its expected image, with its `role`, `capture`, `variant`, `state`, and `media` (with its project `scope`). |
| `presence` | `designed-and-captured`, `design-only`, `captured-only`, or `none`, from whether a design cell is present and whether a capture image is named. |
| `elements` | The primary occurrence's declared element counts, `total` and `byType`; absent when it declares none. |

The map never changes a capture state, verdict, or approval to describe a screen.

## Flows

Each flow scope of the current specifications and of every active change is one flow, ordered by area, then title, then UI scope ID.

| Field | Meaning |
|---|---|
| `uiScope`, `scope`, `title`, `area`, `behavior` | The flow's UI scope ID, project scope, title, area as for a screen, and linked requirements and scenarios with titles. |
| `approval`, `verdict` | The scope's mapping approval and its capture verdict. |
| `steps` | The checkpoints of the current inventory in ascending order: `order`, `member`, `title`, `screen` (the screen key), and `change` (`added`, `moved` with its `approvedOrder`, or `changed`; absent when unchanged). |
| `start`, `end`, `stepCount` | The screen keys of the first and last step, and the number of steps. |
| `removed` | Approved checkpoints the current inventory lacks, with their approved `order`. |
| `recordings` | Per variant that plans a recording: the recording capture's `state` and `media`, with its project scope. |
| `unavailable` | Why a flow without a current inventory has no steps: its inventory is unavailable until `stele ui discover` runs. |

## Components

Members of component-set scopes are listed apart from screens, in scope order: `scope`, `uiScope`, `key`, `kind`, `title`, `state`, and a `design` summary as for a screen.

## Gaps

Each gap has a `kind`, its project `scope`, a `target`, the first linked requirement or scenario as `link` when there is one, and a readable `reason`. They are ordered by kind in the order below, then project scope (the specifications first), then target.

| Kind | Meaning | Target |
|---|---|---|
| `unspecified-screen` | A catalog screen whose key equals no screen key of the map and whose design locator and selector equal no design reference of any occurrence. It is also listed as a screen with status `unspecified`, without an area. | The catalog screen key |
| `inventory-missing` | A UI scope without a current inventory. | The UI scope ID |
| `design-missing` | A design coverage cell of a screen or component that is `missing-required` or `missing-optional`; the reason says which. | `<ui-id>.<member>.<variant>` |
| `capture-missing` | A required capture of an approved scope whose state is `not-run` or `unavailable`. | The capture ID |

Gaps are informational. `design-missing` with a required policy is also the `UI_DESIGN_MISSING` finding of `stele verify`; the map repeats it as information and adds nothing to verification.

## The design catalog

Without a catalog, "unspecified" would be empty: every UI scope links behavior. `stele ui catalog` asks the configured UI adapter to list every designed screen of the design sources your plans already name, validates the answer like an inventory, and stores it under `artifacts/ui/catalog/` with a record of the refresh. It exits `0` when it stored a catalog, `1` when the adapter answered with an invalid or failed catalog, or exited with `3` (provider unavailable), or wrote nothing, and `2` for invalid options. A failed refresh keeps the previous catalog.

The catalog is local state, like discovered inventories: a fresh clone shows `catalog.state: "absent"` until someone runs the command. It never feeds verification, needs no approval, and is not committed. The map's `catalog` carries the stored catalog's `provider`, `providerVersion`, `revision`, and number of `screens`, and the outcome of the last `refresh` (`current`, `unavailable`, or `invalid`, with a reason); `state` is `absent` when no valid catalog is stored.

An adapter that does not support `catalog` exits with code `3` or rejects the request. See [UI verification](/guide/ui-verification#the-catalog-operation) for the request and `UiDesignCatalogV1`, and `fixtures/ui-adapter/v1/catalog.schema.json` for its schema.

## Bounds

A map lists at most 2000 screens, 500 flows, 2000 components, and 500 gaps, in canonical order, and always carries the total of each in `totals`. Compare a list's length with its total to know that the map was cut. The digest covers the complete map. A catalog accepts at most 5000 screens.

## Media

Every media reference of the map (thumbnails, capture images, recordings) is a `UiMediaRef` with its project `scope`; a catalog thumbnail has none. The workspace host serves a digest the map references with `media/<hex>?map` and describes it with `api/media/<hex>?map`, from the verified local file or the verified stored copy, and answers not found for any other digest. A renderer that already has a scope-specific URL can keep using it.

## Fixtures

`fixtures/app-map/v1/` holds the canonical `app-map.json`, composed by the real composer from the committed, invented `projects/bookshop-ui` project: a current-specification flow and surface set that share a screen, a component set, element counts, a change with a reordered flow and a new screen, a stored catalog with an unspecified screen, a scope without an inventory, and stored captures. Every image the map references is a copy of a file in the project's `design/` folder, so a renderer can serve media by digest. `go run ./tools/reviewfixtures` regenerates it and `--check` fails when it is stale; `--materialize DIR --project bookshop-ui` prepares the project, with its captures and catalog stored, in `DIR`. The fixtures ship in `@jensvansteen/stele-spec`.

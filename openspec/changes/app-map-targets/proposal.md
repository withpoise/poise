## Why

The App map models an app as one skeleton: one record, one entry set, one site map per app. A product that exists as a web app and as a mobile app with the same behavior does not fit that. The two builds have different routers (a tab bar and stack navigation on mobile, a sidebar and URLs on web), different screens on one side only (a native share sheet, a printable receipt), and different gaps (the web recording lacks a screen the specification covers). Today the only choices are two apps, which duplicates the specifications and loses "this is the same behavior", or one blended record, which cannot say which build a screen, a route, or an edge belongs to.

Stele already has the concept that fits. A **target** is a place that produces evidence, configured once in `stele.config.json`; a specification declares the targets it covers and a requirement or scenario narrows them with `Targets:`; a UI scope already names the one target it is for (`target` is required when its linked behavior is targeted); and the replicas pattern says that the same behavior built for several targets needs its own evidence for each. The App map should reuse exactly that: one app, several targets, one shared specification, and one recording, skeleton, and set of gaps per target.

## What Changes

- **An app's targets come from its specifications, and optionally its configuration.** The targets of an app are the targets that the specifications at or below its folder declare, in the order in which they are declared (not alphabetical, so a web and mobile app reads Web, then Mobile), without `evidenceOnly` targets. A new optional `targets` list on `ui.apps.declare` entries splits an app by target on the map without adding `Targets:` lines or per-target evidence to its specifications; it is validated against the project's configured targets and combines with the specifications' targets by one stated rule (configured names first, in their listed order, then the specifications' others). No new registry is introduced, and an app with neither has no targets and is composed exactly as before.
- **The record is per target.** A target's recording lives in its own JSON Lines file, `openspec/app-map/record.<target>.jsonl` (and `openspec/changes/<change>/app-map/record.<target>.jsonl`), in the existing entry format with the target named in the header. Each target's explorer (expo-router or react-navigation on mobile, a web router on web, whether or not the code is shared) writes only its own file, so re-recording one target never touches the other's diff. The existing `record.jsonl` and its `schemaVersion` 1 are unchanged and keep describing untargeted apps.
- **Specifications stay shared.** Nothing new is written in a specification. A flow or journey applies to every target of its app unless a `Targets:` line, or the target of its UI scope, narrows it. Screens carry one key across targets, as they already do across scopes, so the web and mobile versions of a screen are one screen with a recorded side per target.
- **Composition per app and target.** `ProjectAppMapV1` gains optional fields only: each app lists its targets with their record state and counts; each screen lists, per target, whether it is specified for the target, whether the target's record has it, and what the record says (route, source, states, edges, captures, design, elements), plus a deterministic spread (`all`, `some`, `one`) and the aspects in which its target sides differ; flows, edges, skeletons, gaps, and overlay entries carry their `target`. Each target has its own skeleton, so a tab bar and a sidebar are different entries. Screens and journeys that exist on only some targets are marked, and a gap names the target where the specification covers it and the recording lacks it.
- **Change overlays per target.** An overlay lists, per touched app and target, the footprint, the flows with their marks, the screens, the edges, and the skeleton as the change leaves it, and says per app which targets the change touches.
- **Join UI scopes to the map.** An overlay also lists every UI scope of the change with the screens and components it presents, and each overlay screen names the scope and member that present it, so a review can start from where a change lands in the app and open a screen's design and capture comparison without joining anything itself. The overlay still carries no approval, verdict, or finding.
- **Check, replay, and routes per target.** `stele ui map check` validates each target's record on its own and adds `APP_MAP_SOURCE_OUTSIDE_TARGET` (a recorded source file outside the target's `paths`, like `ANCHOR_TARGET_OUTSIDE_PATHS`) and `APP_MAP_RECORD_TARGET_MISSING`. `stele ui map normalize`, `replay`, `routes`, and `check` accept the existing `--target NAME`, repeatable. A different program per target can be configured, because a mobile flow runner and a web one are different programs.
- **Plan entries name their target.** `entry`, `journey`, and `app` entries of `openspec/app-map/plan.json` may name a `target`, and an `entry` of an app with targets must.
- **Fixtures, documentation.** A second invented ride-hail fixture project with the rider app on web and mobile, composed beside the existing one, whose bytes and digest do not change; `docs/reference/app-map.md` and `docs/guide/targets.md` gain the targets sections.
- **Additive and versioned.** Every new field is optional and omitted when empty, so a project without targeted apps produces byte-identical map JSON, digest, record handling, check output, and fixtures. `ProjectAppMapV1` keeps `schemaVersion` 1. The record format keeps `schemaVersion` 1 because no existing line changes: a target record is a new file, and only its header gains the optional `target` field that `record.jsonl` must not carry.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `app-map`: adds requirements only, so no current requirement changes wording. The `app-map` specification is still the unarchived change `app-map`; this change's delta is written against it as ADDED requirements and merges when both are archived (see `design.md`, Depends on).

## Impact

- `internal/stele/app_map*.go`: target discovery for apps (`app_map_apps.go`), target record loading, normalization, and checks (`app_map_record.go`, `app_map_check.go`), per-target composition of screens, edges, flows, skeletons, gaps, and overlays, the scope index of overlays, per-target replay and routes storage (`app_map_replay.go`, `app_map_routes.go`), per-target plan entries (`app_map_plan.go`), the command line (`app_map_cli.go`), `ui.apps.declare[].targets` and the optional per-target commands in `ui_config.go`.
- Contracts: additive optional fields on `ProjectAppMapV1`; a new `fixtures/app-map/v1/` fixture project and map. The existing app map fixture, `ProjectSnapshotV1`, `ReviewSnapshotV1`, `UiReviewV1`, `UiAdapterInventoryV1`, and their digests do not change. `UiAdapterRequestV1` gains the optional `target` on the `routes` and `replay` operations.
- No new dependency, no network access, and nothing runs while composing the map.
- The renderer change is `ui-app-map-targets` in `stele-ui` and depends on this change's release.

## Depends on

- app-map

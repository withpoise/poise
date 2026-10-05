## Context

`app-map` (released in 0.1.0-rc.26 and rc.27, still an active change in this repository) composes `ProjectAppMapV1` from specification folders, the record `openspec/app-map/record.jsonl`, UI plans, inventories, and captures. It models each app once: one record, one set of entries, one skeleton, one site map. What exists today that this change builds on:

- **Targets** (`verification-targets`): `stele.config.json` is the only registry; a specification declares `targets: a, b` on its first line; a requirement or scenario narrows with `Targets:`; `evidenceOnly` marks a target that proves without implementing; `paths` say where a target's code and tests live; commands take `--target NAME`, repeatable; Stele lists targets ordered by name. The replicas pattern is "the same behavior built for several targets, each needing its own evidence".
- **UI scopes already name a target.** A UI scope has an optional `target`, required when its linked behavior declares targets (`UI_PLAN_INVALID` otherwise, `UI_PLAN_UNKNOWN_ID` when the behavior does not apply to it). A project that builds one app twice therefore already plans one flow scope or surface set per target, each with its own design, inventory, variants, and captures. `UiReviewV1` carries the scope's `target` and every variant's environment.
- **Screen identity is a project-wide key.** An inventory member's `screen` key, and a record screen's `id`, are the same namespace, so the design side and the recorded side join by exact equality.
- **The record is one file per scope.** `record.jsonl` for the project and one per change, with a header, then screens, states, edges, flows, entries, and captures in canonical order. A failed check names a line.
- **The skeleton, overlay, and gaps are per app today.** Entries, depth and parent, edge roles, exits, and journeys are computed per app from the one record; an overlay's footprint, flows, screens, edges, and skeleton are per app; a gap names its app.

So the pieces needed are: which targets an app has, a record per target, and every per-app list made per app and target where the app has targets.

## Goals / Non-Goals

**Goals:**

- One app with several targets, from the specifications that already declare them, with no new registry.
- A separate record, skeleton, route list, replay result, and set of gaps per target, written by one explorer per target.
- Shared specifications: a journey applies to every target of its app unless narrowed, and a screen is one screen across targets.
- Marks for what exists on only some targets, a hint for what differs on a screen shared by targets, and gaps where the specification covers a target and the recording lacks it.
- A change overlay per target that says which targets a change touches, and a join from the overlay to UI scopes so a renderer can start from where a change lands and drill into a screen's design and capture comparison.
- Purely additive: a project without targeted apps keeps every byte and digest.

**Non-Goals:**

- Deciding that two screens recorded under different keys are the same screen. The key is the identity; an explorer for each target records the key the inventory declares.
- Comparing images, or deciding that a web screen matches a mobile one. The comparison hint lists aspects that differ and is never a verdict.
- Running an explorer, an agent, or a runner other than through the existing configured programs.
- A target-specific apps root or a second app registry; targets are not apps.
- Any verdict, finding, attention item, or approval derived from targets, markers, or overlays.

## Decisions

### 1. An app's targets: declared by its specifications, optionally named by the configuration, in declared order

The targets of an app are the combination of two sources.

- **Specifications.** The distinct names in the first-line `targets` field of the current specifications at or below the app's folder and of the delta specifications of active changes, minus `evidenceOnly` targets (an end-to-end suite has no screens). Names are taken in order of first appearance: current specifications in path order, then delta specifications in change ID then path order, each in the order of its `targets` list. `targets: web, mobile` therefore lists Web, then Mobile.
- **Configuration.** `ui.apps.declare[].targets` is a non-empty list of configured, non-`evidenceOnly` target names for the app at that entry's path, including a structural app (the entry already replaces its `id` and `title` there). It makes the app targeted for the map without touching its specifications: no `Targets:` line, no plan entry, no per-target evidence, nothing in `stele verify`. This is the escape hatch for a project that wants one app shown per target but does not want per-target evidence.
- **Combination rule.** The configured names come first in their listed order, then the specifications' names the list does not name, in their order of first appearance. So the configuration can fix an order the specifications do not give, and a specification's target is never lost. Each target records whether the specifications, the configuration, or both name it, so a renderer and a reviewer can see where it came from.
- **Validation.** The list is strictly decoded like every `ui` object: an unknown or `evidenceOnly` target, a name that is not configured, an empty list, a repeated name, or any `targets` in a project that configures none is exit code `2` naming the entry.
- **Order is not alphabetical.** Stele lists targets by name elsewhere (the target matrix, the index). The app map follows the order the people who wrote the specifications and the configuration chose, so the page can show Web | Mobile. The order is part of the map's bytes, so it is deterministic and covered by the digest.
- An untargeted specification inside an app with targets applies to every target of the app (confirmed).
- **A config-split app cannot narrow by specification.** With untargeted specifications every screen is specified for every target, so a screen that only one target builds reports an `unrecorded-screen` gap for the others. The gap is informational and the fix is the `Targets:` narrowing the escape hatch deliberately avoids; the design accepts this trade-off.
- *Alternative: `targets` as an app field outside `ui.apps`.* Rejected: `ui.apps.declare` already is where an app's id and title are overridden.
- *Alternative: derive targets from which record files exist.* Rejected: a target that the specification or configuration covers and the explorer never ran for is exactly the gap to show.
- *Alternative: model web and mobile as two apps.* Rejected by Jens: the specifications and behavior are shared.

### 2. One record file per target, same entry format

`openspec/app-map/record.<target>.jsonl`, and `openspec/changes/<change>/app-map/record.<target>.jsonl` for a change. Header, entries, canonical form, ordering, and `APP_MAP_RECORD_INVALID` are those of the existing record, with one addition: the header of a target record names its `target`, which must equal the file name and be a configured, non-`evidenceOnly` target that at least one app has. `record.jsonl` must not name a target.

- *Alternative: a `target` on every entry of one file (schema version 2).* Rejected: it interleaves two explorers' output in one diff, makes re-recording one target rewrite lines of the other, forces a version bump and a migration of every existing record, and needs every entry kind's ordering rule to be extended. Separate files keep the released format untouched and let a project record one target before the other.
- *Alternative: a folder per target (`openspec/app-map/<target>/record.jsonl`).* Rejected: a target named like a file of the folder (`plan`) would collide, and `record.<target>.jsonl` globs as one family.
- **Same screen id on both targets is one screen.** An explorer for each target records the project-wide key. Entry screens, edges, and flows are each record's own, so the two skeletons can differ. A screen of an app with targets that appears in `record.jsonl` is reported by the check (`APP_MAP_RECORD_TARGET_MISSING`), because it says nothing about which build it is; a project migrates by moving its lines into the target files and running `stele ui map normalize`.
- A target record can cover several apps, as `record.jsonl` does; an `entry` names the app and must name an app that has the target.
- Version note: the record keeps `schemaVersion` 1. If a later change needs per-entry targets, that is the record's version 2.

### 3. Screens stay one object, with a side per target

`screens` stays one list keyed by screen key, so "shared across targets" is a fact of one object and no renderer joins two lists. A screen of an app with targets gains `targets`: one entry per target of the app that either specifies the screen or records it, with `specified`, `recorded`, and the recorded route, source, states, edges (`leadsTo`, `reachedFrom`), captures per revision, the target's design summary, capture summary, and element counts. The top-level `route`, `source`, `states`, `leadsTo`, `reachedFrom`, and `recordedCaptures` of such a screen stay empty (they describe the untargeted record), and `recorded` is false.

- **Specified for a target** comes from what already exists: an occurrence's UI scope has a `target`, so the screen is specified for it; an occurrence of an untargeted scope is specified for every target of the screen's app.
- **Spread** summarizes the targets where the screen exists, the union of specified and recorded: `all` (every target of the app), `one` (exactly one, named), or `some`. The renderer words "both", "web only", "mobile only" from it.
- **Comparison hint** (`comparison`): for a screen present on at least two targets, the aspects in which the target sides differ, from `title`, `states`, `leadsTo`, `reachedFrom`, and `elements`. A route or a design differing is expected across targets and is not an aspect. The hint is a list of names, never a score.
- *Alternative: one screen object per target and key.* Rejected: it moves the cross-target join into every client, which is the second source of truth the app map exists to avoid, and it doubles the screen count for the header.
- *Alternative: compare designs by digest.* Rejected: designs of two targets differ by construction.

### 4. Lists that describe a record gain a `target`

Edges, flows that come from a record, skeletons, journeys, route and replay results, per-target record states, overlay apps, flows, screens, and edges, and gaps carry an optional `target`, and are one entry per target. A flow scope's `target` is its UI scope's. This keeps every list flat, ordered by the existing rule with the target as the last key before the final tie-break, and an untargeted entry keeps its bytes. An edge key is unique within one target's record, so the pair (target, key) is the identity.

- **Siblings.** Flows of one journey on several targets are the same journey. Two flows are siblings when they belong to the same app, have different targets, and either their first linked requirement or scenario is the same (the rule the overlay already uses to match a change's flow scope to a current one) or, for recorded flows without linked behavior, they have the same record `id`. A flow lists its siblings, and its `spread` is computed from itself and them. Spread is the marker of a journey in the journeys list.
- *Alternative: a `journeys` list that groups flows.* Considered; siblings keep the existing flow list intact and need no new top-level collection. If a renderer needs a grouped list it is a trivial fold over `siblings`.

### 5. A skeleton per app and target

For an app with targets, `skeletons` has one entry per target instead of one per app, computed by the existing rules from that target's record: the entries recorded by that explorer (a tab bar's three tabs on mobile, a sidebar's items on web), approved plan entries for that target, depth, parent, edge roles, exits, unreachable, and journeys. An app target without a record has a skeleton of its specified screens only, with every entry inferred and the screens unreachable, so the renderer has something honest to show with the gap.

### 6. Gaps name the target

Existing kinds apply per target when the app has targets and carry `forTarget`: `unrecorded-screen` (a screen specified for a target whose record exists and lacks it), `unrecorded-route` (the target's stored route list has a route that its record's screens do not name), and the others unchanged. Three kinds are new, ordered after `unrecorded-screen`: `unrecorded-target` (the specification covers a target of an app and no record of it exists), `unrecorded-journey` (a journey specified for a target whose record exists has no recorded flow on it), and `recorded-not-specified` (a screen recorded on a target that no occurrence specifies it for; informational, since specifications may lag). The field is named `forTarget` because the gap's existing `target` is the subject of the gap (a screen key, a route). This naming collision is open question 1.

### 7. Overlays per target, and a join to UI scopes

An overlay's `apps`, `flows`, `screens`, `edges` are per app and target. The new `touches` lists, per touched app, the touched targets and their extent, which is what "this change touches only mobile" reads. Because the change's UI scopes are already per target, the overlay's design comparison and capture comparison of a screen compare the change's occurrence for that target with the current specification's occurrence for the same target.

For a review that starts from the map, each overlay screen names its **occurrence**: the UI scope, member, and member kind that present it, and the overlay lists every UI scope of the change in `scopes` with its kind, title, `target`, app, the screen keys and component keys it presents, and whether a current inventory exists. This is the only join the renderer needs: it opens the scope and member in the `UiReviewV1` it already reads, where the approval, verdict, design coverage, captures, and variants stay. The overlay itself keeps carrying no approval, verdict, or finding, which the existing requirement forbids and which this change leaves in force, so `scopes` has no state of its own beyond identity and join keys.

- *Alternative: copy approval and verdict into the overlay.* Rejected: it would break the overlay's "no verdict, approval" rule and duplicate the UI review, which has the decisions and their digest.
- *Alternative: let the renderer join occurrences of `screens` to the UI review.* Possible for specification screens (an occurrence has the scope and member), but an overlay screen has no occurrence reference today, and component sets and scopes without inventory would then be unreachable from the map. The `scopes` list is what guarantees that no UI scope of a change is lost when its review starts from the map.

### 8. Check per target

`stele ui map check` runs its existing checks for each record on its own, with the target in each finding's target text, and adds two findings: `APP_MAP_SOURCE_OUTSIDE_TARGET` (a recorded `source` file that matches none of the target's `paths`, the same rule as `ANCHOR_TARGET_OUTSIDE_PATHS`, so a mobile record cannot cite a web file; shared code in both targets' paths is fine) and `APP_MAP_RECORD_TARGET_MISSING` (a screen of an app with targets in the untargeted `record.jsonl`, or a target record whose target no app has). `APP_MAP_SCREEN_UNRECORDED` is evaluated per target, against the screens specified for that target. `--target` selects records as it selects scenarios elsewhere, and `--target` in a project without targets is exit code `2`.

### 9. Replay and routes per target, with an optional program per target

A mobile flow runner (Argent flows) and a web one are different programs. The replay and routes requests carry the `target`, results are stored per target (`artifacts/ui/map/replay.<target>.json`, `routes.<target>.json`), and the configuration may name a different program per target, `ui.replay.targets.<target>.command` and `ui.adapter.targets.<target>.command`, falling back to the single command. Invalid entries are exit code `2` like every other `ui` object problem.

### 10. Plan entries name a target

An `entry` of an app with targets has no meaning without a target, since entries are per skeleton; it must name one, or `APP_MAP_PLAN_INVALID`. A `journey` entry may name the target it applies to, and without one it applies to the recorded flow of that id on every target. Approval digests of existing entries do not change because the field is omitted when empty.

### 11. Additive, deterministic, offline

Every new field is `omitempty`, and nothing is emitted for an app without targets, so existing fixtures, digests, and approvals keep their bytes. The record stays `schemaVersion` 1. Ordering rules gain the target as a sort key after the existing keys. Composition still reads saved state only.

## Risks / Trade-offs

- **Specifications or configuration must name the targets.** Either `targets:` on the specifications (with per-target evidence) or `ui.apps.declare[].targets`.
- **Screen keys across targets depend on the explorers.** If the mobile and web explorers name the same screen differently the map shows two screens, each on one target. → The check cannot know; the inventory `screen` key (approved with the mapping) is what both explorers should read, and the spread marker makes the mismatch visible rather than hiding it.
- **Per-target lists grow.** A two-target app doubles edges and skeletons. → The existing bounds apply to the flat lists and the totals report every one; overlays keep their own bound.
- **Name collision on gaps.** `target` is already the gap's subject. → `forTarget` (open question 1).
- **The `app-map` specification is not merged.** Adding requirements to a capability whose spec is still an active change relies on archive order. → See Depends on.

## Verification

Every scenario is proven in process by the existing composer and check tests: a temporary ride-hail style project built by the tests, a stub explorer's record files, the stub UI adapter and runner the existing map tests use. The fixture project is invented (a rider app on two targets); nothing comes from another repository. The linkage plan holds the levels and their rationale.

## Migration Plan

Additive only. A project without targeted apps changes nothing. A project with a targeted app and one `record.jsonl` gets `APP_MAP_RECORD_TARGET_MISSING` from the check, and the map shows each target as unrecorded until its record exists; the migration is to split the lines by target and run `stele ui map normalize`. Plan entries, approvals, and fixtures of untargeted apps keep their digests.

## Resolved Questions

Jens approved the plan with these answers:

1. The order of an app's targets is the order in which the specifications and the configuration declare them (Web | Mobile), not alphabetical; core orders them and the page keeps core's order.
2. An untargeted specification inside a targeted app applies to every target of the app.
3. An app-level configuration escape hatch exists: `ui.apps.declare[].targets`, strictly validated, combined deterministically with the specifications' targets (decision 1).

## Open Questions

1. **Gap field name.** `forTarget` avoids the clash with the gap's `target`; renaming the old field is a contract break and is not proposed.
2. **Per-target program configuration.** Is `ui.replay.targets.<target>.command` and `ui.adapter.targets.<target>.command` enough, or should the routes analyzer get its own `ui.routes` object?
3. **Comparison aspects.** Is the list `title`, `states`, `leadsTo`, `reachedFrom`, `elements` the right set of aspects to hint at?
4. **Archive order.** `app-map-targets` adds requirements to the `app-map` capability, which is still an active change, so it must archive after `app-map`.

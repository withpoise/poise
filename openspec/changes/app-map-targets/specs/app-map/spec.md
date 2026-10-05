<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Identify the targets of an app
Verification-ID: req.appmap.e8b4de34b53e
An app SHALL have the targets that its specifications declare and that the configuration names for it, in one deterministic order. The specifications' targets SHALL be the distinct names in the `targets` field of the first-line annotation of every current specification and every delta specification of an active change at or below the app's path, without the targets that are `evidenceOnly`, taken in the order in which each name first appears: current specifications in path order, then delta specifications in change ID order and then path order, each read in the order of its `targets` list. The configuration MAY name targets for an app with `targets` on an entry of `ui.apps.declare`, a non-empty list of target names that SHALL each be a configured target that is not `evidenceOnly` and SHALL NOT repeat, which applies to the app at the entry's path, including a structural app, as the entry's `id` and `title` do, and SHALL add no `Targets:` line, plan entry, or evidence requirement to any specification. The app's targets SHALL be the configured names in their listed order, followed by the specifications' targets that the list does not name in their order of first appearance, and this order, not name order, SHALL be the order of the app's targets wherever the map lists them. An untargeted specification at or below the app's path SHALL apply to every target of the app. An app with neither declared nor configured targets SHALL have no targets and SHALL be composed, recorded, checked, and presented exactly as before, and a project without a targeted app SHALL produce a map with byte-identical canonical JSON and digest. Each app with targets SHALL list, for each of its targets, the target's name, whether the specifications, the configuration, or both name it, the state of the target's record (`absent`, `recorded`, or `invalid`, with its revision and explorer when recorded), and the numbers of screens, flows, and edges that belong to the app on that target. The map's record state SHALL list the same record states per target. Apart from `targets` on `ui.apps.declare`, no new configuration, registry, or app field SHALL declare a target: a name in a specification that is not a configured target SHALL stay a verification error as it is today, and a `targets` entry that is malformed, empty, repeated, unknown, or `evidenceOnly`, or that appears in a project whose configuration has no `targets`, SHALL stop every command with exit code `2` naming the entry, as any other invalid `ui.apps` object does.

#### Scenario: List the targets of an app from its specifications
Verification-ID: scn.appmap.dd0f81586e84
- **WHEN** the specifications below an app declare the targets `a` and `b` and the specifications below another app declare none, and the project also configures an `evidenceOnly` target `c` that one of the first app's specifications declares
- **THEN** the map lists the targets `a` and `b` for the first app and none for the second, lists no target `c`, gives each target its record state and counts, and the second app and the project's other lists are as before

#### Scenario: Order the targets as the specifications declare them
Verification-ID: scn.appmap.d7bdfc58bfd9
- **WHEN** the first specification of an app declares `targets: b, a`, a later specification declares `targets: a, c`, and `b`, `a`, and `c` are configured targets
- **THEN** the app's targets are `b`, `a`, `c` in that order in the app, its records, its screens' sides, its flows, its skeletons, and an overlay's `touches`, and not in name order

#### Scenario: Split an app by target in the configuration
Verification-ID: scn.appmap.543e88994632
- **WHEN** `ui.apps.declare` gives the structural app `apps/first` the `targets` `b` and `a`, its specifications are untargeted, and another of its specifications declares `targets: c, a`
- **THEN** the app's targets are `b`, `a`, `c`, each marked with whether the configuration, the specifications, or both name it, the untargeted specifications apply to all three, no `Targets:` line, plan entry, or evidence requirement is added to any specification, and `stele verify` reports what it reported without the configuration

#### Scenario: Reject invalid targets in the apps configuration
Verification-ID: scn.appmap.dc2eb084a8c3
- **WHEN** `ui.apps.declare` lists a target that `stele.config.json` does not configure, an `evidenceOnly` target, an empty list, or a repeated name, or lists targets in a project that configures none
- **THEN** every command exits with code `2` naming the entry, and no map is composed

#### Scenario: Apply an untargeted specification to every target
Verification-ID: scn.appmap.e2d2a7582f92
- **WHEN** an app has one specification declaring targets `a` and `b` and another untargeted specification whose behavior a screen presents
- **THEN** the screen is specified for `a` and for `b`

#### Scenario: Keep an untargeted project byte-identical
Verification-ID: scn.appmap.9b8cfc908d55
- **WHEN** the map of a project whose specifications declare no target is composed before and after this change
- **THEN** the canonical JSON and the digest are identical, and no field of this change appears in it

### Requirement: Record each target of an app apart
Verification-ID: req.appmap.cbc309bf78b8
A target's recording SHALL be a JSON Lines file, `openspec/app-map/record.<target>.jsonl`, and the recording of the app as a change leaves it for that target SHALL be `openspec/changes/<change>/app-map/record.<target>.jsonl` when it exists. A target record SHALL have the entries, canonical form, ordering, and validity rules of the record, SHALL have a `schemaVersion` of `1`, and SHALL carry in its `header` entry the `target` it records, which SHALL equal the target in its file name; `record.jsonl` SHALL NOT carry a `target`. A target SHALL be a configured target that is not `evidenceOnly` and that at least one app has. A target record MAY hold screens of several apps, and an `entry` entry of it SHALL name an app that has the target. A target record that breaks a rule SHALL be reported as `APP_MAP_RECORD_INVALID` naming its file and line, a header target that differs from the file name SHALL be such a finding, and no map SHALL be composed from an invalid record of that target while the other targets' records are used. `stele ui map normalize` SHALL rewrite a target record into canonical form like the record, SHALL accept `--target NAME`, repeatable, to select records, and SHALL leave a canonical file byte-identical. An explorer SHALL write only its own target's file, and Stele SHALL NOT run it. A screen with the same `id` in the records of two targets SHALL be one screen of the map, which is how the specification's shared behavior is joined with no mapping of its own.

#### Scenario: Read the records of two targets
Verification-ID: scn.appmap.c3ba56ebf668
- **WHEN** a project has the records `record.a.jsonl` and `record.b.jsonl`, each with its header target, screens, edges, a flow, and entries of its own, and both record a screen with the same id
- **THEN** the map states a record per target with its revision and explorer, lists the screen once with a side for each target, and lists each target's edges, flows, and entries apart

#### Scenario: Reject a target record that names the wrong target
Verification-ID: scn.appmap.c1c680e38069
- **WHEN** `record.a.jsonl` has a header with the target `b`, and `record.jsonl` has a header with a target
- **THEN** the check reports `APP_MAP_RECORD_INVALID` for each naming its file and line, composes no map from `record.a.jsonl`, and still composes the other targets' records

#### Scenario: Record one target without touching the other
Verification-ID: scn.appmap.41899aa07304
- **WHEN** an explorer rewrites `record.a.jsonl` and `stele ui map normalize --target a` runs, then runs again
- **THEN** the first run writes the canonical form of `record.a.jsonl` only, leaves `record.b.jsonl` byte-identical, and the second run leaves both byte-identical

### Requirement: Check each target's record
Verification-ID: req.appmap.3713d1b85f10
`stele ui map check` SHALL verify every target record of the project and of each active change on its own, deterministically from the repository alone and under the same conditions as the check of the record, and SHALL apply to each its findings `APP_MAP_RECORD_INVALID`, `APP_MAP_SOURCE_STALE`, `APP_MAP_ENTRY_UNKNOWN`, `APP_MAP_FLOW_BROKEN`, `APP_MAP_FLOW_FILE_STALE`, and `APP_MAP_ROUTE_UNKNOWN`, each naming the target. `APP_MAP_SCREEN_UNRECORDED` SHALL be reported for a target whose record exists, for a screen key that a UI scope of the current specifications presents and that is specified for the target, and SHALL NOT be reported for a screen that is not specified for it. The check SHALL also report, as errors: `APP_MAP_SOURCE_OUTSIDE_TARGET`, a recorded `source` file that matches none of the `paths` of the record's target, naming the screen, the file, the target, and its paths, with a file that matches the paths of several targets accepted by each of them; and `APP_MAP_RECORD_TARGET_MISSING`, a screen of an app that has targets in `record.jsonl`, or a target record whose target no app has, naming the screen or file. `--target NAME`, repeatable, SHALL select the records to check, a `--target` that names no configured target or any `--target` in a project without targets SHALL exit with code `2` before anything is checked, and the exit codes and the isolation from `stele verify`, `validate`, `check`, and `ui show` SHALL be those of the check of the record.

#### Scenario: Report a recorded source file outside the target
Verification-ID: scn.appmap.d6a58db61a5c
- **WHEN** a screen of `record.a.jsonl` names a source file that matches the paths of target `b` and not those of target `a`, and another screen of `record.b.jsonl` names a file that matches the paths of both
- **THEN** the check reports `APP_MAP_SOURCE_OUTSIDE_TARGET` for the first naming the screen, the file, the target `a`, and its paths, reports nothing for the second, and exits with code `1`

#### Scenario: Report a screen specified for one target and missing from its record
Verification-ID: scn.appmap.6ab3264f13a9
- **WHEN** a UI scope of target `a` presents the screen key K, the record of target `a` lacks K, and the record of target `b` has K but no scope presents K for `b`
- **THEN** the check reports `APP_MAP_SCREEN_UNRECORDED` naming K and target `a`, and none for `b`

#### Scenario: Report a record that is not split by target
Verification-ID: scn.appmap.4dd36f843ee3
- **WHEN** `record.jsonl` holds a screen of an app that has targets, and a file `record.d.jsonl` exists although no app has the target `d`
- **THEN** the check reports `APP_MAP_RECORD_TARGET_MISSING` for the screen and for the file, and exits with code `1`

#### Scenario: Select one target to check
Verification-ID: scn.appmap.6b552db7c26e
- **WHEN** the check runs with `--target a` in a project whose record for `b` has a stale source file, and then with `--target z` that no configuration names
- **THEN** the first reports nothing for `b` and exits with code `0` for a consistent `a`, and the second exits with code `2` before checking anything

### Requirement: Describe each screen by target
Verification-ID: req.appmap.4140ea182b5a
A screen of an app that has targets SHALL list `targets`: one entry for every target of its app that specifies the screen or whose record has it, in the app's target order, each with whether it is `specified` for the target and `recorded` in the target's record, and, from the target's record, the route, source file, states, the keys of the screens it leads to and is reached from, and the recorded captures per revision, and from the target's occurrence, its design summary, capture summary, and element counts. A screen SHALL be specified for a target when an occurrence of it belongs to a UI scope of that target, or to an untargeted UI scope of its app. For such a screen the top-level route, source file, states, edges, and recorded captures SHALL be absent and `recorded` SHALL be false, because they belong to the untargeted record.

A screen SHALL carry its `spread`: the targets on which it exists, as the union of those that specify it and those whose record has it, and its `extent`, `all` when it exists on every target of its app, `one` when on exactly one, and `some` otherwise. A screen on at least two targets SHALL carry `comparison`: the aspects in which its sides differ, from `title`, `states`, `leadsTo`, `reachedFrom`, and `elements`, ordered in that order and omitted when none differs. The comparison SHALL be informational: it SHALL NOT compare images, SHALL NOT treat a different route or design as an aspect, and SHALL produce no finding, verdict, or requirement.

#### Scenario: Describe a screen shared by two targets
Verification-ID: scn.appmap.1bfdea549c86
- **WHEN** screen K is recorded on targets `a` and `b` with the same states but a different edge out of K on each, and each target's UI scope presents it
- **THEN** K lists a side for `a` and one for `b`, each specified and recorded with its own route, source file, edges, and design summary, its spread is `a` and `b` with extent `all`, and its comparison lists `leadsTo`

#### Scenario: Mark a screen that exists on one target
Verification-ID: scn.appmap.b794030ec45a
- **WHEN** a screen is presented only by a UI scope of target `a` and recorded only in `record.a.jsonl`, in an app with the targets `a` and `b`
- **THEN** its spread names `a` with extent `one`, its entry for `b` is absent, and it carries no comparison

#### Scenario: Show a screen recorded where no specification places it
Verification-ID: scn.appmap.807d110bcbd7
- **WHEN** a screen is recorded on target `b` and only a UI scope of target `a` presents it
- **THEN** its entry for `b` is recorded and not specified, its spread names `a` and `b`, and no finding or verdict changes

### Requirement: Present flows and journeys by target
Verification-ID: req.appmap.f57827ccc6fe
A flow of an app that has targets SHALL carry its `target`: the target of its UI scope for a flow scope, and the target of its record for a recorded flow, so a flow scope without a target in such an app SHALL apply to every target of the app and SHALL be listed once per target. The flows of one journey on several targets SHALL be siblings: two flows of the same app with different targets whose first linked requirement or scenario is the same, or, for recorded flows without linked behavior, that have the same record `id`. A flow SHALL list its `siblings`, each with the flow's ID, project scope, and target, and SHALL carry its `spread` and `extent` as a screen does, computed from its own target and its siblings'. The journeys of a skeleton SHALL carry the same spread. The ordering of flows SHALL gain the target as its key after the existing ones, and a flow without targets SHALL keep its bytes.

#### Scenario: Group the flows of one journey across targets
Verification-ID: scn.appmap.f966f2a71126
- **WHEN** a flow scope of target `a` and a flow scope of target `b` link the same first requirement, and a recorded flow with the same title exists only on target `a`
- **THEN** the two flow scopes are siblings, each lists the other with its target, both have spread `a` and `b` with extent `all`, and the recorded flow lists no sibling

#### Scenario: Mark a journey that one target lacks
Verification-ID: scn.appmap.0cf143a80edc
- **WHEN** a flow scope with target `a` links behavior that no flow scope of target `b` links, in an app with the targets `a` and `b`
- **THEN** its spread names `a` with extent `one` and it lists no sibling

### Requirement: Compose a skeleton per app and target
Verification-ID: req.appmap.cc141a6eab11
For every app that has targets and every target of it, the map SHALL carry a skeleton of the app on that target, computed from that target's record by the rules of the skeleton of an app and carrying its `target`: the target's `entries` (recorded, approved for the target, or proposed, and inferred when none), the `depth`, `parent`, and edge `role` of its screens and edges, its exits, its unreachable screens, and its journeys with their spread. Edges SHALL carry their `target` and SHALL be listed per target, and an edge's key SHALL be unique within its target. An app target without a record SHALL have a skeleton of the screens specified for it, with each such screen unreachable and the first screen its inferred entry, so that a gap has something to show. A skeleton of one target SHALL NOT use the edges, entries, or screens of another, the same record and plan SHALL produce a byte-identical skeleton, and an app without targets SHALL keep its one skeleton.

#### Scenario: Give each target its own entries and edges
Verification-ID: scn.appmap.fedcab28c982
- **WHEN** target `a` records three entry screens and target `b` records one, with different edges between the screens they share
- **THEN** the app has two skeletons, each with its own entries, depths, parents, and edge roles computed from its own record only, and neither lists the other's edges

#### Scenario: Show a target that has no record
Verification-ID: scn.appmap.8797bda4e187
- **WHEN** an app has targets `a` and `b`, records only `a`, and specifications place screens P and Q on `b`
- **THEN** the skeleton for `b` lists P and Q as unreachable with an inferred entry, and the skeleton for `a` is unaffected

### Requirement: List gaps by target
Verification-ID: req.appmap.fc4c96227518
For an app that has targets, a gap SHALL carry `forTarget`, the target it concerns. `unrecorded-screen` SHALL name a screen specified for a target whose record exists and lacks it, and `unrecorded-route` SHALL name a route of the target's stored route list that no screen of the target's record names. The map SHALL add, ordered after `unrecorded-screen`: `unrecorded-target`, a target of an app for which the specifications declare behavior and no record exists; `unrecorded-journey`, a journey specified for a target whose record exists that has no recorded flow on it; and `recorded-not-specified`, a screen recorded on a target that no occurrence specifies it for. The ordering of gaps SHALL use `forTarget` as a key after the existing ones. Gaps SHALL stay informational: they SHALL produce no diagnostic, verdict, attention item, approval, or exit code, and a gap of an app without targets SHALL keep its bytes.

#### Scenario: Show where the specification covers a target and the recording lacks it
Verification-ID: scn.appmap.e4392e013d84
- **WHEN** an app has targets `a` and `b`, a screen is specified for both, the record of `a` has it, the record of `b` exists without it, and a third target `c` of the app has no record
- **THEN** the map lists `unrecorded-screen` for the screen on `b`, `unrecorded-target` for `c`, and nothing for `a`, and `stele verify` and `stele validate` report what they reported without the map

#### Scenario: Keep a narrowed screen from being a gap
Verification-ID: scn.appmap.4083f2c6929f
- **WHEN** a screen is presented only by a UI scope of target `a` and target `b`'s record exists without it
- **THEN** no gap names the screen for `b`

### Requirement: Overlay a change by target
Verification-ID: req.appmap.9773d35de9ef
An overlay SHALL describe a change per app and target when the app has targets: its `apps`, `flows`, `screens`, and `edges` SHALL each carry their `target`, with one entry per touched app and target, and the footprint of an app on a target SHALL count only what the change alters on that target. A flow scope or screen occurrence of the change SHALL revise, and be compared with, the current specification's flow or occurrence of the same target, and a change's target record SHALL be diffed against the current record of the same target. The overlay SHALL carry `touches`: for each app it touches, the targets it touches and the extent, `all`, `some`, or `one`, over the targets of the app. The skeleton of a touched app on a target SHALL be computed from the change's record of that target as the overlay requirement defines, and an overlay SHALL state the state of the change's record for each target. A screen's design comparison and capture comparison SHALL be those of its target, and the overlay SHALL NOT change any capture state, verdict, or approval.

#### Scenario: Touch only one target of an app
Verification-ID: scn.appmap.37464dcdd342
- **WHEN** an active change adds a screen and moves a step in a flow scope of target `a` and plans nothing for target `b`, in an app with targets `a` and `b`
- **THEN** the overlay lists the app on target `a` with its footprint, lists nothing for `b`, and its `touches` names the app with the target `a` and extent `one`

#### Scenario: Touch both targets differently
Verification-ID: scn.appmap.edc9ea48dbef
- **WHEN** a change adds a screen on target `a` and changes a design on target `b`
- **THEN** the overlay lists the app once per target, each footprint counts only its own target's marks, and `touches` names `a` and `b` with extent `all`

#### Scenario: Compare against the same target's record
Verification-ID: scn.appmap.324a18119660
- **WHEN** the change's record `record.a.jsonl` drops an edge that the current `record.b.jsonl` also has, and keeps the one in the current `record.a.jsonl`
- **THEN** the overlay lists the dropped edge as removed on target `a` only, and nothing changes for `b`

### Requirement: List a change's UI scopes in its overlay
Verification-ID: req.appmap.6844df081eee
An overlay SHALL carry `scopes`: every UI scope of the change, in plan order, each with its UI scope ID, kind, title, `target` when it has one, app when its area lies in one, the keys of the screens it presents, the keys of the components it presents, and whether a current inventory exists, so that every UI scope of a change is reachable from its overlay, including component sets and scopes without an inventory or without a screen. Each screen of the overlay SHALL carry its `occurrence`: the UI scope, member, member kind, and flow order of the change's occurrence that presents it on its target. The scope list and occurrences SHALL be identity and join keys only: the overlay SHALL carry no approval, verdict, capture state of a scope, or finding beyond what it carries today, and a renderer that joins them to the UI review of the change by UI scope ID and member key SHALL need no rule of its own to find the scope, member, variants, design coverage, captures, or approval of a screen. A change without a UI scope SHALL have no overlay.

#### Scenario: Reach every UI scope from the overlay
Verification-ID: scn.appmap.b05a4438d8fc
- **WHEN** a change has a flow scope of target `a`, a surface set of target `b`, and a component set with no target and no inventory
- **THEN** the overlay lists the three scopes with their kinds, targets, and presented screens and components, lists the component set with no inventory and no screens, and each overlay screen names the scope and member that present it

#### Scenario: Keep approvals out of the overlay
Verification-ID: scn.appmap.b11601c997ee
- **WHEN** one of the change's UI scopes is pending approval and another has a failed capture
- **THEN** the overlay lists both scopes with identities and join keys only, and its JSON holds no approval or verdict of either

### Requirement: Replay and route per target
Verification-ID: req.appmap.493fb91589ef
`stele ui map replay` and `stele ui map routes` SHALL accept `--target NAME`, repeatable. For an app with targets they SHALL run once per selected target that has a record (replay) or once per selected target (routes), SHALL put the `target` in the request, and SHALL store the results per target under `artifacts/ui/map/`, with the stored route list of a target compared only with that target's record, and a replay result attached to the flow of that target. The configuration MAY name a different program per target with `ui.replay.targets.<target>.command` and `ui.adapter.targets.<target>.command`, each a program and arguments run as the existing commands are, and a target without an entry SHALL use the single command, which receives the target. A target entry that names no configured target, or an entry with an unknown field or an empty command, SHALL stop every command with exit code `2` naming it. Exit codes, the unavailable outcome, and the rules that a previous result is kept and the record is never edited SHALL be those of the existing commands, and a project without targets SHALL keep its commands and bytes.

#### Scenario: Replay each target with its own runner
Verification-ID: scn.appmap.02ee44217bc2
- **WHEN** a project configures one runner for target `a` and another for `b` and both records have a replayable flow
- **THEN** each flow replays through its own target's runner with the target in its request, each result is stored under its target, and the exit code is `1` when either drifted

#### Scenario: Store routes per target
Verification-ID: scn.appmap.69aeece10ed0
- **WHEN** `stele ui map routes --target a` runs with an adapter that lists three routes
- **THEN** the list is stored for `a` only, the record of `b` is compared with no route list, and the next map lists as unrecorded the routes of `a` that the record of `a` does not name

#### Scenario: Reject an invalid target program
Verification-ID: scn.appmap.66df68068d76
- **WHEN** `ui.replay.targets` names a target the configuration does not define, or an entry with an empty command
- **THEN** every command exits with code `2` naming the entry

### Requirement: Approve plan entries by target
Verification-ID: req.appmap.bb89f48e5c39
An `entry` of the app map plan for an app that has targets SHALL name the `target` whose skeleton it enters, and SHALL be reported as `APP_MAP_PLAN_INVALID` without one, with a target the app does not have, or for an app without targets. A `journey` entry MAY name a `target`, and without one it SHALL apply to the recorded flow of its `id` on every target. An `app` entry SHALL NOT name a target. The approval of an entry SHALL bind its canonical content as before, so an entry without a target keeps its digest and approval, and an approved `entry` for one target SHALL NOT change the skeleton of another.

#### Scenario: Approve an entry for one target
Verification-ID: scn.appmap.b33f4ef73de3
- **WHEN** an agent proposes an `entry` for the app's target `a` and a person approves it
- **THEN** the skeleton of `a` lists the approved entry instead of the recorded one, the skeleton of `b` keeps its own entries, and an `entry` for the same app without a target is reported as `APP_MAP_PLAN_INVALID`

### Requirement: Print and serve targets
Verification-ID: req.appmap.c432dbf1711a
`stele ui map` SHALL print, for each app that has targets, its targets with each target's record state, screens, and flows, SHALL print the gap counts including the new kinds, and SHALL print the targets that each overlay touches. `stele ui map --json`, `stele_get_app_map`, and `api/app-map` SHALL return the canonical map with the fields of this change, and the `map` media scope SHALL serve every digest the new fields reference, including per-target thumbnails and captures. The map SHALL keep `schemaVersion` `1`, and every field of this change SHALL be optional and absent when it is empty.

#### Scenario: Print an app with two targets
Verification-ID: scn.appmap.ed5c24213869
- **WHEN** `stele ui map` runs in a project with an app that has targets `a` and `b`, the first recorded and the second not
- **THEN** the summary names both targets under the app with the first's record state and counts and the second as unrecorded, and `--json` lists the same targets

### Requirement: Publish targeted app map fixtures
Verification-ID: req.appmap.f1fcbf8ae120
Stele SHALL publish a second canonical `ProjectAppMapV1` fixture, composed by the real composer from a committed, invented fixture project of a ride-hail service whose rider app has two targets, with specifications that declare both and narrow a requirement and a scenario to one, per-target UI plans with an inventory per target, per-target records with different entries and edges, a screen shared by both targets with a different edge on each, a screen on each target alone, a journey on both targets and one on each alone, a target record that lacks a specified screen, an active change that touches one target only, a change record for that target, and per-target stored route lists and replay results. The first fixture, its project, and its digest SHALL NOT change. A check SHALL fail when the committed fixture differs from what the composer produces, and the fixture SHALL ship in the `stele-spec` package.

#### Scenario: Keep the targeted app map fixture current
Verification-ID: scn.appmap.e3038ca74795
- **WHEN** the fixture generator runs twice and then checks a copy of the fixtures in which the targeted map was edited
- **THEN** both runs produce the committed bytes, the first fixture is unchanged, and the check names the edited file and fails

#### Scenario: Ship the targeted fixture in the package
Verification-ID: scn.appmap.0558f44ecd1b
- **WHEN** the packed `stele-spec` package is inspected
- **THEN** it contains the targeted fixture's map and its fixture project beside the first

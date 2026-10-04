<!-- stele: spec v1 -->
## Purpose

Give people and tools one deterministic map of a whole project's apps: which apps with a front end the project holds beside its shared domain logic, the key journeys through each app as ordered screens, how every screen links to requirements and scenarios, which active changes add or alter screens in that skeleton and how their designs and captures differ from the app as specified, and which designed screens no specification covers yet, so the repository's specifications stay the single source of truth and the visual layer only renders it.

## ADDED Requirements

### Requirement: Compose a canonical app map
Verification-ID: req.appmap.44692cfaeee9
Stele SHALL compose a versioned `ProjectAppMapV1` from saved repository state. The map SHALL carry its schema version, the project's identity as the project snapshot defines it, one digest, its counts, its apps, its shared domain, its flows, its screens, its components, its edges, its app skeletons, its element inventory, its change overlays, its gaps, the state of the recorded map, and the state of the design catalog. It SHALL be plain JSON in the canonical form of the project snapshot, with its own `schemaVersion` of `1` that only additive optional fields may extend, and its structure SHALL be Stele's own: no bundle or file format of an outside tool is read, written, or required. It SHALL be composed from the project's specification folders, configuration, and approved app map plan, the recorded app map (the current record and the record of each active change), the UI verification plans of the current specifications and of every active change, each UI scope's current inventory (the latest valid discovered inventory, or else the approved snapshot), the stored capture results, and the stored design catalog. Composing the map SHALL NOT run an adapter or a test, SHALL NOT make a network request, and SHALL NOT write any file.

The counts SHALL be the numbers of apps, of screens by status and in total, of flows, of components, and the sum of the known element counts, in total and by element type, with the number of screens that have one; each app SHALL carry the same numbers for its own screens and flows. The element inventory SHALL list every element type with its total, the number of screens that declare it, and the same two numbers per app. The areas of an app SHALL be the distinct capability paths of its screens and flows, each with the purpose of that capability when it is a current specification and its numbers of screens and flows.

The map SHALL list at most 100 apps, 2000 screens, 500 flows, 2000 components, 500 gaps, 5000 edges, and 100 change overlays, in canonical order, and SHALL always carry the total of each. The digest SHALL cover every field of the map except the digest itself, the revision, and the worktree state. Collections SHALL be ordered deterministically: apps by path; shared capabilities by path; areas by capability path; flows by app in app order, then area, then title, then UI scope ID; screens by app in app order, then area, then title, then key; flows and screens without an app last; edges by source screen key, then target screen key, then source; change overlays by change ID; and the same saved repository state SHALL produce byte-identical canonical JSON. Nobody writes the map by hand: it is composed from records that an explorer made and that checks verify. The map SHALL contain only provenance Stele reads from the local repository: no absolute project path, remote, pull request, or hosted-review context.

#### Scenario: Map a project's screens and flows
Verification-ID: scn.appmap.38a39cc0699a
- **WHEN** an app map is composed for a project with two apps and a shared domain capability, whose current specifications have an approved flow over screens A and B in the first app and an approved surface set with screen C in the second app, and whose active change plans a flow in the first app ending in a new screen D
- **THEN** the map counts two apps, four screens (three `specified`, one `planned`), and two flows, lists each screen and flow under the app of its linked capability, lists the shared capability apart from both apps, and lists every collection in canonical order

#### Scenario: Keep the app map deterministic and offline
Verification-ID: scn.appmap.3edac3dde21a
- **WHEN** the same saved repository state is composed twice with no adapter configured and no network available
- **THEN** both maps have identical canonical JSON and digests, contain no response time or other volatile field, and no file in the project changed

#### Scenario: Bound a large map and disclose the totals
Verification-ID: scn.appmap.0f2af9431cae
- **WHEN** a project's plans and inventories present 2300 distinct screens
- **THEN** the map lists the first 2000 screens in canonical order, its counts and totals report 2300, and its digest covers the complete map

### Requirement: Identify the apps of a project
Verification-ID: req.appmap.32d73e768f2f
An app SHALL be a capability folder of the specifications, so an app is the same thing as a folder page in the project snapshot. A capability folder is a path relative to `openspec/specs/` that is a directory of the current specifications holding a `README.md` or a `spec.md` at any depth, or that is the capability path, or a parent of the capability path, of a delta specification of an active change. Stele SHALL identify apps in this order.

- **By structure.** The folder `apps` below `openspec/specs/` is the apps root, which `ui.apps.root` in `stele.config.json` MAY name differently as a path relative to `openspec/specs/`, or switch off with an empty string. Every capability folder that is a direct child of the apps root SHALL be an app, with or without a specification, a README, or a UI scope of its own, so that an app a change plans is an app before its first screen exists. A folder deeper than that, such as `apps/rider/book-ride`, is a capability of its app and SHALL NOT be an app.
- **By configuration.** `ui.apps.declare`, a list of objects with a `path` and optionally an `id` and a `title`, SHALL add the capability folder at `path`, anywhere in the tree, as an app, and SHALL replace the id or title of a structural app at the same path. `ui.apps.exclude`, a list of paths, SHALL remove the structural app at each path.
- **By approved plan entry.** An `app` entry of the approved app map plan SHALL act as the same declaration or exclusion, with source `plan`, and the configuration SHALL win over a plan entry for the same path. An `app` entry that a human has not approved SHALL be listed as a `proposed` app and SHALL count in no app total.

An app SHALL carry its `id`, `title`, `path`, and `source` (`structure`, `config` when a declaration names its path, or `plan`), its `purpose` as the project snapshot gives it for the folder or else the purpose of its own specification, whether it is `planned` (no current capability at or below its path), and the active changes with a delta specification at or below its path, each with the change's lifecycle stage. Its id SHALL be the final segment of its path unless configured, its title SHALL be the configured title or else its id with hyphens as spaces and its first letter capitalized, and an id SHALL be lowercase letters, digits, and hyphens. An app SHALL have a front end when it has at least one screen or flow; an app without one SHALL still be listed, with zero counts.

A screen's or flow's app SHALL be the app whose path is the longest prefix, on a path segment boundary, of its area (the capability path of its first linked behavior), and a screen or flow whose area lies in no app SHALL have no app. The shared domain SHALL list every capability folder of the current specifications and of the active changes' delta specifications that lies at or below no app and is not a parent of one, with its path, the purpose as the project snapshot gives it, and the ids of the apps that use it: an app uses a shared capability when a screen or flow of the app links behavior in it, or when a requirement at or below the app's path relies on a requirement or capability in it.

A malformed `ui.apps` object, an unknown field, an id that is not valid or used twice, a path that is absolute, escapes `openspec/specs/`, or lies at or below another app, or an `exclude` path that is no structural app SHALL stop every command with exit code `2` naming the entry, as any other invalid `ui` object does.

#### Scenario: Find apps from the spec folders
Verification-ID: scn.appmap.965c6a0a9fdf
- **WHEN** a project's specifications hold the capabilities `apps/first/one`, `apps/second/two`, and `shared/rules`, and a screen links behavior in `apps/first/one` and another screen links behavior only in `shared/rules`
- **THEN** the map lists the apps `first` and `second` with source `structure`, lists `shared/rules` in the shared domain and not as an app, gives the first screen the app `first`, and gives the second screen no app

#### Scenario: Declare and override apps in the configuration
Verification-ID: scn.appmap.15fc67e6836b
- **WHEN** `ui.apps` declares the folder `ops/console` with the title "Operations console", retitles `apps/second`, and excludes `apps/first`
- **THEN** the map lists `console` with source `config` and that title, lists `second` with its configured title and source `config`, and lists no app `first`, whose capabilities appear in the shared domain

#### Scenario: Show an app that only a change plans
Verification-ID: scn.appmap.74050fdc9f1b
- **WHEN** an active change at stage `approved` adds the capability `apps/third/start` while no current specification lies below `apps/third`
- **THEN** the map lists the app `third` as planned with that change and its stage, with zero screens and flows until the change's UI plan presents a screen

#### Scenario: Reject an invalid apps configuration
Verification-ID: scn.appmap.f76a2b7a5ce4
- **WHEN** `ui.apps` declares two apps with the same id, or an app whose path lies below another app's path
- **THEN** every command exits with code `2` naming the entry, and no map is composed

### Requirement: Identify screens across UI scopes
Verification-ID: req.appmap.fdc5658656a4
Every flow checkpoint and every screen or state member of a surface set in a current inventory SHALL be an occurrence of exactly one screen. An occurrence's screen key SHALL be its member's `screen` key when the member declares one; else `design:` followed by its first design reference: the path of its member-wide design, or else the locator and, after `#`, the selector of its first per-variant design in the scope's variant order; else its member identity `<ui-id>.<member-key>`. Occurrences with the same screen key SHALL be one screen.

Each occurrence SHALL carry its project scope, UI scope ID and kind, member key, member kind, flow order, state, the scope's mapping approval, and the member's change against the approved inventory: `added`, `moved`, `changed`, or `removed` for an approved member the current inventory lacks. A screen's primary occurrence SHALL be its first occurrence in the order current specifications before active changes in change ID order, then plan scope order, then canonical member order. A screen's title SHALL be its primary occurrence's member title. Members of component-set scopes SHALL be listed as components with their UI scope, key, kind, title, state, and design summary, and SHALL NOT be screens.

#### Scenario: Join a checkpoint and a screen that declare the same key
Verification-ID: scn.appmap.7cc44edc7e43
- **WHEN** a flow's second checkpoint and a surface set's first screen both declare the same screen key K, with different member keys and titles
- **THEN** the map has one screen K with both occurrences, the flow checkpoint first because the flow comes first in plan order, and the checkpoint's title as the screen's title

#### Scenario: Join occurrences by design reference without a key
Verification-ID: scn.appmap.613563505b2f
- **WHEN** two members of different scopes declare no screen key, and both have a design cell for their first variant with the same locator and selector
- **THEN** they are one screen keyed `design:<locator>#<selector>`, and a third member without a key or a design reference is its own screen keyed by its member identity

#### Scenario: Keep components apart from screens
Verification-ID: scn.appmap.5de03dadccb5
- **WHEN** a project has a component-set scope with two members beside its flows
- **THEN** the map lists both members as components with their scope and design summary, and neither appears among the screens or in the screen count

### Requirement: Describe each screen
Verification-ID: req.appmap.51ffb8a49ff1
Each screen SHALL carry its key, title, app, area, route, source file, status, linked behavior, occurrences, flows, states, edges it leads to and is reached from, touching changes, variants, design summary, capture summary, presence, and element counts.

- The **area** SHALL be the capability path of the first requirement or scenario its primary occurrence's UI scope links, in link order, resolved in the occurrence's project scope; a screen whose links resolve to no capability has no area.
- The **app** SHALL be the app of its area as the identification of apps defines, or absent.
- The **route**, **source file**, and **states** SHALL be those of the recorded screen whose id equals the screen's key in the current record, each state with its key, title, and presentation (`modal`, `sheet`, `drawer`, `popover`, or `inline`), or absent when no recorded screen has that id. The screen SHALL say whether it is **recorded**, and its recorded captures SHALL be listed per revision.
- The **status** SHALL be `specified` when an occurrence belongs to the current specifications, `planned` when all its occurrences belong to active changes, and `unspecified` when it exists only in the design catalog.
- The **linked behavior** SHALL be the union of the requirements and scenarios its occurrences' scopes link, each with its ID, kind, title, and project scope, in canonical order.
- The **flows** SHALL be the flows in which one of its occurrences is a step, each with its UI scope ID, its project scope, and the screen's step order, in canonical flow order.
- The **edges** SHALL be the keys of the screens it leads to and is reached from, as the edges requirement defines.
- The **touching changes** SHALL be the active changes with an occurrence of the screen, each with its lifecycle stage as the project snapshot derives it and the occurrence's member change, or `unchanged`.
- The **variants** SHALL be the distinct variants of its occurrences with their key and environment.
- The **design summary** SHALL count its occurrences' design coverage cells by state and SHALL name, as its thumbnail, the first stored thumbnail of its primary occurrence in variant order, with the project scope that references it.
- The **capture summary** SHALL carry the aggregate state of the required captures of its occurrences in approved scopes, using the UI verdict's order (`failed`, then `stale`, `unavailable`, `not-run`, then `passed`), or `none` when no capture is planned, and SHALL name the latest image: the actual image of its primary occurrence's first render capture with one, in variant order, else its expected image, with the capture's state and project scope.
- The **presence** SHALL be `designed-and-captured`, `design-only`, `captured-only`, or `none`, from whether a design cell is `present` and whether a capture image is named.
- The **element counts** SHALL be the primary occurrence's declared `elements` with their total, or absent when it declares none.

The map SHALL NOT change any capture state, verdict, or approval to describe a screen.

#### Scenario: Describe a specified screen that a change alters
Verification-ID: scn.appmap.21f2e79d9dd8
- **WHEN** screen K is presented by an approved flow of the current specifications with a passed render, and an active change C at stage `approved` adds a checkpoint with the same screen key whose design is present but which has no capture yet
- **THEN** the screen is `specified`, its area is that flow's linked capability, it lists C with stage `approved` and member change `added`, its capture summary is `passed` with the actual image of the specifications' render, and its presence is `designed-and-captured`

#### Scenario: Describe a planned screen without captures
Verification-ID: scn.appmap.f594c9c4cc79
- **WHEN** an active change C adds a screen that only its own unapproved flow presents, with a present design and a thumbnail
- **THEN** the screen is `planned`, its capture summary is `none`, its presence is `design-only`, and its design summary names the thumbnail with the change as its project scope

#### Scenario: Place a screen in its app and list its flows
Verification-ID: scn.appmap.25986214483d
- **WHEN** screen K is a step of two flows, one with its area in the app `first` and one with its area in the shared domain, and K's primary occurrence has an area below `apps/first`
- **THEN** the screen's app is `first`, its flows list both flows with K's step order in each, and its element counts are those of its primary occurrence

#### Scenario: Show a screen's route, source file, and states
Verification-ID: scn.appmap.ca67e36759ef
- **WHEN** the current record has a screen with the id K, a route, a source file, and two states with the presentations `sheet` and `modal`
- **THEN** the map's screen K carries the route and the source file path, lists the two states with their presentation, says it is recorded, and a screen of the map whose key no recorded screen has says it is not recorded

### Requirement: Present flows as ordered screen paths
Verification-ID: req.appmap.d8386d6d4515
Each flow scope of the current specifications and of every active change, and each flow of the current record and of the record of every active change, SHALL be one flow in the map. A flow scope SHALL be identified by its UI scope ID and have the origin `scope`; a recorded flow SHALL be identified by its record ID and have the origin `record`. The map SHALL present the flows of each app before its screens, as the key journeys of that app. A flow SHALL carry its origin, project scope, app, title, area as for a screen, linked requirements and scenarios with titles, mapping approval, capture verdict, and its steps: for a flow scope the checkpoints of its current inventory in ascending order, for a recorded flow its recorded steps in order, each with its order, title, screen key, the status of its screen (`specified` or `planned`) with the number of requirements and scenarios the screen links, and, for a flow scope, member change. A recorded flow SHALL be a `key` journey when an approved `journey` entry of the app map plan names it, a `proposed` journey when an unapproved entry does, and a `recorded` flow otherwise, and its linked behavior and area SHALL be those of its journey entry, and its category the entry's, else the record's flow `category`, else absent; a flow scope SHALL be a key journey when its UI mapping is approved. A flow SHALL name its first and last step as start and end and SHALL carry its number of steps. Approved checkpoints a flow scope's current inventory lacks SHALL follow its steps as removed steps with their approved order. When a flow scope plans a recording, it SHALL carry, per variant with a recording, the recording capture's state and media reference with its project scope, and a recorded flow SHALL carry its latest replay result.

A step's member change SHALL compare it with the approved inventory of its own scope, which is what a mapping approval reviews. How a change's flow differs from the app as specified is the overlay of that change, not a member change.

A flow scope without a current inventory SHALL be a flow without steps that says its inventory is unavailable until discovery runs.

#### Scenario: Show a flow as a numbered path of screens
Verification-ID: scn.appmap.90094ac9ee2d
- **WHEN** a flow's current inventory has the checkpoints A, B, and C in that order, the last with a passed `desktop` recording, and A and B are presented by a current specification while C only by an active change
- **THEN** the flow lists three steps numbered 1 to 3 with their screen keys and the status `specified` for A and B and `planned` for C, starts at A, ends at C, has 3 steps, and carries the passed `desktop` recording with its media reference

#### Scenario: Show a change's reordered flow
Verification-ID: scn.appmap.61d400b76778
- **WHEN** an active change C moves a checkpoint of its approved flow, adds one, and drops one
- **THEN** the change's flow lists its steps in current order with the moved step marked `moved` with its approved order and the new step marked `added`, and the dropped checkpoint follows as a removed step

#### Scenario: Distinguish key, proposed, and recorded journeys
Verification-ID: scn.appmap.bd6ec5b2735d
- **WHEN** the current record has three flows, one named by an approved `journey` entry, one by an unapproved entry, and one by none
- **THEN** the map lists the three flows with the origin `record` and the journeys `key`, `proposed`, and `recorded`, and only the first takes the entry's linked behavior and area as approved

### Requirement: Link screens with navigation edges
Verification-ID: req.appmap.fec6973b0ed6
The map SHALL show how screens connect with the edges of the current record: each edge entry SHALL be an edge from its source screen to its target screen, or an exit with the label of what the action leaves the app for when it has no target screen, with the action that triggers it (a kind from `tap`, `swipe`, `back`, `link`, and `system`, and the label of what was acted on) and, when the edge starts in a state, that state. An edge SHALL name the app of its source screen, SHALL list the IDs of the flows that walk it, and SHALL be marked `crossApp` when its two screens belong to different apps. Each screen SHALL list the keys it leads to and is reached from. Edges SHALL be informational in the map: listing them SHALL NOT produce a finding, change a verdict, or add a requirement, and a screen without edges SHALL stay a screen of the map.

#### Scenario: Link screens through recorded edges
Verification-ID: scn.appmap.767ed1a7c5c3
- **WHEN** the current record has the screens A, B, C, and D, the edges A to B by tap on a label, B to C by swipe, and B to D by tap from a sheet state, and a flow A, B, C
- **THEN** the map lists the three edges with their actions and the sheet state of the third, lists the flow's ID on the first two, and A lists B as a screen it leads to and B lists A as a screen it is reached from

### Requirement: Describe the navigation skeleton of each app
Verification-ID: req.appmap.fa84b8953f3e
For every app with at least one screen the map SHALL carry a skeleton: everything a renderer needs to draw the app as a site map, tree, or graph from its entry screens, without deciding anything and without any coordinate, size, or position, so that layout is a deterministic function of the map. The skeleton SHALL carry:

- the app's `entries`: the screens that an approved `entry` entry of the app map plan names for the app, else the screens the current record's `entry` entries name, each marked `recorded` or `approved`, and an unapproved plan entry listed as `proposed` without taking effect; when the app has none, its first screen in canonical order SHALL be its only entry and the skeleton SHALL say `entryInferred`;
- for each screen of the app its `depth`, the number of edges on a shortest path from the nearest entry along edges whose source and target are both screens of the app (an entry has depth 0), and its `parent`, the source screen of the first edge, in canonical edge order, that ends such a shortest path; a screen that no entry reaches SHALL be listed as `unreachable` with no depth;
- for each edge its `role`: `tree` when it is the edge from a screen's parent, `forward` when its target's depth is greater than its source's and it is no tree edge, `lateral` when the depths are equal, and `back` when the target's depth is smaller, an edge into or out of an unreachable screen having no role;
- its exits: for each screen the labels of its exit edges and the edges whose target is a screen of another app, the latter with that app's id;
- its journeys: for each flow of the app its ID, title, category, start and end screens, its `via` (the label of the action of the flow's first edge, or absent), its number of screens, and the keys of the edges it walks in order, so that a renderer can highlight a path.

The skeleton SHALL be informational: it SHALL NOT produce a finding, verdict, or requirement. The same record, plan, and specifications SHALL produce a byte-identical skeleton.

#### Scenario: Derive depths, parents, and edge roles from the entry screens
Verification-ID: scn.appmap.5c6d020c1dea
- **WHEN** the current record has an entry for an app at screen E, the screens E, A, B, C, and D, the edges E to A, E to B, A to C, B to C, and C to E, and no edge reaching D
- **THEN** E has depth 0, A and B depth 1, and C depth 2 with the parent A, the edge B to C is `forward`, the edge C to E is `back`, the other edges are `tree`, and D is listed as unreachable

#### Scenario: Infer the entry screen when none is recorded
Verification-ID: scn.appmap.e980c31718e9
- **WHEN** an app has screens but neither the record nor the approved plan names an entry
- **THEN** its first screen in canonical order is its only entry and the skeleton says the entry was inferred, and a proposed plan entry for another screen is listed as proposed without taking effect

#### Scenario: Show exits and edges into other apps
Verification-ID: scn.appmap.f4fcc434268f
- **WHEN** a screen has an edge that leaves the app with the exit label "opens the phone dialer" and an edge to a screen of another app
- **THEN** the skeleton lists the label as an exit of that screen and the other edge as an exit naming the other app, and neither is a tree edge

#### Scenario: Describe a journey for highlighting
Verification-ID: scn.appmap.f38e4f87ad67
- **WHEN** a recorded flow with the category `booking` walks the screens E, A, and C along the edges E to A and A to C
- **THEN** its journey lists the category, start E, end C, three screens, the `via` label of the action on E to A, and the keys of the two edges in order

### Requirement: Record the app skeleton in a versioned file
Verification-ID: req.appmap.0e9dc0c5225f
The app's skeleton SHALL be a *record*, a JSON Lines file that an explorer produces and nobody writes by hand: `openspec/app-map/record.jsonl` is the *current record*, and `openspec/changes/<change>/app-map/record.jsonl`, when it exists, is the record of the app as that change leaves it. The explorer is any program or agent the project chooses: it MAY analyze code statically and explore what routes do not reach, and Stele SHALL NOT run it, call an agent, or trust its output beyond the checks of this specification.

The first line SHALL be the `header` entry with `schemaVersion` `1`, the repository `revision` the record was made at, and the `explorer` as a name and version text. Every other line SHALL be one entry, and one line SHALL hold exactly one entry, in canonical compact form so that a record diffs line by line:

- `screen`: an `id` that matches the UI key pattern and is the project-wide screen key, a `title`, an optional `route`, and an optional `source` with a workspace-relative `path` and the `digest` of that file.
- `state`: the `screen` it belongs to, a `key`, a `title`, and a `presentation` from `modal`, `sheet`, `drawer`, `popover`, and `inline`.
- `edge`: a `from` screen id, a `to` screen id or, when the action leaves the app (a phone dialer, a map application, a browser), an `exit` label instead, an optional `state` of the source, and the `action` that triggers it with a `kind` from `tap`, `swipe`, `back`, `link`, and `system` and an optional `label`.
- `flow`: an `id`, a `title`, its ordered `steps` (each a `screen` id and an optional `state` key), an optional `category` that matches the UI key pattern, and an optional `replay` with the workspace-relative `file` of a flow file and its `digest`.
- `entry`: an `app` id and the `screen` id at which a person enters that app; an app MAY have several entries.
- `capture`: the `screen`, an optional `state` and `flow` step, the `revision` it was captured at, a `variant`, and an `image` reference under `artifacts/ui/` with digest, media type, and size.

Entries SHALL be ordered by kind in the order above, then by `id`, or by screen, state key, from, to, and action for the others, or by app and screen for entries, or by screen, revision, and variant for captures. A record SHALL be invalid, reported as `APP_MAP_RECORD_INVALID` naming the line, when it has no header, an unsupported version, an unknown entry kind or field, a line that is not canonical, entries out of order, a duplicate identity, or an edge, state, flow step, entry, or capture that names a screen or state that is no entry, or a path that is absolute or escapes the project. `stele ui map normalize` SHALL rewrite a valid record into canonical form and order and SHALL leave an already canonical file byte-identical. A record SHALL carry no timestamp, absolute path, URL, or credential.

The map SHALL state whether a current record exists and, when it does, its revision, explorer, and counts, and a project without a record SHALL get a map that says so.

#### Scenario: Read a recorded skeleton
Verification-ID: scn.appmap.9f14bf1b2629
- **WHEN** a current record has a header, three screens (one with a route and a source file), a sheet state, two edges, a flow of three steps with the category `booking`, and an entry for an app
- **THEN** the map lists the screens with their route and source, the state on its screen, the edges with their actions, the flow with its steps and category, and the app's entry screen, and states the record's revision and explorer

#### Scenario: Reject a record that is not canonical or has dangling references
Verification-ID: scn.appmap.8206913b196f
- **WHEN** a record has its entries out of order, an edge to a screen id that no entry defines, and a flow step with an unknown state
- **THEN** the check reports `APP_MAP_RECORD_INVALID` for each, naming the line, and no map is composed from the record

#### Scenario: Normalize a record
Verification-ID: scn.appmap.ac538b12a9fd
- **WHEN** `stele ui map normalize` runs on a valid record whose lines are in a different order or form, and then runs again
- **THEN** the first run writes the canonical order and form and prints what it changed, and the second leaves the file byte-identical

### Requirement: Check the recorded map against the specifications
Verification-ID: req.appmap.b5c5543723f3
`stele ui map check` SHALL verify the current record, and the record of each active change, deterministically from the repository alone, without running an explorer, an adapter, a replay, or a test, without a network request, and without writing a file. It SHALL report these findings, each as an error naming the line or the target:

- `APP_MAP_RECORD_INVALID`, as the record requirement defines;
- `APP_MAP_SOURCE_STALE`: a screen's `source` file is missing or its current digest differs from the recorded one;
- `APP_MAP_SCREEN_UNRECORDED`: a screen key that a UI scope of the current specifications presents through a member `screen` key is no screen of the current record, when a current record exists;
- `APP_MAP_ENTRY_UNKNOWN`: an `entry` of the record or of the plan names an app that is no app of the project;
- `APP_MAP_FLOW_BROKEN`: two consecutive steps of a recorded flow have no recorded edge between them;
- `APP_MAP_FLOW_FILE_STALE`: a flow's `replay` file is missing or its digest differs;
- `APP_MAP_ROUTE_UNKNOWN`: a screen's `route` is in no stored static route list, when one is stored.

The command SHALL exit with code `0` when it reports nothing, `1` when it reports findings, and `2` for invalid options, and a project without any record SHALL print that there is nothing to check and exit with code `0`. The check SHALL NOT change the output or exit code of `stele verify`, `validate`, `check`, or `ui show`.

#### Scenario: Report a recorded source file that changed
Verification-ID: scn.appmap.25889b3db694
- **WHEN** a recorded screen names a source file whose current digest differs from the recorded digest
- **THEN** the check reports `APP_MAP_SOURCE_STALE` naming the screen and the file, and exits with code `1`

#### Scenario: Report a specified screen the record lacks
Verification-ID: scn.appmap.06c3b87f6ecd
- **WHEN** a UI scope of the current specifications presents the screen key K and the current record has no screen K
- **THEN** the check reports `APP_MAP_SCREEN_UNRECORDED` naming K and the scope, and exits with code `1`

#### Scenario: Report an entry for an unknown app
Verification-ID: scn.appmap.88567e8c6817
- **WHEN** the current record has an entry for an app id that no structure, configuration, or plan entry makes an app
- **THEN** the check reports `APP_MAP_ENTRY_UNKNOWN` naming the entry, and exits with code `1`

#### Scenario: Report a flow with a missing edge
Verification-ID: scn.appmap.9cbd2b35ed61
- **WHEN** a recorded flow walks the screens A, B, and C and the record has an edge from A to B but none from B to C
- **THEN** the check reports `APP_MAP_FLOW_BROKEN` naming the flow and the step pair B and C

#### Scenario: Pass a consistent record
Verification-ID: scn.appmap.d1fa303c173c
- **WHEN** every source digest matches, every presented screen key is recorded, every flow step pair has an edge, and every flow file is current
- **THEN** the check reports nothing, exits with code `0`, and `stele verify` prints the same report as without the record

### Requirement: Replay recorded flows deterministically
Verification-ID: req.appmap.c74728cca228
`stele ui map replay [--flow ID]` SHALL replay the recorded flows that have a `replay` file, in record order, with the runner that `ui.replay.command` in `stele.config.json` names as a program and arguments run without a shell, from the project root, once per flow with the flow file's path in a request file, and SHALL NOT run an agent. The runner SHALL write a result that lists, per step, the screen id it observed and optionally a capture image under `artifacts/ui/`. A flow SHALL replay as `matched` when the observed screens equal the recorded steps in order, as `drift` naming the first step that differs otherwise, and as `unavailable` when the runner exits with code `3` or writes no result. Stele SHALL store each result, with the repository revision and the captures, under `artifacts/ui/map/`, SHALL keep an earlier result when the runner is unavailable, and SHALL NOT change the record. The command SHALL refuse a flow whose file digest differs from the recorded one with `APP_MAP_FLOW_FILE_STALE`, and SHALL exit with code `0` when every selected flow matched, `1` when one drifted or was stale, and `2` for invalid options or a missing `ui.replay.command`. Replay SHALL need no network access of its own and no model.

#### Scenario: Replay a recorded flow that still matches
Verification-ID: scn.appmap.fe5deb26d884
- **WHEN** a recorded flow of three steps replays through a synthetic runner that observes the same three screens
- **THEN** the result is `matched`, the result and captures are stored with the repository revision, and the command exits with code `0`

#### Scenario: Report a drifted flow
Verification-ID: scn.appmap.98f9e3906fad
- **WHEN** the runner observes a different second screen
- **THEN** the result is `drift` naming step 2, the command exits with code `1`, and the record is unchanged

#### Scenario: Keep the previous result when the runner is unavailable
Verification-ID: scn.appmap.4ef041ee2b90
- **WHEN** a result is stored and the runner exits with code `3`
- **THEN** the stored result is unchanged and the flow reports as unavailable

### Requirement: Derive static routes from code
Verification-ID: req.appmap.599386a505f7
`stele ui map routes` SHALL ask the configured UI adapter for the routes that the project's code declares, deterministically and without running the app, by sending one `UiAdapterRequestV1` with the operation `routes` and an output path under `artifacts/ui/map/`. The adapter SHALL write a list of routes, each with the `route` pattern and the workspace-relative `source` file with its digest, and Stele SHALL validate it, store it with its refresh record, keep the previous list when the adapter exits with code `3` or writes an invalid list, and exit with code `0` when it stored a list, `1` when the answer was invalid or failed, and `2` for invalid options. The map SHALL list a static route that no recorded screen names as an `unrecorded-route` gap, and the check SHALL report a recorded `route` that no stored list contains as `APP_MAP_ROUTE_UNKNOWN`. The route list SHALL NOT change the output of `stele verify`.

#### Scenario: Store the static routes of the code
Verification-ID: scn.appmap.46d6762be3a7
- **WHEN** `stele ui map routes` runs with an adapter that lists four routes
- **THEN** the list is stored under `artifacts/ui/map/`, the command exits with code `0`, and the next map lists as unrecorded every route that no recorded screen names

#### Scenario: Report a recorded route that the code does not declare
Verification-ID: scn.appmap.65181dd0c0f2
- **WHEN** a list is stored and a recorded screen's route is not in it
- **THEN** the check reports `APP_MAP_ROUTE_UNKNOWN` naming the screen and the route

### Requirement: Approve what an agent proposes
Verification-ID: req.appmap.5bf3c86e5678
An agent or a person MAY propose which capability folders are apps and which recorded flows are key journeys in `openspec/app-map/plan.json`, a file with `schemaVersion` `1` and entries of three kinds: `app` (`path`, optional `id` and `title`, and an `action` of `declare` or `exclude`), `journey` (the recorded flow `id`, a `title`, an optional `category` that matches the UI key pattern, and the requirement and scenario IDs it `links`), and `entry` (an `app` id and the `screen` id at which that app is entered), each with `proposedBy` of `agent` or `human`. An entry SHALL count only once a human has approved it: `stele ui map approve --show` SHALL list every entry that is unapproved or stale with the review digest and write nothing, and `stele ui map approve --confirmed-in-chat --expect-digest DIGEST` SHALL record the approver, date, and the digest of each entry's canonical content in the approval log as plan approvals are recorded, and SHALL refuse a digest that is not the current one. Changing an approved entry SHALL make its approval stale. A link that names an unknown requirement or scenario SHALL be reported as `APP_MAP_PLAN_INVALID`, and a project without a plan file SHALL behave as without proposals. Approval SHALL NOT change any verdict or the output of `stele verify`, and Stele SHALL NOT propose, run an agent, or approve by itself.

#### Scenario: List unapproved proposals
Verification-ID: scn.appmap.893985a15302
- **WHEN** a plan file has an `app` entry and a `journey` entry proposed by an agent and one approved `journey` entry
- **THEN** `stele ui map approve --show` lists the two unapproved entries with the review digest, writes nothing, and the map lists them as proposed

#### Scenario: Approve with the shown digest only
Verification-ID: scn.appmap.d30afa8f35d7
- **WHEN** `stele ui map approve --confirmed-in-chat` runs with the shown digest, and again with that same digest
- **THEN** the first records the approvals and the second is refused because the digest changed, and the map lists the approved entries as approved

#### Scenario: Approve an entry screen
Verification-ID: scn.appmap.8310412f8a71
- **WHEN** an agent proposes an `entry` for an app that the record gives a different entry, and a person then approves it
- **THEN** before the approval the skeleton lists it as proposed and keeps the recorded entry, and after it the skeleton lists the approved entry and no longer the recorded one

#### Scenario: Make an approval stale when an entry changes
Verification-ID: scn.appmap.051283ca1dfa
- **WHEN** an approved `journey` entry's linked behavior changes
- **THEN** its approval is stale, `approve --show` lists it, and the map lists the journey as proposed again

### Requirement: Overlay a change on the app skeleton
Verification-ID: req.appmap.154c2825388a
Every active change with a UI scope SHALL have one overlay in the map: its change ID, its lifecycle stage as the project snapshot derives it, the apps it touches, its flows, its screens, and its footprint. The overlay SHALL show where in the apps' skeleton the change adds or alters UI, as a diff of the change's UI plan against the current specifications, and SHALL carry no verdict, approval, or finding.

The overlay SHALL diff the record of the change, when it has one, against the current record, entry by entry: a screen whose id the current record lacks is `added`, a current screen the change's record lacks is `removed`, and a screen in both whose route, source digest, or states differ is `changed`; an edge is `added` or `removed` by its source, target, and action. A flow of the change's record SHALL revise the current record's flow with the same id and is a new flow when there is none. A flow scope of the change SHALL revise the flow of the current specifications whose scope links the first requirement or scenario that the change's scope links, the first such flow in canonical order when several do; a flow scope that revises none SHALL be a new flow. For each revising flow the overlay SHALL compare the step screen keys of the change's flow with those of the revised flow, and SHALL mark each step of the change's flow with a possibly empty list of marks:

- `added` when its screen key is no step of the revised flow;
- `moved` when its screen key is a step of both flows but not part of the longest common subsequence of the two key lists, taking the subsequence that keeps the earliest steps of the revised flow when several are as long;
- `changed` when its screen key is a step of both flows and the design of its occurrence in the change differs from the design of the same screen in the current specifications by design digest.

Steps of the revised flow whose screen key is no step of the change's flow SHALL follow as `removed`. A screen that the change's UI scopes present and the current specifications do not SHALL be an added screen, and a screen present in both with a different design digest SHALL be a changed screen, whether or not a flow presents it. The footprint SHALL give, per app touched, the numbers of new flows, revised flows, added screens, changed screens, moved steps, removed steps, and added and removed edges, and an app SHALL be touched when any of them is not zero. For each touched app the overlay SHALL also carry the skeleton of the app as the change leaves it, computed as the skeleton requirement defines from the change's record, with every screen and edge marked `added`, `removed`, `changed`, or unchanged against the current skeleton and with removed screens and edges kept in the lists, so that a map of the change can show them; a change without a record SHALL carry no skeleton. The overlay SHALL NOT change any capture state, verdict, or approval, and a change without a UI scope SHALL have no overlay.

#### Scenario: Mark added, moved, and changed steps of a revised flow
Verification-ID: scn.appmap.c2b399a618fc
- **WHEN** the current specifications have a flow over the screens A, B, C, D, and an active change plans a flow that links the same first requirement over the screens A, B, N, D, C, where N is new and the design digest of B differs from the current one
- **THEN** the overlay revises the current flow, marks N `added`, D `moved`, and B `changed`, marks A and C with no mark, lists no removed step, and gives the app a footprint of one revised flow, one added screen, one changed screen, and one moved step

#### Scenario: List a dropped step and a new flow
Verification-ID: scn.appmap.a91384f41777
- **WHEN** an active change plans a flow over A and C that revises the current flow over A, B, and C, and a second flow that links no behavior of any current flow
- **THEN** the first flow lists B as a `removed` step after its steps, and the second flow is a new flow with its screens as added screens

#### Scenario: Touch two apps and leave the third alone
Verification-ID: scn.appmap.02edbebfdc8b
- **WHEN** an active change adds a screen presented in the first app and changes the design of a screen of the second app, and a third app has no screen of the change
- **THEN** the overlay lists the first and second apps as touched, each with its footprint, and does not list the third

#### Scenario: Mark added and removed nodes on the skeleton
Verification-ID: scn.appmap.af8962c57c11
- **WHEN** an active change's record adds a screen N with an edge from the entry, and drops a screen R that the current skeleton has with its edges
- **THEN** the overlay's skeleton for the app lists N as `added` with its depth and the edge to it as `added`, keeps R and its edges listed as `removed` with their current depths, and leaves the other screens and edges unmarked

#### Scenario: Show added and removed edges of a changed record
Verification-ID: scn.appmap.a5674a4dd0a4
- **WHEN** an active change's record has an edge from B to a new screen N and lacks the edge from B to C that the current record has
- **THEN** the overlay lists the edge B to N as `added` and the edge B to C as `removed`, lists N as an added screen, and the footprint counts one added and one removed edge

### Requirement: Compare designs first and captures after
Verification-ID: req.appmap.5443a71347c1
Each screen of an overlay SHALL carry its design comparison: the *base* design, which is the design summary thumbnail and digest of the screen's primary occurrence in the current specifications and is absent for an added screen, and the *proposed* design, which is the first stored thumbnail and digest of the change's occurrence in variant order with the project scope that references it and the design source revision the adapter reported, or absent with the reason when the change's design is missing. The comparison's state SHALL be `added`, `changed`, `unchanged`, or `no-design`. The comparison SHALL cover each state of the screen as it covers the screen. Every design reference and every capture of the comparison SHALL carry the revision it belongs to: for a design the design source `revision` that the adapter's inventory reported, for a capture the repository revision recorded in its stored result or its record entry, each omitted when none was recorded. A proposed design SHALL be shown as proposed for as long as its change is active.

An overlay SHALL carry an evidence `stage`: `design` while no required capture of any approved scope of the change has a stored result, and `capture` once one has. In the `capture` stage each screen of the overlay SHALL also carry its recorded captures of the current record and of the change's record per revision, and each screen with a stored capture result SHALL carry its capture comparison: the capture summary of its change occurrence, with the latest image, state, and project scope as for any screen, so that a reviewer sees the proposed design and what the implementation renders together. The `design` stage SHALL NOT depend on any capture, so a plan review can approve designs before anything is implemented, and the map SHALL NOT compare images or decide whether a capture matches its design: the capture state is the one the stored result reports.

#### Scenario: Show proposed designs in a plan review
Verification-ID: scn.appmap.6feaec668d7b
- **WHEN** an active change has a changed screen and an added screen with present designs and thumbnails, and no capture of its scopes has a stored result
- **THEN** the overlay's stage is `design`, the changed screen carries its base and proposed thumbnails, each with its design source revision, with the state `changed`, the added screen carries only its proposed thumbnail with the state `added`, and no screen carries a capture comparison

#### Scenario: Add captures in an implementation review
Verification-ID: scn.appmap.d4a0a3c73992
- **WHEN** the same change has stored passed captures for its changed screen
- **THEN** the overlay's stage is `capture`, the changed screen carries its design comparison and its capture comparison with the actual image and state `passed`, and the added screen without a capture carries none

#### Scenario: Keep a screen without a proposed design visible
Verification-ID: scn.appmap.ecfa755c1b48
- **WHEN** a change's added screen has no stored design thumbnail
- **THEN** the screen is listed in the overlay with the design state `no-design` and the reason, and the overlay lists it as added

### Requirement: Declare screen keys and element counts in adapter inventories
Verification-ID: req.appmap.73b120ec7b6b
A `UiAdapterInventoryV1` member of kind `checkpoint`, `screen`, or `state` MAY carry a `screen` key that matches the UI key pattern and names the screen it shows across the project. Any member MAY carry an `elements` object that maps element types, each matching the UI key pattern, to non-negative integer counts; it SHALL name at most 50 types, each with at most 100000. A `screen` on another member kind, or a malformed `screen` or `elements`, SHALL make the inventory invalid, and discovery SHALL keep the previous inventories and record the failed refresh.

A member's `screen` key SHALL be one of its canonical fields, so adding, removing, or changing it changes the inventory digest. Its `elements` SHALL NOT be part of the inventory digest or of the member comparison, and the approved inventory snapshot SHALL keep them as discovered. An inventory without `screen` or `elements` SHALL stay valid and keep exactly the digest it had before this change.

#### Scenario: Keep inventories without the new fields unchanged
Verification-ID: scn.appmap.54415c252cd8
- **WHEN** an adapter returns an inventory whose members have neither `screen` nor `elements`
- **THEN** discovery accepts it, its canonical form and inventory digest equal those of the previous release, and an existing approval of it stays current

#### Scenario: Bind screen keys but not element counts to the approval
Verification-ID: scn.appmap.824576a5caac
- **WHEN** an approved scope is discovered again, once with only changed element counts and once with a new `screen` key on one checkpoint
- **THEN** the first discovery keeps the inventory digest and the approval current while the map shows the new counts, and the second changes the digest, marks that checkpoint `changed`, and makes the approval stale

#### Scenario: Reject malformed screen keys and element counts
Verification-ID: scn.appmap.58ce571861e5
- **WHEN** a discovered component declares a `screen` key, or a screen declares an element count of `-1` or 51 element types
- **THEN** discovery reports the scope's refresh as failed naming the member and field, and keeps the previous current and approved inventories

### Requirement: Catalog the project's designed screens
Verification-ID: req.appmap.463759c833a7
`stele ui catalog` SHALL send the configured adapter one `UiAdapterRequestV1` with the operation `catalog`, the distinct design sources (provider, locator, and selector) of every UI scope of the current specifications and of every active change, and an output path under `artifacts/ui/catalog/`. The adapter SHALL write a `UiDesignCatalogV1` that lists each designed screen with a key matching the UI key pattern, a title, an optional group such as a design page, a design reference with locator, optional selector, and digest, an optional thumbnail, and optional `elements`. Stele SHALL validate it with the reference rules of its provider and the thumbnail and element rules of inventories, SHALL accept at most 5000 screens, and SHALL store the valid catalog with its refresh record.

An invalid catalog, an adapter that exits with code `3`, or one that writes no output SHALL leave the previous catalog in place and SHALL record the failed refresh. The command SHALL exit with code `0` when it stored a catalog, `1` when the adapter answered with an invalid or failed catalog, and `2` for invalid options. The catalog SHALL NOT change the output of `stele verify`, `validate`, `check`, `index`, `review`, `project`, or `ui show`.

The map SHALL carry the catalog's state: `absent`, or the stored catalog's provider, revision, number of screens, and the outcome of its last refresh.

#### Scenario: Store a design catalog
Verification-ID: scn.appmap.9e122eca13b4
- **WHEN** `stele ui catalog` runs with an adapter that lists five designed screens of a design source
- **THEN** the catalog is stored under `artifacts/ui/catalog/`, the command exits with code `0`, and the next app map reports the catalog's provider and five screens

#### Scenario: Keep the previous catalog when the adapter cannot list
Verification-ID: scn.appmap.560919ffffd4
- **WHEN** a catalog is stored and `stele ui catalog` runs again with an adapter that exits with code `3`
- **THEN** the stored catalog is unchanged, the refresh is recorded as unavailable, the command exits with code `1`, and the map shows the previous catalog with the failed refresh

### Requirement: List gaps without changing verification
Verification-ID: req.appmap.49d74d102032
The map SHALL list its gaps, each with a kind, its project scope, its app when its target has one, its target, the first linked requirement or scenario when there is one, and a readable reason, ordered by kind in the order below, then by project scope, then by target:

1. `unspecified-screen`: a catalog screen whose key equals no screen key of the map and whose design locator and selector equal no design reference of any occurrence. The map SHALL also list it as a screen with status `unspecified`, without an area or an app, with its catalog group, design reference, thumbnail, and element counts.
2. `inventory-missing`: a UI scope without a current inventory.
3. `design-missing`: a design coverage cell of a screen or component occurrence that is `missing-required` or `missing-optional`, naming which.
4. `capture-missing`: a required capture of an approved scope whose state is `not-run` or `unavailable`.
5. `unrecorded-route`: a route of the stored static route list that no recorded screen names, and a specified screen that the current record lacks, as `unrecorded-screen`, both only when a record or route list exists.

Gaps SHALL be informational: listing them SHALL NOT produce a diagnostic, change a verdict, attention list, approval, or exit code, and SHALL NOT be counted anywhere but in the map.

#### Scenario: Prompt a specification for a designed but unspecified screen
Verification-ID: scn.appmap.f0c8cabcc2f8
- **WHEN** the stored catalog lists a screen U that no UI scope presents, and a screen V whose locator and selector equal a flow checkpoint's design
- **THEN** the map lists U as an `unspecified` screen without an area and one `unspecified-screen` gap naming it, and lists no gap for V

#### Scenario: List coverage gaps without failing verification
Verification-ID: scn.appmap.0a9165bfff10
- **WHEN** a change's surface set has no inventory, one of its flow's checkpoints lacks a `dark` design under the optional policy, and an approved specifications scope has a required render that never ran
- **THEN** the map lists one `inventory-missing`, one `design-missing` marked optional, and one `capture-missing` gap in that order, and `stele verify` and `stele validate` report the same findings, verdicts, and exit codes as without the map

### Requirement: Print the app map and serve it over MCP
Verification-ID: req.appmap.c966f58754f2
`stele ui map` SHALL print a human summary of the app map: its counts, one line per app with its screens, flows, and the changes that touch it, the numbers of shared capabilities and change overlays, the gap counts by kind, the state of the recorded map, and the catalog state. With `--json` it SHALL print the canonical `ProjectAppMapV1`, and with `--output-file PATH` it SHALL write the same bytes to that file. A project without any UI verification plan or stored catalog SHALL get an empty map, with zero counts and a summary that says so, and exit code `0`. The command SHALL exit with code `2`, name the problem, and print no map when it receives `--change`, `--specs`, `--all`, `--phase`, or a selection.

The local MCP server SHALL expose a read-only `stele_get_app_map` tool without input fields that returns the same canonical map as `stele ui map --json` for the configured project root. The tool SHALL be annotated as read-only, SHALL NOT write any file or run an adapter or a test, and SHALL reject any input field.

#### Scenario: Print the app map
Verification-ID: scn.appmap.f89309067527
- **WHEN** `stele ui map` runs in a project with UI verification plans, then `stele ui map --json`, then `stele ui map --json --output-file map.json`
- **THEN** the first prints the counts, one line per app, the gap counts, and the catalog state, the second prints the canonical map, the file contains the same bytes as the second, and all three exit with code `0`

#### Scenario: Reject a scoped app map request
Verification-ID: scn.appmap.21d616f25fd9
- **WHEN** `stele ui map` receives `--change` with a change ID or a UI scope selection
- **THEN** it prints no map, names the invalid option, and exits with code `2`

#### Scenario: Fetch the app map through MCP
Verification-ID: scn.appmap.2e9bf39eaf9c
- **WHEN** an MCP client lists the local server's tools and calls `stele_get_app_map`, once without input and once with an input field
- **THEN** the tool is listed as read-only, the first call returns the same canonical map as `stele ui map --json`, the second returns an error naming the field, and no project file changes

### Requirement: Serve the app map and its media in the workspace host
Verification-ID: req.appmap.c0f34b7ddc2b
The workspace host SHALL answer `GET api/app-map` with the canonical app map and SHALL list the route in its session. Its media routes SHALL accept the scope `map`: `media/<hex>?map` SHALL serve, and `api/media/<hex>?map` SHALL describe, any media digest the app map references, from the verified local file or the verified stored copy under the rules that apply to a project scope's media, and SHALL answer not found for a digest the map does not reference. A request that changes state SHALL NOT be accepted on these routes.

#### Scenario: Read the app map and a thumbnail through the host
Verification-ID: scn.appmap.4b7ed431e9a1
- **WHEN** a workspace session requests `api/app-map`, then the media of a planned screen's thumbnail with `?map`, then a digest the map does not reference with `?map`
- **THEN** the first answers the canonical map, the second the thumbnail's bytes with its media type, the third not found, and the session lists `api/app-map`

### Requirement: Publish canonical app map fixtures
Verification-ID: req.appmap.efa906576b26
Stele SHALL publish a canonical `ProjectAppMapV1` fixture composed by the real composer from a committed, invented fixture project of a ride-hail service: three apps (two found by spec structure and one declared in the configuration) beside shared domain specifications, with current-specification flows and surface sets, an active change that adds, moves, and changes steps of a flow it revises and touches two apps, a committed record with screens, states, edges (one that exits the app), entry screens, journey categories, a replayable flow and captures per revision, an approved and an unapproved journey and app, a joined screen, a component set, element counts, a stored design catalog with an unspecified screen, a scope without an inventory, and stored captures. A check SHALL fail when the committed fixture differs from what the composer produces. The fixture SHALL ship in the `stele-spec` package.

#### Scenario: Keep the committed app map fixture current
Verification-ID: scn.appmap.0a9138574ce3
- **WHEN** the fixture generator runs twice and then checks a copy of the fixtures in which the map was edited
- **THEN** both runs produce the committed bytes, and the check names the edited file and fails

#### Scenario: Ship the app map fixture in the package
Verification-ID: scn.appmap.e61d7ba1a7d6
- **WHEN** the packed `stele-spec` package is inspected
- **THEN** it contains `fixtures/app-map/v1/app-map.json` and its fixture project

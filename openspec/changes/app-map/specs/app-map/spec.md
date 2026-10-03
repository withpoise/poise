<!-- stele: spec v1 -->
## Purpose

Give people and tools one deterministic map of a whole app: every screen and flow that the project's UI verification plans present, how they link to requirements and scenarios, which active changes alter them, what their designs and captures look like, and which designed screens no specification covers yet, so the repository's specifications stay the single source of truth and the visual layer only renders it.

## ADDED Requirements

### Requirement: Compose a canonical app map
Verification-ID: req.appmap.44692cfaeee9
Stele SHALL compose a versioned `ProjectAppMapV1` from saved repository state. The map SHALL carry its schema version, the project's identity as the project snapshot defines it, one digest, its counts, its functional areas, its screens, its flows, its components, its gaps, and the state of the design catalog. It SHALL be composed from the UI verification plans of the current specifications and of every active change, each UI scope's current inventory (the latest valid discovered inventory, or else the approved snapshot), the stored capture results, and the stored design catalog. Composing the map SHALL NOT run an adapter or a test, SHALL NOT make a network request, and SHALL NOT write any file.

The counts SHALL be the numbers of screens by status and in total, of flows, of components, and the sum of the known element counts, in total and by element type, with the number of screens that have one. The areas SHALL be the distinct areas of the map's screens and flows, each with its capability path, the purpose of that capability when it is a current specification, and its numbers of screens and flows.

The map SHALL list at most 2000 screens, 500 flows, 2000 components, and 500 gaps, in canonical order, and SHALL always carry the total of each. The digest SHALL cover every field of the map except the digest itself, the revision, and the worktree state. Collections SHALL be ordered deterministically: areas by capability path; screens by area, then title, then key, with screens without an area last; flows by area, then title, then UI scope ID; and the same saved repository state SHALL produce byte-identical canonical JSON. The map SHALL contain only provenance Stele reads from the local repository: no absolute project path, remote, pull request, or hosted-review context.

#### Scenario: Map a project's screens and flows
Verification-ID: scn.appmap.38a39cc0699a
- **WHEN** an app map is composed for a bookshop project whose current specifications have an approved browse flow over the book list and book detail screens and an approved surface set with the search results screen, and whose active change `reading-list` plans a flow ending in a new reading list screen
- **THEN** the map counts four screens (three `specified`, one `planned`) and two flows, groups them under the areas of their linked capabilities, and lists every screen, flow, and area in canonical order

#### Scenario: Keep the app map deterministic and offline
Verification-ID: scn.appmap.3edac3dde21a
- **WHEN** the same saved repository state is composed twice with no adapter configured and no network available
- **THEN** both maps have identical canonical JSON and digests, contain no response time or other volatile field, and no file in the project changed

#### Scenario: Bound a large map and disclose the totals
Verification-ID: scn.appmap.0f2af9431cae
- **WHEN** a project's plans and inventories present 2300 distinct screens
- **THEN** the map lists the first 2000 screens in canonical order, its counts and totals report 2300, and its digest covers the complete map

### Requirement: Identify screens across UI scopes
Verification-ID: req.appmap.fdc5658656a4
Every flow checkpoint and every screen or state member of a surface set in a current inventory SHALL be an occurrence of exactly one screen. An occurrence's screen key SHALL be its member's `screen` key when the member declares one; else `design:` followed by its first design reference: the path of its member-wide design, or else the locator and, after `#`, the selector of its first per-variant design in the scope's variant order; else its member identity `<ui-id>.<member-key>`. Occurrences with the same screen key SHALL be one screen.

Each occurrence SHALL carry its project scope, UI scope ID and kind, member key, member kind, flow order, state, the scope's mapping approval, and the member's change against the approved inventory: `added`, `moved`, `changed`, or `removed` for an approved member the current inventory lacks. A screen's primary occurrence SHALL be its first occurrence in the order current specifications before active changes in change ID order, then plan scope order, then canonical member order. A screen's title SHALL be its primary occurrence's member title. Members of component-set scopes SHALL be listed as components with their UI scope, key, kind, title, state, and design summary, and SHALL NOT be screens.

#### Scenario: Join a checkpoint and a screen that declare the same key
Verification-ID: scn.appmap.7cc44edc7e43
- **WHEN** the browse flow's second checkpoint and the book screens surface set's first screen both declare the screen key `book-detail`, with different member keys and titles
- **THEN** the map has one `book-detail` screen with both occurrences, the flow checkpoint first because the flow comes first in plan order, and the checkpoint's title as the screen's title

#### Scenario: Join occurrences by design reference without a key
Verification-ID: scn.appmap.613563505b2f
- **WHEN** two members of different scopes declare no screen key, and both have a design cell for their first variant with the same locator and selector
- **THEN** they are one screen keyed `design:<locator>#<selector>`, and a third member without a key or a design reference is its own screen keyed by its member identity

#### Scenario: Keep components apart from screens
Verification-ID: scn.appmap.5de03dadccb5
- **WHEN** a project has a component-set scope with a button and a dialog beside its flows
- **THEN** the map lists the button and the dialog as components with their scope and design summary, and neither appears among the screens or in the screen count

### Requirement: Describe each screen
Verification-ID: req.appmap.51ffb8a49ff1
Each screen SHALL carry its key, title, area, status, linked behavior, occurrences, touching changes, variants, design summary, capture summary, presence, and element counts.

- The **area** SHALL be the capability path of the first requirement or scenario its primary occurrence's UI scope links, in link order, resolved in the occurrence's project scope; a screen whose links resolve to no capability has no area.
- The **status** SHALL be `specified` when an occurrence belongs to the current specifications, `planned` when all its occurrences belong to active changes, and `unspecified` when it exists only in the design catalog.
- The **linked behavior** SHALL be the union of the requirements and scenarios its occurrences' scopes link, each with its ID, kind, title, and project scope, in canonical order.
- The **touching changes** SHALL be the active changes with an occurrence of the screen, each with its lifecycle stage as the project snapshot derives it and the occurrence's member change, or `unchanged`.
- The **variants** SHALL be the distinct variants of its occurrences with their key and environment.
- The **design summary** SHALL count its occurrences' design coverage cells by state and SHALL name, as its thumbnail, the first stored thumbnail of its primary occurrence in variant order, with the project scope that references it.
- The **capture summary** SHALL carry the aggregate state of the required captures of its occurrences in approved scopes, using the UI verdict's order (`failed`, then `stale`, `unavailable`, `not-run`, then `passed`), or `none` when no capture is planned, and SHALL name the latest image: the actual image of its primary occurrence's first render capture with one, in variant order, else its expected image, with the capture's state and project scope.
- The **presence** SHALL be `designed-and-captured`, `design-only`, `captured-only`, or `none`, from whether a design cell is `present` and whether a capture image is named.
- The **element counts** SHALL be the primary occurrence's declared `elements` with their total, or absent when it declares none.

The map SHALL NOT change any capture state, verdict, or approval to describe a screen.

#### Scenario: Describe a specified screen that a change alters
Verification-ID: scn.appmap.21f2e79d9dd8
- **WHEN** the `book-detail` screen is presented by the current specifications' approved browse flow with a passed render, and the active change `reading-list` at stage `approved` adds a checkpoint with the same screen key whose design is present but which has no capture yet
- **THEN** the screen is `specified`, its area is the browse flow's linked capability, it lists `reading-list` with stage `approved` and member change `added`, its capture summary is `passed` with the actual image of the specifications' render, and its presence is `designed-and-captured`

#### Scenario: Describe a planned screen without captures
Verification-ID: scn.appmap.f594c9c4cc79
- **WHEN** the change `reading-list` adds a reading list screen that only its own unapproved flow presents, with a present design and a thumbnail
- **THEN** the screen is `planned`, its capture summary is `none`, its presence is `design-only`, and its design summary names the thumbnail with the change as its project scope

### Requirement: Present flows as ordered screen paths
Verification-ID: req.appmap.d8386d6d4515
Each flow scope of the current specifications and of every active change SHALL be one flow in the map, identified by its UI scope ID. A flow SHALL carry its project scope, title, area as for a screen, linked requirements and scenarios with titles, mapping approval, capture verdict, and its steps: the checkpoints of its current inventory in ascending order, each with its order, member key, title, screen key, and member change. It SHALL name its first and last step as start and end and SHALL carry its number of steps. Approved checkpoints the current inventory lacks SHALL follow the steps as removed steps with their approved order. When the flow plans a recording, the flow SHALL carry, per variant with a recording, the recording capture's state and media reference with its project scope.

A flow scope without a current inventory SHALL be a flow without steps that says its inventory is unavailable until discovery runs.

#### Scenario: Show a flow as a numbered path of screens
Verification-ID: scn.appmap.90094ac9ee2d
- **WHEN** the browse flow's current inventory has the checkpoints book list, book detail, and add to basket in that order, the last with a passed `desktop` recording
- **THEN** the flow lists three steps numbered 1 to 3 with their screen keys, starts at the book list, ends at add to basket, has 3 steps, and carries the passed `desktop` recording with its media reference

#### Scenario: Show a change's reordered flow
Verification-ID: scn.appmap.61d400b76778
- **WHEN** the change `reading-list` moves a checkpoint of its approved flow, adds one, and drops one
- **THEN** the change's flow lists its steps in current order with the moved step marked `moved` with its approved order and the new step marked `added`, and the dropped checkpoint follows as a removed step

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
- **WHEN** `stele ui catalog` runs with an adapter that lists the book list, book detail, search results, reading list, and author profile screens of the bookshop's design source
- **THEN** the catalog is stored under `artifacts/ui/catalog/`, the command exits with code `0`, and the next app map reports the catalog's provider and five screens

#### Scenario: Keep the previous catalog when the adapter cannot list
Verification-ID: scn.appmap.560919ffffd4
- **WHEN** a catalog is stored and `stele ui catalog` runs again with an adapter that exits with code `3`
- **THEN** the stored catalog is unchanged, the refresh is recorded as unavailable, the command exits with code `1`, and the map shows the previous catalog with the failed refresh

### Requirement: List gaps without changing verification
Verification-ID: req.appmap.49d74d102032
The map SHALL list its gaps, each with a kind, its project scope, its target, the first linked requirement or scenario when there is one, and a readable reason, ordered by kind in the order below, then by project scope, then by target:

1. `unspecified-screen`: a catalog screen whose key equals no screen key of the map and whose design locator and selector equal no design reference of any occurrence. The map SHALL also list it as a screen with status `unspecified`, without an area, with its catalog group, design reference, thumbnail, and element counts.
2. `inventory-missing`: a UI scope without a current inventory.
3. `design-missing`: a design coverage cell of a screen or component occurrence that is `missing-required` or `missing-optional`, naming which.
4. `capture-missing`: a required capture of an approved scope whose state is `not-run` or `unavailable`.

Gaps SHALL be informational: listing them SHALL NOT produce a diagnostic, change a verdict, attention list, approval, or exit code, and SHALL NOT be counted anywhere but in the map.

#### Scenario: Prompt a specification for a designed but unspecified screen
Verification-ID: scn.appmap.f0c8cabcc2f8
- **WHEN** the stored catalog lists an author profile screen that no UI scope presents, and a book detail screen whose locator and selector equal a flow checkpoint's design
- **THEN** the map lists the author profile as an `unspecified` screen without an area and one `unspecified-screen` gap naming it, and lists no gap for the book detail screen

#### Scenario: List coverage gaps without failing verification
Verification-ID: scn.appmap.0a9165bfff10
- **WHEN** a change's surface set has no inventory, one of its flow's checkpoints lacks a `dark` design under the optional policy, and an approved specifications scope has a required render that never ran
- **THEN** the map lists one `inventory-missing`, one `design-missing` marked optional, and one `capture-missing` gap in that order, and `stele verify` and `stele validate` report the same findings, verdicts, and exit codes as without the map

### Requirement: Print the app map and serve it over MCP
Verification-ID: req.appmap.c966f58754f2
`stele ui map` SHALL print a human summary of the app map: its counts, one line per area with its screens and flows, the gap counts by kind, and the catalog state. With `--json` it SHALL print the canonical `ProjectAppMapV1`, and with `--output-file PATH` it SHALL write the same bytes to that file. A project without any UI verification plan or stored catalog SHALL get an empty map, with zero counts and a summary that says so, and exit code `0`. The command SHALL exit with code `2`, name the problem, and print no map when it receives `--change`, `--specs`, `--all`, `--phase`, or a selection.

The local MCP server SHALL expose a read-only `stele_get_app_map` tool without input fields that returns the same canonical map as `stele ui map --json` for the configured project root. The tool SHALL be annotated as read-only, SHALL NOT write any file or run an adapter or a test, and SHALL reject any input field.

#### Scenario: Print the app map
Verification-ID: scn.appmap.f89309067527
- **WHEN** `stele ui map` runs in the bookshop project, then `stele ui map --json`, then `stele ui map --json --output-file map.json`
- **THEN** the first prints the counts, one line per area, the gap counts, and the catalog state, the second prints the canonical map, the file contains the same bytes as the second, and all three exit with code `0`

#### Scenario: Reject a scoped app map request
Verification-ID: scn.appmap.21d616f25fd9
- **WHEN** `stele ui map` receives `--change reading-list` or a UI scope selection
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
Stele SHALL publish a canonical `ProjectAppMapV1` fixture composed by the real composer from a committed, invented fixture project with current-specification and change UI plans, a joined screen, a component set, element counts, a stored design catalog with an unspecified screen, a scope without an inventory, and stored captures. A check SHALL fail when the committed fixture differs from what the composer produces. The fixture SHALL ship in the `stele-spec` package.

#### Scenario: Keep the committed app map fixture current
Verification-ID: scn.appmap.0a9138574ce3
- **WHEN** the fixture generator runs twice and then checks a copy of the fixtures in which the map was edited
- **THEN** both runs produce the committed bytes, and the check names the edited file and fails

#### Scenario: Ship the app map fixture in the package
Verification-ID: scn.appmap.e61d7ba1a7d6
- **WHEN** the packed `stele-spec` package is inspected
- **THEN** it contains `fixtures/app-map/v1/app-map.json` and its fixture project

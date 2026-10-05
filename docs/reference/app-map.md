# App map

`ProjectAppMapV1` is one deterministic JSON document that describes the visual side of a whole project: the apps it holds beside its shared domain logic, the key journeys through each app, every screen with the requirements and scenarios it presents, how the screens connect, which active changes add or alter screens and where, and which designed screens no specification covers yet. A browser renders it without joining or classifying anything itself, so the specifications stay the single source of truth and the map is a lens over them.

```bash
npx stele ui map                              # a summary: counts, one line per app, gaps, record, catalog
npx stele ui map --json                       # the canonical map
npx stele ui map --json --output-file map.json
npx stele ui map check [--target NAME]        # verify the recorded map against the repository
npx stele ui map normalize [--target NAME]    # write the record in canonical form and order
npx stele ui map replay [--flow ID] [--target NAME]  # replay recorded flows through your flow runner
npx stele ui map routes [--target NAME]       # store the routes your code declares
npx stele ui map approve --show               # list what an agent proposed and a human has not approved
npx stele ui catalog                          # optional: list the designed screens of your design sources
```

Over MCP, the read-only tool `stele_get_app_map` takes no input and returns the same map. The [workspace host](/guide/mcp-review#the-browser-workspace) serves it at `GET api/app-map` and serves every thumbnail and capture it references through the `map` scope of its media routes.

The map is composed from saved repository state only: the specification folders, the configuration, the [approved plan](#proposals-and-approval), the [recorded map](#the-record) (the current record and the record of each active change), the UI verification plans of the current specifications and of every active change, each UI scope's current inventory (the latest valid discovered inventory, or else the approved snapshot), the stored capture results, the stored replay results and static routes, and the stored [design catalog](#the-design-catalog). Composing it never runs an adapter, an explorer, or a test, makes no network request, and writes no file. Identical saved state gives identical bytes. A project without a UI verification plan or a stored catalog gets an empty map with zero counts.

The map is information, never a verdict. Its [gaps](#gaps) never produce a finding, change a UI verdict, or change an exit code of `stele verify`, `validate`, or `check`. `stele ui map check` is a separate command with its own exit code; it is not part of `stele verify`.

Nobody writes the map by hand. An explorer (a program or an agent of your choosing) records how the app is built, Stele verifies the record deterministically against the specifications and the code, and a human approves what an agent proposes. Stele never runs an agent.

## Document

```json
{
  "schemaVersion": 1,
  "project": { "name": "ride-hail" },
  "revision": "5ad3ff0e…",
  "repository": { "dirty": false },
  "digest": "sha256:096e1afe…",
  "counts": { … },
  "totals": { … },
  "record": { … },
  "catalog": { … },
  "apps": [ … ],
  "shared": [ … ],
  "flows": [ … ],
  "screens": [ … ],
  "edges": [ … ],
  "skeletons": [ … ],
  "components": [ … ],
  "elements": [ … ],
  "overlays": [ … ],
  "gaps": [ … ]
}
```

| Field | Meaning |
|---|---|
| `project.name` | The project root's directory name, never its absolute path. |
| `revision`, `repository.dirty` | The commit at `HEAD` and whether the worktree has uncommitted changes. No remote, pull request, or hosted-review context is ever included. |
| `digest` | A hash of every field except the digest, the revision, and the worktree state, over the **complete** map, including what the bounds leave out of the lists. |
| `counts` | `apps` (proposed apps are not counted), `screens`, `specified`, `planned`, `unspecified`, `flows`, `components`, and `elements`: the sum of the known element counts, `total` and `byType`, with the number of `screens` that have counts. |
| `totals` | The complete size of each list, `apps`, `screens`, `flows`, `components`, `edges`, `overlays`, and `gaps`, and `gapsByKind` (the three gap kinds of apps with targets only when some app has targets). Lists are cut at [bounds](#bounds); totals never are. |
| `record` | The state of the current [record](#the-record): `absent`, `recorded`, or `invalid`, with the record's `revision`, `explorer`, and counts when it is recorded, and the first `problem` when it is invalid. When apps have [targets](#targets), `targets` lists the same state for the record of each target, with its `target`. |
| `catalog` | The state of the [design catalog](#the-design-catalog). |

Collections are ordered: apps by path; shared capabilities by path; flows by app (in app order), then area, then title, then ID, then project scope; screens by app, then area, then title, then key; flows and screens without an app last; edges by source screen, then target, then action; overlays by change ID.

## Apps

An app is a capability folder of the specifications, the same thing as a folder page in the [project snapshot](/reference/project-snapshot). A **capability folder** is a path below `openspec/specs/` that holds a `README.md` or a `spec.md`, is an ancestor of one, or is the capability path (or a parent of it) of a delta specification of an active change. Stele finds apps in this order:

1. **By structure.** `openspec/specs/apps/` is the apps root. Every capability folder that is a direct child of it is an app, with or without a UI scope, so an app that a change plans exists before its first screen does. A deeper folder, such as `apps/rider/book-ride`, is a capability of the app, not an app.
2. **By configuration.** `ui.apps` in `stele.config.json` adjusts the structure:

   ```json
   {
     "ui": {
       "apps": {
         "root": "apps",
         "declare": [{ "path": "ops/admin", "id": "admin", "title": "Operations admin" }],
         "exclude": ["apps/sandbox"]
       }
     }
   }
   ```

   `root` renames the apps root (a path relative to `openspec/specs/`) or switches it off with an empty string. `declare` adds any capability folder as an app and may set its `id` and `title`; at the path of a structural app it replaces them. `exclude` removes a structural app, and its capabilities then belong to the shared domain. An invalid object (an unknown field, an id that is not lowercase letters, digits, and hyphens or is used twice, a path that is absolute, escapes `openspec/specs/`, or lies at or below another app, or an `exclude` that names no structural app) stops the command with exit code `2` and names the entry.
3. **By approved plan entry.** An `app` entry of the [plan](#proposals-and-approval) declares or excludes a folder the same way once a human approved it. The configuration wins over a plan entry for the same path. An unapproved `declare` entry is listed with `proposed: true` and `proposedBy`, owns no screen, and counts in no total.

An app carries `id` (the last segment of its path unless configured), `title` (the configured one, else the id with hyphens as spaces and a capital first letter), `path`, `source` (`structure`, `config`, or `plan`), `purpose` (the folder's README paragraph, else the purpose of its own specification), `planned` (no current capability at or below its path), `changes` (the active changes with a delta specification at or below it, with their lifecycle stage), `frontEnd` (it has a screen or a flow), `counts` (its screens by status, its flows, and its element counts), and `areas` (the distinct capability paths of its screens and flows, each with the capability's purpose and its numbers of screens and flows). An app without a front end is still listed, with zero counts.

A screen's or flow's app is the app whose path is the longest prefix, on a path-segment boundary, of its **area**: the capability path of the first requirement or scenario its UI scope links. One that lies in no app has none. A recorded flow without an area belongs to the app of its first step's screen, and a flow lists in `crosses` the other apps whose screens it walks.

The **shared domain** (`shared`) lists every capability folder that lies at or below no app and is not the parent of one, with its `path`, its `purpose`, and `usedBy`: the ids of the apps whose screens or flows link behavior in it, or in whose requirements a `Relies on` link names a requirement or capability in it.

## The record

The skeleton of an app (its screens with route and source file, their states, how they connect, the journeys through them, and where each app is entered) is a **record**: a JSON Lines file that an explorer produces. `openspec/app-map/record.jsonl` is the current record, and `openspec/changes/<change>/app-map/record.jsonl`, when it exists, is the app as that change leaves it. The explorer may analyze code statically and may explore what routes do not reach; Stele does not run it and trusts nothing it writes beyond the checks below. When a change is archived, run the explorer again on the merged code, so the current record describes what the code does, rather than copying the change's record.

The first line is the `header`; every other line is one entry, in canonical compact form, so a record diffs line by line:

```jsonl
{"kind":"header","schemaVersion":1,"revision":"4f2a9c1","explorer":"route analysis + agent exploration 1.0"}
{"kind":"screen","id":"rider-home","title":"Home","route":"/","source":{"path":"app/(tabs)/index.tsx","digest":"sha256:…"}}
{"kind":"state","screen":"rider-where-to","key":"saved-places","title":"Saved places picker","presentation":"sheet"}
{"kind":"edge","from":"rider-home","to":"rider-where-to","action":{"kind":"tap","label":"tap Where to?"}}
{"kind":"edge","from":"rider-driver-arriving","exit":"opens the phone dialer","action":{"kind":"system"}}
{"kind":"flow","id":"book-a-ride","title":"Book a ride","category":"booking","steps":[{"screen":"rider-home"},{"screen":"rider-where-to"}],"replay":{"file":"flows/book-a-ride.flow.yaml","digest":"sha256:…"}}
{"kind":"entry","app":"rider","screen":"rider-home"}
{"kind":"capture","screen":"rider-home","revision":"4f2a9c1","variant":"light","image":{"ref":"artifacts/ui/records/4f2a9c1/rider-home.png","digest":"sha256:…","mediaType":"image/png","bytes":2048,"width":195,"height":422}}
```

| Entry | Fields |
|---|---|
| `screen` | `id`, the project-wide screen key (the same namespace as the inventory `screen` key, so the recorded side joins the design side exactly); `title`; optional `route`; optional `source` with a workspace-relative `path` and the `digest` of that file. |
| `state` | The `screen` it belongs to, a `key`, a `title`, and a `presentation`: `modal`, `sheet`, `drawer`, `popover`, or `inline`. |
| `edge` | `from` a screen and `to` a screen, or an `exit` label when the action leaves the app (a phone dialer, a map application, a browser); an optional `state` of the source; the `action` that triggers it, a `kind` of `tap`, `swipe`, `back`, `link`, or `system` and an optional `label`. |
| `flow` | An `id`, a `title`, the ordered `steps` (a `screen` and an optional `state`), an optional `category` (a lowercase key such as `booking`; Stele fixes no vocabulary), and an optional `replay` flow file with its digest. |
| `entry` | The `app` id and the `screen` where a person enters that app. An app may have several, such as one per tab of a tab bar. |
| `capture` | A capture of a `screen` (optionally of a `state` and a flow `step`) at a repository `revision` and a `variant`, with an `image` under `artifacts/ui/`, its digest, media type, and size. Images stay outside the record. |

Entries are ordered by kind in the order above, then by `id`, or by screen and state key, by source, target, and action, by app and screen, or by screen, revision, and variant. A record is invalid, reported as `APP_MAP_RECORD_INVALID` with the line, when it has no header, an unsupported version, an unknown kind or field, a line that is not canonical (Go's compact JSON encoding), entries out of order, a repeated identity, or an edge, state, flow step, entry, or capture that names a screen or state no entry defines, or a path that is absolute or escapes the project. A record carries no timestamp, absolute path, URL, or credential. An invalid record contributes nothing to the map, which shows the problem in `record.problem`.

`stele ui map normalize` rewrites a valid record into canonical form and order, prints how many lines changed, and leaves a canonical file byte-identical. `--change ID` normalizes the record of that change.

## Checking the record

`stele ui map check` verifies the current record and the record of each active change from the repository alone: it runs no explorer, adapter, replay, or test, makes no network request, and writes no file. It exits `0` when it reports nothing, `1` when it reports findings, and `2` for invalid options, and a project without any record prints that there is nothing to check. It never changes `stele verify`.

| Finding | Meaning |
|---|---|
| `APP_MAP_RECORD_INVALID` | The record breaks the format; the target names the file and line. |
| `APP_MAP_SOURCE_STALE` | A screen's `source` file is missing or its digest differs from the recorded one: the code changed, so run the explorer again. |
| `APP_MAP_SCREEN_UNRECORDED` | A screen key that a UI scope of the current specifications presents through a member `screen` key is no screen of the current record. |
| `APP_MAP_ENTRY_UNKNOWN` | An `entry` of the record or of the plan names an app that is no app of the project. |
| `APP_MAP_FLOW_BROKEN` | Two consecutive steps of a recorded flow have no recorded edge between them. |
| `APP_MAP_FLOW_FILE_STALE` | A flow's `replay` file is missing or its digest differs. |
| `APP_MAP_ROUTE_UNKNOWN` | A screen's `route` is in no stored static route list, when one is stored. |
| `APP_MAP_PLAN_INVALID` | The plan breaks its format or links a requirement or scenario that does not exist; for an app with [targets](#targets), an `entry` that names no target or one the app does not have. |
| `APP_MAP_SOURCE_OUTSIDE_TARGET` | A screen of a [target record](#targets) names a `source` file that matches none of the `paths` of that target. |
| `APP_MAP_RECORD_TARGET_MISSING` | A screen or `entry` of an app that has targets is in `record.jsonl`, or `record.<target>.jsonl` belongs to a target no app has. |

## Replay and routes

`stele ui map replay [--flow ID]` replays the recorded flows that have a `replay` file, in record order, through the program in `ui.replay.command` of `stele.config.json` (a program and arguments, run without a shell from the project root, once per flow with a request file; Argent flows are the reference tool). The request is a `UiAdapterRequestV1` with the operation `replay` and the `flow` (its `id`, `title`, `file`, `digest`, and `steps`). The runner writes the result to `result`: `{"schemaVersion": 1, "steps": [{"screen": "…", "state": "…", "image": {…}}]}`, one entry per observed step with an optional capture image under `artifacts/ui/`. A flow is `matched` when the observed screens equal the recorded steps in order and `drift` naming the first step that differs otherwise, and `unavailable` when the runner exits with `3` or writes no usable result. Stele stores each answered result with the repository revision under `artifacts/ui/map/replay/`, keeps an earlier result when the runner is unavailable, and never changes the record. A flow whose file digest differs is refused as `APP_MAP_FLOW_FILE_STALE`. It exits `0` when every selected flow matched, `1` otherwise, and `2` for invalid options or a missing `ui.replay.command`. The map shows the stored result on the flow.

`stele ui map routes` sends the UI adapter one `UiAdapterRequestV1` with the operation `routes` and asks it to write the routes the code declares, found without running the app: `{"schemaVersion": 1, "routes": [{"route": "/trip/[id]", "source": {"path": "app/trip/[id].tsx", "digest": "sha256:…"}}]}`. Stele validates and stores the list under `artifacts/ui/map/`, keeps the previous list when the adapter exits with `3` or writes an invalid list, and exits `0` when it stored one and `1` otherwise. A route no recorded screen names becomes an `unrecorded-route` gap, and a recorded route no list contains an `APP_MAP_ROUTE_UNKNOWN` finding.

## Targets

An app can be built for several places with the same behavior, such as a web app and a mobile app. The app map reuses Stele's [verification targets](/guide/targets) for it: one app, several targets, one shared specification, and a recording, skeleton, route list, replay result, and set of gaps per target. A project whose apps have no targets is composed exactly as before, with byte-identical canonical JSON and digest, and every field below is absent from its map.

**Which targets an app has.** The targets of an app are the names in the first-line `targets` field of the specifications at or below its folder, and of the delta specifications of active changes, without the `evidenceOnly` ones (an end-to-end suite has no screens), in the order in which each name first appears: current specifications in path order, then delta specifications by change ID and path, each in the order of its list. `targets: web, mobile` therefore gives Web, then Mobile, and the map never sorts them by name. `ui.apps.declare[].targets` splits an app by target without a `Targets:` line, a plan entry, or evidence in its specifications:

```json
{ "ui": { "apps": { "declare": [{ "path": "apps/rider", "targets": ["web", "mobile"] }] } } }
```

The configured names come first in their listed order, then the specifications' names that the list does not name. An unconfigured name, an `evidenceOnly` one, an empty list, a repeated name, or any `targets` in a project that configures none stops every command with exit code `2` and names the entry. A specification with no `targets` applies to every target of its app. `apps[].targets` lists, per target, its `name`, its `source` (`specifications`, `configuration`, or `both`), the state of its `record` (with `revision` and `explorer` when recorded), and the numbers of the app's `screens`, `flows`, and `edges` on it.

**One record per target.** The recording of a target is `openspec/app-map/record.<target>.jsonl`, and the recording of the app as a change leaves it for that target is `openspec/changes/<change>/app-map/record.<target>.jsonl`. It has the entries, canonical form, and rules of [the record](#the-record), and its `header` names the `target`, which must equal the file name and be a configured target that some app has; `record.jsonl` names none. An explorer writes only its own target's file, so re-recording one target never touches the other's diff. A screen with the same `id` in the records of two targets is one screen. `stele ui map normalize --target NAME` rewrites that target's record, `--target` is repeatable, and a canonical file stays byte-identical. A record that breaks a rule is `APP_MAP_RECORD_INVALID`, and no map is composed from it while the other targets' records are used. To migrate a project, split the lines of `record.jsonl` by target and run `normalize`.

**Screens.** A screen of an app that has targets lists `targets`: one side per target that specifies it or whose record has it, in the app's order, each with `specified` (a UI scope of that target, or an untargeted scope of the app, presents it), `recorded`, the `title`, and from the target's record the `route`, `source`, `states`, `leadsTo`, `reachedFrom`, and `recordedCaptures`, and from the target's occurrence its `design`, `capture`, and `elements`. The top-level route, source, states, edges, and recorded captures stay empty. `spread` names the `targets` where the screen exists (specified or recorded) and its `extent`: `all`, `one`, or `some`. A screen on two or more targets carries `comparison`, the aspects in which its sides differ, ordered `title`, `states`, `leadsTo`, `reachedFrom`, `elements`; the record-based aspects compare the sides whose record has the screen, `elements` the sides a UI scope specifies. A different route or design is no aspect, no image is compared, and the hint is never a finding or a verdict.

**Flows and journeys.** A flow of an app that has targets carries its `target`: the target of its UI scope, or of its record. A flow scope of no target is listed once for each target. Flows of one journey on several targets are `siblings` (`flow`, `scope`, `target`): the same app and project scope, different targets, and the same first linked requirement or scenario, or, for recorded flows that link nothing, the same record `id`. A flow and a skeleton's journey carry the `spread` of the journey.

**Skeletons, edges, and gaps.** Every edge carries its `target` and is unique within it. For each app and target the map has one skeleton, computed from that target's record by the rules in [Edges and skeletons](#edges-and-skeletons): a tab bar on mobile and a sidebar on web are different entries. A target without a record has a skeleton of the screens specified for it, each unreachable, with the first screen as its inferred entry. A gap of an app that has targets carries `forTarget`, since `target` is its subject. `unrecorded-screen` and `unrecorded-route` apply per target, and three kinds follow `unrecorded-screen`: `unrecorded-target` (the app's specifications cover a target and no record of it exists), `unrecorded-journey` (a flow scope specified for a target whose record exists that no recorded flow of that target links), and `recorded-not-specified` (a screen recorded on a target that no UI scope places on it). A screen narrowed to other targets is no gap.

**Overlays.** An overlay lists `apps`, `flows`, `screens`, and `edges` per app and target, each with its `target`, compared with the current specifications' and record's same target. `touches` names per app the targets the change touches and the `extent`; `records` states the change's record of each target; `scopes` lists every UI scope of the change in plan order with its `uiScope`, `kind`, `title`, `target`, `app`, the keys of the `screens` and `components` it presents, and whether an `inventory` exists; and each overlay screen carries its `occurrence` (`uiScope`, `member`, `memberKind`, `order`) of the change. They are identity and join keys only: a renderer opens the scope and member in the UI review, where the approval, the verdict, the captures, and the variants stay. They appear in the overlays of a project that has an app with targets.

**Plan entries.** An `entry` of the plan for an app with targets names its `target` (the entry belongs to that target's skeleton; `entry:<app>:<screen>@<target>`), a `journey` entry may name one and otherwise applies to the recorded flow of its `id` on every target, and an `app` entry names none. An entry without a target keeps its digest and approval.

**Replay and routes per target.** `stele ui map replay` and `routes` accept `--target NAME`, repeatable. With none, `replay` replays the project's record and every target that has a record, and `routes` asks once for each target of the apps. The request carries the `target`, results are stored per target (`artifacts/ui/map/replay.<target>/<flow>.json` and `artifacts/ui/map/routes.<target>.json`), the stored route list of a target is compared only with that target's record, and a replay result is attached to the flow of that target. A different program per target, because a mobile flow runner and a web one are different programs:

```json
{ "ui": {
  "adapter": { "command": ["node", "ui-adapter.mjs"], "targets": { "mobile": { "command": ["node", "mobile-adapter.mjs"] } } },
  "replay": { "targets": { "web": { "command": ["playwright-flows"] }, "mobile": { "command": ["argent-flows"] } } }
} }
```

A target without an entry uses the single command, which receives the target. A target entry that names no configured target, or has an unknown field or an empty command, exits `2`, and `replay.command` or `adapter.command` may be omitted when every served target has an entry.

**Check per target.** `stele ui map check --target NAME` checks the records of the selected targets (the project's record is always checked), and a `--target` that names no configured target, or any `--target` in a project without targets, exits `2` before it checks anything. Each finding names its target. `APP_MAP_SCREEN_UNRECORDED` is evaluated per target, against the screens specified for that target.

## Proposals and approval

An agent or a person may propose which folders are apps, which recorded flows are key journeys, and where each app is entered, in `openspec/app-map/plan.json`:

```json
{
  "schemaVersion": 1,
  "entries": [
    { "kind": "app", "proposedBy": "agent", "path": "ops/partner", "action": "declare" },
    { "kind": "journey", "proposedBy": "agent", "id": "book-a-ride", "title": "Book a ride", "category": "booking", "links": ["req.…", "scn.…"] },
    { "kind": "entry", "proposedBy": "agent", "app": "rider", "screen": "rider-home" }
  ]
}
```

An entry has no effect until a human approves it. `stele ui map approve --show` lists every unapproved or stale entry with a review digest and writes nothing. `stele ui map approve --confirmed-in-chat --expect-digest DIGEST` records the approvals of exactly the entries that digest covers (the approver, the date, and the digest of each entry's canonical content, in the plan and in the approval log beside it), and refuses a digest that is not current. In a terminal, `stele ui map approve` shows the entries and asks once, and `--all --yes` approves without asking. Changing an approved entry makes its approval stale, and the map lists it as proposed again. Unapproved entries show as `proposed` (an app, a journey, an entry) and are never applied or hidden. Structure and `ui.apps` need no approval: they are reviewed as ordinary repository changes.

A recorded flow is a `key` journey when an approved `journey` entry names it, a `proposed` one when an unapproved entry does, and `recorded` otherwise. An approved entry sets the flow's title and linked behavior (and so its area and app) and its category, else the record's `category` applies. A flow scope of a UI plan is a key journey when its UI mapping is approved.

## Flows

Each flow scope of the current specifications and of every active change, and each flow of the current record and of the record of every active change, is one flow.

| Field | Meaning |
|---|---|
| `id`, `origin`, `uiScope`, `scope` | The flow's identity: its UI scope ID with `origin: "scope"`, or its record id with `origin: "record"`, and the project scope it belongs to (`specs` or a change). |
| `app`, `crosses`, `title`, `area`, `behavior` | The flow's app, the other apps it walks into, title, area as for a screen, and linked requirements and scenarios with titles and capability. |
| `journey`, `category` | `key`, `proposed`, or `recorded` for a recorded flow, `key` for a flow scope with an approved mapping; and the journey's category. |
| `approval`, `verdict` | A flow scope's mapping approval and capture verdict. |
| `steps` | A flow scope's checkpoints in ascending order, or a recorded flow's steps: `order`, `member`, `title`, `screen`, `state`, the screen's `status` (`specified`, `planned`, or `unspecified`), the number of requirements and scenarios it `linked`, and a flow scope's `change` (`added`, `moved` with its `approvedOrder`, or `changed`). |
| `start`, `end`, `stepCount` | The screens of the first and last step, and the number of steps. |
| `removed` | Approved checkpoints the current inventory lacks, with their approved `order`. |
| `recordings` | Per variant that plans a recording: the recording capture's `state` and `media`. |
| `replayable`, `replay` | Whether the recorded flow has a replay file, and its latest stored replay: `outcome`, `revision`, the first `step` that differs, and a `reason`. |
| `unavailable` | Why a flow scope without a current inventory has no steps: its inventory is unavailable until `stele ui discover` runs. |

A step's `change` compares it with the approved inventory of its own scope, which is what a mapping approval reviews. How a change's flow differs from the app as specified is the [overlay](#overlays) of that change.

## Screens

A screen is what a person sees. Every flow checkpoint and every screen or state member of a surface set in a current inventory is an **occurrence** of exactly one screen, and occurrences with the same **screen key** are one screen. The key is, in this order:

1. the member's own `screen` key, when its adapter declares one;
2. `design:` followed by its first design reference: the path of its member-wide design, or else the locator and, after `#`, the selector of its first per-variant design in the scope's variant order;
3. its member identity, `<ui-id>.<member-key>`.

The key is explicit and reviewable: it is part of the [inventory digest](/guide/ui-verification#screen-keys-and-element-counts), so a human approves it with the mapping. The design reference is exact string equality on locator and selector, never fuzzy. Members of component-set scopes are [components](#components), never screens.

| Field | Meaning |
|---|---|
| `key`, `title` | The screen key, and the title of its primary occurrence's member. The **primary occurrence** is the first occurrence in a current inventory, in this order: current specifications before active changes in change ID order, then plan scope order, then canonical member order. |
| `app`, `area` | The area is the capability path of the first requirement or scenario that the primary occurrence's UI scope links, in link order, resolved in the occurrence's project scope; the app is the app of that area. Either is absent when there is none. |
| `route`, `source`, `recorded`, `states`, `recordedCaptures` | What the current record knows of the screen: its route, its source file with the digest, whether a recorded screen has this key, its states with their `presentation`, and its recorded captures per revision. |
| `status` | `specified` when an occurrence belongs to the current specifications, `planned` when all of them belong to active changes, `unspecified` when the screen exists only in the design catalog. |
| `group` | The catalog's group of an unspecified screen, such as a design page. |
| `behavior` | The union of the requirements and scenarios the occurrences' scopes link, each with `id`, `kind`, `title`, `capability`, and the project `scope` it was resolved in. |
| `occurrences` | Each with its project `scope`, `uiScope`, `uiKind`, `member`, `memberKind`, flow `order`, `state`, the scope's mapping `approval`, and its `change` against the approved inventory: `added`, `moved`, `changed`, or `removed` for an approved member the current inventory lacks; absent when unchanged. A screen that only removed members present is left out of the map and stays visible as a removed step of its flow. |
| `flows` | The flows of which the screen is a step, each with the flow `id`, its project `scope`, and the screen's step `order`, in flow order. |
| `leadsTo`, `reachedFrom` | The keys of the screens the recorded edges lead to and come from. |
| `changes` | The active changes with an occurrence, each with its lifecycle `stage` as the [project snapshot](/reference/project-snapshot#changes) derives it and the occurrence's `memberChange`, or `unchanged`. |
| `variants` | The distinct variants of the occurrences with their `key` and `environment`. |
| `design` | `cells`: the occurrences' design coverage cells counted by `present`, `missingRequired`, `missingOptional`, and `notApplicable`; `thumbnail`: the first stored thumbnail of the primary occurrence in variant order, with the project `scope` that references it. An unspecified screen carries the catalog's design `reference` and one present cell. |
| `capture` | `state`: the aggregate state of the required captures of the occurrences in approved scopes, in the UI verdict's order (`failed`, `stale`, `unavailable`, `not-run`, `passed`), or `none`; `image`: the latest image, the actual image of the primary occurrence's first render capture that has one, else its expected image. |
| `presence` | `designed-and-captured`, `design-only`, `captured-only`, or `none`, from whether a design cell is present and whether a capture image is named. |
| `elements` | The primary occurrence's declared element counts, `total` and `byType`; absent when it declares none. |

The map never changes a capture state, verdict, or approval to describe a screen. A screen that only the record knows (no UI scope presents its key) is not a screen of the map yet: write the specification and the screen joins.

## Edges and skeletons

`edges` lists the edges of the current record: `from`, `to` or `exit`, `state`, the `action`, the `app` of the source screen, `crossApp` when the two screens belong to different apps, and the ids of the `flows` that walk it. An edge's `key` is unique within the record. Edges are information: they produce no finding.

`skeletons` carries, for every app with a screen, everything a renderer needs to draw the app as a site map without any coordinate, size, or position:

| Field | Meaning |
|---|---|
| `entries` | The app's entry screens: the screens an approved `entry` of the plan names, else the ones the record's `entry` entries name, each with its `source` (`approved`, `recorded`); a proposed plan entry is listed as `proposed` and takes no effect. Without any, the app's first screen is its only entry and `entryInferred` says so. |
| `screens` | For each screen of the app its `depth` (the number of edges on a shortest path from the nearest entry along edges between the app's screens) and its `parent` (the source of the first edge, in canonical order, that ends a shortest path), or `unreachable`, and its `exits`: the exit edges, with their label, and the edges into another app, with that app's id. |
| `edges` | The edges between two screens of the app, each with its `role`: `tree` for the edge from a screen's parent, `forward` for another edge to a deeper screen, `lateral` between screens at one depth, `back` to a shallower one. An edge into or out of an unreachable screen has none. Each edge also carries the `action` that triggers it, so a renderer labels it with no join. |
| `unreachable` | The screens no entry reaches. |
| `journeys` | For each flow of the current specifications and record that belongs to the app: its `flow`, `title`, `category`, `start` and `end`, `via` (the label of its first action), number of `screens`, and the keys of the `edges` it walks in order, so a renderer highlights a path with no joining. |

The layout is the renderer's, computed from these lists by a deterministic layered algorithm; Stele does not choose a library and the map does not change with it. A cross-app edge is an exit of the app it leaves, so each app has its own map.

## Overlays

Every active change with a UI scope has one **overlay**: where in the apps' skeletons it adds or alters UI, as a diff of its UI plan and record against the current specifications and record. It carries no verdict, approval, or finding.

| Field | Meaning |
|---|---|
| `change`, `stage`, `evidence`, `record` | The change ID, its lifecycle stage, the evidence stage (`design` until a required capture of an approved scope of the change has a stored result, then `capture`; previews never count), and the state of its record. |
| `apps` | The apps the change touches, each with its `footprint` (new and revised flows, added, changed, and removed screens, moved and removed steps, added and removed edges) and, when the change has a valid record, the `skeleton` of the app as the change leaves it, with every screen and edge marked `added`, `changed`, or `removed` against the current record (removed ones are kept, and a removed edge has no `role`, since the current graph's roles say nothing about the one the change leaves) and unmarked when unchanged. A screen whose design the change replaces is marked `changed` on the skeleton, as it is in `screens`. A flow the change leaves as it is does not count as revised. |
| `flows` | Each flow of the change set against the flow it revises. A flow scope revises the first flow scope of the current specifications that links the first requirement or scenario its own scope links; a recorded flow revises the current record's flow with the same id; a flow that revises none is `new`. Steps are marked `added` (the revised flow lacks the screen), `moved` (outside the longest common subsequence of the screen keys, keeping the earliest steps of the revised flow when several are as long), and `changed` (the screen's design digest differs); steps the change drops follow as `removed`. |
| `screens` | The screens the change adds, changes, or removes, each with its `marks`, its design comparison, and, in the capture stage, its captures. A screen is `added` when the current specifications lack it or the current record lacks its id, `changed` when its design digest or its record entry differs, and `removed` when the change's record drops it. |
| `edges` | The edges the change's record adds or removes, by source, target, and action. |

The **design comparison** of a screen compares digests, never images: `state` is `added`, `changed`, `unchanged`, or `no-design`, with the `base` design (the current specifications' thumbnail and digest) and the `proposed` design (the change's), each with the design source revision the adapter reported. A proposed design is shown as proposed for as long as its change is active. Each state of a screen is compared the same way. In the `capture` stage a screen with a stored capture result also carries its capture comparison and the recorded captures of both records per revision. The design stage never depends on a capture, so a plan review can approve designs before anything is implemented.

## Components

Members of component-set scopes are listed apart from screens, in scope order: `scope`, `uiScope`, `key`, `kind`, `title`, `state`, and a `design` summary as for a screen.

## Element inventory

`elements` lists every element type, such as `button` or `text`, with its total, the number of screens that declare it, and the same two numbers per app. A screen without counts is "not counted", never estimated.

## Gaps

Each gap has a `kind`, its project `scope`, its `app` when its target has one, a `target`, `forTarget` for an app that has [targets](#targets), the first linked requirement or scenario as `link` when there is one, and a readable `reason`. They are ordered by kind in the order below, then project scope (the specifications first), then target, then reason, then `forTarget`.

| Kind | Meaning | Target |
|---|---|---|
| `unspecified-screen` | A catalog screen whose key equals no screen key of the map and whose design locator and selector equal no design reference of any occurrence. It is also listed as a screen with status `unspecified`, without an area or app. | The catalog screen key |
| `inventory-missing` | A UI scope without a current inventory. | The UI scope ID |
| `design-missing` | A design coverage cell of a screen or component that is `missing-required` or `missing-optional`; the reason says which. | `<ui-id>.<member>.<variant>` |
| `capture-missing` | A required capture of an approved scope whose state is `not-run` or `unavailable`. | The capture ID |
| `unrecorded-route` | A route of the stored static route list that no recorded screen names. | The route |
| `unrecorded-screen` | A specified screen that the current record lacks, when a current record exists; for an app with [targets](#targets), per target, a screen specified for a target whose record exists and lacks it. | The screen key |
| `unrecorded-target` | A target of an app that its specifications cover and no record exists for. | The target |
| `unrecorded-journey` | A flow scope specified for a target whose record exists that no recorded flow of the target links. | The flow ID |
| `recorded-not-specified` | A screen recorded on a target that no UI scope places on it; information, since specifications may lag. | The screen key |

Gaps are informational. `design-missing` with a required policy is also the `UI_DESIGN_MISSING` finding of `stele verify`; the map repeats it as information and adds nothing to verification.

## The design catalog

Without a catalog, "unspecified" would be empty: every UI scope links behavior. `stele ui catalog` asks the configured UI adapter to list every designed screen of the design sources your plans already name, validates the answer like an inventory, and stores it under `artifacts/ui/catalog/` with a record of the refresh. It exits `0` when it stored a catalog, `1` when the adapter answered with an invalid or failed catalog, or exited with `3` (provider unavailable), or wrote nothing, and `2` for invalid options. A failed refresh keeps the previous catalog.

The catalog is local state, like discovered inventories: a fresh clone shows `catalog.state: "absent"` until someone runs the command. It never feeds verification, needs no approval, and is not committed. The map's `catalog` carries the stored catalog's `provider`, `providerVersion`, `revision`, and number of `screens`, and the outcome of the last `refresh` (`current`, `unavailable`, or `invalid`, with a reason); `state` is `absent` when no valid catalog is stored.

An adapter that does not support `catalog` exits with code `3` or rejects the request. See [UI verification](/guide/ui-verification#the-catalog-operation) for the request and `UiDesignCatalogV1`, and `fixtures/ui-adapter/v1/catalog.schema.json` for its schema.

## Bounds

A map lists at most 100 apps, 2000 screens, 500 flows, 2000 components, 500 gaps, 5000 edges, and 100 change overlays, in canonical order, and always carries the total of each in `totals`. Compare a list's length with its total to know that the map was cut. The digest covers the complete map. A catalog accepts at most 5000 screens.

## Media

Every media reference of the map (thumbnails, capture images, recorded captures, recordings, and the designs and captures of overlays) is a `UiMediaRef` with its project `scope`; a catalog thumbnail or a recorded capture has none. The workspace host serves a digest the map references with `media/<hex>?map` and describes it with `api/media/<hex>?map`, from the verified local file or the verified stored copy, and answers not found for any other digest. A renderer that already has a scope-specific URL can keep using it.

## Fixtures

`fixtures/app-map/v1/` holds the canonical `app-map.json` and `app-map-targets.json`. The second is composed from the committed, invented `projects/ride-hail-targets` project, whose rider app is built for the targets `web` and `mobile`: a specification that declares both and narrows a requirement and a scenario to one, a UI plan per target with an inventory each, a record per target with different entries and edges, a screen shared by both with a different edge on each, a screen on each target alone, a journey on both targets and one on each alone, a target record that lacks a specified screen, an approved journey entry for one target, an active change that touches the mobile target only with its own record, and stored route lists and replay results per target. `--materialize DIR --project ride-hail-targets` prepares it. The first fixture, its project, and its digest are the ones below.

The first fixture is `app-map.json`, composed by the real composer from the committed, invented `projects/ride-hail` project: a rider app and a driver app found by structure, an operations admin declared in the configuration, shared domain specifications, flows and surface sets for each app, a joined screen, a component set, element counts, a committed record with states, exits, a cross-app edge, entries per tab, journey categories, a replayable flow, and captures per revision, an approved and an unapproved app and journey, a stored catalog with unspecified screens, a scope without an inventory, stored captures, and an active change that adds, moves, and changes steps of a flow it revises and touches two apps. Every image the map references is a copy of a file in the project's `design/` folder, so a renderer can serve media by digest. `go run ./tools/reviewfixtures` regenerates it and `--check` fails when it is stale; `--materialize DIR --project ride-hail` prepares the project, with its captures, catalog, routes, and replay results stored, in `DIR`. The fixtures ship in `@jensvansteen/stele-spec`.

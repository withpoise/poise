## Revision: apps and flows first

This is the second plan of this change. Jens rejected the first result, an area-grouped grid of screens with status badges, and asked for the shape of https://revyl.com/atlas/airbnb/ (a header with counts, key journeys as numbered rows of screenshots, a screen inventory, an element inventory) with three additions: apps are first-class, the map is used during review, and Stele defines its own plain JSON structure for the app skeleton. What changes, and what stays:

- **Keep: composition.** One deterministic `ProjectAppMapV1`, composed from saved state, no adapter, no network, own digest, bounded lists with totals.
- **Keep: statuses, presence, gaps, catalog.** `specified`, `planned`, `unspecified`; `designed-and-captured` and the other presence values; the four informational gap kinds; the optional design catalog behind `stele ui catalog`; the `screen` and `elements` inventory fields; the `map` media scope.
- **Change: apps are first-class.** A project holds several apps with a front end plus shared domain logic that belongs to none. The first plan had only "areas" (the capability of a screen's first linked behavior). An app is now a capability folder of the specifications, found by structure and adjusted by configuration; the area survives as the capability path inside an app.
- **Change: the layout is flows first.** Each app opens with its key journeys as numbered paths of screens, each step with its screen's specification status; the screen inventory and the element inventory follow. The grid grouped by area is gone.
- **Change: the map is a review tool.** Per active change the map carries an overlay on the app's skeleton: new screens, steps added, moved, and removed on the flows, and changed screens, as a diff against the current specifications.
- **Change: designs first, captures after.** The overlay compares the proposed design file with the current design in the plan review, and adds the capture comparison once captures exist, in the implementation review.
- **Change: element counts become an element inventory** (totals by type, per app), as Atlas lists "69 buttons, 65 tabs".
- **Change: nobody writes the map by hand.** Jens: agents explore the app (static route analysis from code plus agent exploration of what routes do not reach) and record the result, and the map's job is to show how screens connect. The skeleton is therefore a recorded file in a Stele-defined plain JSON Lines format (screens with route, source file, and states; edges with the triggering action; flows as ordered steps; captures per revision), produced by an explorer and never by Stele (decision 11).
- **Change: the recording is re-checkable deterministically.** Recorded flows replay through a deterministic runner (Argent flows on this machine are the reference tool), static routes are derived from code by an adapter, and `stele ui map check` verifies the record against the specifications without running anything. Stele itself never runs an agent (decisions 12 and 13).
- **Change: humans review and approve.** An agent may propose which capture folders are apps and which flows are key journeys; a human approves them like plan entries (decision 14).
- **Change: a real map, not only rows.** Jens added the Atlas map view: a top-down site map from each app's entry screens with phone-framed nodes, edges labelled with the action, branches per section, exits as small terminal nodes, a journeys sidebar with categories that highlights a path, and a screens grid. Core records the entries and journey categories and composes a per-app skeleton (depth, parent, edge role, exits, journeys); the renderer lays it out deterministically (decision 15).
- **Change: a change is a diff of the recorded map**, design files first in the plan review (from UI plan inventories), captures and the recorded skeleton diff in the implementation review (decision 10).
- **Not planned: importing Screenmap bundles.** Screenmap (https://github.com/aleqsio/screenmap, MIT) and Revyl Atlas are inspiration only. No `.scrmap` or `.diff.scrmap` format is read, written, or copied, and no adapter for it is planned; at most a later importer could turn such output into a Stele record.
- **Change: the fixture project is invented ride-hail** (rider, driver, and operations admin apps plus shared domain specifications) instead of the bookshop, so the fixture shows several apps.
- **Change: the specifications stay generic**, with letters and abstract names in scenarios and no mock domain data.

## Context

See `proposal.md` for why. What exists today, and what this change builds on:

- **Project-level UI data stops at scope counts.** `ProjectSnapshotV1.ui.scopes` (`project.go`, `projectUiScopes`) lists every UI scope of the current specifications and of every active change with its links, approval, member count, capture verdict, and design coverage counts. It has no members, screens, flow steps, thumbnails, or capture media.
- **Full UI data exists per project scope.** `composeUIReview` (`ui_review.go`) builds `UiReviewV1` for one change or for the current specifications, with members, captures and their media, and the design coverage matrix with thumbnails (`ui_coverage.go`). The host serves it per scope (`api/ui?change=` or `?specs`).
- **Archived UI plans are already project state.** `uiPlanPaths` (`ui_scope.go`) reads every archived `ui-verification-plan.json` and its committed `ui-inventories/` snapshots in the current-specifications scope, so "the app as specified" is the specifications' UI model, and "the app as planned" is each active change's model.
- **Spec folders are already a navigation model.** `ProjectSnapshotV1.folders` (`project_folders.go`, from `spec-file-discovery`, `folder-change-status`, and the folder purposes) lists every directory under `openspec/specs/` with a `README.md`, whether it is `planned` (no `spec.md` yet), its purpose (the README's first paragraph), and the active changes that declare its capability. Capability links (`Relies on`) already say which requirement or capability another builds on, in the link index and as `reliedOnBy` on capabilities and planned folders.
- **Screen identity is scope-local.** Inventory member keys are unique only within a scope (`<ui-id>.<member>`). The Figma and Paper adapters key members from a project-owned mapping (screens by mapping key, checkpoints by frame name slug, stories by story ID), so the same screen in a flow and in a surface set has two unrelated keys.
- **A change's UI scope has its own identity.** A change that alters an existing flow plans a flow scope of its own (`ui.<capability>.<hash>`); nothing links it to the archived scope it revises, and its approved inventory snapshot is its own previous plan, not the specifications' flow. A diff against the app as specified therefore needs a rule for which current flow a change's flow revises.
- **No adapter lists a design file.** The protocol has two operations, `discover` and `capture`, both per scope. Figma reads full node documents (types and children) and Paper offers a tree summary, but neither reports element counts. Figma prototype connections are used only to order checkpoints.
- **Media is served per scope.** `ReviewMedia` (`review_host_media.go`) serves a digest only when the requested scope's review references it.
- `runner-maestro` is a test runner without screen identity, and `web-capture` never crawls routes; nothing discovers screens at runtime.

So there is no project-level view of the UI today beyond scope summaries, and these things are missing to compose an app map deterministically: apps, a cross-scope screen identity, a rule that relates a change's flow to the current flow, a source of designed screens that no scope presents yet, and a composer with its own contract and media scope.

## Goals / Non-Goals

**Goals:**

- One deterministic, versioned map of apps, their flows, screens, components, element inventory, change overlays, and gaps that any renderer can draw without joining or classifying anything itself.
- Identify apps from the structure of the specifications, adjustable by configuration, reusing the folder model the project snapshot already has.
- Join screens across scopes with an explicit, reviewable key, and degrade gracefully without one.
- Show, per change, where in the apps' skeleton it adds or alters UI, design files first and captures after.
- Show designed screens that no specification covers, as a prompt to write a spec.
- Purely additive contracts: no existing digest, fixture, verdict, or exit code changes.

**Non-Goals:**

- Running an explorer or any agent from Stele, runtime discovery performed by Stele, and importing another tool's bundle. Later changes may add a "discovered" source with the catalog's shape; it would be informational only, exactly like the catalog.
- Branching flows or edges between flows. Flows stay the ordered checkpoint lists of flow scopes; edges connect screens, informationally.
- Comparing images, or deciding whether a capture matches a design: the map reports the stored capture state and both images.
- Any verdict, finding, attention item, or approval derived from the map or an overlay.
- Changing the Figma or Paper adapters (follow-up changes in `stele-adapters`).
- A visual design for the page (the renderer is the `stele-ui` change `app-map`, with a mockup in that repository).

## Decisions

### 1. A separate contract, not a larger project snapshot

`ProjectAppMapV1` is its own document, served by `stele ui map`, `stele_get_app_map`, and `api/app-map`, with its own digest.

- *Alternative: extend `ProjectSnapshotV1.ui` with members and media.* Rejected: the project snapshot is the bounded, paged book of behavior; screens, occurrences, overlays, and media references would multiply its size, change its digest and fixtures, and make every book page carry the visual lens. The map changes for reasons the book does not (a new discovery or catalog), so it should not move the book's digest.
- *Alternative: let the renderer call `api/ui` once per scope and join.* Rejected: screen identity, statuses, presence, and gaps would be decided in the client, which `stele-ui`'s AGENTS.md forbids and which would make the browser a second source of truth.

The project identity, the change lifecycle stages, the folder model, and the design coverage cells are reused from the existing composers (`ComposeProjectSnapshot`, `project_folders.go`, `composeUIReview`, `ui_coverage.go`); the map composes the implementation-phase UI review of the current specifications and of each active change once, and projects from them.

### 2. Screen identity: explicit key, then design reference, then member identity

Unchanged from the first plan. An inventory member may declare `screen`. Without it, the first design reference stands in, and without that the member identity.

- The explicit key is what a project means by "the same screen"; adapters can take it from their existing mapping (a `screens` mapping key, a flow checkpoint entry's key, or a route), so a later adapter change needs no new project input. An importer of another tool's output would put its route identity there.
- The design-reference fallback joins the common case for free: a flow checkpoint and a surface-set screen that point at the same Figma or Paper node. It is exact string equality on locator and selector, never fuzzy.
- `screen` is canonical (in the inventory digest) because it decides which requirements a screen shows; a human approves it with the mapping. An inventory without it keeps its digest (the field is omitted), so no approval becomes stale on upgrade.
- *Alternative: join on titles or routes.* Rejected: titles collide and drift; routes exist only for web entry points.
- *Alternative: a project-level `screens.json` registry.* Rejected for now: a second file to keep in step with designs and plans, while the adapter already knows the identity.
- *Alternative: union-find over shared design references across variants.* Rejected: transitive joins are hard to explain in review; one rule per occurrence is predictable.

### 3. An app is a capability folder (structure first, configuration may override)

Jens: "a and b kind of": the structure of the specifications says which folder is an app, and the configuration may declare or override it.

- **The model is the folder page.** A capability folder is already what the project snapshot calls a folder (README, planned, purpose, in-flight changes), and a navigation concept of the browser. An app reuses it, so an app has a page, a purpose, and in-flight status without a parallel registry. Folders that only an active change declares (an app being specified for the first time) count too, so the app exists as planned before its first screen.
- **The structural rule is one convention: the children of `apps/`.** `openspec/specs/apps/<name>` is an app; deeper folders (`apps/<name>/<capability>`) are the app's capabilities; everything outside `apps/` (`domain/…`, `platform/…`) is shared. The convention names a place in the specifications, not code: Stele never reads or prescribes source structure.
- **Configuration is the escape hatch, in the existing `ui` object.** `ui.apps.root` renames or switches off the root (a project that keeps `rider/` and `driver/` at the top), `declare` adds any folder as an app and may override its id and title (an operations admin that lives under `ops/admin`), and `exclude` removes a structural app (a tooling folder under `apps/`). Strict decoding and exit code `2` like every other `ui` object problem.
- **An app has a front end when it has a screen or flow.** Listing apps without one (zero counts, "no screens yet") keeps planned apps visible; the renderer says so instead of hiding them.
- **Screens and flows belong to the app of their area**, the longest folder prefix of the capability path of the first linked behavior. This reuses decision 4's area, so no new link between a UI plan and an app exists; the UI scope links requirements, the requirements live in capabilities, and the capability lies in an app or the shared domain. A flow that crosses apps (a rider's request, a driver's accept) belongs to the app of its first linked behavior and says so in its linked behavior.
- **The shared domain is derived, not declared.** Capability folders in no app, with the apps that use them: through the screens' and flows' linked behavior, and through `Relies on` links from requirements in the app. Both are existing data, so a domain capability with no screens still shows which apps depend on it.

- *Alternative: a marker in the folder README (front matter) or a `apps.json`.* Rejected as the default: structure does not need a second file, and the user asked for structure first; the configuration covers what structure cannot.
- *Alternative: derive apps from where UI scopes link.* Rejected: it cannot show a planned app, and a project with flows in `apps/rider/…` and a design-system capability in `apps/` would guess wrongly.
- *Alternative: derive apps from the code (targets in `stele.config.json`).* Rejected: targets are places that produce evidence, not product units, and the map must not depend on code layout.

### 4. Area is the capability of the first linked behavior; the app is the area's app

A screen's or flow's area stays the capability path of the first requirement or scenario its (primary) scope links. This is deterministic, needs no new metadata, and groups screens the way the specifications are organized. The app is a lookup on top. Catalog-only screens have no area and no app and carry the catalog's design group.

- *Alternative: an `app` field in the UI plan.* Rejected: it would duplicate the capability structure and drift from it.

### 5. A design catalog as an optional, informational adapter operation

Unchanged. `stele ui catalog` asks the adapter for every designed screen of the design sources the plans already name (deduplicated provider, locator, selector). The result, `UiDesignCatalogV1`, is validated like an inventory (key pattern, provider prefixes, contained thumbnails with digests, element limits) and stored at `artifacts/ui/catalog/catalog.json` with a refresh record beside it, like discovered inventories. The map compares catalog entries with occurrences by screen key or by exact design locator and selector; the rest are `unspecified` screens and gaps. The catalog is local, ignored state and never feeds verification, so it needs no approval and no commit. Adapters that do not know `catalog` exit with code `3` or reject the request; Stele records the refresh as unavailable and keeps any earlier catalog.

- *Alternative: commit the catalog.* Possible later (open question 1).
- *Alternative: no catalog.* "Unspecified" could then only mean "linked to nothing", which never happens, so the map's main prompt would be empty.
- *Alternative: runtime discovery as the source.* Deferred; see decision 11.

### 6. Element counts are display-only; the map totals them into an inventory

`elements` (type → count) is outside the inventory digest and the member comparison, and kept in approved snapshots because it references no media. The adapter chooses the type vocabulary; Stele checks the key pattern and the limits. The map reports the primary occurrence's counts per screen and sums them: in total for the header, per app, and by type in the element inventory (type, total, number of screens that declare it), so a renderer only sorts and displays numbers core computed. A screen without counts is "not counted", never estimated.

### 7. Statuses and presence are derived in core

The map states, per screen, `status` (`specified` / `planned` / `unspecified`), the touching changes with stage and member change, the aggregate capture state, and `presence`. A flow step repeats its screen's status and the number of requirements and scenarios the screen links, so a flow row can show "specified, 3 requirements" per step without joining anything.

### 8. Gaps are a list, never findings

Gap kinds: `unspecified-screen`, `inventory-missing`, `design-missing` (required or optional), `capture-missing`. A gap now names its app when its target has one, so an app's page can list its own gaps. `design-missing` with `required` already is a `UI_DESIGN_MISSING` finding in change verification; the map repeats it as information and adds nothing to diagnostics, attention, or exit codes.

### 9. Media through a `map` scope

The media routes accept `?map`: the host composes the map's references (thumbnails of design cells, base and proposed thumbnails of overlays, catalog entries, capture images, and recordings) and serves a digest only if the map references it, through the existing local-then-storage verification (`reviewMediaMatch`). Each reference also names its project scope, so a renderer that already has a scope-specific URL can keep using it.

### 10. Overlays: a change as a diff on the skeleton, designs first

A change's value in review is "where in the app does this land". Three decisions make it deterministic.

- **Which current flow does a change's flow revise?** The first current-specification flow scope that links the first requirement or scenario of the change's flow scope (canonical order when several). A requirement that a change modifies keeps its Verification-ID, so a change that modifies the behavior a flow presents links the same ID the archived scope does. No new field, no fuzzy matching; a flow that links nothing current is a new flow. If this proves too weak (a change that moves behavior to a new requirement), the plan format can later gain an explicit `revises` reference to a scope ID without changing the map (open question 4).
- **Which steps are marked?** By screen key against the revised flow: `added` when the screen is not in the current flow, `removed` for current steps the change drops, and `moved` for shared screens outside the longest common subsequence (when several subsequences are equally long, the one that keeps the earliest steps of the current flow, so inserting a step before a screen never marks that screen moved, and swapping two neighbours marks the one that was later in the current flow). A step can also be `changed` when its screen's design digest differs. Marks are a list because a step can be both moved and changed.
- **Designs first, captures after.** Each overlay screen carries its base design (the current specification's thumbnail and digest) and proposed design (the change's), which is what the plan review approves; once any required capture of the change's approved scopes has a stored result the overlay's stage becomes `capture`, screens also carry their capture summary and recorded captures per revision, and, when the change has a record, the overlay diffs it against the current record (screens, states, edges, and flows by id). The stage is derived from stored results, not from the lifecycle stage, so a change that is still "in plan review" but already has preview results does not flip silently: previews never count as captures (see `ui-capture-preview`).

The overlay's `changed` for a design compares digests, never images; the map does not compute pixel differences, and it carries no verdict.

- *Alternative: compute the diff in the renderer.* Rejected: the same second-source-of-truth problem as screen identity.
- *Alternative: one flow identity per journey, declared in plans.* Deferred (open question 4); the first-linked-behavior rule needs no plan change and is explainable in review.
- *Alternative: compare against the change's own approved inventory only.* That comparison exists (member change) and tells a mapping reviewer what changed since they approved; it says nothing about the app as specified, which is what the user asked to see.

### 11. The skeleton is a recorded file in Stele's own format

Jens: use Screenmap only as inspiration; do not copy or import `.scrmap`; define Stele's own plain JSON structure, versioned like the other contracts, with an explorer that records and Stele that verifies. Screenmap shows what a skeleton needs (routes, navigation edges, recorded flows, per-screen states such as drawers and sheets, a changes overlay on a base map); this change gives each a Stele shape.

- **A JSON Lines record, `openspec/app-map/record.jsonl`.** One entry per line, a header first (`schemaVersion` 1, the repository revision, the explorer's name), then `screen`, `state`, `edge`, `flow`, and `capture` entries in a fixed order with fixed field order, so a re-recording changes only the lines that changed and a `git diff` is the map's diff. `stele ui map normalize` writes the canonical form, like `stele ids` does for IDs; a record that is not canonical is invalid, not tolerated, so two explorers cannot produce unreproducible noise.
- **Screens, states, edges, flows.** A screen's `id` is the project-wide screen key, the same namespace as the inventory `screen` key (decision 2), so the recorded side joins the design side exactly. `route` and `source` (path plus digest) say where the screen lives in code; states are modals, sheets, drawers, popovers, and inline states; an edge records the action that triggers it; a flow is the ordered steps an explorer walked, with an optional Argent flow file for replay.
- **Captures per revision.** A `capture` entry names the revision it was taken at. Images stay outside the record (generated media stays out of source control): the entry holds a reference under `artifacts/ui/` and a digest, and the media is stored by the existing artifact storage.
- **Why not extend the UI adapter inventory.** The inventory is design-side data a human approves per scope; a record is code-side data an explorer rewrites often. Mixing them would stale approvals for noise and make the inventory digest depend on exploration. The two sides join by screen key, and the map shows both.
- **Plain JSON, the existing conventions.** Canonical compact JSON, `schemaVersion` 1, additive optional fields only, committed fixtures under `fixtures/app-map/v1/` generated by `tools/reviewfixtures`, and the contract in `docs/reference/app-map.md`, as `ProjectSnapshotV1` and the UI adapter contracts do.

- *Alternative: store the record under `artifacts/` like discovered inventories.* Rejected: a recording is what reviewers diff and what a change carries; ignored local state cannot show a change to someone else.
- *Alternative: one JSON document.* Rejected: line-per-entry makes diffs, merges, and `grep` work.
- *Alternative: adopt Screenmap's `map.json`/`.scrmap` layout.* Rejected by Jens.

A possible later importer for another tool's output (Screenmap bundles included) would be an external program that writes a Stele record; it is not planned and nothing here depends on it. The other reference, RevylAI/app-explorer, depends on Revyl's cloud CLI and is not considered.

### 12. Stele verifies the record, deterministically, and never runs an agent

`stele ui map check` reads the repository and nothing else. It checks the record's own validity (canonical, ordered, references resolve), that each recorded `source` file still has its recorded digest (the record goes stale when the code it describes changes, which is the signal to re-run the explorer), that every screen key a current UI scope presents is recorded (the specified app is in the recording), that each flow's consecutive steps have an edge, that flow files and routes are current. These are errors of `stele ui map check` only, not of `stele verify`: a recorded map is evidence about the app, and wiring it into the verification gate is a later decision (open question 6). No scenario depends on an explorer's quality; it depends only on the file.

- *Alternative: let Stele run the explorer.* Rejected: an agent is not deterministic and Stele's boundary is that it decides nothing from model output.
- *Alternative: trust the record without checks.* Rejected: a record that drifts from code and specifications is the same second source of truth the first plan rejected.

### 13. Replay and static routes are external, deterministic programs

Two small adapter-style operations, like `catalog`: `routes` (static route analysis from code: an adapter reads the route table, such as expo-router files or react-navigation declarations, and lists routes with their source file and digest) and flow replay (`ui.replay.command` runs a flow file through the project's flow runner, Argent flows being the reference on this machine, and returns the observed screen per step plus captures). Both are programs the project configures and Stele runs like it runs UI adapters (no shell, from the project root, a request file, exit code `3` for unavailable). Replay compares what the runner observed with the recorded steps and reports `matched`, `drift`, or `unavailable`; it stores results and captures with the revision and never edits the record. The static route list lets the check find recorded routes the code does not have and the map list code routes that no recording reaches (`unrecorded-route`), which is the part agent exploration must cover.

### 14. Agents propose, humans approve, like plan entries

`openspec/app-map/plan.json` holds `app` and `journey` entries, each proposed by an agent or a person. An entry has no effect until a human approves it with `stele ui map approve`, which mirrors `stele approve`: `--show` lists unapproved and stale entries with a review digest and writes nothing; `--confirmed-in-chat --expect-digest` records approvals bound to the entry's canonical digest in the approval log. Unapproved entries are shown as `proposed` (an app, a journey), never silently applied and never hidden. This is deliberately the same ceremony as evidence levels and UI mappings, so a reviewer sees one consistent rule: agents propose, humans decide. Structure (decision 3) and `ui.apps` configuration need no approval, because they are reviewed as ordinary repository changes.

- *Alternative: only configuration, no plan file.* Rejected: an agent's proposal needs a place to wait for approval, and a config edit is approval by merge, not an explicit decision.

### 15. The skeleton is data, the layout is the renderer's, and it is deterministic

The Atlas map is a top-down graph from the app's entry screen with edges labelled by action. Three questions need an answer: where does it start, what does a deterministic layout need, and who computes it.

- **Entries are recorded, then approved.** The record has an `entry` entry (`app`, `screen`) that the explorer writes, and the plan can carry an `entry` that a human approves and that wins over the record; an app with neither uses its first screen and says the entry was inferred. Journeys carry an optional `category` (a lowercase key such as `booking`, `account`, `safety`, `support`; Stele does not fix a vocabulary) in the record's flow entry or the plan's journey entry.
- **The map carries what a layered layout needs, not the layout.** Per app: entries, each screen's `depth` (shortest edges from the nearest entry) and `parent` (the source of the first edge, in canonical edge order, ending a shortest path), each edge's `role` (`tree`, `forward`, `lateral`, `back`), exits (edges that leave the app or go to another app), unreachable screens, and journeys with category, start, end, `via` (the action label of the first edge), screen count, and walked edges. A top-down layered layout (tree edges give the ranks, forward and lateral edges are routed, back edges are drawn as returns) is then a function of these lists. No coordinate, size, or position is in the map: those depend on thumbnail sizes, which are a rendering concern.
- **Layout is computed in the renderer, deterministically.** Same map in, same layout out: the renderer sorts by the map's canonical order and uses no randomness or measured sizes; a layered algorithm in the dagre or elkjs family fits and either can be configured deterministically, and the choice (including whether to take a dependency) is the renderer plan's (stele-ui design decision 10). Core does not pick a library and its map does not change with it.
- **A change on the map.** The overlay carries the skeleton as the change leaves it, with added and removed screens and edges marked and removed ones kept in the lists, so the renderer can draw the change's map and ghost the removed parts; design files first, captures after, as for flows.
- **Journeys on the map.** A journey lists the keys of the edges it walks, so selecting one in a sidebar highlights its path with no joining in the client.

- *Alternative: ship coordinates in the map.* Rejected: the layout would depend on a library version and thumbnail sizes, and the map digest would change with cosmetic changes.
- *Alternative: let the renderer derive depths and roles.* Rejected: tie rules (which parent, which edges are back edges) decide what a person sees, which is the second source of truth again.
- *Alternative: a fixed vocabulary of journey categories (as Atlas has NAVIGATE, SEARCH, AUTH, PAYMENT, SUPPORT, LEGAL).* Rejected: categories are a project's own; a key plus the renderer's presentation is enough.

## Risks / Trade-offs

- **The apps root is a convention.** A project whose app folders are not under `apps/` must configure `ui.apps`. → The configuration is small, and an unconfigured project simply has no apps (every screen is outside any app) rather than a wrong grouping.
- **Joins depend on adapters.** Until `ui-figma` and `ui-paper` emit `screen`, joins rely on shared design references, and checkpoints that are not mapped to a node stay separate screens. → The map is still correct per occurrence; the adapter follow-up is small.
- **A change's revised flow is found by its first link.** A flow that revises a current one but links a different first requirement shows as new. → The overlay says "new flow" plainly; open question 4 offers an explicit reference.
- **The catalog is local.** Two people can see different unspecified screens. → The map states the catalog's provider, revision, and last refresh; committing it is open question 1.
- **Double counting in the header.** A specified screen that a change alters is one screen with two occurrences, but a change that introduces a flow scope over existing screens without keys creates new screens, which the overlay would show as added. → Documented; keys fix it.
- **Map composition cost.** It composes one UI review per project scope plus the overlays. → The same work `ProjectSnapshotV1` already does for its UI section; no capture or adapter runs.
- **The branch already implements the first plan.** → The tasks name what to change; nothing is applied by this re-plan.

## Verification

`linkage-plan.json` holds the planned evidence entries, with levels and placement, for every scenario. Scenarios whose wording changed come back for approval; nothing is approved by this re-plan.

## Migration Plan

Additive only. Existing inventories, approvals, plans, snapshots, and fixtures keep their bytes and digests. Projects without a UI plan get an empty map. The map has not been released, so replacing the first plan's fields (areas as top-level groups, the bookshop fixture) changes no consumer except the unreleased `stele-ui` branch, which is re-planned in step.

## Open Questions

1. Should the design catalog be committable (for example `openspec/ui-catalog.json`) so CI and fresh clones show unspecified screens, or stay local like discovered inventories?
2. Should a project be able to mark a catalog screen as intentionally unspecified (for example a marketing page), so it leaves the gap list?
3. Is `apps/` the right default root, or should the default be "no structural apps" so a project always chooses? And should a spec folder that is neither under an app nor shared (for example `platform/`) get its own label?
4. Should a change's flow be able to say which current flow it revises (an explicit `revises` scope ID in the UI plan) instead of the first-linked-behavior rule?
5. A flow that crosses apps (a rider's request, a driver's accept) belongs to the app of its first linked behavior. Is that enough, or should a flow list every app its screens belong to?
6. Should `stele ui map check` become part of `stele verify` (and so of the gate), or stay a separate command until explorers are trusted? And should a stale source digest fail only the app map check, or also mark specified screens as unrecorded in review?
7. Where does a change's record go on archive: replace `openspec/app-map/record.jsonl`, or is the explorer re-run on the merged code? And which explorer and flow runner should the project configure first (Argent flows on this machine are the reference for replay)?
8. Should `ProjectSnapshotV1` later carry the map's counts and digest, so the browser can badge the sidebar from the outline it already polls?
9. Is `stele ui map` the right command, or `stele project --map`? The `ui` group keeps all UI verification commands together.
10. Should entries be per app only, or also per tab or section (a tab bar is several entry points of one app, as the Atlas map fans out per tab)? And is `via` (the first edge's label) the right summary for "A → B via C", or should it list every label?

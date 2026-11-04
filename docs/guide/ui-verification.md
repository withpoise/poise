# UI verification

Some behavior is also about how the product looks: a checkout journey that must match the approved screens, or a design-system catalog whose components must match their designs. UI verification links such behavior to a high-level UI scope, keeps the scope's detailed members in step with the design, and records whether each planned capture currently matches.

**UI verification is optional.** A change without a `ui-verification-plan.json` behaves exactly as before, byte for byte, and needs no `ui` configuration. Stele ships the contract and the checks, but no design-tool, browser, editor, or native-app adapter: your project supplies one as an external command.

## Concepts

- A **UI scope** is one high-level thing to verify, identified as `ui.<capability>.<hash>`:
  - a `flow`: an ordered user journey, such as checkout;
  - a `surface-set`: related screens or states, such as the receipt screens;
  - a `component-set`: a component catalog, such as the design system.
- The scope links to the requirements and scenarios it presents. One scenario can cover a whole flow; you never write a scenario per screen or component.
- A **variant** is one environment the scope must look right in: a theme, a viewport or device, a locale, and a data fixture. List only the variants that carry distinct risk.
- The adapter **discovers** the scope's detailed **inventory**: the ordered checkpoints of a flow, the screens of a surface set, or the components and states of a component set. Each member says which variants and capture kinds apply to it.
- A **capture** is one kind of one member in one variant, identified as `<ui-id>.<member>.<variant>.<kind>`. The kinds are `render`, `recording`, `accessibility`, and `interaction`. Captures have a kind, never a unit, integration, or e2e level, and a capture never counts as behavioral evidence.
- A **UI mapping approval** records that a human reviewed the scope's links, design source, entrypoint, variants, and discovered inventory. It is separate from approving evidence levels and from human review.

## A file-provider example

The built-in `file` provider needs no configuration: its locator is a workspace-relative file whose SHA-256 digest the plan records.

`openspec/changes/checkout/ui-verification-plan.json`:

```json
{
  "schemaVersion": 1,
  "changeId": "checkout",
  "scopes": [
    {
      "kind": "flow",
      "title": "Checkout journey",
      "links": {
        "scenarios": ["scn.checkout.4f5e6d7c8b9a"],
        "behaviorEvidence": ["scn.checkout.4f5e6d7c8b9a.e2e"]
      },
      "design": {
        "provider": "file",
        "locator": "design/checkout.png",
        "digest": "sha256:<digest of design/checkout.png>"
      },
      "entrypoint": { "kind": "web-flow", "ref": "checkout/happy-path" },
      "defaults": { "theme": "light", "locale": "en-US" },
      "variants": [
        { "key": "light-wide", "viewport": { "width": 1440, "height": 900, "scale": 1 } },
        { "key": "dark-compact", "theme": "dark", "device": "iphone-15" }
      ]
    }
  ]
}
```

### Capture platform

Scope `defaults` and each variant accept optional `platform`: `web`, `ios`, or
`android`. A variant overrides the default. Use flat fields in the plan:

```json
{
  "defaults": { "platform": "ios", "theme": "light" },
  "variants": [
    { "key": "ios-light" },
    { "key": "android-light", "platform": "android" },
    { "key": "web-light", "platform": "web", "viewport": { "width": 1440, "height": 900 } }
  ]
}
```

Stele resolves these fields into `environment.platform` in the adapter request.
A nested variant `environment` object is invalid. Native screen capture requires
an external adapter with iOS or Android capture hooks, such as stele-adapters;
Stele core supplies the contract and validates the results.

Omitting platform from both defaults and variants leaves it absent in requests
and preserves existing mapping and capture input digests and approvals. Adding
or changing an effective platform changes the mapping digest, makes its approval
and prior captures stale, and requires renewed mapping approval and capture.
When platform is planned, a result reporting another platform (or omitting it)
fails with `UI_RESULT_ENVIRONMENT_MISMATCH`. Without a planned platform, providers
can continue reporting their platform as before. Platform selects capture;
`target` still identifies the linked behavior's verification target.

`stele.config.json` names the adapter as an argument list, run without a shell:

```json
{
  "schemaVersion": 1,
  "change": "checkout",
  "ui": { "adapter": { "command": ["node", "scripts/stele-ui-adapter.mjs"] } }
}
```

Mark the implementation surface and the capture producer with anchors. They use the same comment forms and declaration binding as `@implements` and `@verifies`, and neither counts as one:

```ts
// @presents ui.checkout.0a1b2c3d4e5f
export function checkoutFlow(): Flow { … }
```

```ts
// @captures ui.checkout.0a1b2c3d4e5f
test("captures the checkout journey", async () => { … });
```

## The workflow

```sh
npx stele ui ids --change checkout                 # assign ui.checkout.<hash>; never write one by hand
npx stele ui discover --change checkout            # the adapter expands each scope into its inventory
npx stele ui show --change checkout --phase plan   # review links, design, variants, and members
npx stele ui capture --preview --change checkout   # optional: compare the current state before approving
npx stele ui approve --change checkout             # record the human decision
npx stele ui capture --change checkout             # the adapter renders and compares the captures
npx stele ui show --change checkout                # review states, references, and currentness
npx stele validate --change checkout               # requires ui: passed when a UI plan exists
```

`stele ui approve` follows the rules of `stele approve`: interactive review in a terminal; `--show`, which prints every pending or stale mapping with the UI review digest and writes nothing; `--all`, which asks once after that summary in a terminal; `--all --expect-digest DIGEST`, which approves exactly what the summary showed; `--all --yes` without prompts; and `--confirmed-in-chat --expect-digest DIGEST` for an agent after an explicit yes about the summary with that digest. Without one of them it approves nothing and exits with code `2`, and a project with [human-only approval](/reference/cli#human-only-approval) accepts only the interactive terminal. Approval writes the reviewed inventory as `ui-inventories/<ui-id>.json` beside the plan and one [UI mapping decision](/reference/cli#ui-mapping-decisions) in `approval-log.json`, together with the approval, or writes nothing. Commit this snapshot with the plan: it is the durable base every later discovery is compared with, and it lets verification run offline on a clean checkout.

## Previewing before approval

A human deciding whether to approve a mapping often wants to see how the current implementation compares with the design first, and an agent must never approve one itself. `stele ui capture --preview` captures a scope whose mapping is `pending`, `stale`, or `approved` without counting for anything:

```sh
npx stele ui capture --preview --change checkout                            # every scope with a current inventory
npx stele ui capture --preview --change checkout ui.checkout.0a1b2c3d4e5f   # one scope, member, or capture
npx stele ui show --change checkout                                          # the "Preview captures" section
```

- A preview captures the scope's **current** inventory, the latest discovered one or else the approved snapshot, so run `stele ui discover` first. Without selections, a scope without an inventory or with an unsafe design locator is listed as skipped; naming one exits with code `2`.
- The adapter receives an ordinary capture request with `"preview": true` and the current inventory's digest, and writes under `artifacts/ui/preview/`. Stele validates the manifest exactly as for a capture and merges it into `artifacts/ui/preview/results.json`.
- A preview never writes `artifacts/ui/results.json`, an inventory, a `ui-inventories/` snapshot, the plan, or an approval, and never changes the UI verdict or findings of `verify`, `validate`, `check`, `index`, or `show`. The scope stays `UI_MAPPING_UNAPPROVED`, and `stele ui capture` without `--preview` still refuses it.
- `stele ui show` lists the previews after the scope's members, under "Preview captures (mapping not approved)", or "(not counted in the UI verdict)" for an approved scope, and `--json` adds them as the scope's `previewCaptures`. A later discovery, mapping change, approval, or source change makes a preview `stale`.
- The command exits with code `0` when every preview capture passed and `1` otherwise, like `stele ui capture`.

## Choosing scopes

- Add a UI scope only where appearance is part of the behavior. Leave the rest to behavioral evidence.
- Keep scopes high level: one flow per journey, one surface set per family of screens, one component set per catalog. The inventory holds the detail.
- Plan only the variants that carry distinct risk, such as a dark theme or a compact device. A member declares which variants apply to it, so nothing multiplies across every variant.
- Plan the behavior's own evidence as usual. `behaviorEvidence` only shows it beside the captures in review.

## Synchronization and member changes

Discovery is also the refresh. Every run asks the adapter for the latest inventory, stores it under `artifacts/ui/inventories/`, and compares it with the approved snapshot:

| Change | Meaning |
|---|---|
| `added` | A current member key the approved snapshot lacks |
| `removed` | An approved member key the current inventory lacks |
| `moved` | A flow checkpoint whose position changed |
| `changed` | A member whose source digest or another field changed |

Any change makes the inventory digest differ, so the mapping approval becomes stale (`UI_MAPPING_APPROVAL_STALE`), and captures taken against the old inventory become stale. `stele ui show --phase plan` and the refresh output name the member keys, so a reviewer sees what changed rather than only a digest. A failed refresh keeps the previous inventories and records the failure for review.

Stele never watches files or polls providers. A trusted host decides when to run discovery again:

- **Manual**: a developer or an agent runs `stele ui discover`.
- **Local file watcher**: a local host reruns discovery when design files change.
- **Provider webhook**: a hosted service receives the design tool's change event and runs discovery.
- **Polling**: a host reruns discovery on a schedule and relies on the member delta to report nothing when nothing changed.

The provider-specific watching and fetching live in the host and the adapter. `stele verify`, `stele validate`, and `stele ui show` never run the adapter and never reach the network.

## Design coverage

Every UI scope shows, per member and planned variant, whether a design exists. Stele derives this *design coverage matrix* from the stored inventories only; it never runs the adapter for it or fetches a design. Rows are the current inventory's members, a flow's checkpoints in order and other scopes' members by key, and columns are the scope's variants in plan order. Each cell is:

| State | Meaning |
|---|---|
| `present` | The member declares a design for the variant, or has a member-wide `design` and declares nothing else for it. The cell shows the locator, selector, digest, and a thumbnail when one is stored. |
| `missing-required` | The member lists the variant without a design, and the variant's policy is `required`. |
| `missing-optional` | The same gap under the `optional` policy. It is shown and never fails. |
| `not-applicable` | The member does not list the variant, or declares a reason the variant needs no design of its own. |

The scope's own design source never makes a cell `present`. Each row carries its change against the approved snapshot (`added`, `moved` with the approved position, or `changed`), and approved members the current inventory lacks follow as `removed` rows. A flow adds a **recording row**: per variant, the checkpoints whose `recording` capture the inventory plans, against the flow's design source, or `not-applicable` when there are none. A scope without an inventory says that coverage is available after `stele ui discover`.

`stele ui show` prints the matrix in both phases after the inventory line:

```text
  coverage    3 present · 1 missing-required · 2 missing-optional · 2 not-applicable (light-wide required, dark-compact optional)
    1. cart  light-wide ✓ present · dark-compact ○ missing-optional
    2. payment (moved from 3)  light-wide ✗ missing-required · dark-compact ✓ present [render failed, recording passed]
    recording  light-wide – not-applicable · dark-compact ✓ present (payment) [recording passed] · design design/checkout.png
    4. confirmation  removed
  ✗ missing design ui.checkout.0a1b2c3d4e5f · payment · light-wide — required by the scope policy
```

In the implementation phase each cell adds the state of its member's captures in that variant, with their references, and the recording row the state of its recordings. These are the states the UI verdict uses; coverage never changes a capture state or the verdict. `--json` adds the matrix as `designCoverage` to each scope of `UiReviewV1`, the verification report adds it without thumbnails to each scope of its `ui` object, and [review snapshots](/guide/mcp-review) carry it in their `plan` or `implementation` body.

**Policy.** Whether a missing design matters is a policy, resolved per variant: the scope's `designCoverage.variants` value, else the scope's `designCoverage.missing`, else `ui.designCoverage.missing` in `stele.config.json`, else `optional`:

```json
{
  "kind": "component-set",
  "designCoverage": { "missing": "required", "variants": { "dark": "optional" } }
}
```

Each `missing-required` cell is the error `UI_DESIGN_MISSING` in both stages, naming the scope, member, and variant, and a `design-missing` attention item in review snapshots. Without a policy nothing is required, so existing projects gain no finding. An unknown value, or a variant the scope does not plan, is `UI_PLAN_INVALID`; an invalid `ui.designCoverage` makes every command exit with code `2`.

**Approval.** Designs are approved with the UI mapping; there is no separate approval. The per-variant designs are canonical inventory fields, so the inventory digest the mapping approval binds covers them, and a scope's `designCoverage` object joins its mapping digest when the scope declares one. The project policy is not bound: tightening it shows new gaps without making approvals stale. `stele ui approve` shows each scope's matrix before asking.

## The app map

`stele ui map` composes everything above into one picture of the project: the apps it holds (the folders below `openspec/specs/apps/`, or the ones `ui.apps` declares) beside its shared domain, the key journeys through each app, every screen with the requirements and scenarios it presents, how the screens connect, where each active change adds or alters screens, and the designed screens that no specification covers yet. A browser renders it, so nothing in the browser decides what a screen is. See the [app map reference](/reference/app-map) for the document.

```sh
npx stele ui map            # counts, one line per app, gaps, the recorded map, and the catalog's state
npx stele ui map --json     # the canonical ProjectAppMapV1
npx stele ui map check      # verify the recorded map against the specifications and the code
```

- A screen is joined across scopes by its **screen key**. Declare the same `screen` key on a flow checkpoint and a surface-set screen when they show the same screen; without a key, two members whose first design reference is the same locator and selector are one screen, and any other member is a screen of its own.
- A screen is `specified` when the current specifications present it, `planned` when only active changes do, and `unspecified` when it exists only in the design catalog. The map reports gaps, such as a designed screen no scope presents or a scope without an inventory, as information. A gap is a prompt to write or finish a specification, never a failed check.
- Nobody writes how the screens connect by hand. An explorer (a program or an agent you choose, which Stele never runs) writes a **record**, `openspec/app-map/record.jsonl`: screens with route and source file, states such as sheets and modals, edges with the action that triggers them, flows, the entry screens of each app, and captures per revision. `stele ui map check` verifies it deterministically, `stele ui map replay` replays recorded flows through your flow runner, and `stele ui map routes` lists the routes your code declares. An agent proposes apps, key journeys, and entries in `openspec/app-map/plan.json`, and `stele ui map approve` records a human's approval. When a change is archived, run the explorer again on the merged code.
- The map reads saved state only. Run `stele ui discover` and `stele ui capture` to refresh inventories and captures, and `stele ui catalog` to refresh the design catalog.

To list the screens of your design source that no specification covers yet, run:

```sh
npx stele ui catalog
```

It asks the adapter to list every designed screen of the design sources your plans already name and stores the answer under `artifacts/ui/catalog/`. The catalog is local state, like discovered inventories, and never affects verification. An adapter that cannot list answers unavailable, and the map says that the catalog is absent.

## Verdicts

When a scope has a UI plan, reports add a `ui` verdict from the required captures of approved scopes: `failed`, then `stale`, `unavailable`, `not-run`, and only then `passed`. In the implementation stage a failed capture fails the overall verdict, and any other UI verdict but `passed` keeps it `incomplete`. The UI verdict never changes `execution` or any scenario's outcome. `stele verify` still exits on linkage; `stele validate` also requires `ui: passed`.

A capture is:

- **passed** when the provider reports `matched` and its references, digests, and environment check out;
- **failed** when the provider reports `mismatched` (`UI_RESULT_MISMATCHED`) or `error`, or reports another design, inventory, or environment than planned, or a reference is unsafe, invalid, or does not match its digest;
- **stale** when the `@presents` or `@captures` sources, the mapping, or the approved inventory changed since the capture; its earlier references stay visible;
- **unavailable** when the adapter could not run: no command is configured, it could not start, it exited with code `3`, or it wrote no output;
- **not-run** without a result.

Stele never compares pixels. The adapter decides whether a render matches; Stele checks that the answer belongs to the planned design, inventory, and environment and that the media it names exist unchanged.

## Media and baselines

Generated renders, diffs, recordings, and result manifests belong in the ignored `artifacts/ui/` directory. A reference elsewhere is `UI_REFERENCE_UNSAFE`, and a generated file that Git tracks is a `UI_GENERATED_MEDIA_TRACKED` warning. A project that commits its expected images sets `"baselines": "committed"` and `"baselineDir": "design/baselines"` in the plan; only expected images may lie there. Stele never writes or accepts a baseline itself: updating one is a normal source change.

Media metadata is bounded by default to 20 MB per image, 16384 pixels per side, 200 MB and 120 seconds per recording, and 1000 captures per manifest. Change the bounds, within hard caps, with `ui.limits` in `stele.config.json`.

## Remote design sources

Every provider other than `file` must be declared with the URL prefixes its locators may use:

```json
"ui": {
  "providers": { "figma": { "allowedPrefixes": ["https://www.figma.com/design/AbCdEf/"] } },
  "adapter": { "command": ["node", "scripts/stele-ui-adapter.mjs"] }
}
```

A plan may then use a Figma-shaped locator and node selector, such as `https://www.figma.com/design/AbCdEf/Shop?node-id=12-34` with the selector `checkout-flow`. Stele treats both as opaque text: it checks the allowlisted prefix, rejects user information and query or fragment keys that may carry a credential (`token`, `key`, `sig`, `auth`, `password`, `secret`, `credential`, `access`, and `X-Amz-*`), redacts them in every output, and never fetches the locator. The digest of a remote design is judged only against the digest the result manifest reports.

## Writing an external adapter

An adapter is any program the project configures. Stele runs it from the project root as `<command…> --request <path>`, with the same path in `STELE_UI_REQUEST`. It may fetch provider resources with its own credentials, resolve selectors, drive a browser, simulator, or editor, and compare images. It must not approve mappings, edit plans, record human review, or decide Stele verdicts. Concrete adapters for Figma, Storybook, browsers, editors, or native apps are separate packages or project-owned scripts; Stele ships none of them.

The request, `UiAdapterRequestV1`, has `schemaVersion: 1`, the `operation`, the change or `currentSpecs`, the repository `revision`, and one entry per selected scope with its links, linked behavior, design, entrypoint, target, variants with their resolved environments, approved inventory digest, and UI input digest.

A preview capture request adds `"preview": true`; other requests never carry the field. The mapping of a preview may not be approved: its scope and capture `inventoryDigest` is the current inventory's, which the manifest must echo, and its `outputDir` and `result` lie under `artifacts/ui/preview/`. Otherwise it is an ordinary capture request, and an adapter that ignores the field produces a valid manifest.

**Discovery.** For every scope, write a `UiAdapterInventoryV1` to the scope's `inventory` path:

```json
{
  "schemaVersion": 1,
  "scope": "ui.checkout.0a1b2c3d4e5f",
  "provider": "file",
  "providerVersion": "1.0.0",
  "revision": "etag-42",
  "members": [
    { "key": "cart", "kind": "checkpoint", "order": 1, "title": "Cart", "sourceDigest": "sha256:…",
      "variants": { "light-wide": ["render"], "dark-compact": ["render"] } },
    { "key": "payment", "kind": "checkpoint", "order": 2, "title": "Payment", "sourceDigest": "sha256:…",
      "variants": { "dark-compact": ["render", "recording"] } }
  ]
}
```

Keys are stable lowercase names; `sourceDigest` changes whenever the provider object changes. Flow checkpoints carry `order` 1, 2, …; surface sets hold `screen` or `state` members, and component sets `component`, `story`, or `state` members. A member may add an interaction `state` and contained `design` and `implementation` references with digests. Stele computes the inventory digest itself.

To report [design coverage](#design-coverage), a member declares a design per variant in `designs`, for variants it lists in `variants`:

```json
"designs": {
  "light-wide": { "locator": "design/cart-light.png", "digest": "sha256:…",
    "thumbnail": { "ref": "artifacts/ui/thumbnails/cart-light.png", "digest": "sha256:…", "mediaType": "image/png",
      "bytes": 2048, "width": 320, "height": 240 } },
  "dark-compact": { "notApplicable": "The cart is identical in both themes." }
}
```

- A declaration is either a design, with a `locator`, an optional `selector`, and a `digest`, or a `notApplicable` reason, never both. A member-wide `design` counts for every listed variant without its own declaration.
- A locator follows the scope's provider: a `file` locator is a contained path whose bytes match the digest when discovery stores the inventory; a remote locator starts with an allowed prefix and carries no credential.
- A thumbnail is optional, display only, and must be an image under `artifacts/ui/` within `ui.limits` whose bytes match. It is not part of the inventory digest, so re-encoding one never makes an approval stale, and the approved snapshot is written without it.
- A malformed declaration makes the inventory invalid, and an unsafe locator or thumbnail is reported as `UI_REFERENCE_UNSAFE`; discovery then keeps the previous inventories.
- Adding `designs` changes the inventory digest once, so a mapping approval becomes stale and a human approves the coverage they see. An inventory without `designs` keeps its digest.
- A component set's members may come from the design tool's own component-to-code mapping, such as Figma Code Connect, with the mapped code as the member's `implementation` and its per-variant frames as `designs`. The contract stays provider-neutral.

**Capture.** The request lists each capture with its scope, member, variant, kind, member state, environment, and the design, inventory, and input digests. Write media under the request's `outputDir` and a `UiAdapterResultV1` to its `result` path:

```json
{
  "schemaVersion": 1,
  "provider": "my-renderer",
  "providerVersion": "2.3.0",
  "captures": [
    {
      "capture": "ui.checkout.0a1b2c3d4e5f.payment.dark-compact.render",
      "scope": "ui.checkout.0a1b2c3d4e5f",
      "member": "payment",
      "status": "matched",
      "inventoryDigest": "sha256:…",
      "designDigest": "sha256:…",
      "inputDigest": "sha256:…",
      "revision": "abc123",
      "environment": { "theme": "dark", "device": "iphone-15", "locale": "en-US", "platform": "chromium-128" },
      "expected": { "ref": "artifacts/ui/…/payment.expected.png", "digest": "sha256:…", "mediaType": "image/png",
        "bytes": 81234, "width": 390, "height": 844 },
      "actual": { "ref": "artifacts/ui/…/payment.actual.png", "digest": "sha256:…", "mediaType": "image/png",
        "bytes": 80911, "width": 390, "height": 844 }
    }
  ]
}
```

- `status` is `matched`, `mismatched`, `error`, or `unavailable`. A `mismatched` render needs a `diff`, a recording a `recording`, and accessibility and interaction captures an `accessibility` or `interaction` JSON reference.
- Echo the digests from the request; a different one fails the capture.
- Every media reference names its digest, media type (`image/png`, `image/jpeg`, `image/webp`, `video/mp4`, `video/webm`, or `application/json`), and byte size, plus pixel dimensions for images or a duration for recordings.
- Exit with code `3` when the provider is unavailable, such as a missing simulator or license. Another non-zero exit with a manifest keeps the manifest's statuses.

Stele merges the results into `artifacts/ui/results.json` without discarding other captures, so earlier results stay visible. With [artifact storage](/reference/cli#stele-artifacts), `stele ui capture` then uploads every medium it recorded, including committed expected images, and `stele ui discover` uploads the thumbnails of the inventories it stored and the design images of `file` scopes; `stele artifacts push` backfills the rest. Stele adds `remote` to its stored copy of each reference, and of each thumbnail in the stored inventory, which `UiReviewV1` shows; committed plans, baselines, and design images are never changed. A manifest or discovered inventory that carries `remote` is invalid: only Stele writes it. `stele open` shows every one of these media from the workspace, or from storage when the file is missing. Preview results go to `artifacts/ui/preview/results.json` instead, with the same merge rule. Preview results go to `artifacts/ui/preview/results.json` instead, with the same merge rule.

The package ships the contract in `fixtures/ui-adapter/v1/`: JSON Schemas of the request, the inventory, and the result, and a fixture project with the discovery and capture requests Stele wrote for it, what a scripted adapter answered, and Stele's outcomes, all recorded by Stele's own commands. Test an adapter against them, or run it on a copy of the fixture project.

### Screen keys and element counts

A member of kind `checkpoint`, `screen`, or `state` may declare a project-wide **screen key**, and any member may declare **element counts**, both optional and additive:

```json
{ "key": "payment", "kind": "checkpoint", "order": 2, "title": "Payment", "sourceDigest": "sha256:…",
  "screen": "payment-page",
  "elements": { "button": 3, "text": 12, "image": 1 },
  "variants": { "light-wide": ["render"] } }
```

- `screen` matches the same pattern as member keys, and names the screen the member shows across the whole project. The [app map](/reference/app-map#screens) joins every occurrence with the same key into one screen. Take it from the mapping your adapter already keeps (a screens mapping key, a flow checkpoint entry's key, or a route), so no new project input is needed. A `screen` on any other member kind makes the inventory invalid.
- It is part of the inventory digest, because it decides which requirements a screen shows: adding, removing, or changing one changes the digest, marks the member `changed`, and makes the approval stale.
- `elements` maps element types, each matching the key pattern and chosen by the adapter (for example `button`, `text`, `image`, `input`, `icon`), to counts from 0 to 100000, at most 50 types. It is display-only: outside the inventory digest and the member comparison, like thumbnails, so a design edit that changes a count never makes an approval stale. The approved snapshot keeps the counts as discovered.
- A malformed `screen` or `elements` makes the inventory invalid and discovery keeps the previous inventories. An inventory without either field stays valid and keeps exactly the digest it had.

### The catalog operation

To support `stele ui catalog`, answer a request whose `operation` is `catalog`. It carries `sources`, the distinct design sources (`provider`, `locator`, and optional `selector`) of every UI scope of the current specifications and of every active change, an empty `scopes`, and the `outputDir` for media and the `result` path under `artifacts/ui/catalog/`. Write a `UiDesignCatalogV1` to `result`:

```json
{
  "schemaVersion": 1,
  "provider": "my-design-tool",
  "providerVersion": "1.4.0",
  "revision": "etag-42",
  "screens": [
    { "key": "author-profile", "title": "Author profile", "group": "Authors",
      "design": { "locator": "design/author.png", "selector": "frame-9", "digest": "sha256:…" },
      "thumbnail": { "ref": "artifacts/ui/catalog/media/author.png", "digest": "sha256:…", "mediaType": "image/png",
        "bytes": 2048, "width": 320, "height": 240 },
      "elements": { "button": 1, "text": 10 } }
  ]
}
```

- Each screen has a `key` matching the key pattern, a `title`, an optional `group` such as a design page, a `design` reference with the locator rules of the catalog's provider, an optional display-only `thumbnail` under `artifacts/ui/` with the same rules as inventory thumbnails, and optional `elements`. Stele accepts at most 5000 screens.
- Exit with code `3` when the provider is unavailable, or answer an unknown operation by rejecting the request. Stele then keeps the previous catalog and records the refresh as failed.
- The map compares each catalog screen with the screens of the map by key, and by exact design locator and selector; the rest are `unspecified` screens.

`fixtures/ui-adapter/v1/catalog.schema.json` is the schema of the catalog, and `request.schema.json` and `inventory.schema.json` carry the new fields.

### The routes and replay operations

Two more operations use the same request. `routes` asks the adapter for the routes the code declares, found without running the app, and `stele ui map replay` sends a flow runner (`ui.replay.command`) a `replay` request with the recorded flow. Both answer with exit code `3` when unavailable. See the [app map reference](/reference/app-map#replay-and-routes) for the answers, and `routes.schema.json` and `replay.schema.json` for their schemas.

## Review hosts

A trusted review host, such as an editor extension or a local review server, may offer discovery and capture as actions in its UI. It calls the same core service as the command line, grants each action explicitly, and requires the selected identities and the digest of the `UiReviewV1` view it showed; a stale digest is refused before the adapter runs. The browser side receives only the refreshed `UiReviewV1`, never the adapter command or provider credentials. `stele ui show --json` prints the same `UiReviewV1` contract.

### Screens still to design

An inventory member can omit both `design` and `designs` while listing every planned variant in `variants`. Stele retains the member in mapping approval and review snapshots and marks each listed variant `missing-required` or `missing-optional` according to the coverage policy. Required cells emit `UI_DESIGN_MISSING`; optional gaps remain visible without failing verification. A scope design source does not make these cells present. Adding a real per-variant design later uses the normal mapping change and approval workflow.

Paper and Figma screen mappings can represent this with `paper: {}` or `figma: {}` respectively; the mapping format belongs to the adapter, while the inventory contract belongs to Stele.

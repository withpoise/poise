<!-- stele: spec v1 -->
## Purpose

Link meaningful product behavior to high-level UI flows, surface families, or component collections and provider-produced capture evidence. Validate detailed adapter inventories and evidence deterministically without requiring one OpenSpec scenario per screen or component, while keeping UI evidence separate from behavioral evidence and human decisions.

## Requirements

### Requirement: Plan high-level UI verification scopes in a separate plan
Verification-ID: req.uiverification.e6c41d679531

A change MAY contain a `ui-verification-plan.json` file with `schemaVersion: 1` beside its `linkage-plan.json`. The plan SHALL list high-level *UI verification scopes*. Each scope has:

- an identity `ui.<capability>.<hash>`;
- a kind from `flow`, `surface-set`, and `component-set`;
- one or more links to requirement or scenario IDs, and optionally behavioral evidence IDs from the linkage plan;
- a design collection or flow source with a provider, locator, optional selector, and digest `sha256:<64 lowercase hex>`;
- an implementation, catalog, or runner entrypoint;
- a target, when its linked behavior declares targets;
- one or more *variants*.

A variant has:

- a key made of lowercase letters, digits, and hyphens that is unique within its scope;
- optional theme, viewport or device, locale, and data fixture values that override the scope's defaults;

A concrete adapter SHALL expand a scope into `UiAdapterInventoryV1`. A flow inventory contains ordered checkpoints; a surface-set inventory contains screens or states; a component-set inventory contains components, stories, or component states. Every member SHALL have a stable lowercase key, a kind, a title, a source digest, applicable variants and capture kinds from `render`, `recording`, `accessibility`, and `interaction`, and MAY have an interaction state plus contained design and implementation references. The canonical member list produces an inventory digest. A changed source digest or any other canonical member field is a material member change even when its key remains stable.

Current discoveries SHALL be generated under `artifacts/ui/inventories/`. When a scope is approved, Stele SHALL write its reviewed canonical inventory to `ui-inventories/<ui-id>.json` beside the UI plan and bind that snapshot's digest in the approval. This approved snapshot is the durable comparison base; it is detailed verification data, not additional OpenSpec behavior.

A *capture* is one kind of one inventory member and variant, identified as `<ui-id>.<member-key>.<variant>.<kind>`. Stele SHALL require exactly the member, variant, and kind combinations declared by the approved inventory. It SHALL NOT derive a Cartesian product or require an OpenSpec scenario for each inventory member.

A UI scope SHALL NOT carry a unit, integration, or e2e level. Behavior without a UI scope SHALL need no UI evidence. A malformed scope, variant, inventory, or member SHALL be reported as `UI_PLAN_INVALID`. A linked requirement, scenario, behavioral evidence ID, or target that the change does not declare or that does not apply SHALL be reported as `UI_PLAN_UNKNOWN_ID`. An unsupported schema version SHALL be reported as `UI_PLAN_UNSUPPORTED`. All three findings SHALL be errors in both stages.

#### Scenario: Require only the planned variants
Verification-ID: scn.uiverification.fb6ba4142c6a
- **WHEN** a UI scope lists `light-wide` and `dark-compact` variants and its approved inventory applies only selected capture kinds to each member
- **THEN** verification requires exactly the inventory's member, variant, and kind combinations, and no capture for any other combination

#### Scenario: Reject malformed UI scopes and inventories
Verification-ID: scn.uiverification.fc10ea964edd
- **WHEN** a UI scope has an unknown kind, a duplicate variant key, a `level` field, an invalid design digest, or its inventory has a duplicate member key or an unordered flow checkpoint
- **THEN** verification reports `UI_PLAN_INVALID` naming the scope or member and the offending field, and fails

#### Scenario: Reject UI scopes for unknown identities
Verification-ID: scn.uiverification.50b4054eebcf
- **WHEN** a UI scope links to a requirement or scenario the change does not declare, a behavioral evidence ID its linkage plan does not list, or a target that does not apply
- **THEN** verification reports `UI_PLAN_UNKNOWN_ID` naming the scope and the unknown value, and fails

#### Scenario: Leave behavior without UI scopes untouched
Verification-ID: scn.uiverification.3b955bb096ab
- **WHEN** a change has a UI plan linked to one flow scenario, and its other requirements and scenarios have no UI scope
- **THEN** verification reports no UI finding for the other behavior, and its behavioral evidence is verified exactly as without a UI plan

#### Scenario: Expand one flow into several screen checkpoints
Verification-ID: scn.uiverification.fa1fa58d0759
- **WHEN** one UI scope links to the checkout journey scenario and its adapter inventory contains cart, address, payment, and confirmation checkpoints
- **THEN** Stele verifies the four checkpoint inventories and captures under that one scope without requiring four additional OpenSpec scenarios

#### Scenario: Expand one component set into many components
Verification-ID: scn.uiverification.3588b496a49b
- **WHEN** one component-set scope links to a design-system requirement and its adapter inventory contains buttons, fields, dialogs, and their selected states
- **THEN** Stele verifies those members under the component-set scope without requiring a WHEN/THEN scenario for each component

#### Scenario: Make approval stale when the detailed inventory changes
Verification-ID: scn.uiverification.b7f3bace7aa3
- **WHEN** an approved scope's adapter inventory adds, removes, reorders, or materially changes a member
- **THEN** the inventory digest changes, the scope's UI mapping approval and earlier captures become stale, and the changed members are shown for review

#### Scenario: Detect component updates during repeated discovery
Verification-ID: scn.uiverification.b0a189e5a7e7
- **WHEN** a trusted host runs discovery again after a provider resource changes one component and adds another
- **THEN** Stele compares the refreshed current inventory with the approved inventory snapshot and reports the changed and added member keys without creating new OpenSpec scenarios

### Requirement: Assign UI scope identities
Verification-ID: req.uiverification.5e2515722166

The `stele ui ids --change <change>` command SHALL assign an identity to every UI scope that has none, taking `<capability>` from its first linked requirement or scenario. It SHALL keep every existing identity when mappings, variants, links, or inventory change. It SHALL preserve the rest of the plan and write canonical form, so a second run changes nothing. With `--check`, it SHALL write nothing and exit with code `1` while a scope lacks an identity. An identity used by two scopes SHALL be reported as `UI_PLAN_INVALID`. Member identities SHALL be derived as `<ui-id>.<member-key>` from the approved inventory and SHALL NOT be hand-authored in the UI plan.

#### Scenario: Assign missing identities once
Verification-ID: scn.uiverification.734bf2667c87
- **WHEN** `stele ui ids --change checkout` runs on a UI plan with one scope that has an identity and one that has none
- **THEN** only the second scope gains a `ui.checkout.<hash>` identity, the command prints it, and a second run leaves the file byte-identical

#### Scenario: Keep an identity when its design changes
Verification-ID: scn.uiverification.a36895d8d930
- **WHEN** a scope's design selector and digest are replaced and `stele ui ids` runs again
- **THEN** the scope keeps its identity

#### Scenario: Check identities without writing
Verification-ID: scn.uiverification.65d3f4dd64f6
- **WHEN** `stele ui ids --change checkout --check` runs while a scope lacks an identity
- **THEN** the plan is unchanged, the scope is named, and the command exits with code `1`

### Requirement: Reference design sources and media safely
Verification-ID: req.uiverification.47104febc6fc

Every reference in a UI plan or result manifest SHALL be either a workspace-relative path or a remote locator.

- **Workspace-relative paths:**
  - A path SHALL stay inside the project root after normalization and after resolving symbolic links.
  - An absolute path, a path containing `..` that leaves the root, or a link that escapes the root SHALL be reported as `UI_REFERENCE_UNSAFE`. Stele SHALL read no bytes from such a path.
- **Remote locators:**
  - The locator SHALL name a design provider declared in the `ui.providers` object of `stele.config.json`, and it SHALL start with one of that provider's `allowedPrefixes`.
  - The locator SHALL NOT contain user information, a query string, or a fragment that carries credentials or tokens.
  - A locator that breaks these rules SHALL be reported as `UI_REFERENCE_UNSAFE`, with the offending part redacted in every output.
- **Built-in `file` provider:** It is always available and accepts only workspace-relative paths.

Ordinary verification, `stele ui show`, and identity assignment SHALL make no network request. For a design source from the `file` provider, Stele SHALL compute the SHA-256 digest of the referenced bytes and report `UI_DESIGN_DIGEST_MISMATCH` when it differs from the planned digest. For a remote design source, Stele SHALL compare the planned digest only with digests that a result manifest reports.

#### Scenario: Refuse a reference outside the project
Verification-ID: scn.uiverification.a472be88529e
- **WHEN** a design source or capture reference is an absolute path, climbs out of the project with `..`, or is a symbolic link to a file outside the project
- **THEN** verification reports `UI_REFERENCE_UNSAFE` for that reference and reads none of the outside file

#### Scenario: Refuse an unlisted or secret-bearing remote locator
Verification-ID: scn.uiverification.05d0ad6ffaa3
- **WHEN** a design locator names an undeclared provider, does not start with an allowed prefix, or contains user information or an access-token query parameter
- **THEN** verification reports `UI_REFERENCE_UNSAFE`, and neither the human nor the JSON output contains the user information or token value

#### Scenario: Verify remote design sources without network access
Verification-ID: scn.uiverification.dedddc918274
- **WHEN** verification runs on a UI plan whose design source is an allowlisted remote locator and the network is unavailable
- **THEN** verification completes without a network request and judges the design digest only against the result manifest

#### Scenario: Detect a changed local design file
Verification-ID: scn.uiverification.83e126874807
- **WHEN** a design source from the `file` provider points to an image whose bytes no longer match the planned digest
- **THEN** verification reports `UI_DESIGN_DIGEST_MISMATCH` naming the artifact, the planned digest, and the current digest

### Requirement: Keep concrete UI adapters outside Stele
Verification-ID: req.uiverification.8f771451a415

The Stele distribution SHALL provide the provider-neutral `UiAdapterRequestV1`, `UiAdapterInventoryV1`, `UiAdapterResultV1`, and `UiReviewV1` contracts, their deterministic orchestration, workspace-local `file` reference handling, and the verifier for adapter output. It SHALL NOT contain, depend on, select, or ship a concrete adapter for Figma, Storybook, a browser, an editor, a native application, or any private design tool. A consuming project or separate package SHALL supply a concrete adapter through `ui.adapter.command`, and MAY host that adapter in a trusted `stele-ui` host. Stele SHALL treat provider identity, locator, selector, surface kind, and entrypoint as opaque values subject only to the planned validation and safety rules. Public documentation MAY use a Figma locator and node selector to illustrate those opaque fields without implementing or depending on Figma.

#### Scenario: Ship the contract without a design-tool adapter
Verification-ID: scn.uiverification.1f0737d45671
- **WHEN** the packed Stele distribution and its dependency graph are inspected
- **THEN** they contain the provider-neutral contracts, orchestration, and `file` handling, contain no concrete UI adapter implementation or dependency, and a synthetic external command can still complete the capture protocol

### Requirement: Keep generated UI media out of source control
Verification-ID: req.uiverification.90313188b1c7

Current renders, diffs, recordings, accessibility reports, and result manifests SHALL be generated under `artifacts/ui/`. A result manifest reference to a generated file outside `artifacts/ui/` SHALL be reported as `UI_REFERENCE_UNSAFE`. When the project is a Git repository and Git tracks a referenced generated file, verification SHALL report a `UI_GENERATED_MEDIA_TRACKED` warning. An expected baseline image MAY be a committed project file only when the UI plan sets `baselines` to `committed` and the file lies under the plan's declared `baselineDir`. Otherwise, expected images SHALL also lie under `artifacts/ui/`. Stele SHALL NOT write, replace, or accept a committed baseline on its own.

#### Scenario: Keep generated captures under the artifacts directory
Verification-ID: scn.uiverification.d4b07ded3c43
- **WHEN** a result manifest points an actual render or a recording to a file under `src/`
- **THEN** verification reports `UI_REFERENCE_UNSAFE` for that reference and does not accept the capture

#### Scenario: Warn about committed generated media
Verification-ID: scn.uiverification.1519021fc54d
- **WHEN** a result manifest references an actual render under `artifacts/ui/` that Git tracks
- **THEN** verification reports a `UI_GENERATED_MEDIA_TRACKED` warning naming the file, without changing the verdict

#### Scenario: Accept a committed baseline by project policy
Verification-ID: scn.uiverification.9c39cb9dda5b
- **WHEN** a UI plan sets `baselines` to `committed` with `baselineDir` `design/baselines`, and a manifest's expected image lies in that directory with a matching digest
- **THEN** verification accepts the expected reference, while the actual and diff references must still lie under `artifacts/ui/`

### Requirement: Link implementation surfaces and capture producers through anchors
Verification-ID: req.uiverification.8336345897c2

The source scanners SHALL recognize two anchor families besides `@implements` and `@verifies`:

- `@presents <ui-id>` binds a UI scope to the declaration that implements its surface, catalog, or flow entrypoint.
- `@captures <ui-id>` binds a UI scope to the suite or function that discovers and captures its detailed inventory.

Both SHALL use the same comment forms and declaration binding as the existing anchors, in every supported language.

In the implementation stage:

- Every approved UI scope SHALL have at least one `@presents` anchor, or verification reports `UI_SURFACE_MISSING`.
- Every approved UI scope SHALL have at least one `@captures` anchor, or verification reports `UI_CAPTURE_PRODUCER_MISSING`.
- A `@presents` or `@captures` anchor for an identity the UI plan does not list SHALL be reported as `ANCHOR_UI_UNPLANNED`.

When targets are in use, both anchors SHALL live inside their scope's target paths.

The anchor families SHALL stay separate:

- A `@presents` anchor SHALL NOT satisfy a requirement's `@implements` rule.
- A `@captures` anchor SHALL NOT satisfy a behavioral evidence entry.
- A `@verifies` anchor that names a UI identity, and a `@presents` or `@captures` anchor that names a requirement, scenario, or behavioral evidence ID, SHALL be reported as `ANCHOR_KIND`.

#### Scenario: Resolve surfaces and producers
Verification-ID: scn.uiverification.c78835670b72
- **WHEN** a TypeScript flow entrypoint declares `@presents ui.checkout.0a1b2c3d4e5f` and its suite declares `@captures ui.checkout.0a1b2c3d4e5f`
- **THEN** the index and implementation report list the entrypoint and suite once under the scope, while detailed checkpoints and captures come from its approved inventory

#### Scenario: Keep behavioral anchors strict
Verification-ID: scn.uiverification.dd461db9d7aa
- **WHEN** a requirement's only anchor is `@presents`, a scenario's only anchor is `@captures`, and a test declares `@verifies ui.checkout.0a1b2c3d4e5f`
- **THEN** implementation verification still reports the requirement's missing implementation and the scenario's missing evidence, and reports `ANCHOR_KIND` for the `@verifies` anchor

#### Scenario: Report a missing surface or producer
Verification-ID: scn.uiverification.06710551a588
- **WHEN** an approved UI scope has no `@presents` anchor and no `@captures` anchor
- **THEN** implementation verification reports `UI_SURFACE_MISSING` and `UI_CAPTURE_PRODUCER_MISSING` once for that scope

#### Scenario: Reject an anchor for an unplanned UI scope
Verification-ID: scn.uiverification.f56b97fd9e01
- **WHEN** a suite declares `@captures` for a UI scope the plan does not list
- **THEN** implementation verification reports `ANCHOR_UI_UNPLANNED` with the anchor's path and line

### Requirement: Approve UI mappings explicitly
Verification-ID: req.uiverification.54c3d4cf9e98

A UI scope SHALL be approved separately from verification-plan entries and human review. An approval record SHALL hold:

- the approver;
- the date;
- `via`, with the value `cli` or `agent-confirmed`;
- optionally the revision;
- a mapping digest;
- the current adapter inventory digest.

The mapping digest covers:

- the scope kind, linked requirement and scenario IDs, and whitespace-normalized linked behavior text;
- the design provider, locator, selector, and digest;
- the implementation or runner entrypoint and target;
- every variant with its environment values;
- the behavioral evidence IDs;
- the canonical adapter inventory digest.

Both stages SHALL report `UI_INVENTORY_MISSING` when a scope has no current adapter inventory, `UI_MAPPING_UNAPPROVED` when it has no approval, and `UI_MAPPING_APPROVAL_STALE` when its mapping or inventory digest no longer matches. These findings are errors.

The `stele ui approve --change <change>` command SHALL write approval records with the same interaction rules as `stele approve`:

- interactive review in a terminal, showing linked behavior, scope kind, design locator and digest, entrypoint, variants, inventory summary, and added, removed, reordered, or changed members;
- `--confirmed-in-chat` for a confirmation that a human gave in an agent conversation;
- `--all --yes` without prompts;
- otherwise, it approves nothing and exits with code `2`.

For every selected scope, approval SHALL atomically write the reviewed current inventory as `ui-inventories/<ui-id>.json` beside the UI plan. It SHALL reject approval when no current inventory exists or when the expected review digest is stale. The approved inventory snapshot and approval record SHALL either both be written or neither be written.

The following SHALL NOT create, refresh, or remove a UI approval:

- verification-plan approval;
- human review decisions;
- viewing a design or preview;
- running captures;
- a matching capture result;
- accepting or updating a baseline.

UI approval SHALL NOT approve verification-plan entries.

#### Scenario: Report an unapproved mapping
Verification-ID: scn.uiverification.9df9288386b7
- **WHEN** a UI scope has no approval record
- **THEN** proposal verification reports `UI_MAPPING_UNAPPROVED` naming the scope, its linked behavior, and its design locator

#### Scenario: Make an approval stale when the design or mapping changes
Verification-ID: scn.uiverification.e6f8a50f31f4
- **WHEN** an approved scope's design digest, selector, entrypoint, variant list, linked behavior, or inventory changes, while another approved scope's scenario only changes whitespace
- **THEN** verification reports `UI_MAPPING_APPROVAL_STALE` for the first scope, and the second scope keeps its approval

#### Scenario: Record a UI approval confirmed in the conversation
Verification-ID: scn.uiverification.abb9fde76845
- **WHEN** `stele ui approve --change checkout --confirmed-in-chat` runs after the human confirmed the shown mappings
- **THEN** every pending or stale scope gets an approval record and canonical inventory snapshot with the approver, date, mapping digest, inventory digest, and `via: agent-confirmed`, the output names each approved scope, and `linkage-plan.json` is byte-identical

#### Scenario: Never infer a UI approval
Verification-ID: scn.uiverification.cccc8149ecec
- **WHEN** `stele approve --confirmed-in-chat`, `stele ui show`, `stele ui discover`, and `stele ui capture` run, and every capture of a pending scope matches its expected image
- **THEN** the scope remains `UI_MAPPING_UNAPPROVED`

#### Scenario: Refuse silent UI approval
Verification-ID: scn.uiverification.1f0f00472cd6
- **WHEN** `stele ui approve` runs without an interactive terminal and without `--confirmed-in-chat` or `--all --yes`
- **THEN** it approves nothing, exits with code `2`, and explains how to confirm

### Requirement: Run UI adapters through the core adapter service
Verification-ID: req.uiverification.60bc8df8a692

Open Stele SHALL implement one core UI adapter service with `discover` and `capture` operations. It accepts a change or specification scope, optional selections of UI scope, member, or capture identities, and an expected snapshot digest. The `stele ui discover`, `stele ui capture`, and trusted review hosts SHALL use this same service. It SHALL run the adapter command declared in the `ui.adapter.command` argument list of `stele.config.json` without a shell, from the project root.

For `discover`, it SHALL pass a canonical `UiAdapterRequestV1` describing the selected high-level scopes and require a canonical `UiAdapterInventoryV1`. It SHALL validate and store inventories under `artifacts/ui/inventories/`, calculate their canonical digests, and compare them with the approved inventory snapshots. The resulting delta SHALL classify members as added, removed, moved, or changed and SHALL be included in `UiReviewV1`.

Discovery SHALL be safe to run repeatedly. A trusted host MAY invoke it manually or in response to a file watcher, provider webhook, or polling schedule. Trigger selection and provider fetching belong to the host and adapter. Ordinary `stele verify`, `stele validate`, and `stele ui show` SHALL use stored inventories and SHALL NOT invoke the adapter or make a network request.

For `capture`, it SHALL require a current approved inventory and pass a canonical request that lists:

- each selected capture with its scope, inventory member, linked behavior, target, and design source;
- the scope kind and implementation or runner entrypoint;
- the variant environment;
- the inventory member's expected interaction state, when present;
- the current implementation input digest and revision;
- the output directory under `artifacts/ui/`.

The external adapter MAY fetch authenticated provider resources, resolve design selectors, enumerate flow checkpoints, surfaces, or components, drive the implementation surface, render planned states, compare expected and actual output, and create diffs, accessibility results, interaction results, or recordings. It SHALL NOT approve mappings, mutate plans, record human review, or determine Stele verdicts.

For capture, the core service SHALL validate the result manifest, merge its entries into the stored UI results without discarding unselected entries, derive Stele states, and return a refreshed `UiReviewV1`. A trusted review host SHALL expose only capability-gated selection and expected-digest actions to browser code. Browser code SHALL NOT receive the command, provider credentials, or unrestricted resource access.

Stele SHALL record the selected discovery scopes or captures as `unavailable`, with a reason, in each of these cases:

- no adapter command is configured;
- the command cannot be started;
- the command exits with code `3`, the reserved provider-unavailable code;
- the command writes no inventory for discovery or no manifest for capture.

The command SHALL then exit with code `1`. A failed discovery SHALL preserve the previous approved and current inventories, while recording the failed refresh attempt for review. An unknown selection SHALL exit with code `2` before running anything. `stele ui discover` and `stele ui capture` SHALL NOT run behavioral tests or change behavioral evidence, and `stele test` SHALL NOT run discovery or captures.

#### Scenario: Capture the selected variants
Verification-ID: scn.uiverification.cc1fe22b46de
- **WHEN** `stele ui capture --change checkout ui.checkout.0a1b2c3d4e5f` runs with a configured provider
- **THEN** the provider runs once with a request that lists exactly that scope's approved member captures and their environments, and the validated results are stored under `artifacts/ui/`

#### Scenario: Discover the detailed inventory of a high-level scope
Verification-ID: scn.uiverification.3c43da0d9b57
- **WHEN** `stele ui discover` runs for a flow, surface-set, or component-set scope
- **THEN** the adapter returns stable members in `UiAdapterInventoryV1`, Stele stores its canonical digest, and review shows the members without creating OpenSpec requirements or scenarios for them

#### Scenario: Refresh a remote inventory without coupling Stele to its provider
Verification-ID: scn.uiverification.a4eae5dcc395
- **WHEN** a Figma-shaped external adapter fetches an updated component collection during a later discovery run
- **THEN** Stele accepts the provider-neutral inventory, computes the member delta against the approved snapshot, and performs no provider-specific fetch in its own process

#### Scenario: Record an unavailable provider explicitly
Verification-ID: scn.uiverification.6ee91cb91d35
- **WHEN** `stele ui discover` or `stele ui capture` runs with no configured adapter command, or with a command that exits with code `3`
- **THEN** each selected discovery scope or capture is shown as `unavailable` with the reason, prior inventories and behavioral evidence are unchanged, and the command exits with code `1`

#### Scenario: Keep behavioral and capture runs apart
Verification-ID: scn.uiverification.898e48211b89
- **WHEN** `stele test --change checkout` runs in a change with a UI plan
- **THEN** no adapter command runs and the stored UI inventories and results are unchanged

#### Scenario: Use the same adapter contract from a review host
Verification-ID: scn.uiverification.8fe6d5131dad
- **WHEN** a trusted review host requests a selected capture with the current snapshot digest
- **THEN** the core service writes the same `UiAdapterRequestV1` as the CLI, runs the configured adapter, validates `UiAdapterResultV1`, and returns a refreshed `UiReviewV1`, while browser code receives no adapter command or credential

### Requirement: Validate provider result manifests
Verification-ID: req.uiverification.5f8895fc9d58

A `UiAdapterResultV1` manifest SHALL be canonical JSON with `schemaVersion: 1` that names its provider, provider version, and the approved inventory digest. Each entry SHALL hold:

- a capture identity;
- its scope identity and stable inventory member key;
- a status of `matched`, `mismatched`, `error`, or `unavailable`;
- the observed design digest;
- the implementation input digest and revision it captured;
- its capture environment, meaning its target, theme, viewport or device, locale, fixture, and platform;
- expected, actual, diff, and recording references as the capture kind requires;
- optional accessibility or interaction result references.

Each media reference SHALL carry a digest, media type, and byte size, and SHALL add pixel dimensions for images or a duration for recordings.

Stele SHALL NOT compare pixels. It SHALL judge each capture as follows:

- **`passed`** when the entry is `matched` and every check below holds.
- **`failed`** in these cases:
  - the entry is `mismatched`, which SHALL be reported as `UI_RESULT_MISMATCHED` together with the diff reference;
  - the entry is `error`;
  - the observed design digest differs from the plan, which SHALL be reported as `UI_RESULT_DESIGN_MISMATCH`;
  - the reported inventory digest differs from the approved inventory, which SHALL be reported as `UI_RESULT_INVENTORY_MISMATCH`;
  - the environment differs from the planned variant, which SHALL be reported as `UI_RESULT_ENVIRONMENT_MISMATCH`;
  - a local reference's bytes do not match its digest.
- **`stale`** when:
  - the input digest of the scope's `@presents` and `@captures` sources no longer matches the manifest;
  - the scope's mapping or approved inventory digest changed since the capture.
- **`unavailable`** when the provider reported the capture as unavailable.
- **`not-run`** when no result exists.

A manifest entry for an unplanned scope, member, variant, kind, or capture SHALL be reported as `UI_PLAN_UNKNOWN_ID`. A media type outside `image/png`, `image/jpeg`, `image/webp`, `video/mp4`, `video/webm`, and `application/json` SHALL be reported as `UI_MEDIA_INVALID`. So SHALL a size, dimension, or duration beyond the `ui.limits` of `stele.config.json` or their defaults, or an entry without the references its kind requires.

#### Scenario: Accept a current matching capture
Verification-ID: scn.uiverification.4237e73a75e7
- **WHEN** a manifest entry is `matched`, reports the approved inventory digest, planned design digest, current input digest, and planned environment, and references local files whose bytes match their digests
- **THEN** the capture is `passed` and the report lists its expected and actual references

#### Scenario: Fail a capture that reports a visual difference
Verification-ID: scn.uiverification.a7d95d88facb
- **WHEN** the provider reports a capture as `mismatched` with a diff image
- **THEN** the capture is `failed`, `UI_RESULT_MISMATCHED` names the capture and the diff reference, and the scenario's behavioral execution outcome is unchanged

#### Scenario: Reject a capture of the wrong design or environment
Verification-ID: scn.uiverification.e0692d81fce1
- **WHEN** a `matched` entry reports a design or inventory digest other than the approved one, or a `light` theme for a variant planned as `dark`
- **THEN** the capture is `failed` with `UI_RESULT_DESIGN_MISMATCH`, `UI_RESULT_INVENTORY_MISMATCH`, or `UI_RESULT_ENVIRONMENT_MISMATCH` respectively

#### Scenario: Mark captures stale after the implementation changes
Verification-ID: scn.uiverification.0e6d07325fcc
- **WHEN** a capture passed and the source file carrying its scope's `@presents` anchor changes afterwards
- **THEN** the capture is `stale`, and its earlier result and references remain visible

#### Scenario: Bound media metadata
Verification-ID: scn.uiverification.40f66954c8fc
- **WHEN** a recording reference exceeds the configured duration or byte limit, uses the media type `text/html`, or a `recording` capture has no recording reference
- **THEN** verification reports `UI_MEDIA_INVALID` for that capture and does not accept it

### Requirement: Present UI verification for review
Verification-ID: req.uiverification.f90c05a7d12f

The `stele ui show` command SHALL print a UI review view for a change or the current specifications. It SHALL accept `--phase plan` or `--phase implementation`, defaulting to `implementation`, and an optional scope, member, scenario, or requirement selection. With `--json` it SHALL print canonical JSON with `schemaVersion: 1`, the `UiReviewV1` contract that review surfaces consume.

- **Plan phase:** For each scope, the view SHALL show:
  - its kind and linked requirements and scenarios;
  - its design provider, locator, selector, and digest;
  - a local preview reference when the plan has one;
  - its entrypoint, target, and variants;
  - its discovered member count, inventory digest, and member-change summary;
  - its mapping approval state.

  It SHALL NOT include capture results.
- **Implementation phase:** The view SHALL add:
  - each `@presents` location as a workspace-relative path and line;
  - members grouped as ordered checkpoints, surfaces, or components;
  - for each member capture, its state, expected, actual, diff, and recording references, revision, and currentness;
  - the linked behavioral evidence IDs with their own execution state, shown separately.

Remote locators SHALL be shown as text and never fetched. Human output SHALL present the same facts in plain text with openable workspace-relative paths, one line per capture, and an explicit line for each unavailable provider. The output SHALL be deterministic. An invalid selection SHALL exit with code `2`.

A trusted review host MAY expose the core adapter service as capability-gated discovery and capture actions. Each action SHALL require selected scope, member, or capture identities and the expected snapshot digest, refuse a stale digest before invoking an adapter, and return a refreshed `UiReviewV1`. The renderer SHALL NOT fetch design resources or media directly except through the host's contained media-serving boundary.

#### Scenario: Show the intended UI scope at plan review
Verification-ID: scn.uiverification.874ae9d7b5a9
- **WHEN** `stele ui show --change checkout --phase plan --json` runs on a UI plan with one pending flow scope
- **THEN** the view lists its linked behavior, design source, variants, inventory summary and ordered checkpoints, and `pending` mapping approval, and contains no capture result

#### Scenario: Show current evidence at implementation review
Verification-ID: scn.uiverification.d73c6a50648b
- **WHEN** `stele ui show --change checkout --phase implementation` runs after a capture passed and another reported a mismatch
- **THEN** the view lists the scope entrypoint, its members, both captures with their states and actual, diff, and recording references, and the linked behavioral evidence with its separate execution state

#### Scenario: Keep terminal output useful without a UI
Verification-ID: scn.uiverification.c03835575954
- **WHEN** `stele ui show --change checkout` runs in a plain terminal with one capture unavailable
- **THEN** each capture appears on one line with its state and workspace-relative references, and the unavailable provider and its reason are named

### Requirement: Keep projects without a UI plan unchanged
Verification-ID: req.uiverification.d83dfb69168a

A project scope without a `ui-verification-plan.json` SHALL behave as before this change. Its `stele verify`, `stele validate`, `stele index`, and `stele test` output SHALL be byte-identical apart from the verifier version string, it needs no `ui` configuration, and `stele ui show`, `stele ui discover`, and `stele ui capture` SHALL report that the project scope has no UI plan and exit with code `0`. A UI plan SHALL NOT change the format, validation, or approval digests of `linkage-plan.json` v1 or v2. When a change is archived, its UI plan and approved `ui-inventories/` snapshots SHALL move with its other planning artifacts and SHALL be read in the current-specifications scope the same way `linkage-plan.json` is.

#### Scenario: Produce identical output without a UI plan
Verification-ID: scn.uiverification.e0d99391f32f
- **WHEN** a project without a UI plan or `ui` configuration is verified with this release and with the previous release
- **THEN** both reports and indexes are byte-identical apart from the verifier version string, and both exit codes are equal

#### Scenario: Keep linkage plan approvals valid when a UI plan is added
Verification-ID: scn.uiverification.e848d1fec0eb
- **WHEN** a UI plan is added to a change whose linkage-plan entries are all approved
- **THEN** every linkage-plan entry remains approved and `linkage-plan.json` is unchanged

### Requirement: Guide UI planning in the stele-plan skill
Verification-ID: req.uiverification.c76ce8fe3cd7

The `stele-plan` skill that `stele init` installs SHALL contain a UI verification section. The section SHALL:

- tell the agent to add high-level UI scopes only where appearance is part of the behavior, and not to create one OpenSpec scenario per screen or component;
- tell the agent to list only the variants that carry distinct risk;
- tell the agent to run `stele ui ids` instead of writing identities;
- explain that a capture never replaces behavioral evidence;
- describe asking for UI mapping approval separately from level approval, and running `stele ui approve --confirmed-in-chat` only after an explicit yes.

#### Scenario: Install UI planning guidance
Verification-ID: scn.uiverification.02baa6bd8b1e
- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill contains the UI verification section with the variant rule, the identity command, the separation from behavioral evidence, and the separate UI approval step

### Requirement: Preview UI captures before approving a mapping
Verification-ID: req.uiverification.77b70cddbee6

`stele ui capture --preview` SHALL capture UI scopes whose mapping is `pending`, `stale`, or `approved`, so a human can compare the current implementation with the design before deciding on an approval that an agent must never record itself. The `--preview` option SHALL be accepted only by `stele ui capture`.

A preview SHALL cover each selected scope's current inventory: the latest discovered inventory, or else the approved snapshot. It SHALL use the core adapter service and the capture request of `stele ui capture`, which SHALL add `"preview": true`; no other request SHALL carry the field. The scope and capture `inventoryDigest` of a preview request SHALL be the current inventory's, and its request, `outputDir`, and `result` SHALL lie under `artifacts/ui/preview/`. Stele SHALL validate the result manifest exactly as for a capture and merge its entries into `artifacts/ui/preview/results.json`, keeping other previews.

A preview SHALL NOT write `artifacts/ui/results.json`, an inventory, a `ui-inventories/` snapshot, the plan, or an approval, and SHALL NOT change the UI verdict or the findings of `verify`, `validate`, `check`, `index`, or `ui show`. An unapproved scope SHALL stay `UI_MAPPING_UNAPPROVED`, and `stele ui capture` without `--preview` SHALL still refuse it with exit code `2`, pointing to `--preview`.

Without selections, a preview SHALL cover every selected scope with a current inventory and a safe design locator, and list each other scope as `skipped` with its reason. Naming a scope without a current inventory, or with an unsafe design locator, SHALL exit with code `2` before anything runs. The command SHALL exit with code `0` when every preview capture passed and `1` otherwise, like `stele ui capture`, and `--json` SHALL add `"preview": true` and the `skipped` scopes to its output.

Stele SHALL judge each stored preview like a capture, against the current inventory instead of the approved snapshot. A later discovery that changes the inventory, a mapping change, an approval, or a change of the scope's sources SHALL make a preview `stale`. In the implementation phase, `stele ui show` SHALL list a scope's previews after its members, under "Preview captures (mapping not approved)", or "(not counted in the UI verdict)" for an approved scope, and `UiReviewV1` SHALL add them as the scope's optional `previewCaptures`, whose entries name their `member`.

#### Scenario: Preview a pending mapping
Verification-ID: scn.uiverification.fd486743fca9

- **WHEN** `stele ui capture --preview --change checkout` runs for a flow scope whose discovered inventory is not approved yet
- **THEN** the adapter receives a capture request with `"preview": true` and the discovered inventory's digest that lists every capture of that inventory, the validated results are stored in `artifacts/ui/preview/results.json`, and the command exits with code `0` when they all passed

#### Scenario: Keep previews out of verdicts and approvals
Verification-ID: scn.uiverification.591571e21987

- **WHEN** a pending scope has passing previews
- **THEN** `artifacts/ui/results.json`, the inventories, the plan, and its approvals are unchanged, `stele verify` still reports `UI_MAPPING_UNAPPROVED` with the same UI verdict, and `stele ui capture` without `--preview` exits with code `2` and suggests `--preview`

#### Scenario: Show previews apart from counted captures
Verification-ID: scn.uiverification.562d488f653a

- **WHEN** `stele ui show --change checkout` runs after a preview of a pending scope
- **THEN** the scope's members show their captures as before, a "Preview captures (mapping not approved)" section lists each preview with its member, variant, kind, state, and references, and `--json` lists them under `previewCaptures`

#### Scenario: Skip scopes that cannot be previewed
Verification-ID: scn.uiverification.f86f5df31395

- **WHEN** a preview without selections runs while one scope has no current inventory
- **THEN** that scope is listed as `skipped` with the reason to run `stele ui discover` first, the other scopes are previewed, and naming the skipped scope exits with code `2` before the adapter runs

#### Scenario: Make a preview stale when its inputs change
Verification-ID: scn.uiverification.14dfab8b1532

- **WHEN** a scope's mapping is approved, its inventory changes in a later discovery, or the source carrying its `@presents` anchor changes after a passing preview
- **THEN** the preview is `stale` and not current, and its earlier references stay visible

#### Scenario: Offer a preview in the planning skill
Verification-ID: scn.uiverification.9b56cfd81246

- **WHEN** an agent follows the `stele-plan` skill for a change with UI scopes
- **THEN** the skill tells it to run `stele ui capture --preview` and point the human to the "Preview captures" section before asking for the UI mapping approval, and says that a preview never approves a mapping

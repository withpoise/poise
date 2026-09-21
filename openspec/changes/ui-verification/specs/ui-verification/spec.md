<!-- stele: spec v1 -->
## Purpose

Link a scenario's planned screen states to an exact design source, an implementation surface, and provider-produced capture evidence. Validate that evidence deterministically and present it for review, while keeping it separate from behavioral evidence and human decisions.

## ADDED Requirements

### Requirement: Plan UI artifacts in a separate UI verification plan
Verification-ID: req.uiverification.e6c41d679531

A change MAY contain a `ui-verification-plan.json` file with `schemaVersion: 1` beside its `linkage-plan.json`. The plan SHALL list *UI artifacts*. Each UI artifact describes one planned screen state and has:

- an identity `ui.<capability>.<hash>`;
- the scenario ID it presents;
- an optional list of behavioral evidence IDs from the linkage plan that exercise the same state;
- a design source with a provider, a locator, an optional selector, and a digest `sha256:<64 lowercase hex>`;
- an implementation surface with a kind and an entrypoint;
- an expected interaction state;
- a target, when the scenario's specification declares targets;
- one or more *variants*.

A variant has:

- a key made of lowercase letters, digits, and hyphens that is unique within its artifact;
- optional theme, viewport or device, locale, and data fixture values that override the artifact's defaults;
- one or more capture kinds from `render`, `recording`, `accessibility`, and `interaction`.

A *capture* is one kind of one variant, identified as `<ui-id>.<variant>.<kind>`. Stele SHALL require exactly the listed captures. It SHALL NOT derive further combinations of themes, viewports, locales, fixtures, or states.

A UI artifact SHALL NOT carry a unit, integration, or e2e level. A scenario without a UI artifact SHALL need no UI evidence. A malformed artifact or variant SHALL be reported as `UI_PLAN_INVALID`. A scenario, behavioral evidence ID, or target that the scope does not declare or that does not apply SHALL be reported as `UI_PLAN_UNKNOWN_ID`. An unsupported schema version SHALL be reported as `UI_PLAN_UNSUPPORTED`. All three findings SHALL be errors in both stages.

#### Scenario: Require only the planned variants
Verification-ID: scn.uiverification.fb6ba4142c6a
- **WHEN** a UI artifact lists a `light-wide` variant with a `render` capture and a `dark-compact` variant with `render` and `recording` captures
- **THEN** proposal verification lists exactly those three captures as required, and no capture for any other combination of theme, viewport, or kind

#### Scenario: Reject malformed UI artifacts
Verification-ID: scn.uiverification.fc10ea964edd
- **WHEN** a UI artifact has a duplicate variant key, an unknown capture kind, a `level` field, a design digest that is not `sha256:` followed by 64 lowercase hexadecimal digits, or no variants
- **THEN** verification reports `UI_PLAN_INVALID` naming the artifact and the offending field, and fails

#### Scenario: Reject UI artifacts for unknown identities
Verification-ID: scn.uiverification.50b4054eebcf
- **WHEN** a UI artifact names a scenario that the change does not declare, a behavioral evidence ID that its linkage plan does not list, or a target that does not apply to its scenario
- **THEN** verification reports `UI_PLAN_UNKNOWN_ID` naming the artifact and the unknown value, and fails

#### Scenario: Leave scenarios without UI artifacts untouched
Verification-ID: scn.uiverification.3b955bb096ab
- **WHEN** a change has a UI plan that covers one of its scenarios, and its other scenarios have no UI artifact
- **THEN** verification reports no UI finding for the other scenarios, and their behavioral evidence is verified exactly as without a UI plan

### Requirement: Assign UI artifact identities
Verification-ID: req.uiverification.5e2515722166

The `stele ui ids --change <change>` command SHALL assign an identity to every UI artifact of the change's UI plan that has none, taking `<capability>` from the capability of the artifact's scenario. It SHALL keep every existing identity, including when the artifact's design source, surface, variants, or scenario wording changes. It SHALL preserve the rest of the plan's content and write the plan in canonical form, so a second run changes nothing. With `--check`, it SHALL write nothing and exit with code `1` while an artifact lacks an identity. An identity used by two artifacts SHALL be reported as `UI_PLAN_INVALID`.

#### Scenario: Assign missing identities once
Verification-ID: scn.uiverification.734bf2667c87
- **WHEN** `stele ui ids --change checkout` runs on a UI plan with one artifact that has an identity and one that has none
- **THEN** only the second artifact gains a `ui.checkout.<hash>` identity, the command prints it, and a second run leaves the file byte-identical

#### Scenario: Keep an identity when its design changes
Verification-ID: scn.uiverification.a36895d8d930
- **WHEN** an artifact's design selector and digest are replaced and `stele ui ids` runs again
- **THEN** the artifact keeps its identity

#### Scenario: Check identities without writing
Verification-ID: scn.uiverification.65d3f4dd64f6
- **WHEN** `stele ui ids --change checkout --check` runs while an artifact lacks an identity
- **THEN** the plan is unchanged, the artifact is named, and the command exits with code `1`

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

The Stele distribution SHALL provide the provider-neutral `UiAdapterRequestV1`, `UiAdapterResultV1`, and `UiReviewV1` contracts, their deterministic orchestration, workspace-local `file` reference handling, and the verifier for adapter output. It SHALL NOT contain, depend on, select, or ship a concrete adapter for Figma, Storybook, a browser, an editor, a native application, or any private design tool. A consuming project or separate package SHALL supply a concrete adapter through `ui.capture.command`, and MAY host that adapter in a trusted `stele-ui` host. Stele SHALL treat provider identity, locator, selector, surface kind, and entrypoint as opaque values subject only to the planned validation and safety rules. Public documentation MAY use a Figma locator and node selector to illustrate those opaque fields without implementing or depending on Figma.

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

- `@presents <ui-id>` binds a UI artifact to the declaration that implements its surface.
- `@captures <ui-id>.<variant>.<kind>` binds a capture to the named test or function that produces it.

Both SHALL use the same comment forms and declaration binding as the existing anchors, in every supported language.

In the implementation stage:

- Every approved UI artifact SHALL have at least one `@presents` anchor, or verification reports `UI_SURFACE_MISSING`.
- Every capture of an approved artifact SHALL have a `@captures` anchor, or verification reports `UI_CAPTURE_PRODUCER_MISSING`.
- A `@presents` or `@captures` anchor for an identity the UI plan does not list SHALL be reported as `ANCHOR_UI_UNPLANNED`.

When targets are in use, both anchors SHALL live inside their artifact's target paths.

The anchor families SHALL stay separate:

- A `@presents` anchor SHALL NOT satisfy a requirement's `@implements` rule.
- A `@captures` anchor SHALL NOT satisfy a behavioral evidence entry.
- A `@verifies` anchor that names a UI identity, and a `@presents` or `@captures` anchor that names a requirement, scenario, or behavioral evidence ID, SHALL be reported as `ANCHOR_KIND`.

#### Scenario: Resolve surfaces and producers
Verification-ID: scn.uiverification.c78835670b72
- **WHEN** a TypeScript component declares `@presents ui.checkout.0a1b2c3d4e5f` and a Go test function declares `@captures ui.checkout.0a1b2c3d4e5f.dark-compact.render`
- **THEN** the index and the implementation report list the surface declaration and the producing test with their paths, lines, and selectors under that artifact and capture

#### Scenario: Keep behavioral anchors strict
Verification-ID: scn.uiverification.dd461db9d7aa
- **WHEN** a requirement's only anchor is `@presents`, a scenario's only anchor is `@captures`, and a test declares `@verifies ui.checkout.0a1b2c3d4e5f`
- **THEN** implementation verification still reports the requirement's missing implementation and the scenario's missing evidence, and reports `ANCHOR_KIND` for the `@verifies` anchor

#### Scenario: Report a missing surface or producer
Verification-ID: scn.uiverification.06710551a588
- **WHEN** an approved UI artifact has no `@presents` anchor and one of its captures has no `@captures` anchor
- **THEN** implementation verification reports `UI_SURFACE_MISSING` for the artifact and `UI_CAPTURE_PRODUCER_MISSING` for that capture

#### Scenario: Reject an anchor for an unplanned capture
Verification-ID: scn.uiverification.f56b97fd9e01
- **WHEN** a test declares `@captures` for a variant or kind that its UI artifact does not list
- **THEN** implementation verification reports `ANCHOR_UI_UNPLANNED` with the anchor's path and line

### Requirement: Approve UI mappings explicitly
Verification-ID: req.uiverification.54c3d4cf9e98

A UI artifact SHALL be approved separately from verification-plan entries and human review. An approval record SHALL hold:

- the approver;
- the date;
- `via`, with the value `cli` or `agent-confirmed`;
- optionally the revision;
- a mapping digest.

The mapping digest covers:

- the artifact's scenario ID and whitespace-normalized scenario text;
- the design provider, locator, selector, and digest;
- the surface kind and entrypoint;
- the interaction state and target;
- every variant with its environment values and capture kinds;
- the behavioral evidence IDs.

Both stages SHALL report `UI_MAPPING_UNAPPROVED` for an artifact without an approval, and `UI_MAPPING_APPROVAL_STALE` when the digest no longer matches. Both findings are errors.

The `stele ui approve --change <change>` command SHALL write approval records with the same interaction rules as `stele approve`:

- interactive review in a terminal, showing the scenario, design locator and digest, surface, and variants;
- `--confirmed-in-chat` for a confirmation that a human gave in an agent conversation;
- `--all --yes` without prompts;
- otherwise, it approves nothing and exits with code `2`.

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
- **WHEN** a UI artifact has no approval record
- **THEN** proposal verification reports `UI_MAPPING_UNAPPROVED` naming the artifact, its scenario, and its design locator

#### Scenario: Make an approval stale when the design or mapping changes
Verification-ID: scn.uiverification.e6f8a50f31f4
- **WHEN** an approved artifact's design digest, selector, surface entrypoint, variant list, or scenario wording changes, while another approved artifact's scenario only changes whitespace
- **THEN** verification reports `UI_MAPPING_APPROVAL_STALE` for the first artifact, and the second artifact keeps its approval

#### Scenario: Record a UI approval confirmed in the conversation
Verification-ID: scn.uiverification.abb9fde76845
- **WHEN** `stele ui approve --change checkout --confirmed-in-chat` runs after the human confirmed the shown mappings
- **THEN** every pending or stale artifact gets a record with the approver, date, mapping digest, and `via: agent-confirmed`, the output names each approved artifact, and `linkage-plan.json` is byte-identical

#### Scenario: Never infer a UI approval
Verification-ID: scn.uiverification.cccc8149ecec
- **WHEN** `stele approve --confirmed-in-chat`, `stele ui show`, and `stele ui capture` run, and every capture of a pending artifact matches its expected image
- **THEN** the artifact remains `UI_MAPPING_UNAPPROVED`

#### Scenario: Refuse silent UI approval
Verification-ID: scn.uiverification.1f0f00472cd6
- **WHEN** `stele ui approve` runs without an interactive terminal and without `--confirmed-in-chat` or `--all --yes`
- **THEN** it approves nothing, exits with code `2`, and explains how to confirm

### Requirement: Run UI adapters through the core capture service
Verification-ID: req.uiverification.60bc8df8a692

Open Stele SHALL implement one core capture service that accepts a change or specification scope, optional selections of UI artifact identities or capture identities, and an expected snapshot digest. The `stele ui capture` command and trusted review hosts SHALL use this same service. It SHALL run the capture command declared in the `ui.capture.command` argument list of `stele.config.json` without a shell, from the project root. It SHALL pass the path of a canonical `UiAdapterRequestV1` file that lists:

- each selected capture with its artifact, scenario, target, and design source;
- the surface kind and entrypoint;
- the variant environment;
- the expected interaction state;
- the current implementation input digest and revision;
- the output directory under `artifacts/ui/`.

The external adapter MAY fetch authenticated provider resources, resolve design selectors, drive the implementation surface, render the planned state, compare expected and actual output, and create diffs, accessibility results, interaction results, or recordings. It SHALL write a canonical `UiAdapterResultV1` manifest. It SHALL NOT approve mappings, mutate plans, record human review, or determine Stele verdicts.

The core service SHALL validate that manifest, merge its entries into the stored UI results without discarding unselected entries, derive Stele states, and return a refreshed `UiReviewV1`. A trusted review host SHALL expose only a capability-gated selection and expected-digest action to browser code. Browser code SHALL NOT receive the command, provider credentials, or unrestricted resource access.

Stele SHALL record every selected capture as `unavailable`, with a reason, in each of these cases:

- no capture command is configured;
- the command cannot be started;
- the command exits with code `3`, the reserved provider-unavailable code;
- the command writes no manifest.

The command SHALL then exit with code `1`. An unknown selection SHALL exit with code `2` before running anything. `stele ui capture` SHALL NOT run behavioral tests or change behavioral evidence, and `stele test` SHALL NOT run captures.

#### Scenario: Capture the selected variants
Verification-ID: scn.uiverification.cc1fe22b46de
- **WHEN** `stele ui capture --change checkout ui.checkout.0a1b2c3d4e5f` runs with a configured provider
- **THEN** the provider runs once with a request that lists exactly that artifact's planned captures and their environments, and the validated results are stored under `artifacts/ui/`

#### Scenario: Record an unavailable provider explicitly
Verification-ID: scn.uiverification.6ee91cb91d35
- **WHEN** `stele ui capture` runs with no configured capture command, or with a command that exits with code `3`
- **THEN** every selected capture is stored as `unavailable` with the reason, behavioral evidence is unchanged, and the command exits with code `1`

#### Scenario: Keep behavioral and capture runs apart
Verification-ID: scn.uiverification.898e48211b89
- **WHEN** `stele test --change checkout` runs in a change with a UI plan
- **THEN** no capture command runs and the stored UI results are unchanged

#### Scenario: Use the same adapter contract from a review host
Verification-ID: scn.uiverification.8fe6d5131dad
- **WHEN** a trusted review host requests a selected capture with the current snapshot digest
- **THEN** the core service writes the same `UiAdapterRequestV1` as the CLI, runs the configured adapter, validates `UiAdapterResultV1`, and returns a refreshed `UiReviewV1`, while browser code receives no adapter command or credential

### Requirement: Validate provider result manifests
Verification-ID: req.uiverification.5f8895fc9d58

A result manifest SHALL be canonical JSON with `schemaVersion: 1` that names its provider and provider version. Each entry SHALL hold:

- a capture identity;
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
  - the environment differs from the planned variant, which SHALL be reported as `UI_RESULT_ENVIRONMENT_MISMATCH`;
  - a local reference's bytes do not match its digest.
- **`stale`** when:
  - the input digest of the artifact's `@presents` and `@captures` sources no longer matches the manifest;
  - the artifact's mapping digest changed since the capture.
- **`unavailable`** when the provider reported the capture as unavailable.
- **`not-run`** when no result exists.

A manifest entry for an unplanned capture SHALL be reported as `UI_PLAN_UNKNOWN_ID`. A media type outside `image/png`, `image/jpeg`, `image/webp`, `video/mp4`, `video/webm`, and `application/json` SHALL be reported as `UI_MEDIA_INVALID`. So SHALL a size, dimension, or duration beyond the `ui.limits` of `stele.config.json` or their defaults, or an entry without the references its kind requires.

#### Scenario: Accept a current matching capture
Verification-ID: scn.uiverification.4237e73a75e7
- **WHEN** a manifest entry is `matched`, reports the planned design digest, the current input digest, and the planned environment, and references local files whose bytes match their digests
- **THEN** the capture is `passed` and the report lists its expected and actual references

#### Scenario: Fail a capture that reports a visual difference
Verification-ID: scn.uiverification.a7d95d88facb
- **WHEN** the provider reports a capture as `mismatched` with a diff image
- **THEN** the capture is `failed`, `UI_RESULT_MISMATCHED` names the capture and the diff reference, and the scenario's behavioral execution outcome is unchanged

#### Scenario: Reject a capture of the wrong design or environment
Verification-ID: scn.uiverification.e0692d81fce1
- **WHEN** a `matched` entry reports a design digest other than the planned one, or a `light` theme for a variant planned as `dark`
- **THEN** the capture is `failed` with `UI_RESULT_DESIGN_MISMATCH` or `UI_RESULT_ENVIRONMENT_MISMATCH` respectively

#### Scenario: Mark captures stale after the implementation changes
Verification-ID: scn.uiverification.0e6d07325fcc
- **WHEN** a capture passed and the source file carrying its artifact's `@presents` anchor changes afterwards
- **THEN** the capture is `stale`, and its earlier result and references remain visible

#### Scenario: Bound media metadata
Verification-ID: scn.uiverification.40f66954c8fc
- **WHEN** a recording reference exceeds the configured duration or byte limit, uses the media type `text/html`, or a `recording` capture has no recording reference
- **THEN** verification reports `UI_MEDIA_INVALID` for that capture and does not accept it

### Requirement: Present UI verification for review
Verification-ID: req.uiverification.f90c05a7d12f

The `stele ui show` command SHALL print a UI review view for a change or the current specifications. It SHALL accept `--phase plan` or `--phase implementation`, defaulting to `implementation`, and an optional artifact, scenario, or requirement selection. With `--json` it SHALL print canonical JSON with `schemaVersion: 1`, the `UiReviewV1` contract that review surfaces consume.

- **Plan phase:** For each artifact, the view SHALL show:
  - its scenario title and ID;
  - its design provider, locator, selector, and digest;
  - a local preview reference when the plan has one;
  - its surface, state, target, and variants;
  - its mapping approval state.
  
  It SHALL NOT include capture results.
- **Implementation phase:** The view SHALL add:
  - each `@presents` location as a workspace-relative path and line;
  - for each capture, its state, its expected, actual, diff, and recording references, its revision, and its currentness;
  - the linked behavioral evidence IDs with their own execution state, shown separately.

Remote locators SHALL be shown as text and never fetched. Human output SHALL present the same facts in plain text with openable workspace-relative paths, one line per capture, and an explicit line for each unavailable provider. The output SHALL be deterministic. An invalid selection SHALL exit with code `2`.

A trusted review host MAY expose the core capture service as a capability-gated action. It SHALL require selected artifact or capture identities and the expected snapshot digest, refuse a stale digest before invoking an adapter, and return a refreshed `UiReviewV1`. The renderer SHALL NOT fetch design resources or media directly except through the host's contained media-serving boundary.

#### Scenario: Show the intended screen at plan review
Verification-ID: scn.uiverification.874ae9d7b5a9
- **WHEN** `stele ui show --change checkout --phase plan --json` runs on a UI plan with one pending artifact
- **THEN** the view lists the artifact's scenario, design provider, locator, selector, digest, preview reference, variants, and `pending` mapping approval, and contains no capture result

#### Scenario: Show current evidence at implementation review
Verification-ID: scn.uiverification.d73c6a50648b
- **WHEN** `stele ui show --change checkout --phase implementation` runs after a capture passed and another reported a mismatch
- **THEN** the view lists the surface location, both captures with their states and actual, diff, and recording references, and the linked behavioral evidence with its separate execution state

#### Scenario: Keep terminal output useful without a UI
Verification-ID: scn.uiverification.c03835575954
- **WHEN** `stele ui show --change checkout` runs in a plain terminal with one capture unavailable
- **THEN** each capture appears on one line with its state and workspace-relative references, and the unavailable provider and its reason are named

### Requirement: Keep projects without a UI plan unchanged
Verification-ID: req.uiverification.d83dfb69168a

A scope without a `ui-verification-plan.json` SHALL behave as before this change. Its `stele verify`, `stele validate`, `stele index`, and `stele test` output SHALL be byte-identical apart from the verifier version string, it needs no `ui` configuration, and `stele ui show` and `stele ui capture` SHALL report that the scope has no UI plan and exit with code `0`. A UI plan SHALL NOT change the format, validation, or approval digests of `linkage-plan.json` v1 or v2. When a change is archived, its UI plan SHALL move with its other planning artifacts and SHALL be read in the current-specifications scope the same way `linkage-plan.json` is.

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

- tell the agent to add UI artifacts only for scenarios whose appearance is part of the behavior;
- tell the agent to list only the variants that carry distinct risk;
- tell the agent to run `stele ui ids` instead of writing identities;
- explain that a capture never replaces behavioral evidence;
- describe asking for UI mapping approval separately from level approval, and running `stele ui approve --confirmed-in-chat` only after an explicit yes.

#### Scenario: Install UI planning guidance
Verification-ID: scn.uiverification.02baa6bd8b1e
- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill contains the UI verification section with the variant rule, the identity command, the separation from behavioral evidence, and the separate UI approval step

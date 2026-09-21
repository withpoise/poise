## Why

Stele can link a requirement to code and a scenario to tests, but it cannot link an approved UI flow, surface family, or component collection to the plan, or show that the implementation still matches it. Reviewers see designs, behavioral OpenSpec scenarios, and rendered results in CI logs, with nothing that ties them together, says which inventory is current, or keeps "looks right" separate from "behaves right". Modeling every screen, checkpoint, and component as its own OpenSpec scenario would make specifications unreadable. The review surfaces now being planned (`editor-review-experience`, `mcp-review-interface`) need a deterministic, provider-neutral UI contract that works at a higher level and can still drill into detailed evidence.

## What Changes

- **UI verification plan.** A new, optional `ui-verification-plan.json` (`schemaVersion: 1`) beside `linkage-plan.json` in a change. Each entry is a high-level *UI verification scope*: a stable `ui.<capability>.<hash>` identity whose kind is `flow`, `surface-set`, or `component-set`. It links:
  - one or more relevant requirements or scenarios, and optionally behavioral evidence IDs;
  - an exact design collection or flow source: provider, locator, selector, and digest;
  - an implementation or runner entrypoint;
  - a target, when the project uses targets;
  - an explicit list of *variants*, each with its theme, viewport or device, locale, and data fixture. The discovered inventory selects the capture kinds required for each member and variant.
  
  Only listed variants are required, so no Cartesian product arises. One OpenSpec scenario can cover an entire flow with several screens; a component-set can cover a catalog without one WHEN/THEN per component. `linkage-plan.json` v2 is unchanged.
- **Adapter-expanded inventory.** `stele ui discover` asks the configured adapter to expand each scope into a canonical `UiAdapterInventoryV1`: a flow becomes ordered checkpoints, a surface-set becomes screens or states, and a component-set becomes components or stories. Members have stable keys and source digests. Approval stores the reviewed canonical inventory under the change's `ui-inventories/` directory and binds its digest. Adding, removing, reordering, or materially changing a member makes approval and previous results stale without requiring a new OpenSpec scenario.
- **Repeatable synchronization.** Discovery is also the refresh operation. A trusted host may invoke it after a local file change, a provider webhook, a manual refresh, or a polling interval. Every run fetches or reads the latest provider resource through the external adapter, stores the current inventory under `artifacts/ui/inventories/`, and compares it with the approved inventory snapshot. The review contract reports member-level additions, removals, moves, and changes. Stele owns the comparison; provider-specific watching and fetching stay in adapters or trusted hosts. Ordinary `verify`, `validate`, and `ui show` remain offline and never trigger a refresh.
- **Evidence kind separate from level.** UI captures have a *kind*: `render`, `recording`, `accessibility`, or `interaction`. They have no unit, integration, or e2e level. A capture never satisfies a behavioral evidence entry, and a behavioral test never satisfies a capture.
- **Identities.** `stele ui ids --change <change>` assigns missing UI scope identities. Nobody writes these identities by hand. Detailed member identities are derived from the approved adapter inventory.
- **Anchors.**
  - `@presents <ui-id>` marks the implementation surface, catalog, or flow declaration.
  - `@captures <ui-id>` marks the suite or function that drives the scope.
  
  Neither anchor counts as `@implements` or `@verifies`, and mixing identity kinds between the anchor families is an error.
- **Provider-neutral capture and results.**
  - Open Stele owns the versioned `UiAdapterRequestV1`, `UiAdapterInventoryV1`, `UiAdapterResultV1`, and `UiReviewV1` contracts plus the orchestration that discovers inventory, selects captures, computes digests, invokes an adapter, validates its output, stores results, and derives verdicts.
  - `stele ui capture` and trusted review hosts use that same core service; the private UI does not reimplement verification logic.
  - A project-configured external adapter may fetch provider resources, resolve selectors, drive the implementation surface, render states, compare expected and actual output, and write a versioned result manifest.
  - Stele validates the manifest: identities, target applicability, design digest, implementation input digest and revision, capture environment, expected, actual, diff, and recording references, bounded media metadata, and currentness.
  - Stele ships no design-tool, browser, editor, or native-app adapter. Public documentation may use Figma locators as an example of the opaque contract; concrete integrations live in separate packages or project-owned commands and can be hosted by `stele-ui`.
  
  Stele never compares pixels itself.
- **Safety.**
  - Local references are contained in the workspace.
  - Remote locators must match allowlisted providers and URL prefixes, and cannot carry credentials, tokens, or query secrets.
  - Media metadata is bounded.
  - Ordinary verification never fetches remote content.
  - Generated current, diff, and recording files live under the ignored `artifacts/ui/` directory.
  - A committed baseline is allowed only when the consuming project's plan chooses that policy.
- **Separate approval.**
  - `stele ui approve` records explicit human approval of each UI mapping and its discovered inventory. It supports `--confirmed-in-chat` and never approves silently.
  - Any change to the design source, its digest, the entrypoint, the variants, the linked behavior, or the discovered inventory makes that approval stale.
  - Opening a design, accepting a baseline, a matching render, verification-plan approval, and implementation review never create or imply one another.
- **Verdicts and explicit unavailability.**
  - When a scope has a UI plan, reports gain a separate `ui` verdict: `pass`, `fail`, `stale`, `unavailable`, or `not-run`.
  - An unavailable provider or an absent result makes the overall verdict `incomplete`, never silently passing and never failing unrelated scenarios.
  - Scopes without a UI plan produce byte-identical output.
- **Review integration.**
  - `stele ui show [--phase plan|implementation] [--json]` prints a versioned `UiReviewV1` view.
  - At plan review it shows the intended scope: linked behavior, design source, variants, inventory members and delta, and mapping approval.
  - At implementation review it shows the linked current render, diff, and recording, their state, and the `@presents` location that opens the implementation surface.
  - Plain terminal output lists the same facts with openable paths.
  - A trusted review host can refresh discovery or request a capture through core actions and receive a refreshed `UiReviewV1`; browser code never runs adapter commands or receives adapter credentials.
  - The review snapshot planned in `mcp-review-interface` consumes this contract when present.
- **Guidance and docs.** The `stele-plan` skill gains a UI planning section. The verification-evidence concept page and new reference pages describe the plan, anchors, manifest, and safety rules.

## Capabilities

### New Capabilities

- `ui-verification`: the UI verification plan and its identities, design source and media reference safety, `@presents` and `@captures` anchors, UI mapping approval, provider-neutral capture and result-manifest validation, the separate UI verdict with explicit unavailability, review and terminal presentation, and compatibility for projects without a UI plan.

### Modified Capabilities

- `verify`: the verdict requirement adds a `ui` verdict when the scope has a UI plan, folds it into `overall`, and keeps reports without a UI plan unchanged.

## Impact

- `internal/stele`:
  - new UI plan model, validation, and identity assignment;
  - reference safety and a digest helper;
  - anchor scanning for two new tags in the TypeScript and Go scanners;
  - UI approval;
  - the adapter command runner, inventory comparator, and manifest validator;
  - the UI verdict in the report;
  - the `stele ui` command group.
  
  `cmd/stele/main.go` stays a composition root.
- `stele.config.json` gains an optional `ui` object: design providers, allowed URL prefixes, the adapter command, and media bounds. Without it, projects behave as today.
- Tests:
  - co-located unit tests;
  - integration tests against a small synthetic adapter in `testdata`;
  - one installed-package e2e journey.
  
  No proprietary design tool or browser is required.
- Documentation: verification evidence, the CLI reference, the diagnostics catalogue, a new UI verification guide, and the changelog. Private design context informs the scope but is not copied.
- Concrete design-tool integrations are explicitly deferred. This change documents only the external-adapter protocol, illustrates it with provider-neutral and Figma-shaped examples, and proves it with a synthetic harness.
- Order: verification targets are validated through the `verification-targets` applicability rules when that change has landed. The review snapshot integration lands with or after `mcp-review-interface`. Neither blocks the core plan, anchors, manifest, or CLI.

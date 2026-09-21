## Why

Stele can link a requirement to code and a scenario to tests, but it cannot link a specific approved screen or state to the plan, or show that the implementation still matches it. Reviewers see the intended screen in a design tool, the behavior in OpenSpec, and the rendered result in CI logs, with nothing that ties them together, says which one is current, or keeps "looks right" separate from "behaves right". The review surfaces now being planned (`editor-review-experience`, `mcp-review-interface`) need a deterministic, provider-neutral UI contract before they can show the intended screen at plan review and the current render, diff, or recording at implementation review.

## What Changes

- **UI verification plan.** A new, optional `ui-verification-plan.json` (`schemaVersion: 1`) beside `linkage-plan.json` in a change. Each entry is a *UI artifact*: a stable `ui.<capability>.<hash>` identity for one planned screen state. It links:
  - a scenario, and optionally the behavioral evidence IDs that exercise the same state;
  - an exact design source: provider, locator, selector, and digest;
  - an implementation surface kind and entrypoint;
  - a target, when the project uses targets;
  - an expected interaction state;
  - an explicit list of *variants*, each with its theme, viewport or device, locale, data fixture, and the capture kinds it requires.
  
  Only listed variants are required, so no Cartesian product arises. `linkage-plan.json` v2 is unchanged.
- **Evidence kind separate from level.** UI captures have a *kind*: `render`, `recording`, `accessibility`, or `interaction`. They have no unit, integration, or e2e level. A capture never satisfies a behavioral evidence entry, and a behavioral test never satisfies a capture.
- **Identities.** `stele ui ids --change <change>` assigns missing UI artifact identities. Nobody writes these identities by hand.
- **Anchors.**
  - `@presents <ui-id>` marks the implementation surface declaration.
  - `@captures <ui-id>.<variant>.<kind>` marks the named test or function that produces a capture.
  
  Neither anchor counts as `@implements` or `@verifies`, and mixing identity kinds between the anchor families is an error.
- **Provider-neutral capture and results.**
  - Open Stele owns the versioned `UiAdapterRequestV1`, `UiAdapterResultV1`, and `UiReviewV1` contracts plus the orchestration that selects captures, computes digests, invokes an adapter, validates its output, stores results, and derives verdicts.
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
  - `stele ui approve` records explicit human approval of each UI mapping and its design digest. It supports `--confirmed-in-chat` and never approves silently.
  - Any change to the design source, its digest, the surface, the variants, or the scenario wording makes that approval stale.
  - Opening a design, accepting a baseline, a matching render, verification-plan approval, and implementation review never create or imply one another.
- **Verdicts and explicit unavailability.**
  - When a scope has a UI plan, reports gain a separate `ui` verdict: `pass`, `fail`, `stale`, `unavailable`, or `not-run`.
  - An unavailable provider or an absent result makes the overall verdict `incomplete`, never silently passing and never failing unrelated scenarios.
  - Scopes without a UI plan produce byte-identical output.
- **Review integration.**
  - `stele ui show [--phase plan|implementation] [--json]` prints a versioned `UiReviewV1` view.
  - At plan review it shows the intended screen: design locator, digest, local preview, variants, and mapping approval.
  - At implementation review it shows the linked current render, diff, and recording, their state, and the `@presents` location that opens the implementation surface.
  - Plain terminal output lists the same facts with openable paths.
  - A trusted review host can request a capture through the core action and receive a refreshed `UiReviewV1`; browser code never runs adapter commands or receives adapter credentials.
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
  - the capture command runner and manifest validator;
  - the UI verdict in the report;
  - the `stele ui` command group.
  
  `cmd/stele/main.go` stays a composition root.
- `stele.config.json` gains an optional `ui` object: design providers, allowed URL prefixes, the capture command, and media bounds. Without it, projects behave as today.
- Tests:
  - co-located unit tests;
  - integration tests against a small synthetic capture provider in `testdata`;
  - one installed-package e2e journey.
  
  No proprietary design tool or browser is required.
- Documentation: verification evidence, the CLI reference, the diagnostics catalogue, a new UI verification guide, and the changelog. Private design context informs the scope but is not copied.
- Concrete design-tool integrations are explicitly deferred. This change documents only the external-adapter protocol, illustrates it with provider-neutral and Figma-shaped examples, and proves it with a synthetic harness.
- Order: verification targets are validated through the `verification-targets` applicability rules when that change has landed. The review snapshot integration lands with or after `mcp-review-interface`. Neither blocks the core plan, anchors, manifest, or CLI.

## Why

Stele can navigate from a requirement to every implementation location, but a reviewer sees an unordered list and must reconstruct the implementation path alone. Optional ordered, described anchors can expose a readable code flow without moving implementation detail into OpenSpec or treating that narrative as proof of correctness.

## What Changes

- Extend `@implements` with an optional positive step suffix and optional plain-text description, for example `@implements req.checkout.123456789abc.2 Reserve inventory`.
- Keep the requirement ID canonical: `.2` is ordering metadata, not a new requirement or verification identity.
- Group all implementation anchors of a requirement into an ordered flow. Several declarations may share one step, and one declaration may carry anchors for several requirements without an identity collision.
- Preserve unnumbered `@implements` anchors as compatible, unordered implementation locations.
- Preserve `@verifies` evidence identity syntax while allowing optional descriptive text after it. A single named test may carry several evidence anchors, runs once, and records its outcome for every linked evidence entry; several tests may still contribute to one evidence entry.
- Expose order and descriptions deterministically through the link index and language server without making gaps, repeated step numbers, or prose differences fail behavioral verification.

## Capabilities

### New Capabilities

- `implementation-flow`: Defines ordered and described implementation anchors, grouping, collision behavior, compatibility, and their non-normative relationship to behavioral verification.

### Modified Capabilities

- `ts-anchors`: Parse optional implementation-step suffixes and descriptions from TypeScript comments while preserving declaration binding.
- `go-support`: Parse the same optional anchor metadata from Go comments while preserving declaration binding.
- `link-index`: Export ordered implementation flows and anchor descriptions deterministically.
- `language-server`: Present the ordered implementation flow and descriptions when reviewing and navigating a requirement.
- `execution`: Make the existing shared-test behavior explicit: a named test with several evidence anchors runs once and supplies the same outcome to every linked entry.

## Impact

- Changes the public comment grammar and the JSON link-index schema additively.
- Extends `Anchor`, index, report, and LSP presentation models while keeping existing anchors valid.
- Requires matching scanner tests for TypeScript and Go, index/LSP tests, shared-test execution coverage, CLI compatibility evidence, and documentation updates.
- Does not add implementation steps to OpenSpec, require numbered anchors, or change whether behavioral evidence passes.

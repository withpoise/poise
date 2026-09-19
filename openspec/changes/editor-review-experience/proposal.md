## Why

Stele's language server exposes correct traceability and execution data, but its editor presentation makes review harder than it needs to be: every heading says "Run all", stable IDs dominate the source, and linked code and tests are only locations rather than readable evidence. Editors need a structured, focused review contract that keeps Stele as the authority while allowing a human-friendly specification view.

## What Changes

- Replace generic heading run labels with scope-specific actions for a specification, requirement, scenario, and test anchor, and omit redundant evidence-level actions.
- Add a versioned, on-demand `stele/review` request for one requirement or scenario, including readable specification content, status, linked locations, bounded source excerpts, and exact server-owned run targets.
- Preserve unresolved and planned evidence in the review response and distinguish excerpts read from unsaved documents from saved execution results.
- Advertise review support through the existing experimental Stele capability while keeping `stele/index` byte-compatible.
- Keep hover concise enough for quick inspection while leaving complete linked evidence to the review surface.
- Document compatibility for old clients and clients that do not implement a review surface.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `language-server`: provide contextual run actions and an editor-neutral structured review request with bounded implementation and test excerpts.

## Impact

- Language-server protocol types, initialization capabilities, request routing, CodeLens generation, hover presentation, and project snapshot handling.
- New review-model and excerpt tests plus an installed-executable protocol check.
- Editor integration and CLI reference documentation.
- Existing clients remain compatible because the new request and capability advertisement are additive and `stele/index` remains unchanged.

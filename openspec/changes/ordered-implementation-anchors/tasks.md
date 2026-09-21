## 1. Anchor grammar and model

- [x] 1.1 Extend `Anchor` and resolved link/index location types with optional implementation step and description fields, plus an internal invalid-flow record, and verify focused model and JSON omission tests pass.
- [x] 1.2 Replace the shared behavioral-anchor regex path with separate `@implements` and `@verifies` token parsing, preserving canonical identities and evidence ordinals, and verify the grammar table in `internal/stele/anchors_test.go` covers valid, legacy, described, and invalid suffixes.
- [x] 1.3 Propagate the grammar through TypeScript comment scanning and declaration binding, and verify stacked anchors bind together while strings and template literals remain ignored in `internal/stele/anchors_test.go`.
- [x] 1.4 Propagate step and description metadata through Go comment groups and test-function binding, and verify `internal/stele/goanchors_test.go` covers stacked implementations and described evidence anchors.
- [x] 1.5 Add the `ANCHOR_FLOW_INVALID` catalogue entry and exclude malformed flow anchors from linkage, navigation, test grouping, and index relationships; verify validation reports every invalid source location without satisfying a requirement.

## 2. Deterministic implementation flows

- [x] 2.1 Carry optional metadata from physical anchors into resolved links and index anchor locations, and verify empty metadata is omitted from JSON.
- [x] 2.2 Add the pure implementation-flow composer and optional `IndexRequirement.implementationFlow`, grouping numbered contributors, retaining described unnumbered contributors, and verifying numeric step order plus deterministic contributor order in `internal/stele/index_test.go`.
- [x] 2.3 Preserve every physical implementation location while collapsing exact duplicates only inside the derived flow, and verify one declaration can contribute to several requirements without collisions.
- [x] 2.4 Add the legacy index regression fixture and verify `tests/cli.test.mts` observes byte-identical public JSON apart from the version string when no new syntax is present.

## 3. Execution semantics

- [x] 3.1 Keep exact path-and-selector grouping independent of descriptions, and verify a named test with described anchors for several scenarios executes once and fans its result out to every evidence entry.
- [x] 3.2 Preserve execution of every distinct named test linked to one evidence ID and worst-outcome aggregation, and verify one failure makes the evidence entry and scenario fail.
- [x] 3.3 Verify numbered steps and descriptions never create identities, approvals, selections, or successful evidence, including the missing-test case in `internal/stele/verify_test.go`.

## 4. Language server presentation

- [x] 4.1 Render an `Implementation flow` section in requirement hover cards with ordered steps, grouped contributors, descriptions, selectors, and workspace-relative locations; verify complete output in `internal/stele/lsp_hover_test.go`.
- [x] 4.2 Render optional step and description on implementation-anchor hovers while retaining the linked requirement text, and verify the exact hover response in process.
- [x] 4.3 Keep definitions and references based on physical anchors, and verify every contributor location is returned once in the existing deterministic order.

## 5. Documentation and traceability

- [x] 5.1 Document numbered and described anchor syntax, advisory flow semantics, invalid suffixes, and compatibility in `README.md`, `docs/reference/architecture.md`, `docs/reference/cli.md`, and `docs/reference/link-index.md`; verify `npm run docs:build` succeeds.
- [x] 5.2 Add `@implements` anchors for every requirement and `@verifies` anchors for all 22 planned evidence entries as their implementation and tests land; verify `stele verify --stage implementation --change ordered-implementation-anchors` reports no missing or dangling links.
- [x] 5.3 Run focused Go and CLI tests during each section, then run `npm run verify` and confirm the pinned lint, formatting, vet, race, 100% core coverage, native build, CLI, package smoke test, and Stele self-verification gates all pass.

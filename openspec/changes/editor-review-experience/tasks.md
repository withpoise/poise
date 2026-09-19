## 1. Review protocol

- [ ] 1.1 Add schema-version-1 review request and response protocol types plus parameter validation, and verify focused protocol unit tests reject malformed roots, IDs, scopes, and schema versions
- [ ] 1.2 Advertise `stele/review` with `stele/index` in the experimental initialization capability and route the request, and verify the in-process server test observes both advertised methods
- [ ] 1.3 Preserve the byte-for-byte `stele/index` response contract and verify the existing index and LSP regression suites pass unchanged

## 2. Review model and excerpts

- [ ] 2.1 Implement the pure requirement and scenario review composer over `Index`, including status, scope, parent relationships, evidence, and exact run targets, and verify the planned scenario and requirement review unit evidence passes
- [ ] 2.2 Implement project-contained excerpt resolution over the current file snapshot, excluding anchor comments and reporting language, range, focus, modification, and truncation, and verify the planned excerpt and 24-line bound unit evidence passes
- [ ] 2.3 Preserve unresolved, planned, unreadable, binary, and outside-root entries with safe availability states, and verify the planned unavailable-evidence unit table exposes no outside-project bytes
- [ ] 2.4 Connect open-document overlays to review excerpts while retaining saved execution state, and verify the planned LSP integration evidence passes with an unsaved edit
- [ ] 2.5 Implement optional-scope filtering and deterministic multi-scope ordering, and verify the planned current-and-change scope evidence passes

## 3. Contextual CodeLens

- [ ] 3.1 Split specification, requirement, scenario, and anchor lens generation and add the scope-specific labels and targets, and verify the planned placement, naming, aggregation, test-anchor, summary, and show-specification unit evidence passes
- [ ] 3.2 Suppress evidence-level actions for a single level and retain them for multiple distinct levels, and verify the planned single-level and multi-level unit evidence passes

## 4. Installed contract and documentation

- [ ] 4.1 Add an installed-executable stdio test for capability advertisement, schema-v1 review, and unchanged index output, and verify the planned protocol integration evidence passes against the built package
- [ ] 4.2 Document the review request, response fields, bounds, unsaved-versus-saved behavior, contextual CodeLens hierarchy, and compatibility fallback, and verify `npm run docs:build` succeeds

## 5. Change verification

- [ ] 5.1 Run formatting and focused Go tests for review and CodeLens behavior and verify all planned evidence anchors resolve
- [ ] 5.2 Run `npm run verify` and `stele verify --stage implementation --change editor-review-experience`, and verify the complete repository gate passes before review

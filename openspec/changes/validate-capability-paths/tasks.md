## 1. Confirm the external validation boundary

- [x] 1.1 Inspect pinned OpenSpec 1.13.0 capability selection and add real-tool coverage for nested capability IDs, selected malformed specs, unselected malformed specs, and multiple failures; verify with the focused scope tests using `-timeout=30m`.

## 2. Resolve and carry paths

- [x] 2.1 Extract shared path normalization/matching into `spec_path.go` while preserving review wrappers; verify trailing slashes, exact/absolute files, traversal, segment boundaries, and existing review-folder tests.
- [x] 2.2 Register a dedicated repeatable validate path list and reject unsupported/empty/unknown selections before routing or output writes; verify parser and stage/writer-spy cases, including valid-plus-invalid paths.
- [x] 2.3 Carry deterministic resolved paths/files in `verificationScope` and filter `openSpecBackend.SpecFiles`; verify parent/nested folders, union/deduplication, and identical scope handoff through every gate stage.
- [x] 2.4 Implement the proven selected-capability OpenSpec invocation and aggregate failures; verify selected and no-path integration cases.

## 3. Isolate findings and preserve evidence

- [x] 3.1 Restrict combined archived evidence to selected behavior while preserving wording/order winner rules and global declarations; verify selected archive fixtures and existing current-specification scope tests.
- [x] 3.2 Attribute retired identities and other capability findings, keeping fatal shared-input and unattributable integrity failures; verify selected/unselected retired-anchor and broken shared-input cases.
- [x] 3.3 Apply selection to relevant UI behavior and source diagnostics while keeping cross-capability references readable; verify unrelated failures, shared UI scopes, and selected external-reference cases.
- [x] 3.4 Extend runner targeted/merge handling for paths; verify successive selections preserve executions and input sets, unrelated failures do not affect the scoped verdict, shared tests execute once, targets intersect, and reuse/force behavior remains correct.

## 4. Report and document

- [x] 4.1 Add deterministic path labels and valid rerun guidance to human reports and Markdown/step summaries; verify fixed-input report/summary tests, target labels, and unchanged machine schemas and no-path output.
- [x] 4.2 Document path repeatability, recursion, exact/absolute forms, supported combinations, examples, and exit code 2 in CLI help and `docs/reference/cli.md`; verify help assertions and `npm run docs:build`.

## 5. Complete implementation verification

- [x] 5.1 Add `@implements` and `@verifies` anchors for this change and run focused Go tests with `-timeout=30m`; verify every approved evidence entry has independently selectable evidence and all focused tests pass.
- [ ] 5.2 Run `npm run verify`, `npm run docs:build`, `npm run verify:self`, and `npm run check:changes`; verify the required repository gates pass.
- [x] 5.3 Run `npm run stele -- check --change validate-capability-paths` and present the completed implementation for review; verify the change gate passes before considering archive under CONTRIBUTING.md.

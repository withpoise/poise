## 1. Approval

- [x] 1.1 Confirm the verification levels with the human (`stele approve --change markdown-tables --show`), and verify the proposal check reports no `PLAN_UNAPPROVED`

## 2. Declarations

- [x] 2.1 Add the lexical table detector, declare `plan.markdownVersion` `1` or `2` in `review_plan.go`, and add an optional top-level `markdownVersion` to implementation-phase review snapshots and `ProjectSnapshotV1` (from the complete snapshot, on every page); verify with `review_plan_test.go`, `review_test.go`, and `project_folders_test.go`
- [x] 2.2 Keep `AdvisoryV1` at version 1 and update the doc comments in `advisory.go` and `project_folders.go`; verify with `advisory_test.go`

## 3. Fixtures

- [x] 3.1 Add a table with alignment, an escaped pipe in a code span, a short row, and a header without a delimiter row to the checkout fixture's design, regenerate the review and project snapshot fixtures, and verify that implementation-phase recordings stay byte-identical with `npm run test:node`

## 4. Documentation

- [x] 4.1 Define restricted Markdown versions 1 and 2 in the MCP review guide, declare the version in the project snapshot reference, keep the advisory reference at version 1, and add the change to `CHANGELOG.md`; verify with `npm run docs:build`

## 5. Verification

- [x] 5.1 Add the planned tests with `@verifies` anchors and `@implements` anchors, then run `npm run verify` and `stele check --change markdown-tables` until green

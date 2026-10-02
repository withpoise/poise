## 1. Approval

- [ ] 1.1 Confirm the verification levels with the human (`stele approve --change folder-change-status --show`), and verify the proposal check reports no `PLAN_UNAPPROVED`

## 2. Folder changes

- [ ] 2.1 Give each `ProjectFolder` its `changes` from the composed changes' capabilities and stages, on every page; verify with `project_folders_test.go`
- [ ] 2.2 Regenerate the canonical project snapshot fixtures and verify that only folders a fixture change declares gain `changes`

## 3. Folder selection

- [ ] 3.1 Accept a capability folder in `validatedReviewPath`, mark the selection, and filter the plan, implementation, and attention composers with one `coversPath` helper; verify with `review_test.go`
- [ ] 3.2 Verify that `stele review --path` and the host's `api/snapshot` with `change` or `specs` accept a folder with and without a trailing slash, with `review_host_workspace_test.go`

## 4. Documentation

- [ ] 4.1 Document `folders[].changes` in the project snapshot reference, folder selection in the CLI reference and MCP review guide, and the change in `CHANGELOG.md`; verify with `npm run docs:build`

## 5. Verification

- [ ] 5.1 Add the planned tests with `@verifies` anchors and `@implements` anchors on the implementation, then run `npm run verify` and `stele check --change folder-change-status` until green

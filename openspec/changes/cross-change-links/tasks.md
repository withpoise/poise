## 1. Approval

- [ ] 1.1 Confirm the verification levels with the human (`stele approve --change cross-change-links --show`), and verify the proposal check reports no `PLAN_UNAPPROVED`

## 2. Resolution and the dependency graph

- [ ] 2.1 Build the change dependency graph (`speclinks_changes.go`): one parse of every active change's declared IDs, removed current IDs, links, and `## Depends on` entries; edges, archived-change recognition, and strongly connected components; verify with `speclinks_changes_test.go`
- [ ] 2.2 Add the third resolution layer to `linkResolver`, `SPEC_LINK_AMBIGUOUS`, the cross-change stale title, and the `SPEC_LINK_UNKNOWN` message for the current specifications; verify with `speclinks_test.go` and `speclinks_changes_test.go`
- [ ] 2.3 Report `CHANGE_DEPENDENCY_UNKNOWN` and `CHANGE_DEPENDENCY_CYCLE` in a change's verification; verify with `speclinks_changes_test.go`
- [ ] 2.4 Extend `SPEC_LINK_UPSTREAM_CHANGED` and add `SPEC_LINK_REMOVED_ELSEWHERE` for relying requirements of other active changes, grouped in the human report; add the four codes to `diagnostics.go`; verify with `speclinks_changes_test.go` and `diagnostics_test.go`

## 3. Index, reviews, and the project snapshot

- [ ] 3.1 Add other changes' relying requirements to `reliedOnBy` in `index.go`; verify with `index_test.go`
- [ ] 3.2 Attach `dependsOn` and `dependedOnBy` with stages to top-level review snapshots, one level deep; verify with `review_plan_test.go`
- [ ] 3.3 Attach `dependsOn` and `dependedOnBy` to every `ProjectChange` after all changes are composed; verify with `project_links_test.go`

## 4. Archive

- [ ] 4.1 Add `UPSTREAM_UNARCHIVED` and `DEPENDENCY_CYCLE` blockers to `ComputeArchiveEligibility`; verify with `archive_test.go`, including a committed repository where the upstream change is archived with the bundled OpenSpec

## 5. Documentation and guidance

- [ ] 5.1 Document cross-change links, `## Depends on`, and archive order in the spec-links guide; the four codes in the CLI diagnostics table and the two blockers in the archive table; `reliedOnBy` scopes in the link index reference; `dependsOn` and `dependedOnBy` in the project snapshot and MCP review references; tell agents in the `stele-plan` skill's Links section; add the change to `CHANGELOG.md`; verify with `npm run docs:build`

## 6. Verification

- [ ] 6.1 Add the planned tests with `@verifies` anchors and `@implements` anchors on the implementation, then run `npm run verify` and `stele check --change cross-change-links` until green

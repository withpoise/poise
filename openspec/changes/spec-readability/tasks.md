## 1. Approval

- [x] 1.1 Confirm the verification levels with the human (`stele approve --change spec-readability --show`), as the stele-plan skill describes, and verify `stele verify --stage proposal --change spec-readability` reports no `PLAN_UNAPPROVED`

## 2. Source notes

- [x] 2.1 In `sources_refs.go`, split a value at its first standalone `—` or `--` token outside a code span, read the part before it with the existing grammar, keep the note on `SourceRef`, remove a separator directly after `none`, report an empty note or a missing reference as `SOURCE_REF_MALFORMED`, and compare only source and reference (and the `none` reason) for repeats; verify with the table-driven tests in `sources_refs_test.go`
- [x] 2.2 In `specmeta.go` and `ids_migrate.go`, write a `--` separator as `—` when converting a source line to a comment and keep other `--` unconvertible; verify with `ids_migrate_test.go`
- [x] 2.3 Give references their `note` in `sources_snapshot.go` (review `changeSources` and `sources`, project `sources`, `lineage`, `pending`), keep `sourceCoverage` keyed without notes; verify with `sources_proposal_test.go` and the project snapshot tests
- [x] 2.4 Show the note form in the `stele-propose` and `stele-plan` skill templates and the `stele` schema's proposal template; verify with `workflowschema_test.go` and `init_test.go`

## 3. Folder purpose

- [x] 3.1 Add the README paragraph reader and `purpose`/`purposeTruncated` to `ProjectFolder` in `project_folders.go`, kept by `withoutReadmeText`; verify with `project_folders_test.go`
- [x] 3.2 Regenerate the project snapshot folder fixtures (`fixtures/project-snapshot/v1/`) and verify every other fixture stays byte-identical

## 4. Capability links

- [x] 4.1 In `speclinks.go`, read a `Relies on:` value without a `.` in its first token as a capability path, with the malformed cases, own-capability and repeat checks; verify with the parser tests in `speclinks_test.go`
- [x] 4.2 Resolve capability links against the scope's capabilities, the change's added capabilities, and README-only folders, report `SPEC_LINK_UNKNOWN` naming another active change when one declares the path, include them in `requirementContent`, and keep them out of `SPEC_LINK_REMOVED` and `SPEC_LINK_UPSTREAM_CHANGED`; verify with `speclinks_test.go`
- [x] 4.3 Add `SPEC_LINK_PROSE` for `Depends-On:`/`Depends on:` lines in requirements, with the rewrite in the file's metadata form, to the parser and the diagnostics catalog (`diagnostics.go`); verify with `speclinks_test.go` and `diagnostics_test.go`
- [x] 4.4 Export `reliesOnCapabilities` (path, status, scope, planned, purpose) in `index.go` and copy it into `ReviewRequirement`; verify with `index_test.go` and `review_plan_test.go`
- [x] 4.5 Add `reliedOnBy` to `ProjectCapability` and `ProjectFolder` from current and active-change links, on every page; verify with `project_links_test.go`

## 5. Compatibility

- [x] 5.1 Extend `tests/cli.test.mts` so the recordings under `tests/fixtures/spec-links-compatible/` still match byte for byte apart from the version, and verify with `npm run test:node`

## 6. Documentation

- [x] 6.1 Document notes in the sources guide (separator table, code spans, `none`, a real project's README rewrite), capability links and `Depends-On:` in the spec-links guide, `purpose`, `reliedOnBy`, and `reliesOnCapabilities` in the project snapshot and link index references, `SPEC_LINK_PROSE` in the diagnostics reference, and the change in `CHANGELOG.md` under "Unreleased"; verify with `npm run docs:build`

## 7. Verification

- [x] 7.1 Add the planned tests with `@verifies` anchors and keep `@implements` anchors on the implementation, then run `npm run verify` and `npm run stele -- check --change spec-readability` until green

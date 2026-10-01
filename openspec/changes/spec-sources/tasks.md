## 1. Approval

- [ ] 1.1 Confirm the verification levels with the human (`stele approve --change spec-sources --show`), as the stele-plan skill describes

## 2. References in specifications and proposals

- [ ] 2.1 Add the `source` metadata key to `specmeta.go` (both forms, conversion, `SPEC_METADATA_FORM`) and parse source lines in heading metadata blocks in `specs.go`, with `SOURCE_REF_MALFORMED` and `SOURCE_REF_MISPLACED`
- [ ] 2.2 Read the `## Sources` section of a change's `proposal.md` as change-level references, and apply them to the change's added, modified, and renamed items
- [ ] 2.3 Prove that the bundled OpenSpec keeps references through strict validation and archiving, for specifications and proposals

## 3. Registry and adapters

- [ ] 3.1 Parse and validate `sources` and `requireSources` in `stele.config.json` (`git`, `command`, `mcp`, `recorded`, `excerpt`), exiting `2` on invalid configuration
- [ ] 3.2 Implement the built-in Git resolver: locator grammar, pinned revision, exact range bytes, title, browse URL, and the `.stele/cache/sources/<name>.git` cache for URL repositories
- [ ] 3.3 Implement the source adapter protocol: describe, batched resolve, strict decoding, timeout, per-locator errors, and Stele-computed digest and excerpt
- [ ] 3.4 Validate the generic MCP options contract and pass it as request options
- [ ] 3.5 Write the request, response, and MCP options JSON Schemas and the canonical cases under `fixtures/source-adapter/v1/`, and add them to the package files

## 4. Lock, commands, and verification

- [ ] 4.1 Read and write `openspec/sources.lock.json` deterministically; compute the references in use (current specs, active changes, active and archived proposals)
- [ ] 4.2 Add `stele sources resolve`, `refresh`, `accept`, `record`, and `conformance`, with `--json` output and the documented exit codes
- [ ] 4.3 Add the source checks to verification and validation: `SOURCE_UNKNOWN`, `SOURCE_UNRESOLVED`, `SOURCE_LOCK_MALFORMED`, `SOURCE_LOCK_MISMATCH`, `SOURCE_LOCATOR_UNRESOLVED`, `SOURCE_REPOSITORY_UNAVAILABLE`, `SOURCE_DRIFT`, and the `SOURCE_MISSING` policy, without starting any adapter

## 5. Lineage and snapshots

- [ ] 5.1 Derive lineage and pending changes from archived and active delta specs (ID, rename by title, scenario text changes), reusing the archive listing
- [ ] 5.2 Add `sources`, `lineage`, `pending`, and `sourceCoverage` to `ProjectSnapshotV1`, keeping outlines and pages bounded and every field absent without references
- [ ] 5.3 Add `changeSources`, item `sources`, specs-scope lineage, `sourceEntries`, and the `source-unresolved` and `source-drift` attention items to `ReviewSnapshotV1`, including the scenario lens
- [ ] 5.4 Extend the review and project snapshot fixture projects with sources and regenerate the committed fixtures; keep the fixtures without sources byte-identical

## 6. Skills, schema, and documentation

- [ ] 6.1 Update the `stele-propose` and `stele-plan` skill templates and the `stele` schema's proposal template with the citation guidance and the optional `## Sources` section
- [ ] 6.2 Write the sources guide (rebuild and feature-work walkthroughs, privacy, connectors through `mcp` and `recorded`), and update the configuration, CLI, diagnostics, snapshot, and adapter protocol references
- [ ] 6.3 Add the change to `CHANGELOG.md` under "Unreleased"

## 7. Verification

- [ ] 7.1 Add the planned tests with `@verifies` anchors and `@implements` anchors on the implementation
- [ ] 7.2 Run `npm run verify`, `npm run docs:build`, and `npm run stele -- check --change spec-sources` until green

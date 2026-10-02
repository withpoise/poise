## 1. Approval

- [x] 1.1 Confirm the verification levels with the human (`stele approve --change simple-sources --show`), as the stele-plan skill describes

## 2. Reference grammar

- [x] 2.1 Rewrite `parseSourceValue` in `sources_refs.go`: source name, free-text reference, optional resolve part (link or `<source>:<locator>`), `none` with its optional reason (shown as `note`), and the malformed cases; replace `Locator`/`Relation` on `SourceRef` with `Reference` and `Resolve`
- [x] 2.2 Accept the rc.18 forms with `SOURCE_REF_DEPRECATED`: a trailing relation word removed before the resolve part is recognized, and `none assumption` read as `none`, each with the rewritten line
- [x] 2.3 Make `SOURCE_REF_MISPLACED` a warning whose message shows the line rewritten for the heading's metadata block, prefixing `<source>` when needed
- [x] 2.4 Read the proposal's `## Sources` section with the same grammar and drop the change-level `dropped` exception

## 3. Registry, lock, and verification

- [x] 3.1 Make `sources` and a source's `adapter` optional in `sources_config.go`, add `title`, and reject `excerpt` or adapter options on a source without an adapter
- [x] 3.2 Make `SOURCE_UNKNOWN` a warning reported only when a registry exists, and add `SOURCE_NO_ADAPTER` for a locator of a source without an adapter
- [x] 3.3 Limit the references in use to locators of sources with adapters in `sources_resolve.go` and `sources_verify.go`, pass the stripped locator to Git and adapters, and read no lock and write no lock file when none is in use
- [x] 3.4 Count every well-formed reference and `none` in the `requireSources` policy, and update the diagnostics catalog (`diagnostics.go`) for the changed severities and the two new codes

## 4. Snapshots

- [x] 4.1 Reshape `ReviewSourceRef` (`source`, `sourceTitle`, `reference`, `resolve`, `url`, `resolved`, `unresolved`) and `sourceCoverage` (references per source name) in `sources_snapshot.go`
- [x] 4.2 Add `sourceEntries` and `source-unresolved` attention only for references in use, in the review composer, including the scenario lens
- [x] 4.3 Update the source fixture projects to the new grammar (attribution, link, and locator references) and regenerate the project and review snapshot fixtures; keep the fixtures without sources byte-identical

## 5. Skills, schema, and documentation

- [x] 5.1 Update the `stele-propose` and `stele-plan` skill templates and the `stele` schema's proposal template: cite `<source> <reference>`, add a resolve part only with a link or a locator, `none` with an optional reason for assumptions, differences in the requirement's text
- [x] 5.2 Rewrite the sources guide as "attribution first, resolution optional", with the tokenization table, the rewrite of a real project's prose `Source:` and `Refactor:` lines, and the rc.18 migration; update the configuration, CLI, diagnostics, project snapshot, and MCP review references
- [x] 5.3 Add the change to `CHANGELOG.md` under "Unreleased", marking the relation removal and the snapshot reshaping as breaking for the candidate series

## 6. Verification

- [x] 6.1 Add and update the planned tests with `@verifies` anchors and keep `@implements` anchors on the implementation
- [x] 6.2 Run `npm run verify`, `npm run docs:build`, and `npm run stele -- check --change simple-sources` until green

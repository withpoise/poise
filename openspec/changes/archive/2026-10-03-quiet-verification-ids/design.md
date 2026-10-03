## Context

See proposal.md for why. Today the parser (`internal/stele/specs.go`) reads a `Verification-ID:` line anywhere below a heading as that heading's ID, and `Targets:` and `Relies on:` lines only in the metadata block directly below a heading. All three are left out of requirement and scenario text. The plan approval digest (`evidenceDigest` in `plan.go`) covers the evidence entry, the scenario ID, and the scenario text with whitespace collapsed. The UI mapping digest covers the linked behavior's text. Execution input sets leave `openspec/` out (`digestScanRoots`). So an ID line is part of no text digest, and a change that only moves where the ID is written, keeping the text and the line numbers, changes no approval or freshness.

The review snapshot is different. The plan phase carries each planning artifact's raw Markdown (`reviewPlanArtifact`), and the implementation phase's reviewed digest hashes the bytes of every file under `openspec/`. Human review decisions (`artifacts/review.json`, local and gitignored) are bound to the snapshot digest.

On 30 September 2026 the bundled OpenSpec 1.13.0 was checked by hand in a scratch project. A change with `<!-- id: … -->` and `<!-- relies-on: … -->` lines in `ADDED`, `MODIFIED`, `RENAMED`, and `REMOVED` sections passed `openspec validate --strict`. Delta parsing kept the comments in requirement and scenario text. `openspec archive` kept every comment below its heading in the replaced `MODIFIED` block, in the renamed requirement, in the added requirement, and in the new capability's specification. As it does for version 1, it dropped the annotation line from the new specification and kept the merged specification's first line. VitePress's Markdown renderer passes the comments through as HTML comments, so they do not show.

## Goals / Non-Goals

**Goals:** rendered specifications show no IDs or links; identity stays in the file and travels with the text; version 1 keeps working without changes; one deterministic, idempotent migration; no approval or freshness changes when migrating.

**Non-Goals:** hiding `Targets:` (see decision 3 and the open question); changing the ID grammar or derivation; converting this repository's or `stele-examples`' specifications in this change (decision 8); renderer or editor extension work in other repositories.

## Decisions

### 1. One comment per metadata line, replacing the version 1 line in place

```markdown
<!-- stele: spec v2 -->
### Requirement: Remove an item
<!-- id: req.cart.4d5e6f7a8b9c -->
<!-- relies-on: req.cart.2b3c4d5e6f7a (Add items) -->
Targets: ios
The cart SHALL remove an item.
```

A metadata comment is a whole line with the lowercase key `id` or `relies-on`, the value between `:` and `-->`, trimmed and without `--` (HTML comments may not contain it, and the annotation's field values have the same rule). Stele reads it exactly as the version 1 line it replaces, so the metadata block, placement rules, text exclusion, and every diagnostic come from one code path, with the line's form checked against its file's version. Because the migration replaces one line with one line, every heading, anchor target, diagnostic, review source, and index location keeps its line number.

*Alternatives:* one combined comment per heading, such as `<!-- stele: id req…; relies-on req… -->`, which is more compact but loses the one-to-one mapping and needs a second grammar for lists. A namespaced key such as `<!-- stele-id: … -->` is safer against other tools' comments, but the file is already marked by its first-line annotation, and the key is only read in a heading's metadata block. Putting the ID into the heading as `### Requirement: Add items {#req…}` stays visible in most renderers. A front-matter or trailing table of IDs is the tracking table the maintainer rejected.

### 2. The first-line annotation selects the form; version 1 stays supported

`spec v2` means hidden metadata. A line in the other version's form is `SPEC_METADATA_FORM`, an error, and is still read as metadata, so one misplaced form does not cascade into missing IDs or polluted digests. An unannotated file is read in the form of its first metadata line. Archived changes stay version 1 forever and are still read (for example by `declaredIdentities`, the ID collision scan).

*Alternative:* accept both forms anywhere, whatever the version. This is simpler, but a file could then mix forms without anyone noticing, and archive merges would make mixing the normal state.

### 3. `Relies on:` is hidden, `Targets:` stays visible (put to the maintainer)

An ID and a link are navigation: they say what this behavior is called and which rule it builds on, and Stele's UI shows both. `Targets:` narrows *which* products the behavior applies to. A reader of the rendered specification who does not see "Targets: ios" would read an iOS-only rule as universal. So the rule is: hide what identifies and links, show what changes the meaning. One rendering quirk remains: a `Targets:` line directly followed by the requirement text renders in the same paragraph, as the `Verification-ID:` line does today.

### 4. The version a writer chooses, and keeping archives consistent

`stele annotate` (and so `stele init`, `stele ids`, and the editor quick fix) inserts `v1` when the file's first metadata line is visible, `v2` when it is a comment, and, for a file without metadata, the version of its capability's current specification, or `v2` when there is none. A new delta spec for a version 1 capability is therefore written in version 1. OpenSpec copies requirement blocks verbatim into a current specification whose first line it keeps, so mixing forms would break that specification after archiving. A project moves to version 2 through the migration, not through one new change at a time. New capabilities start in version 2.

As a safety net, `stele annotate` rewrites any metadata line whose form does not match its file. `stele annotate --specs` is already the mandatory step after archiving, so a change written in version 1 on a branch cut before the project migrated is repaired when it is archived.

*Alternative:* let `stele ids` always write version 2 and convert the current specification at archive time. Rejected: archiving would then silently migrate capabilities one at a time, and a plain `openspec archive` would leave mixed files.

### 5. Migration: `stele ids --migrate`, whole project, atomic per file

The command covers the current specifications and every active change together. Converting only one change would create exactly the version mismatch that decision 4 avoids, so `--change` is refused with exit code `2`. Per file it either converts everything or leaves the file unchanged and reports why: a broken annotation, or a value containing `--`. It is idempotent, has `--check` and `--json`, and never opens archived changes for writing. It lives under `stele ids`, because it rewrites how IDs are written; `stele annotate` only normalizes lines as a repair.

### 6. What migration changes, and what it does not

It does not change plan approvals, UI mapping approvals, execution freshness, text, IDs, or source lines. It does change file bytes, so the review snapshot of a migrated scope gets a new digest, and a human review decision recorded before the migration shows as stale. We accept this and document it: review decisions are local (`artifacts/`), the plan snapshot really does show different Markdown, and making the reviewed digest ignore metadata form would need a second canonical file representation for a one-time event. `approval-at-scale`'s decision service binds a bulk approval to the plan review digest it showed. A migration between showing and approving makes it refuse, and the reviewer asks for the summary again.

### 7. Editor: hover and inlay hints from the index

The heading hover adds the ID and the links in both directions from the link index (`reliesOn`/`reliedOnBy`, from `spec-links`). A new `textDocument/inlayHint` handler puts one hint at the end of each heading line: the ID, plus `· relies on n` and `· relied on by m`. It is computed from the same index snapshot as the hover, so it is deterministic and the same for both versions. Go to definition from an anchor keeps returning the heading line. The metadata comment line resolves to its heading, as the `Verification-ID:` line does today.

*Alternative:* code lenses for IDs. Rejected: lenses already carry run actions and summaries, and a lens adds a line above the heading, while a hint sits inline after it.

### 8. This repository migrates after a release, not in this change

CI's `verify:self` checks `openspec/specs` with the published `stele-published` package, which reports `spec v2` as `SPEC_ANNOTATION_UNSUPPORTED`. This change's own delta specs are therefore written in version 1, and archive into version 1 current specifications. Converting this repository waits for a release containing this change and a `stele-published` bump. Then comes one mechanical `stele ids --migrate` commit, ideally when few changes are in flight. `stele-examples` follows the same order.

## Risks / Trade-offs

- [A Markdown renderer that escapes raw HTML (for example `markdown-it` with `html: false`) shows the comments as text] → GitHub, VitePress, and CommonMark-default renderers hide them, and the prose scenario tests the documentation site's renderer. The private review renderer must hide them too; this is recorded as a `stele-ui` follow-up.
- [Tools outside Stele that grep for `Verification-ID:` stop finding IDs] → marked **BREAKING** in the proposal. Stele's JSON outputs are the supported interface. The legacy `docs/.stele/config.toml` patterns accept both forms.
- [A branch cut before the migration merges version 1 deltas] → decision 4's normalization after archiving, and `stele ids --migrate` is safe to rerun after `git merge origin/main`.
- [A `Relies on:` title containing `--` cannot be hidden] → the migration and normalization leave the file unchanged and name the line. Renaming the title is the fix.
- [Human review decisions go stale once, at migration] → decision 6, documented in the migration guide.

## Migration Plan

1. Ship the version 2 reader and writers, `stele ids --migrate`, the language server, and the documentation in a release. Version 1 projects notice nothing, except that new capabilities start in version 2.
2. A project migrates with `stele ids --migrate`, reviews the diff (only metadata lines and annotations change), and commits. Rolling back means reverting that commit. There is no version 2 to version 1 command, because none is needed while version 1 stays supported.
3. This repository and `stele-examples` migrate after the release and the `stele-published` bump (decision 8).

Archive order: none required. No requirement that another active change adds or modifies is modified here. `spec-links` should archive first only because this change's `Relies on:` equivalence assumes it, not because OpenSpec needs it. `ordered-implementation-anchors` also adds to `language-server`, in a different requirement. `verification-plan-source` and `approval-at-scale` are already on `main`, and this change's edits to the `stele-plan` skill (the Targets and Links wording) are made on top of them. `pr-summary-scope`: the later migration commit touches every active change's `openspec/changes/<name>/`, so that pull request's summary lists every active change as changed. This is expected.

## Open Questions

- Should `Targets:` also move into a hidden comment? This design keeps it visible because it changes what the rule means for a reader (decision 3). If the maintainer prefers fully clean prose, `<!-- targets: ios -->` fits the same grammar, and the hint and hover would show it.
- Should `stele ids` offer a version 2 to version 1 conversion for projects that must keep publishing to an older Stele? Not planned; version 1 stays readable.

## Verification strategy

`linkage-plan.json` holds the evidence entries. Two choices follow from the decisions above. OpenSpec compatibility (decision 4) and rendering (decision 1) are integration tests, because the risk lies in the real bundled OpenSpec and a real CommonMark renderer (VitePress's), not in Stele's code. The promise that migration changes no approval or freshness (decision 6) is an end-to-end test of the installed CLI: it compares verification and index output before and after, because every digest path must stay unchanged, not just the parser.

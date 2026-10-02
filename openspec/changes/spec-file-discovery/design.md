## Context

`openSpecBackend` (`internal/stele/adapter.go`) lists specifications with `walk(specsRoot, isMarkdown)` in `SpecFiles` and `ArchivedSpecFiles`, and `Capability()` and `capabilityOf()` (`report.go`) name a flat `specs/<name>.md` after its file. `declaredIdentities` (`scope.go`) reads `Verification-ID` lines from every Markdown file under `openspec/`. Every consumer (verify, test, validate, ids, annotate, migrate, index and LSP, review plan artifacts, spec links, targets, summary, project snapshot, MCP) reaches specifications through `SpecFiles`, so narrowing the backend narrows them all. A project shaped like the first real project on Stele (268 README-only capability folders plus `openspec/specs/README.md`) currently yields 268 capabilities, one named `README`, and would yield duplicate capability IDs once `spec.md` files are added beside the READMEs.

## Goals / Non-Goals

**Goals:** OpenSpec's rule, `<capability>/spec.md`, everywhere Stele reads specifications; README-only folders visible to a browser as planned capabilities without becoming verifiable behavior.

**Non-Goals:** rendering folders (stele-ui), README text in `ReviewSnapshotV1`, a `--capability` page for a planned folder, changing the `verify` or `verification-scope` requirement text (see Open questions).

## Decisions

### 1. One predicate, `isSpecFile`: base name exactly `spec.md`, at least one directory below `specs/`

Replace `isMarkdown` in `SpecFiles` and `ArchivedSpecFiles`, and use the same predicate in `declaredIdentities` (restricted to `spec.md` files inside a `specs/` directory of `openspec/`). Case-sensitive, like OpenSpec. *Alternative:* exclude `README.md` only. Rejected: any other note (`notes.md`, `CHANGES.md`) would still become a capability; OpenSpec itself only reads `spec.md`.

### 2. Drop the flat `specs/<name>.md` form

It was never documented; only `ids_test.go` (`Capability` of `specs/tasks.md`) and `speclinks_test.go` (`linkCapability` of `specs/billing.md`) exercised the path rule, and OpenSpec never creates or reads it. `Capability()` and `capabilityOf()` return the directory only; those two tests change. CHANGELOG names the removal. *Alternative:* keep it for compatibility. Rejected: it is exactly what makes `README.md` at the specs root a capability.

### 3. `IdentityFiles` stays broad

It only feeds the collision registry when deriving new IDs and never writes. Keeping proposal/design/README text in it can only avoid collisions, and keeps derivation unchanged for existing projects. `stele ids` writes only into `SpecFiles`.

### 4. `folders` in `ProjectSnapshotV1`, composed in a new `project_folders.go`

`ProjectFolder{Path, Planned, Readme *ProjectReadme{Markdown, Digest, Truncated}}`, `folders,omitempty`. Root as `.` with `planned: false` (it is the index, not a capability). `planned` is per directory: a grouping folder with no `spec.md` of its own is `planned` even when a child is specified; a browser can infer grouping from paths. *Alternatives:* `planned` only for leaf folders (rejected: ambiguous for a folder planned and grouping at once); a separate `PlannedCapability` list (rejected: READMEs beside real specs are useful navigation too).

### 5. Bounded README text, digest covers folders

16 KiB, cut at a UTF-8 boundary, digest of the complete file. README text is displayed content, so the snapshot digest covers it (a README edit changes the digest). This is an explicit exception to "no file contents" of `req.projectsnapshot.8d8ca1f3b27f`, stated in the new requirement. Outline and capability pages carry folders without text, so 268 READMEs cost at most ~4.3 MiB only in the complete snapshot. *Alternative:* exclude folders from the digest. Rejected: a browser caching by digest would show stale README text.

## Risks / Trade-offs

- A project that kept specifications as `specs/<name>.md` loses them silently → CHANGELOG entry; `stele verify --specs` then reports no current specifications (exit 2), which is loud.
- An anchor that only matched a `Verification-ID` written in a non-spec Markdown file becomes undeclared → that is the intended fix; the CHANGELOG says so.
- The complete snapshot grows with README text → bounded per README, pages omit it.

## Dependencies

- Archive after `project-snapshot`: the `project-snapshot` delta here adds a requirement to a capability that change introduces. No conflicting MODIFIED deltas: `backend` and `project-snapshot` are only ADDED to.
- `review-host` and `browser-workspace-host` already read `specs/<cap>/spec.md` directly; unaffected. In-flight `private-distribution` and `embed-workspace-renderer` are not touched.

## Open questions

- `verify`'s "every Markdown delta spec" and `verification-scope`'s "no Markdown files under `specs/`" wording stays; the new backend requirement defines what a delta spec is. Modify them in this change instead?
- Should `--capability` accept a planned folder path to fetch one README without the complete snapshot?

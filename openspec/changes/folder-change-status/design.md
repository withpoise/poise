## Context

See proposal.md; the request is `2026-10-02-folder-pages.md`, of which this change covers parts B's optional snapshot field and C's data access.

- **Folders and changes are separate lists.** `projectFolders` (`project_folders.go`) lists README folders with `planned`; `ProjectChange.capabilities` lists the capability paths a change's delta specs declare, and `stage` is derived per change in `project_stage.go`.
- **The review path is exact today.** `validatedReviewPath` (`review.go`) accepts only a path equal to one of the scope's specification files (`openspec/specs/<cap>/spec.md` or `openspec/changes/<id>/specs/<cap>/spec.md`), and the plan, implementation, and attention composers compare `selection.Path` with a file path by equality. `api/snapshot` passes `path` into the same selection.

## Goals / Non-Goals

**Goals:**

- Every client reads which active changes fill in a folder from one field.
- One request returns every specification below a folder, for a change or for the current specifications.

**Non-Goals:**

- The workspace's breadcrumbs, tree status, and folder page, which `stele-ui` builds on these fields.
- Folder counts ("0 specified · 7 in a change · 7 planned"): a renderer computes them from `folders`, `capabilities`, and `changes`.
- Folders without a README in `folders`: their capabilities are in `capabilities` and `changes[].capabilities` already.

## Decisions

### D1. `folders[].changes` matches exact capability paths

A change fills in a folder when one of its delta specs declares exactly that capability path. A parent folder such as `domain/charges` lists no change for its children's specifications: the tree derives "a change is working below here" from its children, and an exact match keeps the field small and unambiguous. Each entry is `{ changeId, stage }`, ordered by change ID, with the stage from the same snapshot, so a renderer can show "In change `charges` · planned" without another request.

- *Alternative: list changes for every ancestor folder.* Duplicates the information on every level of a deep tree.

### D2. A folder selection is recognized only when the path is not a specification file

The path keeps its exact meaning when it names a specification file of the scope, so every existing selection behaves as before. Otherwise it is cleaned (`filepath.Clean`, trailing `/` removed) and read as a capability folder relative to `openspec/specs/`, and it selects each specification file whose capability path, as `capabilityOf` derives it for current and delta files alike, equals the folder or starts with the folder and `/`. The selection carries an unexported folder flag after validation, and the three composers use one `selection.coversPath(file)` helper instead of comparing paths.

- *Alternative: a separate `folder=` parameter.* The request allows either; one parameter keeps the CLI, MCP, and host unchanged, and file paths and folders cannot collide because a file path ends in `spec.md` and starts with `openspec/`.
- *Alternative: plain string prefix.* `domain/charges` would select `domain/charges-archive`.

### D3. An empty folder selection is an error

A folder that selects no specification of the scope is rejected like an unknown file path, so a typo never returns an empty but valid snapshot. A requirement or scenario selected with a folder must lie below it.

## Risks / Trade-offs

- [A folder named like a file path] → Impossible in practice: folders are relative to `openspec/specs/` and file paths start with `openspec/`.
- [A large folder selection returns a large snapshot] → It is bounded by the scope's whole snapshot, which the same request could already return without a path.

## Migration Plan

Additive; existing selections and snapshots are unchanged. The canonical folder fixtures gain `changes` where a fixture change declares a folder's capability.

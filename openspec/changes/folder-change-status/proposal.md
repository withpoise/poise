## Why

In a project with a deep specification tree, the browser workspace loses the link between an active change and the outline it fills in. A planned folder that a change is specifying still reads "Not specified yet", and a reader who wants to review a whole domain, such as `domain/charges`, has to open its capabilities one by one. The data a workspace needs for both is close to what core already has, but every client would have to derive it, and the review selection only accepts one exact specification file.

This change covers the core half of the folder-pages request: the project snapshot says which active changes fill in each folder, and a review can be selected by folder. The workspace pages that use them are built in `stele-ui`.

## What Changes

- **Folders name the changes that fill them in.** Each `folders` entry of `ProjectSnapshotV1` carries `changes`: `{ changeId, stage }` for every active change whose delta specs declare a capability at that folder's path, in change ID order, on every page. A planned folder that a change specifies, and a specified capability that a change modifies, both carry it; it is absent when no change touches the folder. Folders stay navigation only: nothing changes for verification, approval, counts, attention, or stages.
- **A review can be selected by folder.** The review selection path, `stele review --path`, the MCP review tools, and the workspace host's `api/snapshot?change=ID&path=` and `api/snapshot?specs=1&path=`, also accepts a capability folder relative to `openspec/specs/`, such as `domain/charges`. It selects every specification of the scope whose capability path is that folder or lies below it on a segment boundary, so `domain/charges` selects `domain/charges/charge-types` but not `domain/charges-archive`. A path that names a specification file keeps its exact meaning, and a folder that selects no specification of the scope is rejected as today.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `project-snapshot` (in flight, change `project-snapshot`): a new requirement gives every folder the active changes that fill it in.
- `review-service`: a new requirement selects every specification below a capability folder.

## Impact

- **Go core (`internal/stele`):** `project_folders.go` and `project.go` (`folders[].changes`), and `review.go` with the path filters of the plan, implementation, and attention composers (folder selection). The CLI, MCP, and host pass the path through unchanged. No new dependency.
- **JSON:** `ProjectSnapshotV1` keeps schema version 1 and gains an optional field; the canonical folder fixtures gain `changes` where a fixture change touches a folder. A review snapshot selected by folder echoes the folder as its `selection.path`.
- **Documentation:** the project snapshot reference, the CLI reference for `stele review --path`, and the MCP review guide.
- **Other changes:** this change adds a requirement to `project-snapshot`, which the unarchived `project-snapshot` and `spec-file-discovery` changes create, and must be archived after them. It is planned on the same branch as `cross-change-links` and touches none of its requirements.

## Sources

- Source: request 2026-10-02-folder-pages.md — Jens's request for breadcrumbs, in-flight status in the tree, and folder pages; this change covers its core part, `folders[].changes` and folder selection.

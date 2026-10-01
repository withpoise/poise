## Why

Stele treats every Markdown file under `openspec/` as a specification. A real project (268 capability folders under `openspec/specs/`, each holding only a `README.md`, plus `openspec/specs/README.md`) gets 268 bogus capabilities from `stele project`, including one named `README`, and as soon as a `spec.md` is written beside a `README.md` the same capability ID comes from two files. `stele ids` would also insert IDs into READMEs, and a `Verification-ID:` line in any Markdown file counts as declared. OpenSpec's own rule is simpler: a capability's specification is exactly `<capability path>/spec.md`, in the current specifications and in a change's delta specifications; other Markdown is documentation.

## What Changes

- Discover specifications only as files named exactly `spec.md` under `openspec/specs/**`, `openspec/changes/<id>/specs/**`, and archived changes' `specs/**`. This applies to verification, `stele ids`, `stele annotate`, declared identities for anchors, the link index and language server, review snapshots (plan artifacts), and the project snapshot.
- `README.md` and any other Markdown beside specifications are never parsed, annotated, given IDs, or counted as declaring an identity. A change whose `specs/` holds no `spec.md` has no delta specs.
- **BREAKING (undocumented form):** a flat `specs/<name>.md` file was read as capability `<name>`. It was never documented and only appeared in path-derivation unit tests; it is dropped and named in the CHANGELOG.
- `ProjectSnapshotV1` gains an optional `folders` list for navigation: every directory under `openspec/specs/` that holds a `README.md`, with the README text (bounded to 16 KiB, with a `truncated` flag and the full file's digest) and `planned: true` when the directory has no `spec.md` yet. Folders are never capabilities and never enter verification, attention, counts, or lifecycle stages. `schemaVersion` stays `1`.
- Fixtures and the project snapshot reference are updated.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `backend`: adds how the OpenSpec backend discovers specification files.
- `project-snapshot`: adds capability folders for navigation (capability introduced by the active `project-snapshot` change).

## Impact

- `internal/stele/adapter.go` (`SpecFiles`, `ArchivedSpecFiles`, `Capability`), `scope.go` (`declaredIdentities`), `report.go` (`capabilityOf`), `project.go` plus a new folder composer, fixture generator `tools/reviewfixtures`, `fixtures/project-snapshot/v1/`, `docs/reference/project-snapshot.md`, CHANGELOG.
- `IdentityFiles` keeps scanning all Markdown under `openspec/`: it only avoids collisions when deriving new IDs and never writes.
- Planning artifacts (`proposal.md`, `design.md`, `tasks.md`), skills, and templates keep their own explicit paths and are unaffected.
- No new dependency.

## 1. Archive order

- [x] 1.1 Derive a dependency from an edit of a requirement another active change adds, in `internal/stele/speclinks_changes.go`, with `edits` on `ChangeDependency` and in the `UPSTREAM_UNARCHIVED` message.

## 2. Archive guidance

- [x] 2.1 Group the dry-run blockers by code with what clears them, and list an eligible change's blockers as `[]`, in `internal/stele/archive_cli.go` and `internal/stele/archive.go`.
- [x] 2.2 Archive through `stele archive` in `internal/stele/templates/stele-archive.md` and `.agents/skills/stele-archive/SKILL.md`.

## 3. Documentation and gates

- [x] 3.1 Update `docs/reference/cli.md` and the `CHANGELOG.md` entry under Unreleased.
- [ ] 3.2 A person approves the plan with `stele approve --change archive-order-and-guidance`.

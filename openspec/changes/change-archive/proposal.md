## Why

The browser review can show a change's plan and implementation and record decisions, but finishing a change still happens outside Stele: an agent or person decides that the change is done, runs OpenSpec's archive, and remembers the `stele annotate --specs` repair. Nothing checks, at that moment, that the plan is approved, the evidence is fresh and passing, a human approved exactly the implementation being archived, and the files are committed. A browser cannot decide that either: eligibility and verdicts belong to core. The browser also cannot approve UI mappings, and it cannot show what a change does to the current specifications, including behaviour it removes, because the review snapshot carries only the change's own requirements.

## What Changes

- Add a core archive service that computes archive eligibility for a change: `{ eligible, digest, blockers[] }`, where `digest` is the change's current implementation review digest and each blocker has a stable code (`PLAN_UNAPPROVED`, `PLAN_APPROVAL_STALE`, `CHECK_FAILED`, `EVIDENCE_FAILED`, `EVIDENCE_NOT_RUN`, `EVIDENCE_STALE`, `REVIEW_MISSING`, `REVIEW_STALE`, `REVIEW_CHANGES_REQUESTED`, `WORKTREE_DIRTY`), a message, and a target.
- Archive only at an expected digest, under the project mutation lock: recompute eligibility, refuse a stale digest or a blocked change without writing, otherwise run the bundled pinned OpenSpec `archive`, then the `stele annotate --specs --targets-from <archive-dir>` repair, and report the archive directory. Nothing in archive history, the plan, the approval log, or the review record is deleted.
- Add `stele archive --change ID [--dry-run] [--json] [--expect-digest D] [--yes | --confirmed-in-chat]`, with the confirmation rules of `stele approve`, including `approval.agents: false`.
- Add host routes `GET api/archive?change=` (eligibility) and `POST api/archive {change, digest}` (409 stale, 422 blocked), and `POST api/ui-approve {change, phase, uiId, mappings?, digest, reviewer}` through the `stele ui approve` service with `via: local-review` (or `remote-review` for a remote host request). Errors use `{ "error": { "code", "message" } }`; a change the host does not serve is `404` with code `unavailable`.
- Add an optional `specChanges` projection to `ReviewSnapshotV1` of a change, in both phases: per capability, each requirement the change adds, modifies, removes, or renames, with the baseline Markdown (`before`) from the current specification and the delta Markdown (`after`). Removed behaviour is always present with its baseline. `schemaVersion` stays `1`; fixtures are regenerated.
- Accept `local-review` and `remote-review` as UI approval provenances.

## Capabilities

### New Capabilities

- `change-archive`: Core-computed archive eligibility, digest-checked archive execution, and the `stele archive` command.

### Modified Capabilities

- `review-host`: adds the archive routes and the UI mapping approval route.
- `review-service`: adds the specification change projection of a change review.
- `ui-verification`: `Approve UI mappings explicitly` accepts approvals recorded by the browser host.

## Impact

- New command `stele archive`; new file `internal/stele/archive.go` (service), `archive_cli.go`, `review_host_archive.go` (routes, registered in one place), `review_spec_changes.go`. Standard library only; OpenSpec is the already bundled `@fission-ai/openspec` 1.13.0.
- `ReviewSnapshotV1` gains an optional field, so snapshot digests of changes change; `fixtures/review-snapshot/v1` is regenerated and a fixture project with modified, removed, and renamed requirements is added. Renderers that ignore unknown fields are unaffected.
- Docs: `docs/reference/cli.md`, `docs/guide/mcp-review.md` (host routes, contract), the stele-archive skill, `CHANGELOG.md`.
- Dependencies: the host routes build on the host from `review-host` and, for workspace mode and `remote-review`, on `browser-workspace-host`, which merges first; this change rebases on it and registers its routes through its hook. `review-host` is not yet archived: archive `review-host` (and `browser-workspace-host`) before this change, since all add requirements to the `review-host` capability.
- No AI overview, no automatic approval, no archive decision in a renderer.

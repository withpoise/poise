## Why

A change's links resolve only against the specifications as they will be after that change is archived: its own requirements and the current requirements it keeps. A link to a requirement that only another active change declares fails with `SPEC_LINK_UNKNOWN`, and the only fixes are to merge the two changes into one large change or to archive the upstream change first.

That does not scale to a rebuild with hundreds of capabilities and many changes in flight. A domain change such as `charges`, which specifies `domain/charges/*`, and an app change such as `admin-charges`, whose screens rely on those rules, move at different speeds. Planning the screens should not wait until every domain rule is implemented and reviewed, and the screens should not restate the rules to avoid the link.

Links between active changes should work like "blocked by" in an issue tracker: a feature change may rely on rules planned in another active change, and Stele derives, shows, and enforces the resulting order at archive time, deterministically and offline.

## What Changes

- **A third resolution layer.** A change's link resolves against its own requirements, then the current requirements it keeps, and only then the requirements that other active changes declare. Exactly one other change declaring the ID resolves the link to that change; several make it `SPEC_LINK_AMBIGUOUS` (error). `SPEC_LINK_UNKNOWN` is no longer raised when exactly one other active change declares the ID. Because IDs survive archiving, the link resolves to the current specifications once the upstream change is archived, without an edit. `SPEC_LINK_TITLE_STALE` applies across changes.
- **Derived dependencies.** A link that resolves to another active change makes the relying change depend on it. Dependencies are computed from links and never stored. An optional `## Depends on` proposal section, one change per list item, adds edges for what a link cannot express; an entry naming an archived change is satisfied, and one naming neither an active nor an archived change is `CHANGE_DEPENDENCY_UNKNOWN` (warning). Changes that depend on each other are `CHANGE_DEPENDENCY_CYCLE` (warning).
- **Both sides see the link.** `stele index` gives the relying requirement a `linked` entry whose `scope` is the upstream change, and the upstream change's index lists the relying requirements of other active changes in `reliedOnBy`. Review snapshots of a change carry `dependsOn` and `dependedOnBy`, each `{ changeId, stage, links, declared }`; the project snapshot carries the same lists on every change, beside `blockedBy`.
- **Upstream edits are visible.** A change that modifies a current requirement that another active change's requirement relies on reports `SPEC_LINK_UPSTREAM_CHANGED` (warning) for it, with the change ID; a change that removes one reports the new `SPEC_LINK_REMOVED_ELSEWHERE` (warning). An upstream change that drops a requirement makes the dependent's link `SPEC_LINK_UNKNOWN`, as today. None of these makes an approval, evidence, or human review stale.
- **Archive order is enforced.** Archive eligibility gains two blockers: `UPSTREAM_UNARCHIVED` while a change it depends on is active, and `DEPENDENCY_CYCLE` while it is part of a dependency cycle. `stele archive --dry-run` lists them and `stele archive` refuses. Only archive is gated; planning, implementation, and verification stay independent.
- **Unchanged without cross-change links.** A project whose links never resolve to another active change and whose proposals have no `## Depends on` section produces byte-identical output.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `spec-links` (in flight, change `spec-links`): `Resolve every link` gains the third layer and `SPEC_LINK_AMBIGUOUS`; new requirements derive dependencies between active changes, with `## Depends on` and cycles, and report upstream edits to other active changes.
- `link-index`: a new requirement shows links between active changes in the index and both review phases.
- `project-snapshot` (in flight, change `project-snapshot`): a new requirement gives every change `dependsOn` and `dependedOnBy`.
- `change-archive` (in flight, change `change-archive`): a new requirement blocks archiving on active upstream changes and on cycles.

## Impact

- **Go core (`internal/stele`):** `speclinks.go` (third layer, ambiguity, upstream edits elsewhere), a new change dependency graph (links, `## Depends on`, cycles), `index.go` and the review composers (`reliedOnBy` from other changes, `dependsOn`, `dependedOnBy`), `project.go` and `project_stage.go`, `archive.go` (two blockers), `diagnostics.go` (four codes), and the `stele-plan` skill template. No new dependency.
- **JSON:** the link index, `ReviewSnapshotV1`, `ProjectSnapshotV1`, and `ArchiveEligibility` keep their schema versions and gain optional fields and codes only.
- **Documentation:** the spec-links guide, the CLI diagnostics and archive tables, and the link index and project snapshot references.
- **Other changes:** this change modifies `req.speclinks.aca53916780c`, which `spec-links` adds, and adds requirements to capabilities that `project-snapshot` and `change-archive` create. It must be archived after those changes and after `spec-readability`, whose capability links are unchanged by it. `folder-change-status`, planned on the same branch, touches other requirements.

## Sources

- Source: request 2026-10-02-cross-change-links.md — Jens's request for links across active changes, with the proposal, diagnostics table, and acceptance criteria this change follows.

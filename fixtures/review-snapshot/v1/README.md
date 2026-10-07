# Canonical `ReviewSnapshotV1` fixtures

These snapshots are composed by Stele's real review composer from the committed
`projects/checkout`, `projects/checkout-ui`, `projects/share`,
`projects/revise`, `projects/sources`, and `projects/statements` fixture
projects, as `fixture.json` scripts them. They are the shared contract between open Stele and
every review renderer, and they ship in the `@jensvansteen/stele-spec` package.

- `plan-change.json`, `plan-scenario.json`: plan-phase reviews of the change and
  of one focused scenario.
- `implementation-change.json`, `implementation-scenario.json`:
  implementation-phase reviews, including a multi-file ordered flow with a
  repeated step and an unnumbered contributor.
- `plan-design-coverage.json`, `implementation-design-coverage.json`: plan- and
  implementation-phase reviews of `checkout-ui`, whose UI plan has a flow and a
  component set. Their `designCoverage` has present, missing-required,
  missing-optional, and not-applicable cells, moved, added, and removed
  checkpoints, a recording row, and the captures the project's scripted adapter
  stored before a later discovery moved the checkpoints.
- `plan-targets.json`: the plan-phase review of `share`, whose specification
  targets `ios` and `android`. Its entries carry their `target`, one approved
  with its approval record and two pending. Its `design.md` still carries a
  verification table from the earlier workflow that disagrees with the plan:
  it appears only as design text, and the entries come from
  `linkage-plan.json` alone.
- `plan-spec-changes.json`, `implementation-spec-changes.json`: both phases of
  `revise`, whose delta adds, modifies, removes, and renames requirements of the
  current `list` specification. Their `specChanges` carry each requirement's
  kind, its baseline `before` Markdown from the current specification, its
  `after` Markdown from the delta, and the previous name of the renamed one;
  the removed requirement keeps its baseline text with both scenarios. Every
  change snapshot carries `specChanges`; the other fixtures only add.
- `plan-sources.json`, `implementation-sources.json`: both phases of
  `reserve-books`, whose proposal names a Linear issue and a Notion page with
  changed drift as `changeSources`, whose requirement has a legacy locator
  without a lock entry and an attribution-only reference to a source with only
  a title, and whose scenarios carry a resolved legacy locator, a `none`
  reference with its note, and a link. Their `sourceEntries` hold the lock
  entries with excerpts,
  the drifted one with its observed excerpt, and their attention holds a
  `source-drift` and a `source-unresolved` item.

- `plan-statements.json`: the plan-phase review of `pin-notes`, whose five
  requirements carry every `statement` state, decided through the joint
  decision service: one `pending` after a rejection and a later scenario edit,
  with the rejection and its reason in `history`; one `approved` together with
  its evidence; one `stale`, approved together and then reworded, with the
  approved title and wording in `approvedAs`; one `rejected` with its reason;
  and one `test-plan-approved` by an evidence-only approval. Every plan
  snapshot carries `statement` on each requirement planned as evidence.

Regenerate with `go run ./tools/reviewfixtures`, check with
`go run ./tools/reviewfixtures --check`, and prepare the fixture project for a
renderer's tests with `go run ./tools/reviewfixtures --materialize DIR`, adding
`--project checkout-ui` for the UI project. See the
[MCP review guide](../../../docs/guide/mcp-review.md) for the contract.

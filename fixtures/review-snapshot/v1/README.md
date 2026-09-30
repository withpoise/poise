# Canonical `ReviewSnapshotV1` fixtures

These snapshots are composed by Stele's real review composer from the committed
`projects/checkout` and `projects/checkout-ui` fixture projects, as
`fixture.json` scripts them. They are the shared contract between open Stele and
every review renderer, and they ship in the public `stele-spec` package.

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

Regenerate with `go run ./tools/reviewfixtures`, check with
`go run ./tools/reviewfixtures --check`, and prepare the fixture project for a
renderer's tests with `go run ./tools/reviewfixtures --materialize DIR`, adding
`--project checkout-ui` for the UI project. See the
[MCP review guide](../../../docs/guide/mcp-review.md) for the contract.

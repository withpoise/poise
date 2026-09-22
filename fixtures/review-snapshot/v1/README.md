# Canonical `ReviewSnapshotV1` fixtures

These snapshots are composed by Stele's real review composer from the committed
`projects/checkout` fixture project, as `fixture.json` scripts it. They are the
shared contract between open Stele and every review renderer, and they ship in
the public `stele-spec` package.

- `plan-change.json`, `plan-scenario.json`: plan-phase reviews of the change and
  of one focused scenario.
- `implementation-change.json`, `implementation-scenario.json`:
  implementation-phase reviews, including a multi-file ordered flow with a
  repeated step and an unnumbered contributor.

Regenerate with `go run ./tools/reviewfixtures`, check with
`go run ./tools/reviewfixtures --check`, and prepare the fixture project for a
renderer's tests with `go run ./tools/reviewfixtures --materialize DIR`. See the
[MCP review guide](../../../docs/guide/mcp-review.md) for the contract.

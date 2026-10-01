# Canonical `ProjectSnapshotV1` fixtures

These snapshots are composed by Stele's real project composer from the
committed `projects/bookshop` fixture project, as `fixture.json` scripts it.
They are the shared contract between open Stele and every project browser,
and they ship in the `@jensvansteen/stele-spec` package.

- `project.json`: the complete snapshot. Two current capabilities, `catalog`
  with an ordered implementation flow, passing unit evidence, and stale
  end-to-end evidence, and `cart` with failing evidence, a scenario without
  evidence, and a requested change; and five active changes, one at every
  lifecycle stage: `wishlist` (planned), `gift-cards` (approved),
  `order-history` (implementing), `search` (verified, modifying `catalog`),
  and `returns` (reviewed). Its `folders` list the specs root README, the
  README beside `catalog`, and the planned `loyalty` folder, which has a README
  and no specification yet.
- `project-outline.json`: the outline page of the same state.
- `project-capability.json`: the `catalog` page of the same state.

All three carry the same digest. Regenerate with `go run ./tools/reviewfixtures`,
check with `go run ./tools/reviewfixtures --check`, and prepare the fixture
project for a browser's tests with
`go run ./tools/reviewfixtures --materialize DIR --project bookshop`. See the
[project snapshot reference](../../../docs/reference/project-snapshot.md) for
the contract.

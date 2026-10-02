# Canonical `ProjectSnapshotV1` fixtures

These snapshots are composed by Stele's real project composer from the
committed `projects/bookshop` and `projects/rentals` fixture projects, as
`fixture.json` scripts them.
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
  and no specification yet, each with the `purpose` taken from its README. The
  `cart` requirement "Add a book to the cart" relies on the capability
  `catalog` and the planned folder `loyalty`, so it carries
  `reliesOnCapabilities` and both targets carry `reliedOnBy`.
  The `catalog` folder lists `search`, the change that modifies it, in its
  `changes`. The `order-history` requirement relies on the `gift-cards`
  requirement, so `order-history` carries `dependsOn` and `gift-cards`
  carries `dependedOnBy`, each with the other's stage and the link.
- `project-outline.json`: the outline page of the same state.
- `project-capability.json`: the `catalog` page of the same state.
- `project-sources.json`: the complete snapshot of `rentals`, a project that
  uses sources. Its requirement's `lineage` names the archived change that
  added it and the later one that modified it, each with its proposal
  `sources`, resolved through a locator or shown as a link; its scenarios list
  only the changes that shaped them, one with a locator reference of its own
  and its `note`, and one with a `none` reference and its note; the active change
  `weekly-rent` is `pending`, with an attribution-only proposal reference and a
  source that has only a title; `sourceCoverage` lists every reference per
  source; and a drifted proposal source adds a `source-drift` attention item.

The three `bookshop` snapshots carry the same digest. Regenerate with `go run ./tools/reviewfixtures`,
check with `go run ./tools/reviewfixtures --check`, and prepare the fixture
project for a browser's tests with
`go run ./tools/reviewfixtures --materialize DIR --project bookshop`. See the
[project snapshot reference](../../../docs/reference/project-snapshot.md) for
the contract.

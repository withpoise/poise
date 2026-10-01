## Why

`stele open --workspace` serves the browser workspace only with `--renderer DIR`, because release builds embed the pinned renderer's `compact`, `full`, and `mcp` entries but not its `workspace` entry. A colleague who installs a Stele release cannot open the browser without a local `stele-ui` checkout. The private renderer release `review-ui-v0.1.0-rc.4` now ships the `workspace` entry, so a release can embed it.

## What Changes

- Re-pin the renderer to `review-ui-v0.1.0-rc.4` (tag, asset, SHA-256, and its manifest, which adds the `workspace` entry).
- The pinned-release check requires exactly the `compact`, `full`, `mcp`, and `workspace` entries, and requires the workspace entry's `index.js`, `stylex.css`, and `manifest.json`, with workspace files limited to those and `assets/` files. A pin or archive without them fails the release build before any executable is produced.
- Release builds embed the workspace entry (its entry files and every asset its `manifest.json` lists) beside the `full` entry, verified against the pinned digests.
- `stele open --workspace` without `--renderer` serves the embedded workspace entry, offline and without npm. `--renderer DIR` stays the development override and wins over the embedded renderer.
- A build without an embedded renderer (a contributor build) refuses `stele open --workspace` without `--renderer` with exit code `2` and a message naming `--renderer`, before listening.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-ui-embedding`: adds a requirement that releases embed the pinned renderer's browser workspace entry and that `stele open --workspace` serves it. The capability is introduced by the active `embed-review-ui` change; this change only adds a requirement, so it can archive before or after it.

## Impact

- `internal/stele/review-ui.pin.json` (re-pinned), `scripts/review-ui-release.mts` (entry set and workspace paths), `scripts/build-go.mts` (embed the workspace entry, run the new renderer-only tests).
- `internal/stele/open.go` (no-renderer refusal names `--renderer` for `--workspace`; embedded workspace entry directory as a constant beside `fullReviewRendererDir`), `review_host.go`.
- Tests: `tests/review-ui-release.test.mts`, a `reviewui`-tagged Go test in `internal/stele`, an installed-package test in `tests/review_ui_package_test.go`, and the existing `stele open` unit tests.
- Docs: `docs/reference/cli.md`, `docs/guide/mcp-review.md`, `CHANGELOG.md` (Unreleased).
- No change to the host's guards, routes, or the workspace-host behavior with `--renderer`. The renderer tag already exists; nothing new is published by this change.
- Coordination: `browser-workspace-host` owns the workspace host and its renderer-selection requirement; this change does not modify it. The in-flight `private-distribution` change may also edit the release packaging (`scripts/build-go.mts`, release workflow); whichever merges second rebases.

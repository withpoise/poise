## Why

The renderer release `review-ui-v0.1.0-rc.11` self-hosts the Inter variable fonts (SIL Open Font License 1.1) so the review UI no longer depends on fonts installed on the reader's machine. The workspace host already serves the assets its renderer entry's `manifest.json` lists, but the single-review host (`stele open`) serves only `full/index.js` and `full/stylex.css`, so the `full` entry's stylesheet requests `full/assets/InterVariable.woff2` and gets not found. The MCP Apps document has no host to serve files, so it needs to carry its fonts itself.

## What Changes

- Re-pin the renderer to `review-ui-v0.1.0-rc.11`.
- The single-review host serves the assets its `full` entry's optional `manifest.json` lists (names `assets/<name>` with an allowed extension, including `woff2` with content type `font/woff2`) under the same guards and the same content security policy as every other response, and nothing else under `full/assets/`. It checks every listed asset before listening, as the workspace host does.
- The release check requires nothing new of the `full` entry beyond limiting its non-entry files to a `manifest.json`, `assets/` files, and type declarations; release builds embed the `full` entry whole (its manifest and listed assets, and the font license) beside the workspace entry.
- The MCP Apps document keeps carrying its fonts inline, with no font request and no change to the resource.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-ui-embedding`: adds a requirement that the single-review host serves the renderer's listed assets, such as fonts, and nothing else, and that release builds embed them.

## Impact

- `internal/stele/review_host.go`, `review_host_workspace.go` (shared manifest asset check), `scripts/review-ui-release.mts`, `scripts/build-go.mts`, `internal/stele/review-ui.pin.json`.
- Tests: `internal/stele/review_host_fonts_test.go`, `tests/review-ui-release.test.mts`, the `reviewui`-tagged embedded test, the installed workspace test, and the release-only browser journeys.
- `CHANGELOG.md` (Unreleased). No change to the host's guards, routes, or content security policy: `font-src 'self'` is already allowed.

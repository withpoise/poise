## Context

`review-ui-v0.1.0-rc.11` self-hosts Inter. Its `workspace` and `full` entries each ship `manifest.json`, `assets/InterVariable.woff2`, `assets/InterVariable-Italic.woff2`, and `assets/LICENSE-Inter.txt`, and start their `stylex.css` with `@font-face` rules naming `assets/InterVariable.woff2` relative to the stylesheet. The MCP Apps document carries both fonts inline and adds them with the CSS Font Loading API, so it requests no file. The workspace host already serves the assets its manifest lists; the single-review host does not.

## Goals / Non-Goals

**Goals:** every Stele host shows Inter: the workspace host, the single-review host, and the MCP Apps document; the host stays as tight as before.

**Non-Goals:** changing the content security policy (`font-src 'self'` already holds), the MCP resource (it serves the pinned document as is), or the renderer.

## Decisions

### 1. One manifest check for both hosts

`checkReviewRenderer` checks the assets of a `manifest.json` for either host, and `listedAssetType` decides a request's content type from the same manifest and allowed-extension pattern the workspace host uses. The single-review host adds one route, `full/assets/<name>`, which serves a name only when the manifest lists it. No manifest means no assets, so an older renderer keeps working.

### 2. Pin the full entry's files and embed them whole

`validatePin` limits a `full` entry's files to its entry files, `manifest.json`, `assets/` files, and type declarations. `build-go.mts` embeds every `dist/full/` file of the pin, as it does for `workspace`. The license is embedded and not served, as the Open Font License asks for it to travel with the fonts.

### 3. Verification

Proposed, awaiting approval.

| Scenario | Level | Evidence ID | Placement | Rationale |
| --- | --- | --- | --- | --- |
| Serve the fonts a single-review page names | unit | `scn.reviewuiembedding.3b740ce6a8a2.unit` | `internal/stele/review_host_fonts_test.go` | In-process HTTP over a temporary renderer shows the type, policy, and refusals. |
| Refuse an unusable asset manifest | unit | `scn.reviewuiembedding.c40d46e9cf94.unit` | `internal/stele/review_host_fonts_test.go` | The refusal comes before listening. |
| Embed the single-review fonts in a release | unit | `scn.reviewuiembedding.3d736acc1cc0.unit` | `tests/review-ui-release.test.mts` | The release check is pure logic over a pin. |
| Embed the single-review fonts in a release | integration | `scn.reviewuiembedding.3d736acc1cc0.integration` | `internal/stele/review_full_embedded_test.go` | Only the real embedded files show the build copied the assets. |

The renderer's browser evidence for Inter (computed fonts in the workspace, the single-review page, and the MCP document) lives in `stele-ui`; the installed browser journeys here assert the loaded `Inter` face and the served font types.

## Risks / Trade-offs

- A renderer whose manifest lists a file type the host does not allow fails at start, not at request time, which is the workspace host's rule too.

## Migration Plan

Merge with the re-pin; the next release embeds rc.11. Rollback: re-pin to rc.10, whose `full` entry has no manifest.

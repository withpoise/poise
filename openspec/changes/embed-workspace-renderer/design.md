## Context

`embed-review-ui` embeds a verified, pinned `@stele/review-ui` release in release builds: `scripts/build-go.mts` downloads the pinned asset with `STELE_RELEASE_TOKEN`, `scripts/review-ui-release.mts` verifies it against `internal/stele/review-ui.pin.json`, and the build copies a fixed list of `compact`, `full`, and `mcp` files into `internal/stele/reviewui/dist`, which the `reviewui` build tag embeds. `browser-workspace-host` added `stele open --workspace`, which already reads an embedded `reviewui/dist/workspace` directory when one exists and otherwise refuses with a message naming `--renderer`. Nothing puts the workspace entry there, and the pin check accepts only three entries.

`stele-ui` released `review-ui-v0.1.0-rc.4`, whose manifest adds a `workspace` entry with `dist/workspace/index.js`, `dist/workspace/stylex.css`, and `dist/workspace/manifest.json` (an asset list, empty in rc.4). Contributor builds embed no renderer and must keep building without the private release.

## Goals / Non-Goals

**Goals:** an installed release serves `stele open --workspace` with no `--renderer`, offline; the pin check requires the workspace entry so a release can never ship without it; `--renderer DIR` stays the development override; a renderer-free build refuses clearly.

**Non-Goals:** changing the workspace host's routes, guards, or renderer validation (owned by `browser-workspace-host`); changing the renderer; distributing Stele (owned by `private-distribution`); embedding the workspace in contributor builds.

## Decisions

### 1. Re-pin to rc.4 from the release's own manifest

Replace the pin's tag, asset, SHA-256, and manifest with those of `review-ui-v0.1.0-rc.4`: download the asset with `gh release download`, take `review-ui.manifest.json` from the archive verbatim, and take the SHA-256 from the archive bytes and the release notes. `node scripts/review-ui-release.mts download <dir>` then proves the pin against the tagged revision and every file digest. The repository has no pin-writing command; adding one was considered, but one re-pin per renderer candidate does not justify more release tooling, and the existing download check catches any transcription error.

### 2. Exact entry set and constrained workspace paths in the pin check

`validatePin` requires the entries `compact`, `full`, `mcp`, and `workspace`, in that order, as the renderer's release check does. It requires the workspace entry to contain `dist/workspace/index.js`, `stylex.css`, and `manifest.json`, and allows otherwise only `dist/workspace/assets/<name>` files with the host's allowed asset extensions. `verifyArchive` accepts `dist/workspace/` paths and requires the three workspace files, so an archive missing one fails before extraction. Alternative: accept any entry set and embed whatever the manifest lists. Rejected: a pin silently lacking the workspace would produce a release whose `--workspace` refuses at runtime, which is the failure this change removes.

### 3. Embed the workspace entry's files from the pin

`build-go.mts` keeps its fixed `compact`, `full`, and `mcp` file list and adds every file of the pinned `workspace` entry (entry files and listed assets), each extracted from the verified archive into `reviewui/dist/workspace/`. Deriving the workspace list from the pin keeps future assets embedded without another script change; the host's own manifest check still serves only listed assets. The release-only Go and installed tests the build runs gain the new workspace test.

### 4. Embedded entry is the default; `--renderer` overrides

`openRenderer` already prefers `--renderer DIR` and otherwise takes the embedded entry. Name the embedded workspace directory as a constant beside `fullReviewRendererDir` so both entries are declared in one place. For a build with no embedded renderer, `--workspace` gets its own refusal naming `--renderer` (today it gets the scoped message, which suggests `stele review --json` and `stele mcp` and does not name `--renderer`). The scoped `stele open` message is unchanged. Exit code stays `2`, before listening.

### 5. Verification

The levels are in `linkage-plan.json` (Proposed, awaiting approval). The installed-release scenario needs the real packed package with the real embedded bytes, so it is an e2e test gated on `STELE_EMBED_REVIEW_UI=1`, like the existing installed renderer tests, and checks served bytes against the pinned workspace digests over HTTP; rendering the workspace in a browser is `stele-ui`'s evidence, not Stele's. The pin refusal, the `--renderer` override, and the renderer-free refusal are in-process logic with stubbed files and listeners, so unit tests suffice; the archive half of the pin refusal reuses the verified release archive and runs only in release-only runs, as the existing negative archive test does.

## Risks / Trade-offs

- The installed test packs with `npm pack --json`; on a machine whose npm wrapper prefixes that output, the test fails to decode the inventory while CI passes → report it, do not bypass the wrapper.
- rc.4's manifest changes every pinned digest, so the existing renderer-only suites (canonical fixtures, MCP Apps journey, `stele open` journey) must pass against rc.4 too → run the full release-only suite once locally and in CI.
- `private-distribution` may edit `build-go.mts` or the release workflow concurrently → keep this change's edits to the renderer staging block; the second to merge rebases.
- A workspace asset added in a later renderer would be embedded automatically → the pin check limits it to `assets/` files with allowed extensions, and the host validates them before listening.

## Migration Plan

Merge with the re-pin; the next Stele release embeds the workspace. No configuration changes. Rollback: re-pin to rc.3 and revert the entry-set check, which restores `--renderer`-only workspace use.

## Open Questions

None.

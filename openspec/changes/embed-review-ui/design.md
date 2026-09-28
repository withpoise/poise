## Context

`mcp-review-interface` publishes the phase-aware `ReviewSnapshotV1` contract, canonical fixtures, structured MCP tools, and server-authoritative action semantics. It intentionally does not publish product presentation. `stele-ui` owns the compact MCP Apps surface and full review, while this change makes an installed Stele release able to consume one exact renderer build.

## Decisions

### Local-first implementation order

Build and exercise the loopback review host against the current local `stele-ui` renderer build before release packaging. This is a development milestone, not a distributable build: it must use the same guarded Stele review services and loopback/token/host/origin protections planned for the release host, and must not expose write actions through the existing Tailscale preview. Use a real project change to prove that Plan Review can load, request changes with a note, persist the decision, and refresh from Stele's authoritative snapshot. Then pin, verify, and embed the private release asset for the offline release path below. This ordering does not relax any release requirement or evidence entry.

### 1. Pin one renderer release

The repository commits a pin containing the private `jensvansteen/stele-ui` release tag (`review-ui-v0.1.0-rc.3`; rc.1 omitted packed header artwork and rc.2 preceded the corrected MCP bridge), asset filename, asset SHA-256, package name, exact version, per-file digests, and supported snapshot versions. The release asset is the `npm pack` tarball of the committed renderer build, attached to a release in the private repository. Release CI downloads only that exact asset with a read-only GitHub token into an ignored directory, verifies the asset SHA-256 before extraction, then checks the package manifest, its build revision against the release tag's commit, and every declared file digest. Any mismatch fails before producing an executable. No renderer source or generated bundle is committed to Stele. The UI repository keeps its package private and needs no npm registry publication, scope change, or registry credential.

The agreed package interface is `review-ui.manifest.json` at the root of `@stele/review-ui`. Its `schemaVersion` is `1`; it has `package`, `version`, `buildRevision`, `supportedReviewSnapshotVersions`, and `entries`. `entries` has exactly `compact`, `full`, and `mcp` in this package version, with each entry's `files` listing package-relative `path` and `sha256` for every file it needs. Stele verifies all listed digests and embeds the `mcp` and `full` assets it serves; `compact` is also declared and verified because it is a distributable entrypoint. A VS Code entry is deferred to a later package version, not silently accepted or required here. The asset checksum protects the archive as fetched; the manifest protects each extracted file and the renderer compatibility claim.

### 2. Keep the runtime offline

The renderer is embedded in release executables. Installed Stele serves the MCP Apps resource and local full-review assets from those files without npm, network access, or access to the renderer source repository. Contributor builds can omit the renderer and retain all structured tools. Release CI and trusted same-repository PR CI need authenticated access to the private UI repository to run renderer-dependent Stele evidence; forked PRs never receive the token. Trusted PR CI retains the verified temporary asset copy through Stele's separate evidence run, then its ephemeral runner is discarded. Neither the token nor the downloaded tarball is committed or included as a separate distributable artifact.

### 3. Keep the server authoritative

`stele_open_review` returns the structured snapshot and, when the verified renderer is present, references `ui://stele/review/v1`. The renderer consumes tool results and invokes declared tools; it never reads repository files, executes commands, or constructs URLs. `stele_open_full_review` validates the expected digest and returns a server-created opaque target preserving phase, scope, selection, revision, and digest.

### 4. Use a loopback-only full-review host

The host starts lazily on `127.0.0.1` with an ephemeral port and an unguessable process token. It validates loopback peer, `Host`, `Origin`, and token before serving embedded assets or performing actions. It uses a same-origin no-network CSP and routes snapshot, evidence, approval, and human-review actions through the same guarded services as MCP.

### 5. Verify the fixture corpus and the real journey

Release CI renders every canonical plan and implementation fixture in compact and full surfaces through the installed server. The renderer compatibility harness reads `data-stele-ready` (the displayed snapshot digest, set after rendering completes), `data-stele-phase`, and `data-stele-scope` (`<kind>:<id>`) from the review root. It checks one `data-stele-status` element with `data-stele-value` for each of the four independent states, `data-stele-attention-total` and one `data-stele-attention` per shown item, and one `data-stele-action` control per offered action kind. Decision controls and inputs carry `data-stele-decision` and `data-stele-input`. These are attributes only, never presentation or authority. The harness also runs the MCP Apps journey, offline installed-package test, and real-host visual recording. The canonical fixtures are the compatibility boundary between open Stele and `stele-ui`.

## Follow-up boundary

The renderer package is implemented and visually verified in `stele-ui`. This change only integrates the already-built package and verifies the transport, packaging, and compatibility boundary.

## Approved verification levels

Approved by the maintainer in chat on 2026-09-26. The canonical approval records are in `linkage-plan.json`.

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
| --- | --- | --- | --- | --- |
| Serve the embedded renderer offline | e2e | `scn.mcpreview.4c97750e21ee.e2e` | `tests/package_install_test.go` | Only an installed offline package proves the end-user path. |
| Refuse an incompatible renderer bundle | unit | `scn.mcpreview.c3445d2f415a.unit` | `internal/stele/renderer_bundle_test.go` | Digest and version verification is pure bundle logic. |
| Degrade to structured review without a renderer | integration | `scn.mcpreview.f84c1dd59d4a.integration` | `internal/stele/mcp_server_test.go` | A real MCP client proves the fallback tool contract. |
| Open an interactive review | e2e | `scn.mcpreview.b848e5375a77.e2e` | `tests/review-ui/mcp-apps.spec.mts` | An installed host must render the real compact UI. |
| Run evidence from the interface | e2e | `scn.mcpreview.345c7a257004.e2e` | `tests/review-ui/mcp-apps.spec.mts` | The action must cross the bridge, runner, and snapshot refresh. |
| Open the full review with its context | integration | `scn.mcpreview.0f542a974775.integration` | `internal/stele/review_http_test.go` | The MCP action and local host must preserve review context. |
| Refuse a stale full-review request | unit | `scn.mcpreview.86bfd0f14cdb.unit` | `internal/stele/review_open_test.go` | Digest conflict is decided before issuing a target. |
| Reject unauthorized local review requests | integration | `scn.mcpreview.b20631628495.integration` | `internal/stele/review_http_test.go` | Crafted HTTP requests prove the host's access checks. |
| Render every canonical fixture | e2e | `scn.mcpreview.56220f85d117.e2e` | `tests/review-ui/fixtures.spec.mts` | The installed renderer must cover the entire contract corpus. |
| Exclude product presentation from open Stele | integration | `scn.mcpreview.b7f336f20b8c.integration` | `tests/package_install_test.go` | Source and tarball inspection proves the ownership boundary. |

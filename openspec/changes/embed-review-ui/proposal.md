## Why

The contract release deliberately stops at canonical `ReviewSnapshotV1` data and authoritative actions. A rendered review belongs in `stele-ui`, where the compact MCP Apps surface and complete Plan Review and Implementation Review can evolve with the shared design system. Stele still needs a verified integration boundary so an installed release can expose that renderer without npm access, network access, or trust in client-provided URLs.

## What Changes

- Pin one private `stele-ui` GitHub Release asset by tag, package version, asset filename and SHA-256, then verify its manifest and per-file digests in release builds.
- Embed the verified compact and full-review bundles only in release artifacts.
- Expose the compact renderer through the `ui://stele/review/v1` MCP Apps resource and hand off to a server-owned loopback full-review target.
- Add renderer compatibility checks for every canonical plan and implementation fixture.
- Add the installed-server MCP Apps journey, offline packaged-install coverage, and visual recording evidence.
- Keep structured MCP review data and actions working when a renderer is absent.

## Capabilities

### New Capabilities

- `review-ui-embedding`: Integrate the `stele-ui` renderer with exact pinning, verified release embedding, MCP Apps resource serving, and local full-review handoff.

## Impact

- Adds release-only renderer fetching and embedding to `internal/stele`, build scripts, release CI, and packaged-install tests.
- Adds the local full-review host and renderer-dependent MCP metadata.
- Depends on the merged `mcp-review-interface` contract and the private `review-ui-v0.1.0-rc.3` release asset containing `@stele/review-ui` with `ReviewSnapshotV1` support. Release CI and trusted same-repository PR CI use an authenticated read token; users need no GitHub access, and forked PRs do not receive the token.
- Presentation source, visual design, accessibility, and renderer implementation remain in `stele-ui`.
- Does not add GitHub persistence, hosted review, or native SwiftUI implementation.

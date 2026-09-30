## Why

A reviewer can only see the full Plan Review or Implementation Review through an MCP Apps host today: the release build embeds the pinned `@stele/review-ui` renderer, but the loopback full review starts only from the `stele_open_full_review` MCP tool, and the local host behind it is compiled only into renderer builds and the `localreview` development tool. Someone working from a terminal has no way to open the review they are asked to approve. Approvals the host records must also pass verification afterwards, which they do not today: approvals recorded through MCP carry `via: mcp-ui`, which plan validation rejects (jensvansteen/stele#77).

## What Changes

- Add `stele open --change ID | --specs`, with the review options of `stele review` (`--phase`, `--path`, `--requirement`, `--scenario`), `--no-browser`, and `--idle-timeout DURATION`. It validates the selection, starts a local review host on `127.0.0.1` at a random port with an unguessable per-session token, prints the URL on standard output, and opens it in the system browser unless `--no-browser` is given. It runs until interrupted or idle.
- Compile the local review host into every build. Only the renderer files stay release-only: a build without the embedded renderer refuses `stele open` with a message that names the alternatives and exits with code `2`, before opening a port.
- Harden the host for a long-lived browser session: exact `Host` and `Origin` checks against DNS rebinding and cross-site requests, same-origin JSON-only mutations, a no-network content security policy that also allows same-origin media, and no caching.
- Host capabilities are run evidence, approve plan entries, and record a review decision, each through the existing shared services with the displayed digest. Plan approvals from the browser record `via: local-review` and the reviewer's name. The full review opened through `stele_open_full_review` uses the same host and records the same provenance.
- Serve the scope's `UiReviewV1` as JSON and its capture media (screenshots, diffs, recordings) by digest, only for references a stored capture result names, contained in `artifacts/ui/`, within the declared size, matching the digest, with the declared media type.
- Serve the `ProjectSnapshotV1` of the project as JSON, with the outline and capability pages of `stele project`, for a future project view. No renderer view uses it in this change.
- Accept `mcp-ui` and `local-review` approvals in plan validation (fixes #77).

## Capabilities

### New Capabilities

- `review-host`: The local browser review host: the `stele open` command, request guards, host actions through recorded services, evidence media and UI review serving, the project snapshot route, and the host lifetime.

### Modified Capabilities

- `verification-strategy`: `Record and enforce approvals` adds the `local-review` provenance, and a scenario that verification accepts every recorded provenance.

## Impact

- New command `stele open`; `stele review` is unchanged. The help text, `docs/reference/cli.md`, `docs/guide/mcp-review.md` and a new guide section for the browser review, and `CHANGELOG.md`.
- `internal/stele`: the host moves out of the `localreview || reviewui` build tags and serves the renderer from the embedded file system instead of temporary copies; `stele_open_full_review` reuses it; `tools/review-local` keeps serving a local renderer directory through it. Standard library only.
- Plan validation accepts two more `via` values; existing plans are unaffected.
- Depends on jensvansteen/stele#76 (`project-snapshot`, which adds `ComposeProjectSnapshot` and `stele project`): implementation merges `main` after #76 lands. Archive after `mcp-review-interface`, which modifies the same `verification-strategy` requirement, and after `embed-review-ui`, whose full-review host this change reuses.
- No hosted review, remote access, UI discovery or capture from the browser, or project view in the renderer.

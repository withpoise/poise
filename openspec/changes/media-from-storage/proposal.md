## Why

Since `stored-media`, `stele open` serves every medium from the workspace and uses artifact storage only when a local file is missing. A reviewer cannot tell whether the bucket actually holds what the review shows, and a team that treats the bucket as the record of its evidence (a CI job uploads, people review from any machine) wants the browser to show exactly what was stored, not whatever happens to lie in the reviewer's `artifacts/` directory. The maintainer asked that the review browser's captures, diffs, recordings, thumbnails, design images, and Playwright attachments come from the bucket by choice, not only as a fallback.

## What Changes

- `stele open --media local|storage`, and the same choice as `review.media` in `stele.config.json`. The command-line option overrides the configuration; the default is `local`, which is today's behavior. Any other value exits with code `2`.
- With `storage`, the host fetches every medium a review references from the configured bucket first, through the same verified path as the fallback (key from the digest and configuration, presigned `GET` of at most 60 seconds, no redirects, size and digest checked, bytes kept in the session's temporary directory). Only when the bucket answers that the object does not exist does it serve the matching local file, still digest-checked. Any other storage failure is shown as unavailable instead of silently falling back to the workspace.
- `stele open` with `storage` refuses to start, with exit code `2` and a message naming what is missing, when `artifactStorage` is not configured or `AWS_ACCESS_KEY_ID` or `AWS_SECRET_ACCESS_KEY` is unset, for scoped and `--workspace` hosts alike.
- The media status route `api/media/<hex>` reports, in storage mode, `source` as where the medium was or will be served from, and `stored: true|false` once this session asked the bucket for it. Local mode answers exactly as today.
- A medium fetched from storage is served from the session directory for the rest of the host's lifetime, without another request, and is removed when the host stops (unchanged from `stored-media`, now also for media that exist locally).
- Documentation: `stele open` options and `review.media` in the CLI reference, the storage-first mode in "Media from artifact storage" of the MCP review guide, a remote review example (`stele open --workspace --media storage …` with credentials loaded from a private environment file) in the continuous integration guide, and the changelog.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-host` (in flight, changes `review-host` and `stored-media`): two new requirements, one choosing the host's media source from the command line or configuration and refusing an unusable `storage` choice at startup, and one serving media from artifact storage first in `storage` mode with the status fields and the session cache. The requirements of `stored-media` are unchanged and keep describing `local` mode.

## Impact

- Code: `internal/stele/open.go` and `cli.go` (option, configuration, startup check), `review_host_remote.go` (`reviewConfig` gains `media`), `review_host.go` and `review_host_media.go` (storage-first media resolution for scoped and workspace hosts), `review_host_storage.go` (status fields, absence versus failure). No new dependency.
- Tests: `internal/stele/review_host_storage_test.go` and `review_host_test.go` (with `review_host_workspace_test.go`) against the existing in-process fake S3 and its request log.
- Contracts: `UiReviewV1`, review snapshots, and their digests are unchanged. The status route gains the optional `stored` field. No renderer change is needed; a renderer may show the source.
- Archive order: archive after `review-host` and `stored-media`, which add the `review-host` capability and the requirements this change builds on.

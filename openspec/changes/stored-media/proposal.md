## Why

A specification should always be browsable with the visuals that prove it: screenshots, diffs, recordings, design images, and test videos. Today only part of them can be stored, and only when someone runs `stele artifacts push`: `artifact-storage` left design coverage thumbnails, committed baselines, and design images out, uploads only on request, and the local review host of `stele open` serves media only from `artifacts/ui/`, answering `404` for a file that exists only in storage (jensvansteen/stele#88) and serving no Playwright attachment at all. A reviewer who pulls a branch, or opens a review months later, sees broken images where the evidence should be.

The maintainer chose Hetzner Object Storage, a Ceph-based S3-compatible service whose documentation does not say whether it honors `If-None-Match: *` or `x-amz-checksum-sha256` on `PUT`, so the upload's conditional write must degrade safely instead of failing every push or silently relying on a header the service ignores.

## What Changes

- **Every asset kind is stored**: UI capture and preview media (expected, actual, diff, recording, accessibility, interaction), committed baselines, design coverage thumbnails, design images of provider `file`, and Playwright attachments (videos, screenshots, traces). Generated records gain `remote`; committed files are never changed.
- **Automatic upload** (behavior change for projects that configure `artifactStorage`): with the new `artifactStorage.upload` at its default `auto`, every command that writes evidence (`stele test`, `stele validate`, `stele check`, the review host's run action) or UI records (`stele ui discover`, `stele ui capture`, with or without `--preview`) uploads what it just recorded. A failed upload never changes an outcome or verdict: each artifact not stored is reported on standard error, with a count and a GitHub Actions warning, and `stele artifacts push` retries it. `required` makes such a run exit with code `1`; `manual` keeps upload explicit.
- **The review host serves every kind, local-first**: capture and preview media, thumbnails, committed baselines, design images, and Playwright attachments. When no local file qualifies and storage is configured with credentials in the environment, it fetches the object from the configured bucket through a presigned `GET` of at most 60 seconds, verifies size and digest, and serves it from its own origin with byte ranges; the content security policy stays same-origin and no storage URL reaches the browser. An attachment that is not an image, video, or JSON is only offered as a download. A read-only media status route tells the renderer, per digest, whether media comes from the local file or storage, or why it is unavailable.
- **Implementation review snapshots present test attachments** beside the executions that recorded them, with digests, so a renderer can request them.
- **Upload compatibility**: `artifactStorage.compatibility` (`auto`, default; `strict`; `plain`). In `auto`, a `PUT` rejected as unsupported (`501`, or `400` with `NotImplemented`, `InvalidArgument`, or `InvalidRequest`) is followed by a fresh `HEAD` and, when the key is still absent, one `PUT` without `If-None-Match` and `x-amz-checksum-sha256`, and the rest of the run uses that form. `strict` never falls back; `plain` always uses `HEAD` then `PUT` without the two headers. The signed payload hash keeps the service-side integrity check in every mode, and Stele never sends a `PUT` for a key its `HEAD` found.
- **Kept forever**: Stele never deletes, expires, or locks objects. The guide adds a Hetzner Object Storage configuration (`https://<location>.your-objectstorage.com`, region `fsn1`, `nbg1`, or `hel1`), local read credentials for viewing, and retention guidance: no lifecycle expiration on the prefix, and optional Object Lock chosen at bucket creation, never enabled by Stele, whose compliance mode cannot be ended early.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `artifact-storage` (in flight, change `artifact-storage`): `Configure S3-compatible artifact storage` gains `upload` and `compatibility`; `Upload artifacts once, by content` collects every asset kind and gains the fallback and plain form; a new requirement uploads automatically after the run that records the artifacts.
- `review-host` (in flight, change `review-host`): `Serve UI review and evidence media from local artifacts` serves every asset kind; a new requirement serves stored media through the host and reports media availability.
- `review-service`: a new requirement presents test attachments in implementation snapshots.

## Impact

- `internal/stele`: `artifacts_config.go` (`upload`, `compatibility`), `artifacts_push.go` (collection of thumbnails, design images, and baselines; automatic upload entry point), `artifacts_store.go` (fallback and plain form), `artifacts_url.go` (host fetch), `runner.go`/`runner_reports.go` and the `stele ui discover`/`capture` paths (automatic upload after records are written), `review_host.go` and `review_host_media.go` (all kinds, stored fallback, status route, session directory), the review composer (attachments), and the in-process fake S3 with modes that reject or ignore conditional headers.
- Projects with `artifactStorage` configured start uploading from `stele test` and `stele ui` commands; `upload: manual` restores the previous behavior. Projects without it are unchanged.
- `ReviewSnapshotV1` gains optional attachments on executions; snapshots without attachments, including the canonical fixtures, are unchanged. `UiReviewV1` is unchanged.
- No new Go or npm dependency.
- Documentation: `docs/reference/cli.md`, `docs/guide/mcp-review.md`, `docs/guide/continuous-integration.md`, `docs/guide/ui-verification.md`, `CHANGELOG.md`.
- The pinned private renderer (`@stele/review-ui`) needs a follow-up release to show attachments, thumbnails, and design images and to read the media status route; until then it shows what it shows today.
- Dependencies: builds on the merged `review-host` (#86) and `artifact-storage` (#84) changes, whose capabilities are not archived yet; the MODIFIED requirements reuse their Verification-IDs. Archive this change after both, and after `embed-review-ui` and `mcp-review-interface`, which `review-host` must follow. `review-contract-enrichment` modifies another `review-service` requirement; this change only adds one.

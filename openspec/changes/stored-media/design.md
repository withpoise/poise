## Context

See `proposal.md` for why. Today:

- `stele artifacts push` (`artifacts_push.go`) collects evidence attachments and the media references of `artifacts/ui/results.json` and `artifacts/ui/preview/results.json`, and uploads only when run. Design coverage thumbnails (`UiDesignCell.Thumbnail`, a `UiMediaRef` under `artifacts/ui/` in stored inventories under `artifacts/ui/inventories/`) and design images of provider `file` (`UiDesign` and `UiDesignCell` locators with a digest, committed files) are not collected. Committed expected images may lie in the plan's `baselineDir` (`ui_manifest.go`).
- Evidence attachments (`TestAttachment`) carry `digest` and `bytes` only when storage is configured; no review snapshot presents them.
- `reviewHostHandler.media` (`review_host.go`) serves `media/<hex>` through `ReviewMedia` (`review_host_media.go`), which accepts only capture and preview media of `UiReviewV1`, reads only inside `artifacts/ui/`, checks size and digest, and answers `404` otherwise. `http.ServeContent` provides byte ranges. Every response carries a `'self'`-only content security policy.
- `artifactLink` (`artifacts_url.go`) presigns a `GET` offline with credentials from `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_SESSION_TOKEN`; the `artifact-storage` spec already allows returning such a link to "a trusted review host at request time". `artifactHTTPClient` never follows redirects.
- `artifactStore.upload` (`artifacts_store.go`) always sends `If-None-Match: *` and `x-amz-checksum-sha256`.
- Thumbnails are excluded from the inventory's approval digest (`withoutThumbnails`), so writing `remote` into a stored inventory does not make a UI mapping stale.
- Hetzner Object Storage documents location endpoints `https://fsn1.your-objectstorage.com`, `https://nbg1.your-objectstorage.com`, and `https://hel1.your-objectstorage.com`, with the location as signing region ([using S3 tools](https://docs.hetzner.com/storage/object-storage/getting-started/using-s3-api-tools/)); its [supported actions](https://docs.hetzner.com/storage/object-storage/supported-actions/) do not say whether `PUT` honors `If-None-Match` or checksum headers. Object Lock must be enabled at bucket creation and compliance mode cannot be ended early ([Object Lock retention](https://docs.hetzner.com/storage/object-storage/howto-protect-objects/protect-object-lock-retention/)).

## Goals / Non-Goals

**Goals:**

- Every visual and evidence asset that a record or plan references reaches storage without a separate step, and is kept forever.
- A reviewer with read credentials sees every kind in `stele open` exactly as local files, including video seeking, whatever machine produced them.
- Nothing changes offline or without credentials, except that the renderer can explain a missing medium.
- Uploads work on services that reject or ignore conditional headers, without ever overwriting a key Stele found or deleting anything.

**Non-Goals:**

- Remote design providers such as Figma: their locators are URLs, not files; their thumbnails are stored.
- Restoring fetched files into the workspace, a persistent download cache, or prefetching.
- Changing `UiReviewV1` or the digests of snapshots without attachments.
- The renderer's presentation of attachments and the status route: a follow-up release of the private `@stele/review-ui`.
- Configuring buckets (lifecycle, versioning, Object Lock); Stele only documents it.
- A verification finding for artifacts that are not stored; see Open Questions.

## Decisions

### 1. Upload at the end of the command that records, not in a separate step

Every command that writes evidence or UI records uploads the digests of the records it just wrote, through the same code as `stele artifacts push` narrowed to those digests, after its records are on disk. The set is deterministic (exactly this run's references), the order is ascending digest, and an interrupted upload leaves records a later push completes.

- The failure rule separates evidence from storage: a storage outage must never change a test outcome or verdict, which come only from deterministic checks. With `auto`, every artifact not stored is reported on standard error, with a count, a `::warning` in GitHub Actions, and `stele artifacts push` named to retry; the exit code is the command's own. `required` turns a would-be `0` into `1` for projects whose every runner has credentials and that want a red job when anything is not stored; `manual` restores today's explicit push.
- Missing credentials are reported once, with no request, so a developer without keys sees a clear note on every local run rather than a failure (unless `required`).
- *Alternative: only `stele artifacts push`, run by CI.* It is today's behavior, and it is easy to forget a step or run it in the wrong job; the maintainer asked for automatic upload.
- *Alternative: upload in the background during the run.* Nondeterministic ordering and output, and a race with record writes.
- *Alternative: a verification finding for records without `remote`.* A deterministic gate across jobs, but it adds a diagnostic to `verify` and cannot see design images, which have no record; deferred.

### 2. Collect every asset kind, and never write committed files

Push and automatic upload collect evidence attachments; capture and preview media, including committed expected images; thumbnails of stored inventories; and design images of provider `file` from the UI plans and stored inventories. Generated records (evidence, UI results, stored inventories) gain `remote`. Committed files (UI plans, baselines, design images) are never written, so a design image named only in a plan has no `remote` record and is checked with a `HEAD` on every push. A design image's content type is the image type its leading bytes show (PNG, JPEG, WebP), otherwise `application/octet-stream`.

### 3. Proxy through the host instead of redirecting to storage

The host fetches the object and serves it from its own origin.

- It keeps the content security policy `'self'`, so the `review-host` guard requirement and its scenario stay unchanged. A redirect needs the storage origin in `img-src` and `media-src`, which is per configuration (virtual-hosted `https://<bucket>.<host>` or path-style), and weakens the no-network policy.
- The host verifies size and SHA-256 before a byte reaches the renderer, the same integrity rule as local files. A redirect hands the browser whatever storage returns.
- The presigned link never reaches the browser, its history, cache, developer tools, or a copied address.
- Byte ranges and video seeking come from `http.ServeContent` over the verified file, without depending on the storage service's range and CORS behavior.
- *Alternative: redirect (issue #88's proposal).* Simpler, no local bytes, and playback starts sooner. Rejected for the reasons above.
- *Alternative: stream storage ranges through without a full download.* A partial response cannot be checked against the digest. Rejected: Stele serves only verified bytes.

Cost: the first request for a large recording waits for the whole object, bounded by its size limit. Later ranges come from the session file.

### 4. Fetch from the configured storage by digest, through the link service

Keys are content-addressed, so the host derives the key from the digest and the configuration and ignores the endpoint and bucket a record's `remote` names. A pulled branch can change records; deriving from configuration means signed requests only ever go to the configured endpoint, and objects stored before a record gained `remote` (or design images, which never do) are still found. The host calls `artifactLink` in process with an expiry of `min(60s, maxUrlExpirySeconds)` and sends one `GET` with `artifactHTTPClient`. Errors are redacted with `redactedNetworkError`; the link is never formatted into a message.

- *Alternative: fetch only when `remote` matches the configuration.* Safe too, but misses design images and older objects.
- *Alternative: a header-signed `GET`.* A second signing path for no gain.

### 5. Serve every kind with safe media types

The host accepts a digest only through a reference its scope presents, and reads a file only at the path that reference names, contained in the project. Capture, preview, and thumbnail files stay under `artifacts/ui/`, except committed expected images under `baselineDir`. Attachments are arbitrary runner output, and the host origin holds the session token, so only images, videos, and JSON are served inline; anything else, such as a trace ZIP or an HTML report, is `application/octet-stream` with `Content-Disposition: attachment` and `nosniff`, so it can never run as a page of the host. Design images are served only when their leading bytes are PNG, JPEG, or WebP, bounded by the configured image limit.

### 6. Attachments in the implementation snapshot, not in a host-only route

Executions in `ReviewSnapshotV1` gain optional `attachments` (name, content type, path, digest, bytes), composed from the stored evidence the snapshot already reflects. It is deterministic, belongs to the same reviewed state, and lets any client (MCP, the host, a future pull-request view) show the evidence. It never carries `remote` or a link. Snapshots of evidence without attachments, including the canonical fixtures, stay byte-identical. The change adds a `review-service` requirement instead of modifying `Compose canonical phase-aware review snapshots`, which `review-contract-enrichment` modifies.

- *Alternative: a host route listing attachments per scenario.* Hides evidence from MCP clients and duplicates composition.

### 7. A per-session temporary directory and a status route

Verified bytes are written to an `os.MkdirTemp` directory created when the host starts, via a temporary file renamed after the digest matches; one fetch per digest runs at a time. The directory is removed when the host stops, including on interrupt and idle timeout. Nothing is written into the project.

`GET <token>/api/media/<hex>` answers JSON `{"digest", "source": "local" | "storage" | "unavailable", "reason"?, "message"?, "status"?, "code"?}` under the same guards and reference checks as `media/<hex>`. It decides from local files, configuration, environment, and the host's memory of fetches in this session, and sends no request. Availability depends on the environment, so it never enters a snapshot. The media route itself keeps answering `404` for unavailable media, so today's renderer degrades exactly as before.

### 8. Upload compatibility: detect rejection, configure for silence

A service can honor conditional headers, reject them, or ignore them.

- **Rejection is detectable.** In `auto`, a conditional `PUT` answered `501`, or `400` with `NotImplemented`, `InvalidArgument`, or `InvalidRequest`, triggers one fresh `HEAD` and, if the key is still absent, one plain `PUT`; later artifacts of the run go straight to plain. The fallback requests are single attempts, so the per-artifact retry budget stays within the existing 5 seconds. `BadDigest`, `XAmzContentSHA256Mismatch`, `SignatureDoesNotMatch`, `401`, and `403` never trigger it.
- **Ignoring is not detectable without an overwrite**, which Stele forbids. `plain` exists for such services and for those that answer with an unrecognized error; `strict` for services where dropping the precondition is unacceptable.
- **Why plain is safe.** The key is the content's digest and the signed `x-amz-content-sha256` makes the service reject any other bytes, so plain keeps integrity; only the stored checksum attribute is lost. Stele still never sends a `PUT` after a `HEAD` found the key. The residual case is two jobs racing between `HEAD` and `PUT`: both write identical bytes; on a versioned or Object Lock bucket the earlier version stays.
- The fallback is deterministic for a given sequence of answers and is reported in the output (`"compatibility": "conditional" | "plain"` in JSON, one note line in human output); records never mention it.
- *Alternative: always plain.* Loses the race guarantee on services that honor it.
- *Alternative: probe the service with a test object.* Leaves an object Stele can never delete.

### 9. Retention is documentation

Stele never deletes, expires, or locks. The guide recommends no lifecycle expiration rule on the prefix, and describes Object Lock as an optional, irreversible bucket-creation choice: governance mode for protection an administrator can lift, compliance mode only when retention obligations require it, since it cannot be ended early. Stele never enables either. For viewing, the guide recommends a separate read-only key where the service supports it.

## Risks / Trade-offs

- [Every local `stele test` now contacts storage when credentials are set] → Only this run's digests, `HEAD` first, content-addressed, so reruns cost one `HEAD` per artifact; `upload: manual` opts out.
- [A storage outage hides missing uploads in a green job] → Warnings on standard error and in GitHub Actions; `upload: required` for a red job; `stele artifacts push` retries.
- [A large recording delays first playback until fully fetched] → Bounded by its size limit; the status route lets the renderer say it is loading; streaming unverified ranges is rejected on purpose.
- [Hetzner answers conditional headers with a code outside the list] → Reported with status and code; `compatibility: plain` resolves it.
- [A service silently ignores `If-None-Match`] → Content-addressed keys make the race write identical bytes; documented.
- [An attachment is hostile HTML] → Served only as a download with `nosniff`, under the unchanged policy.
- [The temporary directory fills a small disk] → Only media the reviewer opens are fetched; removed on stop.
- [Until the renderer release, attachments and the status route are not shown] → The host and snapshot contracts are ready; documented.

## Open Questions

- Should a later change add a verification finding, such as `ARTIFACT_NOT_STORED`, so `stele check` fails when a referenced artifact has no `remote`? Deferred; this change reports at upload time.
- Should a later change let `stele open --restore-media` write verified fetched files into `artifacts/` for offline sessions? Deferred; this change never writes into the project.
- Can the maintainer run one manual push against a real Hetzner bucket once implemented, to record in the guide which answer Hetzner gives to the conditional headers? No test reaches a real bucket.

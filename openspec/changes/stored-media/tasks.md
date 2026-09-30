## 1. Configuration and upload compatibility

- [x] 1.1 Add `upload` (`auto`, `required`, `manual`) and `compatibility` (`auto`, `strict`, `plain`), both defaulting to `auto`, to `ArtifactStorageConfig` with strict validation in `artifacts_config.go`; verify the configuration tests accept the listed values and reject `always` and `conditional` with exit code `2` naming the field
- [x] 1.2 Extend the in-process fake S3 (`artifacts_fake_test.go`) with modes that reject conditional headers with `501 NotImplemented`, ignore `If-None-Match`, answer `503` on every request, and store an object between two requests; verify existing push tests still pass
- [x] 1.3 Split `artifactStore.upload` into conditional and plain forms and add the `auto` fallback (fresh single-attempt `HEAD`, then one plain `PUT`, plain for the rest of the run) and the `strict` failure, reporting the form used in human and JSON output; verify the fallback, strict, and plain scenarios against the fake in both modes

## 2. Every asset kind

- [x] 2.1 Collect thumbnails of stored inventories, design images of provider `file` from UI plans and stored inventories, and committed expected images in `collectArtifacts`, record `remote` only in generated records, and derive design image content types from leading bytes; verify the thumbnails, baselines, and design images push scenario and that committed files stay byte-identical
- [x] 2.2 Present attachments on executions of implementation snapshots (name, content type, path, digest, bytes; no `remote`), none in plan snapshots; verify the review-service scenarios and `go run ./tools/reviewfixtures --check`

## 3. Automatic upload

- [x] 3.1 Add an automatic upload entry point that pushes exactly the digests a command's written records reference, reports artifacts not stored on standard error with a count and a `::warning` in GitHub Actions, and applies `auto`, `required`, and `manual`; verify with unit tests against the fake
- [x] 3.2 Call it after `stele test`, `stele validate`, `stele check`, the review host's run action, `stele ui discover`, and `stele ui capture` (with and without `--preview`) have written their records; verify the test-run, UI discovery and capture, warning, and required/manual scenarios, with outcomes and exit codes unchanged under `auto`
- [x] 3.3 Add a CLI journey in `tests/cli.test.mts` that runs the built `stele test` with a Playwright-like attachment against the Node fake storage server and checks the upload and the recorded `remote`; verify with `npm run test:node`

## 4. Review host

- [x] 4.1 Widen `ReviewMedia` to thumbnails, committed baselines, design images of provider `file`, and attachments of the scope's evidence, with per-kind containment, size bounds, and media type rules (attachments other than images, videos, and JSON as `application/octet-stream` downloads); verify the thumbnails, baselines, design images, and attachment scenarios
- [x] 4.2 Add the stored-media fetch: key derived from the digest and configuration, presigned link of at most 60 seconds through the link service, `GET` without redirects, status, size, and digest checks, verified bytes in a session directory created at start and removed at stop, one fetch per digest; verify against the fake S3 including mismatch, oversize, redirect, `404`, and `403`, and that no response, log, or standard error contains `X-Amz-Signature` or `X-Amz-Credential`
- [x] 4.3 Add `api/media/<hex>` with `source`, `reason`, message, and the last failure's status and code, sending no storage request; verify every reason of the status scenario and that `UiReviewV1` and snapshot digests are unchanged

## 5. Documentation

- [x] 5.1 Document `upload`, `compatibility`, automatic upload and its failure rule, and the collected kinds in `docs/reference/cli.md`; the host's media kinds, stored fallback, and status route in `docs/guide/mcp-review.md`; stored thumbnails, baselines, and design images in `docs/guide/ui-verification.md`; verify with `npm run docs:build`
- [x] 5.2 Add a Hetzner Object Storage example (endpoint `https://<location>.your-objectstorage.com`, region `fsn1`, `nbg1`, or `hel1`, cited from Hetzner's documentation), local read credentials for viewing, and retention guidance (no expiry rule; optional Object Lock chosen at bucket creation, compliance mode irreversible, never enabled by Stele) to `docs/guide/continuous-integration.md`; verify with `npm run docs:build`
- [x] 5.3 Add the change to `CHANGELOG.md` under "Unreleased", marking automatic upload as a behavior change for configured projects; the renderer follow-up (show attachments, thumbnails, and design images, and use the media status route) is handed to the coordinator to file in `stele-ui`

## 6. Verification

- [x] 6.1 Run `npm run verify`, `npm run docs:build`, and `npm run stele -- check --change stored-media` until green, with the renderer tests (`STELE_EMBED_REVIEW_UI=1`) since the change touches the review host and snapshots

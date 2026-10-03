## Why

Stele's evidence points at media that only exist on the machine that produced them: Playwright videos, traces, and screenshots listed as evidence attachments, and UI captures, diffs, recordings, and accessibility or interaction outputs under `artifacts/ui/`. In CI those files vanish with the runner, so a reviewer of a pull request, a review host, or a future pull-request summary cannot open the recording that proves a journey. Projects need an optional, private, S3-compatible store where Stele puts these artifacts once, by content, and hands out short-lived links on demand, without adding an SDK to a deliberately dependency-light verifier.

## What Changes

- Add an optional, strictly decoded `artifactStorage` section to `stele.config.json`: `type` `s3`, `endpoint`, `region`, `bucket`, optional `prefix`, `pathStyle` for MinIO-style endpoints, and bounded `maxObjectBytes` and `maxUrlExpirySeconds`. Credentials are read only from `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and optional `AWS_SESSION_TOKEN`, never from configuration, profiles, or instance metadata, and never logged.
- With storage configured, `stele test` records the SHA-256 digest and byte size of each evidence attachment; UI media references already carry digests. Without configuration every output stays byte-identical.
- Add `stele artifacts push`: upload every artifact the local records reference to the immutable key `<prefix>/sha256/<hex>` with its content type, checking with HEAD first and writing with `If-None-Match: *`, never overwriting or deleting. Each record keeps its digest and local path and gains a `remote` reference once the object exists. `--dry-run` lists the work without network access.
- Add `stele artifacts url <digest>`: print a presigned GET URL computed offline with a bounded expiry (default 15 minutes). Presigned URLs are never written to records, reports, snapshots, evidence, annotations, or logs, and are masked in GitHub Actions.
- Implement AWS Signature Version 4 header signing and query presigning in Go with the standard library only, proven against published AWS test vectors; no AWS SDK or other new module dependency.
- Define failure behavior: bounded retries for network errors, throttling, and server errors; no retry and an early stop on access denied; no partially recorded uploads; per-artifact outcomes and exit codes.
- Test against an in-process fake S3 server; no test reaches a real bucket.

## Capabilities

### New Capabilities

- `artifact-storage`: Optional S3-compatible storage of Stele's generated artifacts: configuration and credentials, digest recording, content-addressed immutable uploads, failure behavior, standard-library SigV4 signing, and on-demand presigned links.

### Modified Capabilities

None. Evidence attachments (from the unarchived `configurable-test-runners` change) and UI media references keep their meaning; this change adds optional fields beside them in the new capability, so no existing requirement's text changes.

## Impact

- `internal/stele`: new `artifacts_*.go` files (configuration, collection from records, push, presign, SigV4), `types.go` (`Config.ArtifactStorage`, optional attachment `digest`, `bytes`, `remote`), `runner_reports.go`/`runner.go` (digest recording when configured), `ui_manifest.go` (optional `remote` on stored media references only), `cli.go` (the `artifacts` command group and help).
- No new Go module or npm dependency; `go.mod` and `go.sum` stay unchanged.
- Records: `artifacts/test-results.json` attachments and `artifacts/ui/results.json` / `artifacts/ui/preview/results.json` media references gain optional fields; evidence schema stays 4.
- Documentation: `docs/reference/cli.md` (configuration, commands, exit codes), `docs/guide/continuous-integration.md` (CI upload and least-privilege bucket policy), `docs/guide/ui-verification.md`, and `CHANGELOG.md`.
- Tests: SigV4 vectors under `internal/stele/testdata/sigv4/`, an in-process fake S3 server for Go tests, and a Node fake for the CLI journey.

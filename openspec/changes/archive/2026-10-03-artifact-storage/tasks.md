## 1. Configuration and signing

- [x] 1.1 Parse the strict `artifactStorage` section in `internal/stele/artifacts_config.go` and call it from `withConfig`; verify with `artifacts_config_test.go` that invalid endpoints, prefixes, bounds, and credential fields exit with code `2` without echoing values.
- [x] 1.2 Commit the published Amazon S3 SigV4 examples under `internal/stele/testdata/sigv4/` with their source, and implement header signing and query presigning with an injected clock in `artifacts_sigv4.go`; verify every vector and that `go.mod`, `go.sum`, and `package.json` gain no dependency.
- [x] 1.3 Read credentials only from `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_SESSION_TOKEN`; verify the missing-credential exit code and that no credential file or metadata endpoint is read.

## 2. Records

- [x] 2.1 Record attachment `digest` and `bytes` in `stele test` only when storage is configured; verify with a replaying runner in `runner_integration_test.go` and that `fixtures/test-runner/v1` outcomes are unchanged.
- [x] 2.2 Add the optional Stele-written `remote` reference to attachments and stored UI media references, keep adapter manifests rejecting it, and write record files atomically; verify with `ui_manifest_test.go` and push tests.

## 3. Push and links

- [x] 3.1 Build the in-process fake S3 server for tests (`HEAD`, `PUT`, presigned `GET`, `If-None-Match`, signature and expiry checks, failure injection) in `artifacts_fake_test.go`.
- [x] 3.2 Implement `stele artifacts push` collection, local checks, `HEAD`/`PUT` with `If-None-Match: *`, record updates, outcomes, `--json`, `--dry-run`, and exit codes; verify with `artifacts_push_test.go`.
- [x] 3.3 Implement retries, the stop after `401`/`403`, and redacted messages in `artifacts_store.go`; verify with `artifacts_store_test.go`.
- [x] 3.4 Implement `stele artifacts url` with bounded `--expires`, `response-content-type`, the missing-`remote` note, `--json`, and GitHub Actions masking; verify with `artifacts_url_test.go`.

## 4. CLI journeys, documentation, and gates

- [x] 4.1 Add `tests/cli.test.mts` journeys: the release comparison without configuration, push against a `node:http` fake with environment credentials, and a simulated GitHub Actions run that searches every output for signatures; verify `npm run test:node`.
- [x] 4.2 Document the section, commands, outcomes, exit codes, CI step, least-privilege IAM, lifecycle retention, and link expiry in `docs/reference/cli.md`, `docs/guide/continuous-integration.md`, and `docs/guide/ui-verification.md`, add the help text and `CHANGELOG.md` entry; verify `npm run docs:build`.
- [x] 4.3 Anchor every requirement and planned evidence entry; verify `npm run stele -- check --change artifact-storage`, `npm run verify`, `npm run check:changes`, and `npm run verify:self`.

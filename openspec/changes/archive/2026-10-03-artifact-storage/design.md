## Context

See `proposal.md` for why. Today:

- `stele test` records Playwright attachments in evidence as `{name, contentType, path}` with a repository-relative path under the runner's output folder (`internal/stele/runner_reports.go`, `TestAttachment` in `types.go`); no digest, and the file is overwritten by the next run.
- UI results (`artifacts/ui/results.json`, `artifacts/ui/preview/results.json`) hold `UiMediaRef` entries with `ref`, `digest` (`sha256:<hex>`), `mediaType`, and `bytes` for expected, actual, diff, recording, accessibility, and interaction media, all under the ignored `artifacts/ui/`.
- `stele.config.json` is read with a lenient top-level decode, and each section (`ui`, `runners`, `languages`, `targets`) is decoded strictly by its own parser from `withConfig` (`cli.go`), so an older Stele ignores a new top-level section.
- `go.mod` has no network or cloud dependency, and `CLAUDE.md` asks to keep the verifier deterministic and dependency-light.
- Review snapshots and `UiReviewV1` are deterministic and digest-bound; anything time-dependent, such as a presigned URL, cannot be part of them.

## Goals / Non-Goals

**Goals:**

- Opt-in, private, S3-compatible storage (AWS S3, MinIO, Cloudflare R2, and similar) for artifacts the local records already reference.
- Content-addressed, immutable, idempotent uploads that are safe to run from parallel CI jobs.
- Short-lived links on demand, never persisted.
- No SDK; SigV4 in the standard library, proven by published vectors.
- Exactly today's behavior without configuration.

**Non-Goals:**

- Downloading artifacts back into a workspace, garbage collection, retention, or deleting objects (bucket lifecycle rules own retention).
- Multipart or resumable uploads.
- Serving artifacts through a review host or a pull-request summary (they can call the link service later). `UiReviewV1` and `ReviewSnapshotV1` only carry a stored media reference's `remote` object where they already carry the reference.
- Other storage APIs (GCS JSON, Azure Blob), credential files, profiles, SSO, or instance metadata.
- Uploading committed files, such as design sources or committed baselines, and design-coverage thumbnails.

## Decisions

### 1. Speak the S3 REST subset directly instead of using an SDK

Stele needs three operations: `HEAD` and `PUT` object with header signing, and a presigned `GET`. That is a small, stable surface every S3-compatible service implements.

- *Alternative: AWS SDK for Go v2 or `minio-go`.* Rejected: a large dependency tree in a verifier that ships as a single static binary with a 100% coverage gate, and credential chains we explicitly do not want.
- *Alternative: GitHub Actions artifacts.* Rejected: per-run zip archives, no per-object links, bound to GitHub, and a token with broad scope.
- *Alternative: commit media or use Git LFS.* Rejected: the UI rules forbid committing generated media (`UI_GENERATED_MEDIA_TRACKED`).

### 2. A strict top-level `artifactStorage` section

Storage serves evidence attachments and UI media alike, so it is a top-level section, not part of `ui`. It is decoded strictly by its own parser from `withConfig`, like `runners` and `languages`; an older Stele ignores it, so adding it never breaks an older pinned CLI. `endpoint` is optional: without it Stele uses AWS S3's regional endpoint `https://s3.<region>.amazonaws.com`, so an AWS project names only its region and bucket, while R2, MinIO, and other services name theirs. `pathStyle` selects `<endpoint>/<bucket>/<key>` for MinIO and similar; `http` is accepted only for loopback hosts, which is also what lets tests and local MinIO work without TLS. `maxObjectBytes` defaults to 2,000,000,000 bytes, the UI recording hard cap, and is bounded by S3's 5 GiB single-`PUT` limit; `maxUrlExpirySeconds` defaults to 3600 and is capped at 12 hours.

### 3. Credentials only from three environment variables

`AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and optional `AWS_SESSION_TOKEN`. They are the variables that `aws-actions/configure-aws-credentials` (including GitHub OIDC role assumption), R2, and MinIO clients already use. Strict decoding rejects any credential-like field in the configuration, with a message that does not echo its value.

- *Alternative: the full AWS credential chain (profiles, `credential_process`, SSO, IMDS, web identity).* Rejected: hidden credential sources and a lot of code; CI already exports the variables, and developers can export them from their own tooling.

### 4. Content-addressed immutable keys

The key is `<prefix>/sha256/<hex>` of the recorded digest. Identical bytes from any run, job, or branch share one object; an upload is idempotent; concurrent jobs cannot conflict; and because a key's content can never differ, nothing ever needs to be overwritten or deleted by Stele. The content type is the record's (`contentType` of an attachment, `mediaType` of a UI reference, else `application/octet-stream`); if the same bytes are later recorded with another type, the first upload's stored type stays, and links override it with `response-content-type`.

- *Alternative: keys by revision or run (`<prefix>/<revision>/<path>`).* Rejected: duplicates, overwrites on reruns, and names that encode mutable context.
- *Alternative: add a file extension to the key.* Rejected: two keys for one digest.

### 5. HEAD, then one PUT with `If-None-Match: *` and a signed payload hash

`HEAD` avoids re-sending large recordings. The `PUT` carries `x-amz-content-sha256` equal to the digest's hex, so the service itself rejects bytes that do not match the key, and `If-None-Match: *` makes a race between two jobs end in `412`, which Stele treats as `present`. One request per artifact means an interrupted upload leaves no object, so there are no partial uploads to clean up. The local file is hashed before the upload and must match the record (`changed` otherwise), so a file overwritten by a later run is never stored under an older digest.

- *Alternative: `UNSIGNED-PAYLOAD` for uploads.* Rejected: loses the service-side integrity check for free.
- *Alternative: multipart upload.* Deferred: needed only above 5 GiB or for resumability.
The `PUT` also sends `x-amz-checksum-sha256`, the base64 of the same digest, signed, so services that store checksums keep the SHA-256 with the object and verify it again. Services that ignore the header still verify the signed payload hash.

- *Alternative: parallel uploads.* Rejected for now: sequential uploads keep output and retries deterministic.

### 6. Record digests at test time only when storage is configured

Attachments gain `digest` and `bytes` when `stele test` reads the runner's report, which is the only moment the file is known to be the one the test produced. Doing it only when `artifactStorage` is configured keeps evidence, the `fixtures/test-runner/v1` outcomes, and every project without storage byte-identical. Evidence stays at schema 4 because the fields are optional and readers ignore unknown fields.

- *Alternative: always record digests.* Rejected: changes every project's evidence and the published runner fixtures for a feature they do not use.
- *Alternative: hash at push time.* Rejected: cannot tell whether the file is still the one the test produced; an attachment without a digest is reported `not-digested` instead.

### 7. Records keep digest and path and gain `remote`

After `present` or `uploaded`, every record of that digest gains `remote: {endpoint, bucket, key}`: no time, no URL, no credential. Because stored UI media references carry it, `UiReviewV1` captures and the captures of review snapshots carry it too, as an optional field, so a renderer can offer to open a recording without reading records. The key is derivable from the digest and configuration, so a host can link an artifact even without the record; `remote` tells reviewers and hosts that the object is known to exist and where, and survives a later configuration change. Adapters cannot write it: `UiAdapterResultV1` stays strictly decoded without it, and only Stele's stored copy has it.

- *Alternative: a separate upload index keyed by digest.* Viable, but a second file to keep consistent with the records; rejected to keep one source of truth per artifact.

### 8. An explicit `stele artifacts push` command, no flag on `test` or `ui capture` yet

Uploading is a separate step with its own outcomes and exit code, so `stele test` and `stele ui capture` keep their meaning and determinism. In CI it runs after the tests with `if: always()` so failed runs keep their recordings:

```yaml
- run: npx stele test --change "$CHANGE"
- if: always()
  run: npx stele artifacts push
  env: { AWS_ACCESS_KEY_ID: ..., AWS_SECRET_ACCESS_KEY: ..., AWS_SESSION_TOKEN: ... }
```

- *Alternative: `--push-artifacts` on `stele test` and `stele ui capture`.* Deferred: it mixes upload failures into test exit codes; it can later call the same service.

### 9. Presigned links are computed offline and never persisted

`stele artifacts url <digest>` signs a `GET` locally (no request), default 15 minutes, bounded by `maxUrlExpirySeconds`. Links include `response-content-type` from a local record. They exist only on the command's standard output or in the memory of an in-process caller such as a trusted review host at request time. In GitHub Actions the command first emits `::add-mask::<url>`. With `AWS_SESSION_TOKEN`, a link also stops working when the session expires, which the documentation states.

- *Alternative: a public bucket or CDN.* Rejected: evidence of private products must stay private.
- *Alternative: store links in records or snapshots.* Rejected: they expire, are bearer secrets, and would make deterministic outputs time-dependent.

### 10. SigV4 in the standard library, tested with published vectors

`crypto/hmac`, `crypto/sha256`, `net/http`, and `net/url` suffice. The signer takes an explicit time, so it is a pure function; S3's rules (single URI encoding, `x-amz-content-sha256` always signed, `UNSIGNED-PAYLOAD` for presigning) are applied explicitly. The Amazon S3 examples published in the SigV4 documentation (GET object with `Range`, PUT object, GET bucket lifecycle, list objects, presigned GET, all with `AKIAIOSFODNN7EXAMPLE` and `examplebucket`) are used only as a reference: the committed vectors under `internal/stele/testdata/sigv4/` have their own inputs (a test key, bucket, region, and times), and their expected canonical requests, strings to sign, signatures, headers, and presigned URL were derived with an independent implementation (Python's `hmac` and `hashlib`). The signer was checked once against the AWS examples' published signatures; those texts are not committed. The test states this provenance.

### 11. Failure behavior

Artifacts are handled sequentially in digest order, so output and retries are deterministic. Network errors, timeouts, `429`, and `5xx` are retried twice with capped backoff (at most 5 seconds per artifact); client errors are not retried. `401`/`403` stop the run (`not-attempted` for the rest), because every further request would fail the same way and hammering a denied bucket helps nobody. `RequestTimeTooSkewed` is reported with its code. Messages name the artifact, status, and S3 error code; they never include the `Authorization` header, a query string, or credentials, and push never writes GitHub annotations.

### 12. Tests never reach real S3

Go tests use an in-process fake S3 (`httptest.Server`) with path-style addressing on `127.0.0.1`: it stores objects, answers `HEAD`/`PUT`/`GET`, honours `If-None-Match`, checks the presigned expiry with an injected clock, verifies signatures with test credentials, and injects `403`, `412`, `503`, and dropped connections. The CLI journey in `tests/cli.test.mts` runs the built executable against a small `node:http` fake with environment credentials. A manual MinIO smoke test is documented for maintainers but is not planned evidence.

### 13. Known future use: directory bundles

A planned follow-up is the Stele browser serving a project's built Storybook per revision (live components next to the design), stored as an artifact. The flat, type-agnostic key layout already allows it: a bundle is a canonical manifest object (for example `application/vnd.stele.bundle+json` listing each file's path, digest, bytes, and content type) stored at `sha256/<manifest hex>`, and its files are ordinary content-addressed objects, so unchanged files are shared across revisions and one digest addresses the whole site. A single tar object is the simpler alternative but loses sharing and needs range reads to serve. Because the bucket is private and presigned URLs are per object, relative links inside a multi-file site cannot work from presigned URLs; the review host will have to proxy such sites, resolving each path through the manifest and fetching or redirecting per object. Nothing in this change serves bundles.

## Security

- The bucket stays private; Stele never sets ACLs or policies. Recommended IAM for CI: `s3:PutObject` and `s3:GetObject` on `arn:aws:s3:::<bucket>/<prefix>/*` (`HEAD` uses `GetObject`), and `s3:ListBucket` on the bucket limited to the prefix, because without it S3 answers `403` instead of `404` for a missing object and the push would stop; no `DeleteObject`, and short-lived role credentials through OIDC. Retention is a bucket lifecycle rule on the prefix; default encryption is a bucket setting.
- Credentials are read once from the environment and held only in memory; they never appear in output, records, errors, or annotations.
- Presigned URLs are bearer secrets with short expiry: printed only on request, masked in GitHub Actions, never persisted.

## Advisory placement

Following `AGENTS.md`/`CONTRIBUTING.md`: private product code in `internal/stele`, co-located `*_test.go`, CLI journeys in `tests/cli.test.mts`.

- `internal/stele/artifacts_config.go`: `artifactStorage` parsing and validation.
- `internal/stele/artifacts_sigv4.go`: signer and presigner; vectors in `internal/stele/testdata/sigv4/`.
- `internal/stele/artifacts_store.go`: `HEAD`/`PUT` client, retries, redaction; `artifacts_fake_test.go`: the fake S3 server.
- `internal/stele/artifacts_push.go`, `artifacts_url.go`: collection from records, push, record updates, link service; `cli.go` wires `stele artifacts`.
- `runner_reports.go`/`runner.go`: digest recording when configured.

## Risks / Trade-offs

- [An S3-compatible service ignores `If-None-Match`] → `HEAD` first avoids almost all duplicate writes, and a racing duplicate writes identical bytes to the same key.
- [Lifecycle rules delete objects that records still mark `remote`] → Links then return `404`; a host can `HEAD` before linking. Documented next to the lifecycle advice.
- [Large recordings read twice (hash, then upload)] → Streaming from disk keeps memory flat; bounded by `maxObjectBytes`.
- [Clock skew breaks signatures] → Reported as `failed` with `RequestTimeTooSkewed`, no retry loop.
- [A link leaks through a copied log] → 15-minute default, 12-hour cap, masking in GitHub Actions, and no persistence.
- [Records are generated files under the ignored `artifacts/`] → `remote` lives where the records live (the CI workspace); hosts that only have a digest can still derive the key.

## Migration Plan

Opt-in: add `artifactStorage`, export credentials in CI, add a `stele artifacts push` step. Rollback: remove the section; records with `digest` and `remote` stay readable, and nothing else changes. Objects are never deleted by Stele.

## Open Questions

Resolved with the maintainer before implementation:

1. A failed `stele artifacts push` exits with code `1`; the workflow decides whether that fails the job (`continue-on-error`).
2. Uploads send `x-amz-checksum-sha256`; uploads stay sequential.
3. `endpoint` defaults to the AWS S3 endpoint of `region` when omitted.
4. Design-coverage thumbnails, committed baselines, and design files are not uploaded.
5. The committed SigV4 vectors are derived and verified by us; the AWS examples are only a reference, and the test notes the provenance.
6. The `remote` reference is an additive optional field wherever `UiReviewV1` and review snapshots carry a stored media reference.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Reject invalid storage configuration without echoing secrets | unit | `scn.artifactstorage.4f9692b6a217.unit` | `internal/stele/artifacts_config_test.go` | Strict decoding and message redaction are pure over the configuration bytes. |
| Keep projects without storage configuration unchanged | e2e | `scn.artifactstorage.fad26b1731e5.e2e` | `tests/cli.test.mts`, beside the release-comparison checks | Only running the installed new executable and the pinned previous release on the same fixture proves byte-identical outputs and no network use. |
| Record attachment digests only when storage is configured | integration | `scn.artifactstorage.921f3c137f31.integration` | `internal/stele/runner_integration_test.go`, beside the Playwright attachment tests | The digest must be taken from the file a real runner child process reported, through the same report path as today's attachments. |
| Upload new artifacts once | unit | `scn.artifactstorage.c61df96664e4.unit` | `internal/stele/artifacts_push_test.go` | Keys, content types, request sequence, and record updates are checked against the in-process fake S3 with temporary records. |
| Upload new artifacts once | e2e | `scn.artifactstorage.c61df96664e4.e2e` | `tests/cli.test.mts` | Distinct risk: the built executable must read environment credentials, parse the command, write records, and exit correctly against a real HTTP server. |
| Never overwrite an existing object | unit | `scn.artifactstorage.c842bdfd5d1f.unit` | `internal/stele/artifacts_push_test.go` | The fake's request log proves no second `PUT` or `DELETE`, including the injected `412` race. |
| Refuse local files that no longer match their records | unit | `scn.artifactstorage.a098294b4808.unit` | `internal/stele/artifacts_push_test.go` | Local checks run before any request; temporary files and the fake's empty log prove it. |
| Plan a push without network access | unit | `scn.artifactstorage.e207579e2674.unit` | `internal/stele/artifacts_push_test.go` | A dry run with no credentials and an unreachable endpoint must complete and write nothing. |
| Retry transient failures, then report them | unit | `scn.artifactstorage.ff29621e9801.unit` | `internal/stele/artifacts_store_test.go` | Failure injection and an injected sleep make the retry count and outcomes deterministic in process. |
| Stop on access denied without leaking credentials | unit | `scn.artifactstorage.14fd811c0122.unit` | `internal/stele/artifacts_store_test.go` | Captured human, JSON, and error output are searched for the test credentials and signature after an injected `403`. |
| Refuse to push without credentials | unit | `scn.artifactstorage.340c0de00543.unit` | `internal/stele/artifacts_push_test.go` | Environment handling and the exit code of the in-process command need no server. |
| Match the derived signature test vectors | unit | `scn.artifactstorage.3f9aaf46d076.unit` | `internal/stele/artifacts_sigv4_test.go` | Signing is a pure function of the committed inputs and fixed times. |
| Ship storage without new dependencies | unit | `scn.artifactstorage.dc8edb129de7.unit` | `internal/stele/artifacts_sigv4_test.go` | Reading `go.mod`, `go.sum`, and `package.json` is enough to prove the dependency boundary. |
| Presign a bounded link offline | unit | `scn.artifactstorage.2a6f83301ab9.unit` | `internal/stele/artifacts_url_test.go` | The fake verifies the presigned request at injected times before and after expiry, and records no request during signing. |
| Keep presigned links out of records and logs | e2e | `scn.artifactstorage.f3f5124344ac.e2e` | `tests/cli.test.mts` | Only the built executable run as a CI job, through test, push, url, verify with annotations, and review, shows every file and stream a link could leak into. |

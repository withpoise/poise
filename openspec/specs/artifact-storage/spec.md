<!-- stele: spec v1 -->
# artifact-storage Specification

## Purpose
Let a project keep Stele's generated artifacts, such as test recordings, traces, screenshots, and UI captures, in a private S3-compatible bucket by content digest, and give reviewers short-lived links to them, while a project without storage configuration keeps working exactly as before.

## Requirements

### Requirement: Configure S3-compatible artifact storage
Verification-ID: req.artifactstorage.34ac060a4305

`stele.config.json` MAY contain an `artifactStorage` object. It SHALL be decoded strictly, and every command SHALL exit with code `2` naming the offending field when it has an unknown field or an invalid value. Its fields are:

- `type`: required, the value `s3`;
- `endpoint`: optional, an `https` URL with a host and without user information, path, query, or fragment; `http` SHALL be accepted only for a loopback host; when it is omitted, the endpoint SHALL be the AWS S3 endpoint of the region, `https://s3.<region>.amazonaws.com`;
- `region`: required, a non-empty signing region such as `eu-west-1` or `auto`;
- `bucket`: required, a bucket name of lowercase letters, digits, dots, and hyphens;
- `prefix`: optional, slash-separated segments of lowercase letters, digits, dots, underscores, and hyphens, without an empty, `.`, or `..` segment and without a leading or trailing slash;
- `pathStyle`: optional boolean, default `false`; `true` addresses objects as `<endpoint>/<bucket>/<key>` for MinIO-style servers instead of `<bucket>.<endpoint-host>/<key>`;
- `maxObjectBytes`: optional, the largest artifact Stele uploads, from 1 to 5368709120, default 2000000000;
- `maxUrlExpirySeconds`: optional, the longest link expiry Stele signs, from 1 to 43200, default 3600.

Credentials SHALL NOT be accepted in configuration: a field such as `accessKeyId`, `secretAccessKey`, or `sessionToken` SHALL be rejected as unknown, with a message that credentials come from the environment, and the message SHALL NOT repeat the field's value.

Without `artifactStorage`, Stele SHALL make no storage request, `stele test`, `stele ui capture`, `stele verify`, and every record, report, and evidence file SHALL be byte-identical to the previous release apart from the verifier version string, and `stele artifacts push` and `stele artifacts url` SHALL exit with code `2` stating that artifact storage is not configured.

#### Scenario: Reject invalid storage configuration without echoing secrets
Verification-ID: scn.artifactstorage.4f9692b6a217
- **WHEN** `artifactStorage` has an `http` endpoint for a non-loopback host, a prefix with a `..` segment, a `maxObjectBytes` above 5368709120, or a `secretAccessKey` field with a value
- **THEN** every command exits with code `2` naming the field, the credential case says that credentials come from the environment, and no output contains the secret value

#### Scenario: Keep projects without storage configuration unchanged
Verification-ID: scn.artifactstorage.fad26b1731e5
- **WHEN** a project without `artifactStorage` runs `stele test` with Playwright attachments, `stele ui capture`, and `stele verify`, and then `stele artifacts push`
- **THEN** the evidence, UI results, and report are byte-identical to the previous release apart from the verifier version string, no network request is made, and `stele artifacts push` exits with code `2` stating that artifact storage is not configured

### Requirement: Record artifact digests for upload
Verification-ID: req.artifactstorage.99ed6626e40e

When `artifactStorage` is configured, `stele test` SHALL record for each evidence attachment it stores the `digest` `sha256:<64 lowercase hex>` and the `bytes` of the attachment file as it exists when the run's report is read. An attachment whose file cannot be read SHALL be stored without a digest and SHALL NOT change the test's outcome. UI capture results, preview results, and inventory media references SHALL keep their existing digests. The evidence schema version SHALL stay `4`; the new fields SHALL be optional.

The records SHALL keep referencing every artifact by its digest and workspace-relative path. After an artifact's object is known to exist in storage, its record SHALL gain a `remote` object with the `endpoint`, `bucket`, and object `key`, and no other field. A record's `remote` object SHALL be written only by Stele; an adapter result manifest that contains one SHALL be rejected as invalid. A view that carries a stored UI media reference, such as a capture of `UiReviewV1` or of a review snapshot, SHALL carry its `remote` object unchanged, as an optional field.

#### Scenario: Record attachment digests only when storage is configured
Verification-ID: scn.artifactstorage.921f3c137f31
- **WHEN** a Playwright test with a video attachment runs once with `artifactStorage` configured and once without
- **THEN** the first run's evidence attachment carries the video's SHA-256 digest and byte size next to its name, content type, and path, the second run's attachment carries only its name, content type, and path, and both runs record the same outcome

### Requirement: Upload artifacts once, by content
Verification-ID: req.artifactstorage.bd85c6dc64cb

`stele artifacts push` SHALL collect every artifact that the local records reference: the attachments of the evidence file (`artifacts/test-results.json`, or the file `--evidence-file` names), and the media references of `artifacts/ui/results.json` and `artifacts/ui/preview/results.json`. Positional digests SHALL narrow the selection; a digest no record references SHALL exit with code `2` before any request. It SHALL handle artifacts in ascending digest order, and each distinct digest once.

For each artifact, Stele SHALL:

1. skip it as `not-digested` when its record has no digest, as `missing` when its local file does not exist, as `too-large` when the file exceeds `maxObjectBytes`, and as `changed` when the file's SHA-256 digest differs from the recorded digest, reading no more than `maxObjectBytes` plus one byte;
2. address it as the object key `<prefix>/sha256/<hex>`, or `sha256/<hex>` without a prefix, where `<hex>` is the recorded digest;
3. send a signed `HEAD` request, and treat an existing object as `present` without uploading;
4. otherwise send one signed `PUT` of the file's bytes with its recorded content type, or `application/octet-stream` when it has none, its exact length, the payload's SHA-256 as the signed payload hash and, base64-encoded, as the `x-amz-checksum-sha256` header, and `If-None-Match: *`, and treat a `412 Precondition Failed` answer as `present`;
5. add the `remote` reference to every record of that digest once the object is `present` or `uploaded`, writing each record file atomically.

Stele SHALL NOT overwrite, delete, copy, tag, or change the access control of any object, and SHALL send no request other than `HEAD`, `PUT`, and, only for a presigned link a reviewer opens, `GET`.

The human output SHALL print one line per artifact with its outcome, digest, and workspace-relative path, and a total per outcome. `--json` SHALL print the same facts. `--dry-run` SHALL perform the local checks and list the keys it would check, without credentials, network requests, or writing records. The command SHALL exit with code `0` when every selected artifact is `uploaded` or `present`, and with code `1` otherwise.

#### Scenario: Upload new artifacts once
Verification-ID: scn.artifactstorage.c61df96664e4
- **WHEN** `stele artifacts push` runs twice against an empty bucket for evidence with a video and a trace attachment and UI results with an actual and a diff image
- **THEN** the first run sends one `HEAD` and one `PUT` per artifact to keys `<prefix>/sha256/<hex>` with each record's content type, records the `remote` reference in every record of those digests, and exits with code `0`, and the second run sends only `HEAD` requests, reports every artifact `present`, and leaves the records byte-identical

#### Scenario: Never overwrite an existing object
Verification-ID: scn.artifactstorage.c842bdfd5d1f
- **WHEN** an artifact's key already holds an object, and another artifact's `PUT` is answered `412 Precondition Failed` because a concurrent job stored it first
- **THEN** Stele sends no `PUT` for the first artifact, reports both as `present`, records both `remote` references, and never sends a `DELETE` or a second `PUT` for either key

#### Scenario: Refuse local files that no longer match their records
Verification-ID: scn.artifactstorage.a098294b4808
- **WHEN** one attachment file was overwritten after the run that recorded it, another exceeds `maxObjectBytes`, and a third no longer exists
- **THEN** they are reported as `changed`, `too-large`, and `missing` without any request for their keys, their records stay without `remote`, the other artifacts are uploaded, and the command exits with code `1`

#### Scenario: Plan a push without network access
Verification-ID: scn.artifactstorage.e207579e2674
- **WHEN** `stele artifacts push --dry-run` runs without credentials in the environment
- **THEN** it lists every selected artifact with its key and local check outcome, makes no network request, writes no record, and exits with code `0` when every local check passed

### Requirement: Fail artifact uploads safely
Verification-ID: req.artifactstorage.894887971121

Stele SHALL retry a request that fails with a network error, a timeout, `429`, `500`, `502`, `503`, or `504` at most twice, with increasing delays of at most 5 seconds in total per artifact, and SHALL then report the artifact as `failed`. It SHALL NOT retry `400`, `401`, `403`, `404` answers to `PUT`, or any other client error. After a `401` or `403` answer, Stele SHALL send no further request in that run and SHALL report the remaining artifacts as `not-attempted`.

An artifact SHALL gain a `remote` reference only after a `2xx` answer to its `PUT` or `HEAD`, or a `412` answer to its `PUT`. An interrupted or failed upload SHALL leave its records unchanged, so a later push retries it, and SHALL leave no partial object, because each artifact is sent in one request.

Before any request, `stele artifacts push` SHALL exit with code `2` when `AWS_ACCESS_KEY_ID` or `AWS_SECRET_ACCESS_KEY` is missing or empty, naming the missing variables. Stele SHALL read credentials only from `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and the optional `AWS_SESSION_TOKEN`, and SHALL NOT read credential files, profiles, or instance metadata. A failure message SHALL name the artifact, the HTTP status, and the storage service's error code when one is given, and SHALL NOT contain a credential, an `Authorization` header, a signature, or a presigned URL, in human output, JSON output, standard error, or GitHub Actions annotations.

#### Scenario: Retry transient failures, then report them
Verification-ID: scn.artifactstorage.ff29621e9801
- **WHEN** the storage server answers one artifact's `PUT` with `503` twice and then `200`, and closes the connection on every attempt for another artifact
- **THEN** the first artifact is `uploaded` after three attempts, the second is `failed` after three attempts with its records unchanged, the other artifacts are still handled, and the command exits with code `1`

#### Scenario: Stop on access denied without leaking credentials
Verification-ID: scn.artifactstorage.14fd811c0122
- **WHEN** the storage server answers the first `HEAD` with `403` and the error code `AccessDenied`
- **THEN** that artifact is `failed` with status `403` and `AccessDenied`, the remaining artifacts are `not-attempted`, no further request is sent, the command exits with code `1`, and no output contains the access key ID, the secret key, the session token, or a signature

#### Scenario: Refuse to push without credentials
Verification-ID: scn.artifactstorage.340c0de00543
- **WHEN** `stele artifacts push` runs with `artifactStorage` configured and `AWS_SECRET_ACCESS_KEY` unset
- **THEN** it exits with code `2` naming `AWS_SECRET_ACCESS_KEY` as missing and makes no network request

### Requirement: Sign storage requests with the standard library
Verification-ID: req.artifactstorage.abb0c14cc0c5

Stele SHALL sign every storage request with AWS Signature Version 4 using only the Go standard library: `HEAD` and `PUT` requests with an `Authorization` header over the method, the canonical URI without double encoding, the sorted canonical query, the `host`, `x-amz-content-sha256`, `x-amz-date`, and, when set, `x-amz-security-token`, `x-amz-checksum-sha256`, `content-type`, `if-none-match`, and `range` headers, and the payload hash; presigned `GET` links with the `X-Amz-Algorithm`, `X-Amz-Credential`, `X-Amz-Date`, `X-Amz-Expires`, `X-Amz-SignedHeaders`, optional `X-Amz-Security-Token`, and `X-Amz-Signature` query parameters and the `UNSIGNED-PAYLOAD` payload hash. Signing SHALL be a deterministic function of the request, the credentials, the region, the `s3` service, and the signing time.

The distribution SHALL NOT depend on an AWS SDK or add any Go module or npm dependency for storage.

#### Scenario: Match the derived signature test vectors
Verification-ID: scn.artifactstorage.3f9aaf46d076
- **WHEN** the signer runs on the committed test vectors, which cover a `GET` object with a range header, a `PUT` object with a checksum header, and a presigned `GET` URL with a session token, and whose expected values were derived from their inputs with an independent implementation and checked against the Amazon S3 signing examples AWS documents
- **THEN** it produces exactly the recorded canonical requests, strings to sign, signatures, `Authorization` headers, and presigned URL

#### Scenario: Ship storage without new dependencies
Verification-ID: scn.artifactstorage.dc8edb129de7
- **WHEN** the module and package manifests of a build with artifact storage are inspected
- **THEN** `go.mod` and `go.sum` list no AWS SDK or other module added for storage, and the npm package has no added runtime dependency

### Requirement: Generate short-lived artifact links on demand
Verification-ID: req.artifactstorage.2556cb78c45b

`stele artifacts url <digest>` SHALL print a presigned `GET` URL for the object key of a `sha256:<64 lowercase hex>` digest, computed offline without a network request. `--expires` SHALL accept a duration from 1 second to `maxUrlExpirySeconds`, default 15 minutes; a longer or invalid value SHALL exit with code `2`. When a local record gives the digest a content type, the link SHALL request it as the response content type. When no local record carries a `remote` reference for the digest, Stele SHALL say so on standard error without failing. `--json` SHALL print the digest, key, expiry time, and URL.

A presigned URL SHALL be printed only to the standard output of `stele artifacts url` and returned only to the in-process caller of the same link service, such as a trusted review host at request time. It SHALL NOT be written to any record, evidence file, report, review snapshot, `UiReviewV1`, fixture, standard error, or GitHub Actions annotation. When `GITHUB_ACTIONS` is `true`, `stele artifacts url` SHALL first print an `::add-mask::` workflow command for the URL, so the runner masks it in later log lines.

#### Scenario: Presign a bounded link offline
Verification-ID: scn.artifactstorage.2a6f83301ab9
- **WHEN** `stele artifacts url` runs for an uploaded digest with `--expires 10m`, and again with an expiry above `maxUrlExpirySeconds`
- **THEN** the first run makes no network request and prints a URL that the storage server accepts for that object within 10 minutes and rejects after it, with the recorded content type as the response content type, and the second run exits with code `2` naming the maximum

#### Scenario: Keep presigned links out of records and logs
Verification-ID: scn.artifactstorage.f3f5124344ac
- **WHEN** a CI job with `GITHUB_ACTIONS` set runs `stele test`, `stele artifacts push`, `stele artifacts url` for a pushed digest, `stele verify` with annotations, and `stele review`
- **THEN** the `url` output starts with an `::add-mask::` command for the URL, and no evidence, record, report, review snapshot, standard error, or annotation contains an `X-Amz-Signature` or `X-Amz-Credential` value

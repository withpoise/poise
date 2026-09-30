<!-- stele: spec v1 -->
## MODIFIED Requirements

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
- `maxUrlExpirySeconds`: optional, the longest link expiry Stele signs, from 1 to 43200, default 3600;
- `upload`: optional, when Stele uploads: `auto`, the default, `required`, or `manual`, as the automatic upload requirement describes;
- `compatibility`: optional, how uploads use conditional headers: `auto`, the default, `strict`, or `plain`, as the upload requirement describes.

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

#### Scenario: Choose when and how Stele uploads
Verification-ID: scn.artifactstorage.8758fd405b8c
- **WHEN** `artifactStorage` omits `upload` and `compatibility`, then sets `upload` to `auto`, `required`, or `manual` and `compatibility` to `auto`, `strict`, or `plain`, and then sets `upload` to `always` or `compatibility` to `conditional`
- **THEN** omission means `auto` for both, the listed values are accepted, and each of the last two exits with code `2` naming the field and its allowed values

### Requirement: Upload artifacts once, by content
Verification-ID: req.artifactstorage.bd85c6dc64cb

`stele artifacts push` SHALL collect every artifact that the project's records and plans reference:

- the attachments of the evidence file (`artifacts/test-results.json`, or the file `--evidence-file` names);
- the media references of `artifacts/ui/results.json` and `artifacts/ui/preview/results.json`: expected images, including committed baselines, actual images, diffs, recordings, and accessibility and interaction outputs;
- the design coverage thumbnails of the stored inventories under `artifacts/ui/inventories/`;
- the design images of provider `file` that the UI verification plans of the project's changes and specifications, and the stored inventories, name with a digest.

Positional digests SHALL narrow the selection; a digest nothing references SHALL exit with code `2` before any request. It SHALL handle artifacts in ascending digest order, and each distinct digest once.

For each artifact, Stele SHALL:

1. skip it as `not-digested` when its record has no digest, as `missing` when its local file does not exist, as `too-large` when the file exceeds `maxObjectBytes`, and as `changed` when the file's SHA-256 digest differs from the recorded digest, reading no more than `maxObjectBytes` plus one byte;
2. address it as the object key `<prefix>/sha256/<hex>`, or `sha256/<hex>` without a prefix, where `<hex>` is the recorded digest;
3. send a signed `HEAD` request, and treat an existing object as `present` without uploading;
4. otherwise send one signed `PUT` of the file's bytes with its recorded content type, for a design image the image type its leading bytes show, or `application/octet-stream` when it has none, its exact length, and the payload's SHA-256 as the signed payload hash; in the conditional form, used by `strict` and, until a fallback, by `auto`, the `PUT` SHALL also carry the payload's SHA-256, base64-encoded, as the `x-amz-checksum-sha256` header, and `If-None-Match: *`, and a `412 Precondition Failed` answer SHALL count as `present`; in the plain form, used by `plain` and after a fallback, it SHALL carry neither header;
5. with `auto`, when a conditional `PUT` is answered `501`, or `400` with the error code `NotImplemented`, `InvalidArgument`, or `InvalidRequest`, send one more signed `HEAD` for the key, treat an existing object as `present`, and otherwise send one `PUT` in the plain form, each once without retry; every later artifact of the run SHALL use the plain form, and the push result SHALL state that the run fell back; with `strict`, such an answer SHALL make the artifact `failed`;
6. add the `remote` reference to every generated record of that digest once the object is `present` or `uploaded`, writing each record file atomically; a committed file, such as a UI verification plan, SHALL NOT be changed, so a design image named only there gains no `remote` reference.

Stele SHALL NOT send a `PUT` for a key that a `HEAD` of the same run found, and SHALL NOT overwrite, delete, copy, tag, or change the access control, lifecycle, versioning, retention, or Object Lock settings of any object or bucket. It SHALL send no request other than `HEAD`, `PUT`, and `GET` through a presigned link, which only a reviewer or, for a reviewer's media request, the local review host opens.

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

#### Scenario: Store thumbnails, committed baselines, and design images
Verification-ID: scn.artifactstorage.2b7515b374bd
- **WHEN** `stele artifacts push` runs for a project whose stored inventory has a design coverage thumbnail, whose UI plan commits baselines and names a PNG design image of provider `file`, and whose UI results reference a committed expected image
- **THEN** the thumbnail, the committed expected image, and the design image are each uploaded once with their image type, the stored inventory and the UI results gain `remote` references for their digests, and the UI plan, the committed baseline, and the design image file are byte-identical afterwards

#### Scenario: Fall back when the service rejects conditional headers
Verification-ID: scn.artifactstorage.cb9ef6ff770d
- **WHEN** `stele artifacts push` runs with the default `compatibility` against a storage server that answers any `PUT` carrying `If-None-Match` or `x-amz-checksum-sha256` with `501 NotImplemented`, for three new artifacts, one of which a concurrent job stores between the first `PUT` and the fallback `HEAD`, and then runs again with `compatibility` `strict`
- **THEN** the first run sends one rejected conditional `PUT`, a second `HEAD`, and one plain `PUT` for the first artifact, reports the concurrently stored one `present` without a plain `PUT`, sends only `HEAD` and a plain `PUT` for the rest, states that it fell back, records every `remote` reference, and exits with code `0`, and the `strict` run reports a new artifact `failed` with `501` and `NotImplemented` and sends no plain `PUT`

#### Scenario: Upload with HEAD then PUT in plain mode
Verification-ID: scn.artifactstorage.4ab7cd6bcebf
- **WHEN** `stele artifacts push` runs with `compatibility` `plain` against a storage server that ignores `If-None-Match`, for one new artifact and one whose key already holds an object
- **THEN** it sends one `HEAD` and one `PUT` without `If-None-Match` and `x-amz-checksum-sha256` but with the signed payload hash for the new artifact, sends no `PUT` for the existing key, reports `uploaded` and `present`, and leaves the existing object's bytes unchanged

## ADDED Requirements

### Requirement: Upload artifacts automatically after the run that records them
Verification-ID: req.artifactstorage.46d060d68067
When `artifactStorage` is configured and `upload` is `auto` or `required`, every command that writes evidence, such as `stele test`, `stele validate`, `stele check`, and the review host's run action, and every command that writes UI records, `stele ui discover` and `stele ui capture` with or without `--preview`, SHALL, after writing its records, upload exactly the artifacts that the records it wrote in this run reference, by the rules of `stele artifacts push` for those digests, and record their `remote` references. `stele ui discover` SHALL upload the thumbnails of the inventories it stored and the design images of provider `file` of the scopes it discovered. With `manual`, only `stele artifacts push` SHALL upload.

An automatic upload SHALL NOT change a test outcome, capture status, verdict, review snapshot, or any record field other than `remote`, and SHALL NOT run when the command wrote no record, such as after a usage error.

Every artifact of an automatic upload that ends other than `uploaded` or `present`, including one skipped because `AWS_ACCESS_KEY_ID` or `AWS_SECRET_ACCESS_KEY` is missing, SHALL be reported on standard error with its outcome, digest, and path, followed by one line with the number of artifacts not stored that names `stele artifacts push` to retry; missing credentials SHALL be named once and cause no request. When `GITHUB_ACTIONS` is `true`, the same count SHALL also be written as one `::warning` workflow command. No report SHALL contain a credential, signature, or link. With `auto`, the command's exit code SHALL stay the one its own result determines. With `required`, a command that would exit with code `0` SHALL exit with code `1` when any artifact of its automatic upload is not stored, after writing all its records.

#### Scenario: Store what a test run records
Verification-ID: scn.artifactstorage.9c9bd279f8c6
- **WHEN** `stele test` runs a passing Playwright test with a video, a screenshot, and a trace attachment in a project whose `artifactStorage` points at the fake storage server, with credentials set, and runs again with unchanged attachments
- **THEN** the first run uploads the three attachments once, records their `remote` references in the evidence, and exits with code `0`, the second run sends only `HEAD` requests for them, and both runs record the same test outcome

#### Scenario: Store what UI discovery and capture record
Verification-ID: scn.artifactstorage.0f9bb0886221
- **WHEN** `stele ui discover` stores an inventory with a design coverage thumbnail for a scope whose design image has provider `file`, and `stele ui capture` then records an actual image, a diff, a recording, and accessibility and interaction outputs against a committed baseline
- **THEN** discovery uploads the thumbnail and the design image, capture uploads the five capture outputs and the committed expected image, the stored inventory and the UI results gain `remote` references, and no committed file changes

#### Scenario: Warn and keep the outcome when storing fails
Verification-ID: scn.artifactstorage.7083bbca8261
- **WHEN** `stele test` runs a passing test with a video attachment in GitHub Actions while the storage server answers every request with `503`, and again without `AWS_SECRET_ACCESS_KEY`, both with `upload` omitted
- **THEN** both runs exit with code `0` and record the passing outcome, the first reports the video `failed` with `503` on standard error and writes one `::warning` workflow command with the count, the second names `AWS_SECRET_ACCESS_KEY` as missing and sends no request, and a later `stele artifacts push` with credentials stores the video

#### Scenario: Fail the run when storing is required, and stay manual on request
Verification-ID: scn.artifactstorage.0485b26effd9
- **WHEN** a passing `stele test` runs with `upload` `required` and without credentials, and again with `upload` `manual` and credentials set
- **THEN** the first run writes its evidence with the passing outcome, reports the attachments not stored, and exits with code `1`, and the second makes no storage request and exits with code `0`

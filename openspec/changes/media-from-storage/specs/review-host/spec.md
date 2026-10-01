<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Choose where the review host serves media from
Verification-ID: req.reviewhost.f008b6398556
`stele open` SHALL accept `--media local` or `--media storage`, and `stele.config.json` SHALL accept `review.media` with the value `"local"` or `"storage"`. The option SHALL override the configuration, and without either the media source SHALL be `local`. Any other value of the option or the setting SHALL exit with code `2` before serving, naming the option or setting. The chosen source SHALL apply to every media request of the host, for a scoped host and a `--workspace` host alike, and `local` SHALL keep the media behavior of the host unchanged.

When the media source is `storage`, `stele open` SHALL refuse to start, exiting with code `2` before it listens and with a message that names what is missing and how to provide it, when `artifactStorage` is not configured, or when `AWS_ACCESS_KEY_ID` or `AWS_SECRET_ACCESS_KEY` is unset in its environment. It SHALL NOT fall back to `local` for a missing configuration or missing credentials, and the check SHALL send no storage request.

#### Scenario: Let the command line override the configured media source
Verification-ID: scn.reviewhost.e1be748fc2ba
- **WHEN** `review.media` is `"storage"` and `stele open` runs with `--media local`, and then `review.media` is `"local"` and `stele open` runs with `--media storage`, with storage configured and credentials set
- **THEN** the first host serves a medium that exists locally from the local file and sends no storage request, and the second host fetches it from storage

#### Scenario: Refuse storage media without configuration or credentials
Verification-ID: scn.reviewhost.ff5450f9ccea
- **WHEN** `stele open --media storage` runs, once in a project without `artifactStorage`, and once with `artifactStorage` configured but `AWS_SECRET_ACCESS_KEY` unset, and `stele open --workspace` runs with `review.media` `"storage"` and no credentials
- **THEN** each exits with code `2` before listening, its message names `artifactStorage` or the missing variable, no URL is printed, and no storage request is sent

#### Scenario: Reject an unknown media source
Verification-ID: scn.reviewhost.4ebb6167dc5c
- **WHEN** `stele open` runs with `--media remote`, or `stele.config.json` sets `review.media` to `"bucket"`
- **THEN** the command exits with code `2`, naming `--media` or `review.media` and the accepted values

### Requirement: Serve media from artifact storage first
Verification-ID: req.reviewhost.e0b1564adcbe
When its media source is `storage`, the host SHALL fetch every medium its media route accepts from artifact storage before considering a local file, whether or not a local file qualifies, under the rules the host applies to stored media: the object addressed by the configured endpoint, bucket, and the key of the digest, one `GET` through a presigned link of at most 60 seconds, no redirect followed, served only when the storage service answers `200`, the object is no larger than the size bound of its reference, and its bytes match the digest, from the host's own origin with the reference's media type and byte ranges. Only when the storage service answers `404` SHALL the host serve the local file of the reference, and only when it qualifies as a local file of that reference does. Any other storage failure SHALL make the medium unavailable, reported as `storage-failed`, and the host SHALL NOT serve the local file for it.

A medium fetched from storage SHALL be served from the session's temporary directory for the rest of the host's lifetime without another storage request, and the directory SHALL be removed when the host stops. A `404` SHALL NOT be remembered as the object's absence for later media requests.

In `storage` mode, the media status SHALL report `source` as `storage` for a medium this session holds from storage or has not yet asked the bucket for, `local` for a medium the storage service answered `404` for and whose local file qualifies, and `unavailable` otherwise, with the reasons of the stored media status. It SHALL report `stored: true` once this session holds the object, and `stored: false` once a fetch of this session ended with `404`, and SHALL send no storage request. In `local` mode the status SHALL carry no `stored` field. Neither mode SHALL change `UiReviewV1`, a review snapshot, or its digest.

#### Scenario: Serve the stored copy although a local copy exists
Verification-ID: scn.reviewhost.8f63e9443b2b
- **WHEN** a scoped host and a `--workspace` host, each with media source `storage`, serve a review whose PNG screenshot and MP4 recording exist both locally and in the configured bucket, and the renderer requests the screenshot and a byte range of the recording, then asks for their status
- **THEN** the storage server's request log shows one `GET` for each object per host, the host answers with the screenshot as `image/png` and the requested range as `video/mp4`, and each status reports `source` `storage` and `stored` `true`

#### Scenario: Serve the local file only when the bucket lacks the object
Verification-ID: scn.reviewhost.b782936f6d2c
- **WHEN** a host with media source `storage` serves a screenshot whose object the storage server answers with `404` and whose local file matches its digest, and a second screenshot that is missing both in the bucket and locally
- **THEN** the host serves the first from the local file and reports `source` `local` with `stored` `false`, and answers not found for the second with `source` `unavailable`, reason `not-stored`, and `stored` `false`

#### Scenario: Show a storage failure instead of the local file
Verification-ID: scn.reviewhost.518398762fa3
- **WHEN** a host with media source `storage` requests an object the storage server answers with `403 AccessDenied`, and another it answers with bytes that do not match the digest, while both local files exist and match
- **THEN** the host answers not found for both, serves no local bytes, reports `source` `unavailable` with reason `storage-failed`, and keeps nothing in its session directory for either digest

#### Scenario: Reuse fetched media for the host's lifetime
Verification-ID: scn.reviewhost.27855da03bab
- **WHEN** a host with media source `storage` serves a screenshot three times and a recording with three different byte ranges, and is then stopped
- **THEN** the storage server's request log shows one `GET` for each object, every answer carries the verified bytes, and the session directory is gone after the host stops

<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Serve UI review and evidence media from local artifacts
Verification-ID: req.reviewhost.1c321682351e
The host SHALL serve the `UiReviewV1` of its scope as JSON for a requested phase, and SHALL report that the scope has no UI verification plan when it has none. It SHALL serve a media file by its digest only when the host's scope references that digest through one of these references, each of which names its file:

- a capture's or preview capture's expected, actual, diff, recording, accessibility, or interaction media of a stored capture or preview result;
- a design coverage thumbnail of a stored inventory;
- a design image of a scope or inventory design whose provider is `file`;
- an attachment, with a recorded digest, of a stored execution of a test that evidence of the scope's scenarios names.

A file SHALL qualify only when it lies inside the project without leaving it through `..` or a symbolic link, the file is no larger than the declared size or, for a design image, the configured image limit, and its bytes match the digest. A capture, preview, or thumbnail file SHALL also lie inside `artifacts/ui/`, except that a committed expected image MAY lie inside the plan's `baselineDir`. The host SHALL serve a UI media reference with its declared media type, which SHALL be one of the allowed UI media types; a design image as `image/png`, `image/jpeg`, or `image/webp` as its leading bytes show, and not at all otherwise; and an attachment with its recorded content type when that is `image/png`, `image/jpeg`, `image/webp`, `video/mp4`, `video/webm`, or `application/json`, and otherwise as `application/octet-stream` with `Content-Disposition: attachment`, so that no attachment is ever rendered as a page of the host. It SHALL support byte ranges for recordings and videos. When a referenced digest has no local file that qualifies, the host SHALL answer as the stored media requirement describes. Any other media request SHALL be answered as not found without reading a file outside the project. Serving media SHALL never run the UI adapter or a test.

#### Scenario: Serve a screenshot and a recording by digest
Verification-ID: scn.reviewhost.82e084e925ff
- **WHEN** the scope's stored capture results reference a PNG screenshot and an MP4 recording and the renderer requests both by digest, the recording with a byte range
- **THEN** the host returns the screenshot's bytes as `image/png` and the requested range of the recording as `video/mp4`

#### Scenario: Refuse unknown or unsafe media
Verification-ID: scn.reviewhost.2be8f46fc1c7
- **WHEN** a media request names a malformed digest, a digest no stored result of the scope references, a reference that resolves outside `artifacts/ui/` through `..` or a symbolic link, or a file whose bytes no longer match its digest
- **THEN** the host answers not found and serves no bytes

#### Scenario: Serve thumbnails, committed baselines, and design images
Verification-ID: scn.reviewhost.83b8f5164aa1
- **WHEN** the scope's stored inventory has a design coverage thumbnail, its plan commits baselines under `baselineDir` and a capture's expected image lies there, and a design of provider `file` names a PNG image in the repository, and the renderer requests each by digest
- **THEN** the host returns the thumbnail with its declared type, the committed expected image as `image/png`, and the design image as `image/png`, and answers not found for a design file whose leading bytes are not PNG, JPEG, or WebP

#### Scenario: Serve Playwright attachments without rendering them as pages
Verification-ID: scn.reviewhost.7f72355bd0fc
- **WHEN** stored evidence of a scenario of the scope lists a WebM video, a trace ZIP, and an HTML report attachment, each with a digest, and one attachment without a digest, and the renderer requests each digest, the video with a byte range
- **THEN** the host returns the requested range of the video as `video/webm`, the trace and the HTML report as `application/octet-stream` with `Content-Disposition: attachment`, and serves nothing for the attachment without a digest

## ADDED Requirements

### Requirement: Serve stored media when the local file is missing
Verification-ID: req.reviewhost.7b1fe565c978
When a media reference the host accepts has no local file that qualifies, the host SHALL fetch it from artifact storage only when `artifactStorage` is configured and `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` are set in the host's environment. It SHALL address the object by the configured endpoint, bucket, and the key of the reference's digest, whatever a record's `remote` object names, and SHALL send one `GET` through a presigned link of at most 60 seconds from the artifact link service, following no redirect. It SHALL serve the object only when the storage service answers `200`, the object is no larger than the size bound of its reference, and its bytes match the digest, and SHALL then serve those bytes from its own origin exactly as it serves a local file of that reference, with the same media type rules and byte ranges, under the unchanged content security policy. The host SHALL keep fetched bytes only in a temporary directory of its session, SHALL fetch a digest at most once at a time, and SHALL remove the directory when it stops. It SHALL write nothing into the project.

A presigned link the host uses SHALL NOT appear in any response, header, record, snapshot, log, or standard error, and the host SHALL NOT send credentials or a signed request to an endpoint or bucket other than the configured one.

The host SHALL serve a read-only media status for any digest its media route accepts: whether the media is served from the local file, from storage, or is unavailable, and for unavailable media one reason, `storage-not-configured`, `credentials-missing`, `not-stored`, or `storage-failed`, with a message a renderer can show in place of the media. `not-stored` and `storage-failed` SHALL be reported only after a fetch of this session ended with `404` or another failure, with the storage service's HTTP status and error code and never a credential, signature, or link. The status SHALL NOT send a storage request, and neither the status nor stored media SHALL change `UiReviewV1`, a review snapshot, or its digest.

#### Scenario: Serve media that exist only in storage
Verification-ID: scn.reviewhost.3e06008f2a5b
- **WHEN** the scope's stored capture results reference a PNG screenshot and an MP4 recording and its stored evidence a WebM attachment, whose local files are all missing and whose objects are in the configured bucket, credentials are set, and the renderer requests the screenshot, then two byte ranges of the recording, then the attachment
- **THEN** the host fetches each object once from the storage server, answers with the screenshot's bytes as `image/png`, the requested ranges of the recording as `video/mp4`, and the attachment as `video/webm`, every response carries the same-origin content security policy, the media status reports `storage` for all three, no response, log, or standard error contains an `X-Amz-Signature` or `X-Amz-Credential` value, and the session directory is gone after the host stops

#### Scenario: Prefer the local file and stay offline
Verification-ID: scn.reviewhost.e51b5a39c0fb
- **WHEN** a referenced media file exists locally and matches its digest, and its reference also carries a `remote` reference, with credentials unset
- **THEN** the host serves the local file, the media status reports `local`, and no storage request is sent

#### Scenario: Explain media that cannot be shown
Verification-ID: scn.reviewhost.f7c06ea0d96d
- **WHEN** the renderer asks for the status of media whose local files are missing while `artifactStorage` is not configured, then while `AWS_SECRET_ACCESS_KEY` is unset, and then with credentials set after fetches that the storage server answered with `404` for one digest and `403 AccessDenied` for another
- **THEN** the media route answers not found for each, the statuses are `storage-not-configured`, `credentials-missing`, `not-stored`, and `storage-failed` with `403` and `AccessDenied`, each with a message, and no request reaches any endpoint but the configured one, even for a reference whose `remote` names another endpoint

#### Scenario: Refuse stored bytes that do not match the reference
Verification-ID: scn.reviewhost.c51a4d4b967d
- **WHEN** the storage server answers a stored media fetch with bytes whose digest differs, with more bytes than the reference's size bound, or with a redirect
- **THEN** the host serves no bytes, answers not found, follows no redirect, reports `storage-failed`, and keeps nothing in its session directory for that digest

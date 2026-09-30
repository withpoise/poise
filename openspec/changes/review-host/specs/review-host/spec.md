<!-- stele: spec v1 -->
## Purpose

Open the full Stele review of a change or the current specifications in the user's own browser, from local repository state, through a loopback host that only renders what core composes and routes every decision through core's recorded services.

## ADDED Requirements

### Requirement: Open the full review from the command line
Verification-ID: req.reviewhost.e83f5975e78a
The `stele open` command SHALL select a change with `--change ID` or the current specifications with `--specs`, and SHALL accept the phase and focused selection options of `stele review`: `--phase plan` or `--phase implementation`, defaulting to `implementation`, and an optional specification path, requirement ID, or scenario ID. It SHALL compose the selected review before listening and SHALL reject an unknown or ambiguous selection, a plan phase without a change, or an invalid option with exit code `2` without opening a port. It SHALL then listen on `127.0.0.1` only, at a port the operating system chooses, and SHALL print one URL on standard output that contains a per-session token of at least 256 random bits. Unless `--no-browser` is given, it SHALL ask the system browser to open exactly that URL, passing it as a single argument and never through a shell; when the browser cannot be started, it SHALL say so on standard error and keep serving. Loading the URL SHALL show the full review of the selected phase, scope, and selection, composed with the same digest as `stele review` for the same selection.

#### Scenario: Open a change's plan review in the browser
Verification-ID: scn.reviewhost.ed442b41c924
- **WHEN** `stele open --change checkout --phase plan` runs in a build with the embedded renderer
- **THEN** it listens only on `127.0.0.1`, prints one URL containing the session token, asks the system browser to open that URL, and loading it serves the embedded full review whose snapshot has the digest `stele review --change checkout --phase plan --json` reports

#### Scenario: Print the URL without starting a browser
Verification-ID: scn.reviewhost.dba838f7fcc9
- **WHEN** `stele open --change checkout --scenario scn.checkout.example --no-browser` runs, or the system browser cannot be started
- **THEN** no browser is started, standard output carries the URL, the host serves the focused scenario review, and a failed browser start is reported on standard error without stopping the host

#### Scenario: Reject an invalid selection before serving
Verification-ID: scn.reviewhost.9f3617fb3c75
- **WHEN** `stele open` receives an identity outside the selected scope, a path outside the project, a plan phase without a change, or neither `--change` nor `--specs`
- **THEN** it names the problem, opens no port and no browser, and exits with code `2`

### Requirement: Refuse to open without an embedded renderer
Verification-ID: req.reviewhost.789807549cb3
A Stele build without the embedded review renderer SHALL refuse `stele open` before composing a review or opening a port. The message SHALL say that this build has no review renderer and name `stele review --json` and `stele mcp` as the structured alternatives. The command SHALL exit with code `2`.

#### Scenario: Refuse in a build without a renderer
Verification-ID: scn.reviewhost.e6cecd48bd23
- **WHEN** `stele open --change checkout` runs in a build without the embedded renderer
- **THEN** it prints that the build has no review renderer and names `stele review --json` and `stele mcp`, opens no port and no browser, and exits with code `2`

### Requirement: Guard every local review host request
Verification-ID: req.reviewhost.427521c61f79
The local review host, whether started by `stele open` or by the `stele_open_full_review` MCP tool, SHALL answer a request only when it comes from a loopback peer, its path starts with the session token, and its `Host` header equals the exact `127.0.0.1:<port>` the host listens on. A request with an `Origin` header SHALL be answered only when the origin equals the host's own origin. A state-changing request SHALL use `POST`, carry the host's own origin, and send a JSON body of at most 64 KiB with no unknown field. Every other request SHALL be rejected before the host reads project data or performs an action. Every response SHALL forbid caching, content sniffing, referrers, and framing, and SHALL carry a content security policy that allows scripts, styles, images, media, and connections only from the host itself and allows no form submission, base URI change, or plugin.

#### Scenario: Reject rebinding and cross-site requests
Verification-ID: scn.reviewhost.bcb03baf16e8
- **WHEN** requests reach the host without the token, with a wrong token, with a `Host` of another name that resolves to the loopback address, with a foreign `Origin`, as a `POST` without `Origin`, as a `POST` with a form or text body, or from a non-loopback peer
- **THEN** each is rejected with no project file read, no evidence run, and no plan, evidence, or review record written

#### Scenario: Serve every response under a no-network policy
Verification-ID: scn.reviewhost.5d8295fb9acf
- **WHEN** the host serves its page, the renderer files, a snapshot, and an error
- **THEN** each response forbids caching, sniffing, referrers, and framing, and carries the content security policy that allows only same-origin scripts, styles, images, media, and connections

### Requirement: Act only through core's recorded services
Verification-ID: req.reviewhost.3bc31d45c45d
The host SHALL grant its renderer exactly these actions: navigate between the plan and implementation phases of its scope, refresh, run one run action the displayed snapshot offers, approve explicitly named pending or stale plan entries, and record an `approved` or `changes-requested` review decision. Every action SHALL name the phase, scope, and selection the host serves and the digest of the snapshot the reviewer saw, and SHALL go through the same shared service as the command line and MCP: the exact evidence runner under the project run lock, the shared plan approval service, and the review decision record. A plan approval SHALL record the reviewer the request names, the date, and `via: local-review`. A review decision SHALL record the reviewer, date, decision, note, digest, and revision in `artifacts/review.json`. A stale digest SHALL write nothing and return a conflict with the current digest; an action on another scope or selection, an entry or target the snapshot does not offer, an invalid reviewer, or any other action SHALL write nothing and be rejected. No action SHALL change a deterministic verdict.

#### Scenario: Approve plan entries from the browser
Verification-ID: scn.reviewhost.d429b65141dd
- **WHEN** a reviewer approves two pending plan entries of the displayed plan snapshot through the host with the current digest
- **THEN** only those two entries receive approval records with the reviewer, date, digest, and `via: local-review`, the host returns the refreshed snapshot, and proposal verification of the change reports no `PLAN_EVIDENCE_INVALID` and no `PLAN_UNAPPROVED` for them

#### Scenario: Run evidence and record a decision from the browser
Verification-ID: scn.reviewhost.e13e893e1747
- **WHEN** a reviewer runs a scenario's offered run action and then records an `approved` implementation decision through the host
- **THEN** the exact runner writes that scenario's evidence, `artifacts/review.json` gains one decision with the reviewer, digest, and revision, and each response is the refreshed snapshot

#### Scenario: Refuse stale and ungranted actions
Verification-ID: scn.reviewhost.528281b4f451
- **WHEN** the project changes after the displayed snapshot was composed and the reviewer approves, runs, or records, or a request names another scope, an entry or target the snapshot does not offer, or an action the host does not grant
- **THEN** nothing is written or run, a stale request receives a conflict with the current digest, and every other request is rejected

### Requirement: Serve UI review and evidence media from local artifacts
Verification-ID: req.reviewhost.1c321682351e
The host SHALL serve the `UiReviewV1` of its scope as JSON for a requested phase, and SHALL report that the scope has no UI verification plan when it has none. It SHALL serve a capture's media file by its digest only when a stored capture or preview result of the host's scope references that digest, the reference lies inside `artifacts/ui/` of the project without leaving it through `..` or a symbolic link, the file is no larger than the declared size, and its bytes match the digest. It SHALL serve the file with the declared media type, which SHALL be one of the allowed UI media types, and SHALL support byte ranges for recordings. Any other media request SHALL be answered as not found without reading a file outside `artifacts/ui/`. Serving media SHALL never run the UI adapter.

#### Scenario: Serve a screenshot and a recording by digest
Verification-ID: scn.reviewhost.82e084e925ff
- **WHEN** the scope's stored capture results reference a PNG screenshot and an MP4 recording and the renderer requests both by digest, the recording with a byte range
- **THEN** the host returns the screenshot's bytes as `image/png` and the requested range of the recording as `video/mp4`

#### Scenario: Refuse unknown or unsafe media
Verification-ID: scn.reviewhost.2be8f46fc1c7
- **WHEN** a media request names a malformed digest, a digest no stored result of the scope references, a reference that resolves outside `artifacts/ui/` through `..` or a symbolic link, or a file whose bytes no longer match its digest
- **THEN** the host answers not found and serves no bytes

### Requirement: Serve the project snapshot
Verification-ID: req.reviewhost.91f8a20df2c9
The host SHALL serve the project's `ProjectSnapshotV1` as canonical JSON for the complete snapshot, the outline, or selected capabilities, with the same bytes `stele project --json` writes for the same page and saved repository state. It SHALL reject an unknown capability or an invalid page selection without partial data. The route SHALL be read-only.

#### Scenario: Serve a capability page of the project
Verification-ID: scn.reviewhost.02995c29bae9
- **WHEN** the renderer requests the project snapshot for one capability, and then for an unknown capability
- **THEN** the first response has the same bytes as `stele project --capability <id> --json`, and the second is rejected with the unknown capability named and no snapshot

### Requirement: Bound the host's lifetime
Verification-ID: req.reviewhost.a6a545131bdd
The host started by `stele open` SHALL run until it is interrupted or has received no request for the idle timeout, which SHALL default to 30 minutes, be set with `--idle-timeout DURATION`, and be disabled by `--idle-timeout 0`. A request in progress, such as an evidence run, SHALL keep the host from becoming idle. On interruption or idle timeout the host SHALL stop accepting connections, cancel a request in progress so that a cancelled evidence run writes no evidence, say why it stopped on standard error, and exit with code `0`.

#### Scenario: Stop on interrupt
Verification-ID: scn.reviewhost.b57e5a087589
- **WHEN** the user presses Ctrl-C while `stele open` serves a review and an evidence run is in progress
- **THEN** the host stops accepting connections, the cancelled run writes no evidence, the host says it stopped, and the command exits with code `0`

#### Scenario: Stop after the idle timeout
Verification-ID: scn.reviewhost.f0f6d13a8927
- **WHEN** `stele open --idle-timeout 2s --no-browser` receives no request for two seconds, while another host with the same timeout serves a request that lasts longer than two seconds
- **THEN** the first host stops and exits with code `0` after saying it was idle, and the second keeps serving until two seconds after its request finished

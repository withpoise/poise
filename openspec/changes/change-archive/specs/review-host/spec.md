<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Archive a change through the host
Verification-ID: req.reviewhost.984df45e3617

The review host SHALL serve `GET api/archive?change=<change>` with the eligibility result of the archive service, byte for byte what `stele archive --change <change> --dry-run --json` prints for the same saved state. It SHALL serve `POST api/archive` with the JSON body `{ "change", "digest" }` by archiving through the same service at that digest, and SHALL answer with the archive result. A stale digest SHALL be answered with status `409`, error code `stale`, and the current digest; a blocked change with status `422`, error code `blocked`, and the blockers. Both SHALL write nothing. Every error SHALL use the body `{ "error": { "code", "message" } }`, and a change the host does not serve SHALL be answered with status `404` and code `unavailable`. The routes SHALL keep every request guard of the host. An archive requested through the host is a human action in the browser: it SHALL be accepted when the project sets `"approval": { "agents": false }`.

#### Scenario: Serve archive eligibility
Verification-ID: scn.reviewhost.0a3f784b8ed7

- **WHEN** the browser requests `api/archive?change=checkout` from a host serving `checkout`
- **THEN** the host answers `200` with the same bytes as `stele archive --change checkout --dry-run --json`

#### Scenario: Archive through the host at the displayed digest
Verification-ID: scn.reviewhost.204b5c8bcf38

- **WHEN** the browser posts `{ "change": "checkout", "digest": <current digest> }` to `api/archive` for an eligible change in a project that sets `"approval": { "agents": false }`
- **THEN** the change is archived as the archive service does and the host answers `200` with the archive directory

#### Scenario: Refuse a stale, blocked, or unserved archive request
Verification-ID: scn.reviewhost.abc536c411ba

- **WHEN** the browser posts an older digest, or the current digest of a change with blockers, or requests a change the host does not serve
- **THEN** the host answers `409` with code `stale` and the current digest, `422` with code `blocked` and the blockers, or `404` with code `unavailable`, and no file changes

### Requirement: Approve UI mappings through the host
Verification-ID: req.reviewhost.f71c0d876c1c

The review host SHALL serve `POST api/ui-approve` with the JSON body `{ "change", "phase", "uiId", "mappings", "digest", "reviewer" }`, where `uiId` names a UI scope of the change's UI review and the optional `mappings` names further UI scopes to approve in the same decision. It SHALL approve exactly those scopes through the service behind `stele ui approve`, only when `digest` equals the digest of the change's current `UiReviewV1` for `phase`, and SHALL answer with the refreshed `UiReviewV1`. The approval SHALL record the reviewer as approver, the date, the revision, and `via: local-review`, or `via: remote-review` for a request the host accepted as remote, whose approver is the host's mapped identity. It SHALL answer a stale digest with `409` and code `stale`, a scope that is not pending or stale in that review with `400` and code `invalid`, and a change without a UI plan or not served with `404` and code `unavailable`, writing nothing. A UI approval through the host SHALL NOT approve verification-plan entries or record a human review decision.

#### Scenario: Approve a UI mapping in the browser
Verification-ID: scn.reviewhost.652417e256b6

- **WHEN** the browser posts a pending UI scope of `checkout-ui` with the current plan-phase UI review digest and reviewer `Ada`
- **THEN** the scope's approval records approver `Ada`, `via: local-review`, and the mapping and inventory digests, its inventory snapshot is written, `linkage-plan.json` and `artifacts/review.json` are byte-identical, and verification no longer reports `UI_MAPPING_UNAPPROVED` for it

#### Scenario: Refuse a stale or unknown UI approval
Verification-ID: scn.reviewhost.a04c3e504583

- **WHEN** the browser posts an older UI review digest, or a `uiId` that is not a pending or stale scope of the change
- **THEN** the host answers `409` with code `stale`, or `400` with code `invalid`, and no file changes

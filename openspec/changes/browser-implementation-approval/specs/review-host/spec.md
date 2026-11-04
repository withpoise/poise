<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Explain scoped browser action failures
Verification-ID: req.reviewhost.2a63156879be
The scoped browser host SHALL display an unsuccessful action's HTTP status and a useful message from a string JSON error, a structured JSON error message, or a plain-text response, with a fallback for an empty or unrecognized response. A mismatched action digest SHALL request a refresh without sending the action. A failed refresh after a conflict SHALL remain visible without an unhandled rejection. An action already pending SHALL continue to suppress duplicate submissions. Reporting a failure SHALL never imply that a decision was not persisted when a later operation failed.

#### Scenario: Display host failure responses
Verification-ID: scn.reviewhost.5118a9c3c1fb
- **WHEN** an action receives a string JSON error, a structured JSON error, plain text, or an empty or unrecognized response with an unsuccessful HTTP status
- **THEN** the browser displays the status and a useful error message without replacing it with a JSON parsing error or an object string

#### Scenario: Explain stale actions and contain refresh failures
Verification-ID: scn.reviewhost.aca32ff47970
- **WHEN** an action names a digest different from the displayed snapshot, or an action receives a conflict and the subsequent refresh fails
- **THEN** a mismatched action sends no request and asks for a refresh, and a failed conflict refresh displays its failure without an unhandled rejection; duplicate actions while pending are suppressed

### Requirement: Retain whole-change browser approvals through archive
Verification-ID: req.reviewhost.753af302e451
The browser host SHALL record a confirmed whole-change implementation approval with the displayed digest and empty selection in the served project's `artifacts/review.json`, display the stored approval after reload, and make that same approval available to archive eligibility. When all other archive conditions hold, archiving through Stele SHALL write `archived-by.json`. Local scoped and workspace sessions SHALL record the named reviewer; remote workspace sessions SHALL record the mapped person. Browser errors SHALL never bypass identity or archive checks.

#### Scenario: Record and archive a local browser approval
Verification-ID: scn.reviewhost.18d54a4bdb77
- **WHEN** a reviewer confirms the whole-change implementation review in a local scoped or workspace browser session and all other archive conditions hold
- **THEN** the approval persists after reload, archive eligibility no longer reports `REVIEW_MISSING`, and Stele archives the same change with provenance

#### Scenario: Record and archive a mapped remote browser approval
Verification-ID: scn.reviewhost.4e6ab637e41d
- **WHEN** a mapped remote reviewer confirms the whole-change implementation review through the configured public origin and all other archive conditions hold
- **THEN** the served project's approval names the mapped person and persists after reload, archive eligibility no longer reports `REVIEW_MISSING`, and Stele archives the change with provenance

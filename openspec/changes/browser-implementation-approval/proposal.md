## Why

Issue #171 reports that browser implementation approvals did not persist in the pilot, leaving `stele archive` blocked on `REVIEW_MISSING`. The reports contain no failing request or response. The first reproduction with the pinned release renderer and the real host succeeds locally, in workspace mode, and with simulated remote identity headers. The pilot's cause remains unknown.

The scoped browser bridge does contain independent defects: it assumes every failure is JSON with a string `error`, silently ignores a mismatched action digest, and can lose a refresh failure inside its error handler. Those defects prevent useful diagnosis when a request fails.

## What Changes

- Make scoped browser failures display the HTTP status and a useful message for string or structured JSON errors, plain text, and empty or malformed responses.
- Explain a mismatched client digest and contain a failing conflict refresh, while retaining duplicate submission suppression.
- Add executable bridge regressions and extend the existing release-only browser journeys to implementation approval, persistence, and archive eligibility in local and simulated remote modes.
- Preserve identity, origin, token, read-only, concurrency, and archive checks.
- Record the rc.30/current reproduction outcome; do not claim that diagnostic fixes explain or close the pilot's unresolved failure.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-host`: actionable scoped error reporting and browser implementation-approval regression coverage.

## Impact

- `internal/stele/review_host.go` and co-located host tests.
- `tests/review-ui/` and the release-only browser journey in `tests/review_ui_package_test.go`, reusing the UI checkout's pinned browser tooling.
- No renderer release or sibling repository changes are planned unless a reproduction identifies a renderer defect.

## Sources

- Source: github jensvansteen/stele#171 https://github.com/jensvansteen/stele/issues/171
- Source: github colochousing/platform#203 https://github.com/colochousing/platform/pull/203

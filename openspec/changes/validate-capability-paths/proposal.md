## Why

After archiving a change, users cannot rerun just the touched capabilities through one complete validation gate. Whole-specification runs execute unrelated tests and can take tens of minutes; issue #173 requests the same capability-folder selection already available in review and open.

## What Changes

- Add repeatable `--path` to `stele validate --specs`, selecting a deterministic union of capability folders recursively or exact specification files using review's path semantics.
- Apply the selection to strict OpenSpec validation, linked tests, and verification; reject invalid selections with exit code `2` before downstream work or output writes.
- Exclude findings attributable solely to unselected capabilities while retaining fatal shared-input failures and checks of selected behavior.
- Retain unrelated stored evidence across scoped runs, preserving freshness reuse, `--force`, and target filtering.
- Identify selected paths in human reports and Markdown summaries; preserve existing no-path output and machine schemas. Document the option.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `validate`: path selection, strict validation, invocation errors, and compatibility.
- `verification-scope`: selected current specifications, diagnostic isolation, references, and stored evidence retention.
- `terminal-report`: identify selected paths in human reports and rerun guidance.
- `pr-summary`: identify selected paths in Markdown and step summaries.

## Impact

Changes span `internal/stele/cli.go`, `scope.go`, `adapter.go`, `openspec.go`, `review.go`, `runner.go`, `verify.go`, `removed.go`, `ui_scope.go`, report and summary helpers, their co-located Go tests, and `docs/reference/cli.md`. No dependency upgrade or machine-schema migration is planned. `check`, `verify`, `test`, and change/all scope path selection are outside this change.

## Sources

- Source: github jensvansteen/stele#173 — Issue body and empty comment list supplied in this conversation, fetched by the user on 2026-11-01.
- Source: conversation final plan and maintainer decision — Keep fatal shared-input failures; exclude findings attributable solely to unselected capabilities; prepare planning artifacts and stop before implementation.

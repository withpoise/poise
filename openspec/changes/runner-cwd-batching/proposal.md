## Why

Starting Playwright once per selected file repeats global setup and makes whole-suite validation prohibitively slow. An opt-in shared invocation lets projects record Stele evidence without paying setup costs for every file.

## What Changes

- Add `"batch":"cwd"` to Playwright, Vitest, and Jest runner entries, grouping selected files by entry and resolved working directory.
- Pass every selected file in one invocation and preserve independent outcomes and attachments for identical titles in different files.
- Preserve default batches and output, existing Playwright completion, and per-file Vitest/Jest completion within a shared invocation.
- Give opted-in wrappers plural file and selection metadata; omit the singular file variable even for one selected file.
- Document that a union name filter can execute additional matching tests in selected files; only selected file/selector pairs contribute evidence.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-runners`: strict batching configuration, multi-file commands, wrapper metadata, report mapping, and completion.
- `execution`: allow the documented opt-in selection tradeoff while retaining file-qualified evidence.

## Impact

Changes `internal/stele/testrunners.go`, `batch.go`, `runner_reports.go`, their co-located tests, runner integration fixtures, and `docs/reference/cli.md`. No new product dependency. Existing Go, Node, Swift, Xcode, and Gradle batching remains compatible.

## Depends on

- gradle-test-runner

The configuration delta preserves the Swift and Gradle additions already implemented on this branch; archive it after the Gradle configuration delta.

## Sources

- Source: github stele-build/stele#172 (issue text supplied in chat on 2026-11-01) — repeated Playwright setup, one process per entry and cwd, compatible default behavior, isolated results, tests, documentation, and verify gate.
- Source: conversation jensvs decisions in this thread — include Vitest/Jest, accept union-filter over-selection, and use plural wrapper metadata for opted-in batches.

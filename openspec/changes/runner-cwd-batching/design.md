## Context

See proposal.md for the setup cost. `planConfiguredTest` currently stores one absolute file and cwd-relative argument. `planTestBatches` groups by path/tags unless a runner supplies a key. Report readers filter one file, and process callbacks and attachment maps use selectors alone. Changing only the key would mix identical titles in different files.

## Goals / Non-Goals

Goals are one invocation per entry/cwd, deterministic file-qualified evidence, preserved failure boundaries, and compatible defaults. Changing Node, Go, Swift, Xcode, Gradle, runner-internal worker processes, or application setup ownership is out of scope.

## Decisions

### Configuration and planning

Add an optional batching setting, with presence-aware decoding so explicit JSON null is rejected. Accept only `cwd` on Vitest, Jest, and Playwright. Resolve cwd with the existing marker and directory rules before deriving a namespaced key from runner, entry index, and cleaned absolute directory. Keep symlink spellings in file records and preserve first-match precedence.

Retain selected file records with repository-relative path, cwd-relative target, and absolute path. Merge and sort without duplicates after planning; never derive labels or order from whichever group happened to arrive first. Opted-in labels identify entry and repository-relative cwd. OR exclusivity across the entry and every group's evidence. Existing batches keep their labels and commands.

### Result identity

Use `testGroupKey{Path, Selector}` for multi-file results, attachments and callbacks. A narrow identity adapter can keep selector-only readers for existing runners, but dispatch, take, resultOf, final fallback and attachment lookup must all agree. Public evidence retains its current path and selector fields. Update comments that assume every report batch holds one file.

### Runner commands and reports

Append sorted cwd-relative files for Vitest; for Jest append them after `--runTestsByPath`. Playwright receives one `playwrightFilePattern` per absolute file, preserving resolved symlink alternatives. Retain a union title filter and one temporary report per invocation, cleaned by the existing lifecycle.

Decode a report once into file-indexed tests and completion information. Resolve selected paths independently of title aggregation. Playwright report paths resolve against the reporter's configured root directory; reports without that field use a suffix only when it uniquely identifies one selected file; test overlapping relative suffixes and symlink roots. Preserve projects, flaky/expected handling, retries, attachment filtering and order, describe selectors and skipped statuses.

For Vitest/Jest emit an explicit empty final result for an absent selector in a completed file, as the Gradle finisher does for finished tasks. An incomplete sibling cannot change that result to process-failed. Unresolved selectors in incomplete files use the existing incomplete-batch fallback. Keep Playwright's existing run-level completion, including its no-tests-found exception, and retain reported results after nonzero exits or global report errors.

### Wrapper environment

For every opted-in batch, even with one file, provide `STELE_TEST_FILES=["path",...]`, `STELE_TEST_SELECTIONS=[{"path":"path","selectors":["selector",...]}]`, and `STELE_TEST_NAMES` as the union. Sort paths and selectors, remove duplicates, and remove inherited `STELE_TEST_FILE`. Preserve default environment output byte-for-byte. Continue assigning worker identity and job count through the existing process layer.

### Verification boundaries

Pure configuration, planning, report mapping, attachment and scheduling risks use co-located unit tests. The Playwright stand-in records an append-only invocation log and replays a multi-file report without adding a Playwright dependency. Existing `runnerOutcomes` loses file identity, so multi-file assertions inspect evidence by path and selector. Pinned real Vitest/Jest prove their multi-file command/report contracts; optional `STELE_PLAYWRIGHT_BIN` exercises a real Playwright. Each regression asserts process count, arguments and independent outcomes; elapsed-time benchmarks would add instability without proving the contract.

## Risks / Trade-offs

- A union filter can execute unselected matching tests in selected files. This is explicitly accepted; filter evidence by file and selector and document possible side effects.
- Runner global setup or termination can affect all unresolved selections in its invocation. Separate entry/cwd batches remain independent.
- Multi-file arguments can exceed OS limits. Report the launch failure through the existing process-failure path; do not silently split the requested invocation.
- Configuration requirements overlap active Swift/Gradle deltas. Preserve their full additions and archive this change after the declared dependency.

## Migration Plan

The option is additive. Existing configurations retain their behavior. Wrappers opting in must consume the plural metadata. Removing `batch` restores per-file invocations. Leave the completed change for human implementation review before archive. Commit locally with hooks as requested on 13 November; do not push or open a PR.

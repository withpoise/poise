## 1. Configuration and planning

- [x] 1.1 Add presence-aware `batch` validation for Playwright, Vitest, and Jest; verify valid cwd mode and indexed errors for null, empty, wrong-type, unsupported-mode and unsupported-runner cases.
- [x] 1.2 Add sorted deduplicated file records and entry/cwd keys in planning; verify marker lookup, explicit cwd, first-match precedence, different entries and shuffled input.
- [x] 1.3 Define stable opted-in labels and merged exclusivity; verify default planning/output compatibility and deterministic worker scheduling.

## 2. Execution and reports

- [x] 2.1 Carry file-qualified result identity through callbacks, outcomes, attachments and fallback; verify opposite outcomes and distinct attachments for identical selectors in different files.
- [x] 2.2 Pass all selected files to each runner in one invocation and retain report cleanup; verify exact arguments, configured prefixes and cwd.
- [x] 2.3 Decode each report once with unambiguous file mapping; verify malformed/missing reports, partial results, describe/skipped/project aggregation, symlink roots and overlapping file suffixes.
- [x] 2.4 Preserve per-file Vitest/Jest and run-level Playwright completion; verify completed missing selectors, incomplete siblings, nonzero exits and independence of other batches.
- [x] 2.5 Add plural wrapper metadata and remove inherited singular metadata for opted-in batches; verify exact sorted JSON and unchanged default environments.

## 3. Integration and documentation

- [x] 3.1 Add append-only Playwright invocation recording and multi-file evidence assertions by path/selector; verify one invocation, every file pattern, independent results and attachments, and extend optional real Playwright coverage.
- [x] 3.2 Exercise pinned real Vitest/Jest with several files and identical titles; verify one invocation each and distinct outcomes, including accepted union over-selection with no extra evidence.
- [x] 3.3 Document batch configuration, commands, wrapper metadata, completion and shared selection/failure scope in docs/reference/cli.md; verify npm run docs:build.

## 4. Verification and review

- [x] 4.1 Add compatible @implements and independently selectable @verifies anchors while implementing; verify the approved plan's implementation linkage.
- [x] 4.2 Run focused Go tests with explicit timeouts and npm run verify; resolve failures including the core 100% coverage gate.
- [ ] 4.3 Run npm run verify:self, npm run check:changes, and local change validation; verify current specs and all active changes pass without overwriting unrelated work.
- [x] 4.4 Present the implementation and check results for human review, with a local commit through hooks and no push or PR; defer archive to the human review workflow.

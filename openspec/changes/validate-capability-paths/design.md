## Context

See proposal.md for motivation and scope. `validateCommand` currently passes one `verificationScope` through all gate stages; `openSpecBackend.SpecFiles` returns its full specification inventory. Review already provides lexical normalization and recursive capability matching. `runScopeTests` treats only test selections and targets as targeted runs; filtering specifications alone would replace stored evidence. Archived plans, global declarations, retired anchors, and UI plans are loaded beyond the parsed file set.

## Goals / Non-Goals

**Goals:** Resolve selection once, keep all stages consistent, preserve evidence, and distinguish selected findings from fatal shared-input failures.

**Non-Goals:** Add path flags to other commands or change/all scopes; upgrade OpenSpec; change machine schemas; broaden lexical containment into symlink canonicalization; change batching or approval policy.

## Decisions

### Resolve against the full inventory before running the gate

Register a dedicated repeatable option in `cli.go`, separate from review's scalar `reviewPath`. Reject unsupported scope combinations during parsing, before `--all` dispatch. Extract shared normalization and matching into `spec_path.go`, leaving a review wrapper to preserve existing errors. Reject explicit empty values for validation. Resolve every path against the complete current inventory, sort and deduplicate normalized selections and matching files, and attach both to `verificationScope`. Resolve before strict validation, precheck, execution, or output writes. Filtering independently at each stage risks inconsistent scope; a single resolved scope avoids that.

### Filter backend files while keeping declarations readable

`adapter.go` honors explicit selected files and preserves the existing branch otherwise. Keep global declaration inventory for distinguishing real outside-scope identities from dangling anchors, and retain external specification-link reads. Do not expand test selection through references. Archive plan winner selection remains based on current wording and archive order for selected identities; omit unrelated entries and their attributable diagnostics. Retired behavior needs historical identity-to-capability attribution, since removed identities are absent from live selected files.

### Keep fatal shared-input failures

The maintainer decided that fatal shared-input failures remain fatal, while findings solely attributable to unselected capabilities are excluded. Apply attribution before emitting capability-dependent findings in `scope.go`, `verify.go`, `removed.go`, and `ui_scope.go`; do not erase findings merely because they have no selected identity. Unreadable declaration inventory, malformed shared data needed for selection, and tool failures remain visible. Truly undeclared anchors cannot automatically be assigned to an unselected capability and retain existing integrity treatment. UI plans relevant through any selected behavior remain checked; unrelated UI scopes do not contribute failures. Source checks operate on selected references, retaining errors in shared source data they need.

### Use real selected-capability OpenSpec validation

In `openspec.go`, validate each distinct selected full capability ID with the explicit spec discriminator and aggregate failures. The pinned 1.13.0 invocation is `openspec validate <full-capability-id> --type spec --strict --no-interactive`; real-tool integration coverage proves nested IDs, excluded malformed specs, and aggregation of selected failures. The unfiltered `--specs --strict --no-interactive` invocation remains unchanged. An in-process stub alone cannot prove the external CLI's resolution semantics.

### Merge storage but judge the selected run

Extend the targeted-run condition in `runner.go` to include resolved path selection. Reuse `storeRun`, `withStoredExecutions`, and `mergeEvidence` to retain unrelated stored executions and input sets, while assembling the returned run evidence from selected groups. Preserve shared-test deduplication, freshness reuse, `--force`, and target intersection. Using the aggregate merged-file outcome as the scoped verdict would incorrectly count unrelated failures.

### Name the scope without changing machine schemas

Extend report and summary scope labels with sorted normalized paths; include targets using existing conventions. Audit rerun guidance so path flags are used only on supported validation commands. Preserve existing no-path bytes. Update CLI help and `docs/reference/cli.md` with repeatability, recursion, accepted path forms, unsupported combinations, and exit code `2`.

## Risks / Trade-offs

- Global diagnostics can leak into a partial verdict: exercise broken unrelated archived, source, retired, and UI fixtures beside valid selected evidence, plus fatal shared-input fixtures.
- Shared tests can prove selected and unselected behavior: execute each selected test once, preserve stored unrelated evidence, and scope reported outcomes to selected identities.
- Nested OpenSpec IDs may have different CLI resolution: confirm pinned behavior with real integration coverage as the first implementation task.
- Path normalization is lexical, matching review: do not claim filesystem symlink containment.
- Another active change may touch the same capabilities: preserve all existing requirement/scenario identities and reconcile deltas before implementation or archive.

## Migration Plan

No data migration or dependency update. Add the CLI option and preserve the existing unfiltered path. Validate focused tests with `-timeout=30m`, then the repository gates listed in tasks.md. Archive only after implementation and review using CONTRIBUTING.md's validation, OpenSpec archive, and annotation-repair sequence; use the local verifier when the published release lacks the new behavior.

## Context

See proposal.md for motivation. What exists:

- `ComposeReviewSnapshot` composes the implementation review of a change with per-entry `approval`, `execution` (`status`, `freshness`), and `sourceComparison`, and projects human review from `artifacts/review.json` (`humanReviewFor`, append-only `ReviewDecision`s with `snapshotDigest`). Its digest excludes human review, so recording a decision never invalidates it.
- `stele check` runs ids, annotations, and validation; validation reports plan, anchor, evidence, and UI findings as diagnostics.
- `runBundledOpenSpec` runs the pinned `@fission-ai/openspec` 1.13.0 that the npm package bundles; the repository's own archive workflow (`openspec/config.yaml`, the `stele-archive` skill) is `openspec archive` then `stele annotate --specs --targets-from <archive-dir>` then `stele validate --specs`.
- `changeDelta` (PR summary) already classifies a change's requirements against the current specifications, and `removedBehavior` resolves `## REMOVED` names; the parser records RENAMED `FROM` names only.
- `approveUIMappings` is the only writer of UI approvals, digest-bound through `expectDigest` against the plan-phase `UiReviewV1`, with `via` `cli` or `agent-confirmed`.
- The host (`review_host.go`) routes a fixed switch; agent A's `browser-workspace-host` adds workspace mode, remote identity, and a route registration hook.

## Goals / Non-Goals

**Goals:** one core-owned eligibility answer used by the CLI, the host, and the browser; archive only at the digest a human approved; reuse OpenSpec's archive rather than reimplementing the merge; show spec changes with their baseline, including removed behaviour; UI mapping approval from the browser through the existing service.

**Non-Goals:** AI overview or impact labels; committing or pushing the archive; unarchiving; archiving the current specifications; changing how decisions or plan approvals are recorded; any eligibility logic in a renderer.

## Decisions

### 1. Eligibility is derived from the implementation snapshot plus `check`
`archiveEligibility(root, change)` composes the whole-change implementation snapshot (its digest is the result's `digest`), then maps:
- evidence `approval` `unapproved`/`stale` → `PLAN_UNAPPROVED`/`PLAN_APPROVAL_STALE` (the composer already turns a policy-refused approval into `unapproved`);
- `execution.status` `failed`/`not-run` → `EVIDENCE_FAILED`/`EVIDENCE_NOT_RUN`; `execution.freshness` `stale` or `sourceComparison.status` `changed` → `EVIDENCE_STALE`;
- the review record → `REVIEW_*` (below);
- the error diagnostics of the in-process `check --change` whose codes are not already covered by the above → `CHECK_FAILED` with the diagnostic's code in the message and `path:line` as target;
- `git status --porcelain=v1 -z` limited to the change directory, the current spec files of touched capabilities, and the snapshot's `changedFiles` → `WORKTREE_DIRTY`.
Order: plan, evidence, check, review, worktree; within each, canonical snapshot order or path order.
- Alternative: parse `stele check --json`. It duplicates evidence findings with different targets and loses the snapshot binding; the snapshot is already what the human reviewed.
- Alternative: only trust `check`. It does not know the human review, and a human review of another digest must block.

### 2. Human review rule
Only whole-change (empty selection) implementation-phase decisions for `change:<id>` can approve an archive. Let A be the newest `approved` one. No A → `REVIEW_MISSING`; A's digest ≠ current → `REVIEW_STALE`; every implementation-phase `changes-requested` decision on the change at any selection recorded after A (append order of the record, which is its time order) → `REVIEW_CHANGES_REQUESTED` targeting its selection. A plan-phase decision never counts.
- Alternative: use the projected `humanReview.status` only. It ignores scenario-level changes-requested decisions that the reviewer made after approving.

### 3. Execution reuses OpenSpec and the annotate repair
Under `lockProjectMutations`: recompute eligibility; `digest` mismatch → `*ReviewConflict` (409); blockers → `*archiveBlocked` (422); otherwise snapshot a manifest (path → sha256) of the change directory and every existing `openspec/changes/archive/*`, run `runBundledOpenSpec(root, "archive", change, "--yes")`, find the new `openspec/changes/archive/*-<change>` directory, run the annotate repair in process with `--targets-from` that directory, and verify the manifest: every earlier archived file unchanged and every change file present byte-identical in the new directory. A manifest mismatch is reported as an error (it would mean OpenSpec deleted history). The result is `{ archived: true, change, digest, archiveDir, specs: [updated paths] }`. The OpenSpec runner is a package variable so unit tests stub it; integration tests run the real one.
- Alternative: move files and merge deltas in Go. It would fork OpenSpec's merge semantics; the pinned CLI is what the project already trusts.
- Alternative: roll back on a failed repair. The repair only rewrites annotations of the specs OpenSpec produced and is idempotent; reporting the failure and letting `stele annotate --specs` be re-run is simpler and loses nothing.

### 4. The command mirrors `stele approve`
`stele archive --change ID [--dry-run] [--json] [--expect-digest D] [--yes | --confirmed-in-chat] [--root]`. Mode selection reuses `selectApprovalMode` rules adapted: `--yes` no longer needs `--all`; non-interactive modes need `--expect-digest`. Exit codes: `0` archived or eligible, `1` blocked or stale, `2` usage and refusals. Human output lists blockers as `CODE target — message`.

### 5. Host routes in their own file
`review_host_archive.go` defines `archiveRoutes(host) map[string]http.HandlerFunc` for `api/archive` and `api/ui-approve`; until A's hook lands, one `case` in `ServeHTTP` delegates to it. The routes take `change` explicitly; a scoped host serves only its own change (`404 unavailable` otherwise), and workspace mode serves any active change. Errors use `{ "error": { "code", "message" } }` plus `currentDigest` or `blockers`. POST bodies are decoded strictly (64 KiB, no unknown fields). The host passes its provenance: `local-review`, or `remote-review` with the mapped approver when A's remote guard accepted the request; the reviewer field is used only for local requests.
- Alternative: reuse `hostActionInput`. Its scope/selection shape is for review actions and would make archive look like a review decision.

### 6. UI approval through the host
`approveUIMappings` gains a `via` and a `phase` for the expected digest: the host compares `digest` with `composeUIReview(..., phase, ...)`; selections are `uiId` plus `mappings`; each must be pending or stale (`400 invalid` otherwise, checked before writing); the mode is non-interactive. UI plan validation accepts `local-review` and `remote-review`. The response is the refreshed `UiReviewV1` of the same phase.

### 7. `specChanges`
`reviewSpecChanges(context)` walks the parsed delta files in order. The parser additionally records RENAMED `TO` names and the section of each requirement. `before`/`after` are the exact source lines from a requirement heading up to the next `### Requirement:` or `## ` heading, trimmed of trailing blank lines, read from the saved current spec (`CurrentSpecFile`) and the delta file. Modified is matched to the current requirement by Verification-ID, then by name. The field is top-level on `ReviewSnapshotV1` (`omitempty`), added to `reviewDigestInput`, and not filtered by focus. Fixtures are regenerated with `go run ./tools/reviewfixtures`; a small `revise` fixture project adds modified, removed, and renamed requirements with a current specification.
- Alternative: reuse `summaryRow` marks. They are per scenario with plan and evidence status and carry no text.

## Risks / Trade-offs

- [OpenSpec 1.13 `archive` output or directory naming changes] → locate the new directory by listing before/after, not by parsing output; pinned version.
- [Archive while the host is serving the change] → the mutation lock serializes it with decisions and runs; after archive the change's snapshot routes return an error, which the UI shows as unavailable.
- [Digest churn for every change snapshot] → expected with a new reviewed field; recorded decisions become stale once, which is correct since the reviewed content grew.
- [Merge with `browser-workspace-host`] → routes live in their own file; one wiring line to rebase.

## Open questions

- `uiId` vs `mappings` in `api/ui-approve`: this design reads `uiId` as the reviewed UI scope and `mappings` as further UI scopes approved in the same decision. If the UI meant member-level mappings, that needs a core concept that does not exist today.
- Should an archive be recorded as a decision (who archived, via)? Not in this change: the archive commit carries authorship.

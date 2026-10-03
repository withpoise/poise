## Context

`stele ui capture` runs the project's adapter for the captures of approved scopes and stores the validated results in `artifacts/ui/results.json`, where they decide the UI verdict. A reviewer approving a mapping sees its linked behavior, design, variants, and inventory, but no comparison, because nothing may be captured before approval. See `proposal.md`.

## Decisions

### 1. A preview is a capture request with a flag, not a new operation

The adapter contract stays one `capture` operation. A preview request adds `"preview": true`, names the current inventory's digest in its scopes and captures, and places its request, `outputDir`, and `result` under `artifacts/ui/preview/`. An adapter that ignores the flag still produces a valid manifest, and the manifest is validated by the same code. A separate operation would duplicate the validation and let the two drift.

### 2. Previews live in their own results file

Validated previews are merged into `artifacts/ui/preview/results.json`, never into `artifacts/ui/results.json`. The verdict, the findings, the generated-media warning, and the stored-result paths of `verify`, `validate`, `check`, and `index` read only the capture results, so a preview cannot change them by construction instead of by a filter that every reader must remember.

### 3. Previews are judged like captures, against the current inventory

Stele judges a stored preview with the capture rules (references, media, design, environment, mismatch, staleness), using the current inventory's digest where a capture uses the approved snapshot's. The mapping digest covers the current inventory and the input digest covers the approved snapshot and the anchored sources, so a later discovery that changes the inventory, a mapping change, an approval, or a source change makes a preview `stale` without new bookkeeping. Only captures with a stored preview are listed.

### 4. Selection and skipping

A preview covers every approval state, so the only scopes it cannot cover are those without a current inventory and those with an unsafe design locator. Named, they exit with code `2` before anything runs, as an unapproved scope does for `ui capture`. Without selections they are listed as `skipped` with the reason, and the other scopes are previewed; the adapter still runs when nothing is left, as `ui capture` does without approved scopes, and the command exits with code `1` because nothing passed.

### 5. Review

In the implementation phase, `UiReviewV1` adds `previewCaptures` to a scope, after `behaviorEvidence`, with each entry naming its `member`, and the human view prints them after the members under "Preview captures (mapping not approved)", or "(not counted in the UI verdict)" for an approved scope. Previews are part of the review, so they are part of its digest: an `--expect-digest` shown before a preview is refused after it, as for any other change to the view. The plan phase shows no previews, as it shows no captures.

## Risks / Trade-offs

- [Reviewer confusion] A preview can look like evidence. The command output, the section heading, and the skill all say that it never counts and never approves a mapping, and `verify` keeps reporting `UI_MAPPING_UNAPPROVED`.
- [Disk use] Previews add media under `artifacts/ui/preview/`, which is generated and ignored like the rest of `artifacts/`.

## Rebuild note

This change was first implemented for 0.1.0-rc.13 and packed, but its source was lost before it was committed. It was rebuilt from the documented behavior of that release and checked against the packed rc.13 binary as a black-box oracle: the same fixture projects, commands, outputs, exit codes, and written files.

## Verification plan

Approved by Claude (agent) — pending Jens review.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Preview a pending mapping | integration | `scn.uiverification.fd486743fca9.integration` | `internal/stele/ui_preview_test.go` | The request file, the synthetic adapter run as a real child process, and the manifest merge meet at the process boundary. |
| Preview a pending mapping | e2e | `scn.uiverification.fd486743fca9.e2e` | `tests/cli.test.mts` | Only the built executable proves the option parsing, the journey from discovery to show, and the exit codes. |
| Keep previews out of verdicts and approvals | integration | `scn.uiverification.591571e21987.integration` | `internal/stele/ui_preview_test.go` | A real preview run followed by verification proves that nothing a verdict reads changed. |
| Show previews apart from counted captures | unit | `scn.uiverification.562d488f653a.unit` | `internal/stele/ui_preview_test.go` | Composing and rendering the review from stored results needs no adapter. |
| Skip scopes that cannot be previewed | integration | `scn.uiverification.f86f5df31395.integration` | `internal/stele/ui_preview_test.go` | The adapter's call log proves that a refused selection runs nothing. |
| Make a preview stale when its inputs change | unit | `scn.uiverification.14dfab8b1532.unit` | `internal/stele/ui_preview_test.go` | Judging stored previews after each change is pure over the project files. |
| Offer a preview in the planning skill | unit | `scn.uiverification.9b56cfd81246.unit` | `internal/stele/ui_preview_test.go` | The embedded skill text is data. |

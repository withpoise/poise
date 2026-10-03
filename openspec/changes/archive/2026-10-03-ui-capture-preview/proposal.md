## Why

A human deciding whether to approve a UI mapping wants to see how the current implementation compares with the design first, and an agent must never approve a mapping itself. Today `stele ui capture` refuses every scope that is not approved, so the only way to see a comparison is to approve first, which turns the approval into a formality. The first consumer of UI verification, a design-system audit against Figma, needed exactly this: captures of pending mappings that a reviewer grades before approving them.

## What Changes

- Add `stele ui capture --preview`: capture the current inventory of scopes whose mapping is `pending`, `stale`, or `approved`, through the same core adapter service and capture request, with `"preview": true` and the current inventory's digest.
- Store preview requests, media, and manifests under `artifacts/ui/preview/`, and validated previews in `artifacts/ui/preview/results.json`. A preview never writes `artifacts/ui/results.json`, inventories, snapshots, the plan, or approvals, and never changes a UI verdict or finding.
- Without selections, skip scopes without a current inventory or with an unsafe design locator and list them; naming one exits with code `2`.
- `stele ui show` lists a scope's previews apart from its members under "Preview captures", and `UiReviewV1` adds the optional scope field `previewCaptures`, whose entries name their `member`.
- `stele ui capture` without `--preview` still refuses an unapproved scope, and its message now points to `--preview`.
- The `stele-plan` skill tells the agent to offer a preview before asking for the UI mapping approval.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ui-verification`: preview captures before a mapping is approved (added requirement).

## Impact

- New option `--preview` on `stele ui capture` only; other commands reject it.
- `UiAdapterRequestV1` gains the optional `preview` field, `UiReviewV1` the optional scope field `previewCaptures` and capture field `member`, and the `ui capture --json` output the optional `preview` and `skipped` fields. Adapters that ignore `preview` produce valid manifests.
- New generated files under `artifacts/ui/preview/`, inside the already ignored `artifacts/` directory.
- No change to verdicts, findings, plans, approvals, evidence, or the output of projects that never preview.

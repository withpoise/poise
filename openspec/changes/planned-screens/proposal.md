## Why

Screens without any design must remain visible during planning. Invalid plans and absent UI plans must explain why visual changes cannot be shown.

## What Changes

Stele SHALL retain inventory members without design references in coverage, mapping approvals and review snapshots. Each applicable variant SHALL be missing-required or missing-optional according to policy. Required gaps SHALL emit UI_DESIGN_MISSING. The review host SHALL report invalid UI plan fields instead of returning an empty successful review.

## Capabilities

### New Capabilities

- design-coverage: planned screen discovery and review.

## Impact

Local implementation, regression tests and documentation. Contracts remain owned by Stele core; consumers use their pinned artifact.

## Sources

- Source: none jensvs feature request supplied in the task, 2 November 2026.

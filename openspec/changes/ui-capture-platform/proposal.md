## Why

Core rc.32 cannot express the platform that stele-adapters native capture dispatch reads. Native iOS and Android capture therefore cannot be selected from an accepted UI plan.

## What Changes

- Add optional `platform` to scope defaults and variants, accepting `web`, `ios`, and `android`, with variant overrides.
- Preserve omitted platform serialization and legacy digests; bind explicit platform to mapping approval and capture freshness.
- Forward the resolved platform in capture request `environment.platform` and validate observed platforms when planned.
- Document the canonical plan shape and correct adapter README examples if necessary.
- Prepare and release rc.33 after verification and CI, pinning released languages-v0.1.0-rc.4.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ui-verification`: specify capture platform inheritance, validation, digest compatibility, and adapter propagation.

## Impact

`internal/stele/ui_plan.go`, mapping digests, manifest validation, adapter request tests, UI documentation and fixtures. Concrete native capture remains in stele-adapters. Adapter documentation may need a separate worktree and PR. Release preparation follows #183 / ee81b29.

## Sources

- Source: user 2026-11-05 native capture platform fix and rc.33 release instructions.
- Source: adapter stele-adapters a86cd9d packages/web-capture/src/capture.ts — dispatch reads environment.platform for ios and android.
- Source: repro ~/Projects/stele/.stele-pm/repros/coloc-286/stele-rc32-native-platform-repro.json — rc.32 rejects variant environment.

## Depends on

Release preparation depends on publication of languages-v0.1.0-rc.4, not implementation.

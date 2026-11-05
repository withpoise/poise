## Context

See proposal.md. UiEnvironment already carries Platform. UiDefaults and UiVariant omit it; UiScope.environment merges the other flat fields, and ui_adapter.go places the merged environment in capture requests. At adapter commit a86cd9d, renderImplementation dispatches screens to nativeCapture[environment.platform] for ios/android. environmentDifference currently ignores platform.

## Goals / Non-Goals

Enable explicit native dispatch with legacy digest compatibility. Concrete device capture stays in stele-adapters.

## Decisions

Add Platform string with json omitempty to UiDefaults and UiVariant, following existing flat fields. Reject nested environment rather than introduce competing representations. Validate only nonempty platforms against web/ios/android. Inherit defaults then override at the variant. Keep omission empty instead of materializing web: the adapter's existing fallback provides web behavior and omitempty preserves canonical JSON and digests.

Use existing mapping and capture digest paths; inspect each canonical payload and ensure nonempty platform participates without altering absent-field bytes. Explicit platform changes require renewed mapping approval and recapture. Compare observed platform only when planned, retaining compatibility with legacy provider-specific platform strings.

Use an external synthetic adapter test to inspect serialized capture requests; no simulator is necessary to prove the core boundary. Freeze pre-change digest values in regression tests. Keep co-located Go tests in internal/stele and add anchors for the new requirement and scenarios.

Check adapter README at a86cd9d and update its plan example to flat platform in a separate worktree under ~/Projects/stele/worktrees if needed. No dispatch change is indicated by the inspected code.

## Risks / Trade-offs

Digest regression → freeze rc.32 digests for representative plans with and without defaults. Native result mismatch → compare explicitly planned platform. Documentation mismatch → align adapter examples with the core contract.

## Migration Plan

Existing plans require no edits. Native users add platform to a variant or defaults. Run verify, verify:self and docs:build, with PR CI as renderer gate. Merge only after all CI passes using the recent merge method. Before release preparation poll languages-v0.1.0-rc.4; stop with STELE-PM: stuck after three hours if absent. Prepare rc.33 like #183, pin rc.4 verified assets, tag after green CI, watch release.yml and confirm GitHub Packages publication. Never record approvals without explicit permission.

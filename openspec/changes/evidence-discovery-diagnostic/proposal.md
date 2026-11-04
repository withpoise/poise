## Why
Existing native tests can fail linkage because their files lie outside discovery roots. A missing anchor message currently gives no way to distinguish discovery from annotation problems.

## What Changes
Enrich LINK_EVIDENCE_MISSING with deterministic path-specific discovery explanations and fixes. Inspect advisory placement paths and candidate files containing the missing evidence annotation without treating either as resolved evidence. Keep existing severity, identity, target filtering and proposal behavior.

## Capabilities
### Modified Capabilities
- verification: explain unresolved evidence discovery.

## Impact
Go verification loading and evidence diagnostics; regression tests. No adapter protocol or runner execution changes.

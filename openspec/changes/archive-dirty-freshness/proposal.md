## Why
Archive can report passed evidence as stale after tests run on modified tracked sources, even when verify finds their exact recorded inputs current. This blocks consumers of rc.33.

## What Changes
- Compare test sources with their recorded input-set hashes before consulting revision blobs.
- Record tracked dirty runs as `uncommitted`, ignoring untracked and ignored output for execution provenance.
- Preserve legacy revision fallback and rejection of changed or missing sources.

## Capabilities
### Modified Capabilities
- execution: describe working-tree execution provenance and source comparison.

## Impact
Go runner, implementation review composition, and regression tests. No approval or archive policy changes.

## Sources
- Source: handoff colochousing/platform #286, copied archive freshness handoff and rc.33 patch

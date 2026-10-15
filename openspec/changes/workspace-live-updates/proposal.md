## Why

Workspace users cannot see edits promptly and clearly, and refreshing interrupts reading. The renderer's outline poll invokes core's complete-project composition after an edit even though it only needs to know whether its displayed state may be outdated.

## What Changes

- Add an optional, authenticated workspace freshness route that checks a caller's retained project identity without composing a replacement snapshot.
- Report only a read-only freshness hint. Existing snapshot routes remain the authority for displayed content, verdicts and decision digests.
- Reuse core's validated read sets, including Git state, and return a refresh-needed hint when the host cannot prove the supplied identity current.
- Preserve existing routes and canonical snapshot bytes, local/Tailscale request guards and stale-write protections.
- Document the UI consumer sequence: keep visible content while rereading the selected review, load navigation independently, show changed content and update failures, and use existing polling on older hosts. The UI behavior is a companion change in stele-ui, not implemented by this core change.

## Capabilities

### New Capabilities

- `workspace-freshness`: A bounded, read-only hint about whether a displayed project identity is still current, without recomposition or execution.

### Modified Capabilities

None. The existing workspace routes and canonical snapshot contracts remain unchanged; the optional route is additive.

## Impact

Core's workspace host, session route grants and validated cache in `internal/stele`; co-located unit/integration tests; installed CLI workspace smoke tests and route documentation. No additional dependency or background service is required. A subsequent stele-ui change consumes the route and changes refresh presentation. Cloud can expose the same optional hint only when its stored-snapshot service can honor its semantics.

## Sources

- Source: conversation Jens 2026-10-05 — Investigate slow and unclear live updates first; create a specification and change if needed.
- Source: stele openspec/investigations/workspace-ux-2026-10-05.md — Current implementation findings and proposed refresh sequence.
- Source: stele internal/stele/mcp.go — Complete project composition occurs before outline selection.
- Source: stele internal/stele/validated_cache.go — Read-set validation and bounded retained results already protect snapshot freshness.
- Source: stele-ui packages/review-ui/src/web/workspace/data.tsx — The renderer polls at 15 seconds and discards loaded outcomes on refresh.

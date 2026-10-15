## Context

See proposal.md for the motivation and `openspec/investigations/workspace-ux-2026-10-05.md` for the cross-repository investigation. Core already keeps a complete project snapshot in `validatedCache` under the project key. `composeProject` pages it after retrieval. `readSet.current()` validates file/directory stamps, symlink resolution, missing revision objects and Git output, and compares content when timestamps cannot prove equality. The renderer currently requests a new project outline to find out whether content moved.

## Goals / Non-Goals

**Goals:** expose a freshness check whose work is bounded by validation of retained inputs, preserve canonical snapshot contracts, and let a renderer schedule replacement reads separately from detecting a change.

**Non-Goals:** renderer implementation, stronger snapshot isolation across separate routes, a watcher/SSE service, background prewarming, incremental recomposition, a persistent cache, a particular polling interval or a wall-time latency promise. No core hint claims which statements changed; a renderer needs replacement canonical content to present that difference.

## Decisions

### 1. Expose an optional route with a conservative two-state answer

Add the workspace-only `api/freshness` route and advertise it through the session route list. It accepts the exact digest pair from a project response and returns only `{ "schemaVersion": 1, "state": "unchanged" | "refresh" }`. Validate each query value's multiplicity and format before using the backend.

`refresh` means that the caller should reread core, not that a specific approval became stale. Cache absence, eviction, identity mismatch and validation uncertainty have the same safe answer. This avoids exposing cache internals or interpreting uncertainty as a clean project. An ETag response on `api/project` was considered, but still composes a new snapshot after invalidation and does not separate discovery from expensive replacement work.

### 2. Inspect the retained project without calling cache.get

Add an internal observation operation to the validated cache/backend that obtains the retained entry under its mutex, compares its complete snapshot's digest pair and validates its read set outside the mutex. It must not call `get`, `join` or the composition callback. A backend without a retained project answers `refresh`; a running flight is not a retained success. Recheck entry identity as necessary after validation so replacement, eviction or host-action invalidation cannot be mistaken for the entry observed initially. Never report an in-flight mixed result as current.

Reuse the current read-set safeguards rather than adding an unchecked `fs.watch` cache. A watch event can miss a change and cannot establish correctness. Invalidated entries may be forgotten through the existing cache path, but the hint must not insert snapshots or enlarge retained state. A check is an observation at a time, not a lease: the ordinary decision routes still validate a displayed review digest on every write.

### 3. Preserve the existing host boundary

Implement in `internal/stele`, with the workspace route adjacent to the existing route modules and co-located tests. Run the existing local/remote authorization before parsing or validating repository inputs. Scoped hosts retain their current route set. Existing `ProjectSnapshotV1` and `ReviewSnapshotV1` schemas and fixtures remain unchanged. The optional route has its own typed response and contract tests; it neither becomes a required method for all MCP backends nor leaks provider credentials into canonical snapshots.

Use direct cache/handler tests for deterministic composition/query budgets and refusal behavior, a temporary real Git repository for Git invalidation, and one installed CLI journey for route discovery and wiring. Do not substitute unstable wall-time thresholds for operation counts. Evidence entries and their approval live only in linkage-plan.json.

### 4. Stage the renderer separately

The UI companion should detect support from `api/session.routes`, retaining the existing project-poll fallback for older hosts. Its refresh operation should preserve visible canonical content and unsent notes while fetching a replacement for the active scope; navigation/project refresh must not hold that pane behind a full project composition. Present updating, changed and failure states distinctly. Decisions against known-old content should be disabled until the relevant authoritative snapshot is installed, without relying on the hint to authorize a write.

Avoid combining old and new resources in a single labelled-current generation. Keep a displayed generation and a pending generation, abandon overtaken reads, and install a coherent displayed scope together. Separate noncritical navigation updates can have their own clearly recorded identity. Semantic diff presentation compares core-supplied text and evidence fields and displays core-supplied verdicts.

Do not shorten the timer simply because the response is smaller. Unchanged input validation still costs file checks and Git commands. Measure on the project before choosing an active-tab cadence, pause hidden-tab polling, coalesce checks and keep one request in flight. Cloud may expose the route only if it can implement the documented semantics for its retained state; local operation needs no Cloud service.

## Risks / Trade-offs

- A project may change immediately after an `unchanged` hint → Label it as a check and keep snapshot/action validation authoritative.
- Large read sets still cost validation → Measure and count work; the route removes composition on invalidation but is not a claim of constant-time checking.
- A busy writer can cause repeated `refresh` hints → Coalesce client reads and retain explicit old/updating content; do not add eager server recomposition here.
- Cache entry replacement or eviction can race validation → Keep the observation identity explicit and test races using controlled barriers.
- Core ships before the renderer → Document the additive route and companion sequence; no claim of completed UX until the UI change ships.

## Migration Plan

Ship the additive host route with unchanged legacy snapshot bytes. Update route documentation and installed workspace tests. Release core before the UI companion consumes the advertised capability. Older hosts retain the fallback; reverting the new renderer feature or omitting the route remains compatible.

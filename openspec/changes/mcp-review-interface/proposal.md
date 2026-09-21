## Why

Stele can already compute deterministic linkage and execution state, but reviewing that state still depends on an editor or terminal. Agent-first workflows need to review a change twice: its plan before implementation and its implementation afterwards. Both reviews must use one Stele-owned, revision-bound model, inside the conversation and in a full review, without making ChatGPT, an editor, a web renderer, or a hosted service the authority for Stele state.

The first version of this plan made one public MCP Apps renderer both the conversational surface and the complete review. The review core and MCP server direction hold, but final presentation belongs in a private client repository, and a fullscreen MCP view cannot be the complete destination on every host. `ReviewSnapshotV1` has not shipped, so it can become phase-aware now without a breaking change.

## What Changes

- Add a transport-neutral review service that composes phase-aware `ReviewSnapshotV1` snapshots for `plan` and `implementation` from Stele's existing specification, plan, index, execution, and source-excerpt data.
- Make plan review first-class: one revision-bound bundle of proposal, specifications, design, tasks, and proposed verification entries with their rationale, where suggestions stay distinct from explicit plan approval.
- Keep implementation review requirement-owned and scenario-evidenced, with multiple sources, short deterministic summaries, source comparison separate from execution, exact run state, scoped human decisions, and no invented pull-request provenance.
- Add deterministic attention ordering, with a reason for every surfaced item and a total count, and make scenario-focused review a lens over the same model.
- Add durable, phase-scoped human review decisions through a review-record store interface with a local file store, distinct from verification-plan approval and deterministic execution, with stale detection.
- Add `stele review --json [--phase plan|implementation]` for agents and adapters.
- Add a local stdio MCP server with narrow tools for listing, reading, and opening reviews, opening the full review, running exact evidence targets, approving verification-plan entries, and recording human decisions.
- Make the MCP Apps surface compact and attention-led, with a prominent server-authoritative Open full review action that hands off to a loopback-only local full review preserving phase, scope, selection, revision, and digest.
- Embed the production web renderer from one exact version of a private npm package at release time, verified against a committed pin, manifest digests, and supported snapshot versions, with canonical fixtures and compatibility tests. End users need no npm or private-repository access; builds without the renderer keep the full structured fallback.
- Retire the prototype renderer from public ownership; presentation, theming, and accessibility are specified and tested in the private client repository.
- Keep every mutation server-authoritative: tools validate the expected phase-bound snapshot digest, repository scope, reviewer identity, and current state before writing, then return a fresh snapshot.
- Extend verification-plan approval provenance to record approval performed through Stele's review surfaces.

## Capabilities

### New Capabilities

- `review-service`: Compose deterministic phase-aware review snapshots with attention ordering, expose them as JSON, record revision-bound human review decisions, and keep review state separate from linkage and execution.
- `mcp-review`: Serve Stele review and mutation tools through local MCP, render a compact MCP Apps surface, hand off to a local full review through a server-owned action, and serve only a verified embedded renderer.

### Modified Capabilities

- `verification-strategy`: Allow the shared approval service to record explicit verification-plan approval from Stele's review surfaces with distinct provenance and the existing digest protections.

## Impact

- New review-domain types and services in `internal/stele`, extracted from or shared with the planned `editor-review-experience` composer, including plan-phase composition and attention.
- New CLI commands for JSON review output and local MCP stdio serving, while `cmd/stele/main.go` remains a composition root.
- An MCP protocol adapter, a lazily started loopback full-review endpoint, and embedding and verification of a private renderer bundle; a committed renderer pin and canonical fixtures.
- Release CI gains private-registry access to fetch the renderer; public CI and contributors build without it.
- The existing prototype renderer is removed from public ownership; its presentation-level evidence moves to the private repository.
- A persisted, phase-scoped human-review record and report integration; generated execution evidence remains separate.
- Out of scope: internet-hosted review, authenticated synchronization, GitHub persistence, project-wide requirement browsing, and the native SwiftUI Mac client, which lives outside this repository.
- The change depends on the review model planned in `editor-review-experience`; the shared core lands before either the LSP or MCP adapter consumes it.

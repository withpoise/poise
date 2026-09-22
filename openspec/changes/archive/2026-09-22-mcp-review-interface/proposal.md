## Why

Stele can already compute deterministic linkage and execution state, but reviewing that state still depends on an editor or terminal. Agent-first workflows need to review a change twice: its plan before implementation and its implementation afterwards. Both reviews must use one Stele-owned, revision-bound model. RC.7 exposes that model through the CLI and structured MCP; rendered clients consume it later without becoming the authority for Stele state.

The first version of this plan combined the review contract with an MCP Apps renderer and a local full-review host. The review core and MCP server direction hold, but final presentation belongs in `stele-ui` and its integration follow-up. `ReviewSnapshotV1` has not shipped, so it can become phase-aware now without a breaking change.

## What Changes

- Add a transport-neutral review service that composes phase-aware `ReviewSnapshotV1` snapshots for `plan` and `implementation` from Stele's existing specification, plan, index, execution, and source-excerpt data.
- Make plan review first-class: one revision-bound bundle of proposal, specifications, design, tasks, and proposed verification entries with their rationale, where suggestions stay distinct from explicit plan approval.
- Keep implementation review requirement-owned and scenario-evidenced, with Stele-authored ordered implementation flows, multiple sources, short deterministic summaries, source comparison separate from execution, exact run state, scoped human decisions, and no invented pull-request provenance.
- Add deterministic attention ordering, with a reason for every surfaced item and a total count, and make scenario-focused review a lens over the same model.
- Add durable, phase-scoped human review decisions through a review-record store interface with a local file store, distinct from verification-plan approval and deterministic execution, with stale detection.
- Add `stele review --json [--phase plan|implementation]` for agents and adapters.
- Add a local stdio MCP server with narrow structured tools for listing, reading, and opening reviews, running exact evidence targets, approving verification-plan entries, and recording human decisions.
- Publish the canonical review snapshot fixtures with the contract release. The RC.7 release has no renderer dependency and keeps the structured MCP fallback complete.
- Delete the prototype renderer, browser build pipeline, presentation dependencies, and presentation tests from open Stele. The follow-up `embed-review-ui` change and `stele-ui` own the compact MCP surface and full-review presentation, theming, accessibility, and release embedding.
- Keep every mutation server-authoritative: tools validate the expected phase-bound snapshot digest, repository scope, reviewer identity, and current state before writing, then return a fresh snapshot.
- Extend verification-plan approval provenance to record approval performed through Stele's review surfaces.

## Capabilities

### New Capabilities

- `review-service`: Compose deterministic phase-aware review snapshots with attention ordering, expose them as JSON, record revision-bound human review decisions, and keep review state separate from linkage and execution.
- `mcp-review`: Serve Stele review and mutation tools through local MCP with canonical structured results and server-authoritative actions. Rendered MCP Apps and full-review hosting belong to `embed-review-ui`.

### Modified Capabilities

- `verification-strategy`: Allow the shared approval service to record explicit verification-plan approval from Stele's review surfaces with distinct provenance and the existing digest protections.

## Impact

- New review-domain types and services in `internal/stele`, extracted from or shared with the planned `editor-review-experience` composer, including plan-phase composition and attention.
- New CLI commands for JSON review output and local MCP stdio serving, while `cmd/stele/main.go` remains a composition root.
- An MCP protocol adapter and canonical fixture publication. Renderer embedding, the full-review host, and rendered presentation evidence are follow-up work owned by `embed-review-ui` and `stele-ui`.
- RC.7 release CI builds without registry credentials or a renderer package and publishes the canonical fixtures in `stele-spec`.
- The existing prototype renderer and every presentation implementation file are removed from the public source tree and packed source distribution; presentation-level evidence moves to `stele-ui`.
- A persisted, phase-scoped human-review record and report integration; generated execution evidence remains separate.
- Out of scope: internet-hosted review, authenticated synchronization, GitHub persistence, project-wide requirement browsing, and the native SwiftUI Mac client, which lives outside this repository.
- The change depends on the review model planned in `editor-review-experience`; the shared core lands before either the LSP or MCP adapter consumes it.

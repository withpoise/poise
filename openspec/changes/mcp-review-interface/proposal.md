## Why

Stele can already compute deterministic linkage and execution state, but reviewing that state still depends on an editor or terminal. Agent-first workflows need the same specification, code, test, execution, and approval model inside the conversation, without making ChatGPT, an editor, or a future web dashboard the authority for Stele state.

## What Changes

- Add a transport-neutral review service that composes readable, revision-bound review snapshots from Stele's existing specification, plan, index, execution, and source-excerpt data.
- Add durable human review decisions, distinct from verification-plan approval and deterministic execution, with stale detection when the reviewed inputs change.
- Add `stele review --json` so agents and future adapters can consume the canonical review contract without LSP.
- Add a local stdio MCP server with narrow tools for listing and reading reviews, running exact evidence targets, approving verification-plan entries, and recording a human review decision.
- Add an MCP Apps review interface that renders specifications, code and test excerpts, evidence status, and explicit actions inside compatible conversational hosts.
- Keep every mutation server-authoritative: tools validate the expected snapshot digest, repository scope, reviewer identity, and current state before writing, then return a fresh snapshot.
- Extend verification-plan approval provenance to record approval performed through the MCP review interface.
- Define adapter boundaries that allow the same review service and UI model to support the VS Code extension and a later authenticated HTTP service without duplicating Stele logic.

## Capabilities

### New Capabilities

- `review-service`: Compose deterministic review snapshots, expose them as JSON, record revision-bound human review decisions, and keep review state separate from linkage and execution.
- `mcp-review`: Serve Stele review and mutation tools through local MCP and render an interactive MCP Apps review surface.

### Modified Capabilities

- `verification-strategy`: Allow the shared approval service to record explicit verification-plan approval from the MCP review interface with distinct provenance and the existing digest protections.

## Impact

- New review-domain types and services in `internal/stele`, extracted from or shared with the planned `editor-review-experience` composer.
- New CLI commands for JSON review output and local MCP stdio serving, while `cmd/stele/main.go` remains a composition root.
- An MCP protocol adapter and bundled HTML/JavaScript/CSS resource following the MCP Apps resource and bridge contract.
- A persisted human-review record and report integration; generated execution evidence remains separate.
- New unit tests for snapshots, stale decisions, approval guards, and tool schemas; integration tests for JSON-RPC MCP tools; and end-to-end tests through a real MCP Apps-capable host or the closest standards-conformant browser harness available in CI.
- Documentation for local configuration, permissions, reviewer identity, ChatGPT/Codex use, and the boundary between local stdio and a future hosted transport.
- The change depends on the review model planned in `editor-review-experience`; implementation should land the shared core before either the LSP or MCP adapter consumes it.

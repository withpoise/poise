## Why

The first real `stele-ui` renderer exposed four gaps in `ReviewSnapshotV1`: clients still have to inspect Git or parse planning Markdown to show changed files, individual requirements, and traceable design/task context, while the promised restricted Markdown contract is not defined. RC.8 should close those gaps before the snapshot contract is embedded into more clients.

## What Changes

- Add deterministically ordered changed-file paths and statuses to implementation-phase change snapshots when a repository revision is available.
- Add structured requirements and scenarios to plan-phase snapshots beside the canonical planning artifact text.
- Add explicit requirement links to design decisions and tasks that name the requirement by Verification ID, without inferring links from prose.
- Define the safe restricted Markdown subset shared by review clients; unsupported constructs remain literal source text and never trigger resource loading.
- Regenerate the canonical `ReviewSnapshotV1` fixture corpus and update contract documentation for the additive RC.8 fields.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-service`: Enrich plan and implementation snapshots with changed files, structured plan behavior, explicit requirement links, and a defined restricted Markdown subset.

## Impact

- Affects the transport-neutral review composer and `ReviewSnapshotV1` types under `internal/stele`.
- Adds fields to the additive version-1 JSON contract consumed by CLI and MCP clients.
- Updates canonical fixtures under `fixtures/review-snapshot/v1/`, their generator, tests, and review documentation.
- Does not add renderer source, UI embedding, browser hosting, GitHub backing, or an authored summary sidecar.

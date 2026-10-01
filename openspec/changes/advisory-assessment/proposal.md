## Why

A reviewer opening a large change in the browser sees every requirement, scenario, and changed file with the same weight. The browser design (the stele-design prototype's AI overview and "High / Moderate impact" labels, `docs/context/browser-design-handoff-2026-09-30.md`) asks for a short overview of what deserves attention and a per-requirement impact label with reasons and a review focus. Only a model can write that, and Stele's verdicts must stay deterministic: core never calls a model on its own initiative, and nothing a model writes may change a verdict, an approval, archive eligibility, attention, or ordering. Today there is nowhere to put such an assessment that is bound to what was reviewed, validated by core, and visibly labelled as advisory.

## What Changes

- Add the **AdvisoryV1** contract: `{ schemaVersion: 1, change, phase: "plan" | "implementation", inputDigest, generatedAt, generator: { name, model, version?, requestedBy }, overview: { summary, focus[], impact? }, requirements: [{ id, impact: "high" | "moderate" | "low", reasons[], reviewFocus[], paths[] }] }`. `inputDigest` is the whole-change review snapshot digest the assessment was produced for; the optional `overview.impact` is a change-level label, model-authored like the per-requirement ones. Core validates the schema, the size limits, restricted Markdown version 1 in `overview.summary` (plain text elsewhere), that every requirement ID is a requirement of that snapshot (each at most once), and that every path is among the snapshot's `changedFiles` (implementation) or present plan artifacts (plan).
- **Storage:** the latest advisory per phase is committed beside the change in `openspec/changes/<change>/advisory/<phase>.json`, replaced atomically by a newer one, and archived with the change as history. Advisory files are excluded from the reviewed input digest, from `changedFiles`, and from archive eligibility's uncommitted-path check, so writing one never changes what it describes.
- **Snapshots:** `ReviewSnapshotV1` of a change gains an optional `advisory` for its phase: `{ state: "current" | "stale", ...AdvisoryV1 }` or `{ state: "invalid", problems: [{ code, message, path? }] }`. It is excluded from the snapshot digest; `current` when `inputDigest` equals the whole-change digest, `stale` (still shown) otherwise, `invalid` with problems when the stored file fails validation. Absent when there is none. `schemaVersion` stays `1`.
- **Generation:** `stele.config.json` `advisory: { command: [argv…], timeoutSeconds? }`. `stele advise --change ID --phase plan|implementation [--json]` runs the command in the project root with a bounded input JSON on stdin (the whole-change snapshot plus, for implementation, each changed file's diff) and expects AdvisoryV1 on stdout; core stamps `inputDigest`, `generatedAt`, and `generator.requestedBy`, validates, and writes. `--print-input` prints that input without running anything. Failures, timeouts, and invalid output are reported and write nothing.
- **Recording:** `stele advise --record FILE` validates and records an advisory produced elsewhere, such as by an agent, only for the current digest. MCP tool `stele_record_advisory { change, phase, digest, advisory }` does the same for agent hosts.
- **Host:** workspace routes in their own file through `workspaceHostRoutes`: `GET api/advisory?change=&phase=` (the advisory object directly; `404 unavailable` when there is none) and `POST api/advise { change, phase, digest }` (runs the command and answers the stored advisory object; listed in the session's routes only when a command is configured; `409 stale`, `409 busy`, `404 unavailable` when no command is configured, `422` for failure, timeout, or invalid output; aborting the request cancels the command). `requestedBy` records `local-review`, or `remote-review` with the mapped reviewer and login.
- **Example advisor:** a documented Claude Code CLI advisor (`claude -p` with a prompt file and JSON output) under `docs/public/examples/advisory/`. It is an example, not a dependency: Stele never requires a model.
- **Docs:** guide page "Advisory review overview" (advisory, model-authored, input-bound, never a verdict), reference for AdvisoryV1, `stele advise`, the routes, and the MCP tool; `CHANGELOG.md`.

## Capabilities

### New Capabilities

- `advisory-review`: the AdvisoryV1 contract and its validation, storage, projection into review snapshots, isolation from every verdict, generation through a configured command, recording, the MCP tool, and the workspace host routes.

### Modified Capabilities

None. The snapshot field, the MCP tool, and the host routes are specified as added requirements of `advisory-review` so that no requirement another active change adds or modifies is touched.

## Impact

- **Go core (`internal/stele`):** new `advisory.go` (contract, validation, restricted Markdown check, storage, projection), `advisory_generate.go` (input, command execution, cancellation), `advisory_cli.go` (`stele advise`), `review_host_advisory.go` (routes registered through `workspaceHostRoutes`), an MCP tool in `mcp.go`/`mcp_schema.go`, the `advisory` key of `stele.config.json`, and three exclusions: `inputs.go` (`reviewedDigest`), `review_git.go` (`changedFiles`), `archive.go` (`WORKTREE_DIRTY`). Standard library only.
- **Snapshots:** an optional, digest-excluded field; existing digests and `fixtures/review-snapshot/v1` are unchanged.
- **Renderer (`stele-ui`, follow-up, not in this change):** shows `advisory` labelled "advisory, model-authored", with its state, and never derives a verdict from it.
- **Docs:** `docs/guide/advisory-review.md` (guide), `docs/reference/advisory.md` (AdvisoryV1, input, routes, MCP tool), `docs/reference/cli.md` (`stele advise`, the `advisory` configuration key), `docs/guide/mcp-review.md` (routes table), the example advisor under `docs/public/examples/advisory/`, `CHANGELOG.md`.
- **In-flight changes:** none of their requirements is modified. The `WORKTREE_DIRTY` exception refines behavior added by `change-archive` (active, on `main`) and is stated here as an `advisory-review` requirement, so the two archive in any order. The routes use the hook from `browser-workspace-host` (on `main`).

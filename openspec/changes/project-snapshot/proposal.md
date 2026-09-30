## Why

`ReviewSnapshotV1` answers "is this one change ready?", but nothing answers "what does this project do, and how well is each behavior proven?". A Stele browser needs one deterministic, versioned document it can render as a readable book of the current specifications, with every link to code, tests, and evidence and the live status of each scenario, beside an overview of the changes in flight. Today a client would have to call `stele index --all`, one review per scope, and `stele verify --all`, then join and interpret them itself, which would let each client derive its own, possibly different, lifecycle and attention rules.

## What Changes

- Add a transport-neutral `ProjectSnapshotV1` contract composed from saved repository state: project identity (name, revision, worktree state, input digest), every current capability as a book (capability → requirement → scenario, with text, steps, targets, implementation locations and flow, planned evidence with level, approval, tests, execution status, freshness, and source comparison), every active change with a deterministic lifecycle stage (`planned` → `approved` → `implementing` → `verified` → `reviewed`), the facts that stage rests on, what blocks the next one, and counts, a project-wide ordered attention list, a UI verification summary when UI plans exist, and one stable digest.
- Reuse the `ReviewSnapshotV1` building blocks (requirement, scenario, evidence, source, execution, human review, attention) and its conventions (canonical JSON, `sha256:` digests, local provenance only); `ReviewSnapshotV1` itself does not change.
- Bound the document: no source excerpts, file contents, planning artifact text, or decision history (those stay in the per-scope review snapshot), a capped attention list with its total, and optional paging into an outline and single-capability pages that all carry the same digest.
- Add `stele project [--json] [--output-file PATH] [--outline] [--capability ID]...`.
- Add the read-only MCP tool `stele_get_project`, returning the same canonical snapshot.
- Publish canonical fixtures under `fixtures/project-snapshot/v1/`, generated from a committed fixture project by the existing fixture generator and shipped in the `stele-spec` package.
- Document the contract in a new reference page.

## Capabilities

### New Capabilities

- `project-snapshot`: Compose a deterministic, bounded, versioned project-wide snapshot of the current specifications, active changes with their lifecycle stages, attention, and UI verification, and expose it through the command line, MCP, and canonical fixtures.

### Modified Capabilities

None. The MCP tool is specified in `project-snapshot` so that the in-flight changes editing `mcp-review` and `review-service` are not touched.

## Impact

- New project composer and types in `internal/stele`, reusing the link index, the review composer's requirement and evidence building blocks, verification reports, human review records, and the UI model; `ReviewSnapshotV1`, `stele review`, and the index schema are unchanged.
- A new `project` command in the CLI router, and a new read-only tool on the existing MCP server.
- `tools/reviewfixtures` gains a second corpus; `package.json` `files`, the package install test, and the source-tree boundary test include `fixtures/project-snapshot/v1/`.
- Documentation: a `docs/reference/project-snapshot.md` reference page, the CLI reference, the MCP guide's tool table, and the CHANGELOG.
- No new dependency. No renderer, browser, hosted, or GitHub-backed code: the Stele browser lives in `stele-ui`.
- Room is left, as additive version 1 fields, for requirement relations (`relies-on`, `relied-on-by`), design coverage, and scoped staleness reasons that other in-flight changes will add; this change adds none of them.

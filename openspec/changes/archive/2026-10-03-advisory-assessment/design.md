## Context

See proposal.md for motivation. What exists:

- `ComposeReviewSnapshot` composes the whole-scope snapshot, then `finalizeReview` computes `full.Digest` with `reviewSnapshotDigest` (over `reviewDigestInput`), focuses it, and projects human review and attention. Human review is already a digest-excluded projection bound to a digest; the advisory follows the same pattern.
- `repository.inputDigest` of a snapshot is `inputs.reviewedDigest()`: the repository input set plus every `.json`/`.md`/`.yaml` file below `openspec/`. `changedFiles` is `git diff --name-status` against the merge base plus untracked files (`review_git.go`). Both would pick up a newly written `openspec/changes/<id>/advisory/*.json`, so without exclusions writing an advisory would change the digest it is bound to.
- `archiveEligibility` reports `WORKTREE_DIRTY` for uncommitted paths in the change directory (`archive.go`).
- The workspace host registers extra routes through `workspaceHostRoutes` (`review_host_workspace.go`), with `hostRouteContext{Root, Backend, Actor}`; `review_host_archive.go` is the pattern for its own route file, error body `{ "error": { "code", "message" } }`, and strict 64 KiB body decoding. The host's `api/diff` computes a changed file's unified diff against the same merge base as `changedFiles` (`review_host_source.go`).
- Language adapter commands (`languages.<name>.command`) are argv arrays run without a shell by `execLanguageAdapter`, with a timeout; evidence runs hold `lockProjectRun` and stop their process tree on cancellation.
- MCP mutation tools (`stele_approve_plan`, `stele_record_review`) require an expected digest and return refreshed state.

## Goals / Non-Goals

**Goals:** a validated, input-bound, clearly advisory assessment that the browser can show as the prototype's overview and impact labels; generation only on explicit request through a configured command; an agent path that needs no command; zero influence on anything deterministic.

**Non-Goals:** calling a model from core; a built-in model client or default advisor; using the advisory or its impact labels for ordering, attention, gating, or summaries; rendering (follow-up in `stele-ui`, which shows all three impact labels including `low`); the scoped review host of `stele open --change` (Jens, 1 October 2026: workspace host only); advisory for specification-scope reviews.

## Decisions

### 1. One new capability, no modified requirements
All requirements go in `advisory-review`, including the snapshot field, the MCP tool, and the host routes. `review-service` "Compose canonical phase-aware review snapshots" is modified by the active `review-contract-enrichment`, `mcp-review` "Serve narrow Stele tools" would need a modification to list a tool, and `review-host`/`workspace-host` are not yet in the current specifications; adding there would create archive-order dependencies. The `WORKTREE_DIRTY` exception is stated as an advisory rule ("an advisory file SHALL NOT count as an uncommitted path") rather than as a modification of `change-archive`.
- Alternative: split across `review-service`, `mcp-review`, `review-host`. More natural for a reader of each capability, but it would MODIFY requirements other active changes also touch.

### 2. Bound to the whole-change digest, projected outside it
The projected object is flat, as Jens's contract states: `{ state: "current" | "stale", ...AdvisoryV1 }`, or `{ state: "invalid", problems }` with none of the stored fields (an invalid file may not even parse). The same object is what the snapshot carries, what `GET api/advisory` and `POST api/advise` answer, what `stele advise --json` prints, and what `stele_record_advisory` returns, so a renderer has one shape to handle.
`inputDigest` is always the whole-change (empty selection) snapshot digest of the phase, the digest a renderer's overview shows. `finalizeReview` attaches the advisory after `full.Digest` is computed, to the full and the focused snapshot alike, judged against `full.Digest`. `reviewDigestInput` does not get the field, so it is excluded by construction, and fixtures stay byte-identical (`omitempty`).
- Alternative: bind to the focused digest. A per-requirement view would then show every advisory as stale.

### 3. Excluding advisory files from what is reviewed
A path is an advisory file when it is `openspec/changes/<id>/advisory/<anything>` or `openspec/changes/archive/<dir>/advisory/<anything>`. `reviewedDigest` skips such files from its `openspec` tree, `reviewChangeSet` drops them from `statuses` (so `changedFiles`, `api/diff`, `api/source` ignore them), and `archiveEligibility` skips them for `WORKTREE_DIRTY`. One predicate, `isAdvisoryPath`, is shared.
- Alternative: store advisories outside `openspec/` (for example `artifacts/advisory/<change>/<phase>.json`). It avoids the digest exclusion but loses "archived with the change as history", which Jens asked for, and `artifacts/` is not committed in every project.
- Risk: a project that keeps other files in an `advisory/` folder of a change would have them excluded too. The folder name is reserved by this change and documented.

### 4. Validation in two layers
`validateAdvisoryDocument(raw)` is snapshot-independent: strict JSON decoding (`DisallowUnknownFields`, required fields via pointer checks), enums (`phase`, each requirement `impact`, and the optional change-level `overview.impact`, all `high`/`moderate`/`low`), size limits, single-line plain text without control characters, restricted Markdown v1 in `overview.summary`. `validateAdvisoryAgainst(advisory, snapshot)` checks change, phase, requirement IDs (from `Implementation.Specifications` or the plan's delta requirements), duplicates, and paths (`changedFiles` or present `plan.artifacts[].path`). Recording runs both; the projection runs both when `inputDigest` is current and only the first when stale, since a stale advisory's IDs refer to another snapshot.

Every problem is `{ code, message, path? }` with `path` a JSON location such as `requirements[2].paths[0]`. Codes: `ADVISORY_UNREADABLE` (missing file is not a problem, unreadable or non-JSON is), `ADVISORY_SCHEMA` (version, missing field, wrong type, bad enum), `ADVISORY_UNKNOWN_FIELD`, `ADVISORY_LIMIT` (size or count), `ADVISORY_TEXT` (multi-line or control characters), `ADVISORY_MARKDOWN`, `ADVISORY_SCOPE` (change or phase mismatch), `ADVISORY_UNKNOWN_REQUIREMENT`, `ADVISORY_DUPLICATE_REQUIREMENT`, `ADVISORY_PATH` (not clean, outside the project, or not among the snapshot's files), and `ADVISORY_STALE` for a record whose `inputDigest` is not current. Problems are sorted by path, then code.

Limits: document 256 KiB; `generator.name`/`model`/`version` 1–100 characters; `overview.summary` 1–4,000 characters; `overview.focus` at most 8 items of 1–300 characters; `requirements` at most 500; per requirement 1–5 `reasons` and 0–5 `reviewFocus` of 1–500 characters, and at most 20 `paths`.

Restricted Markdown v1 is already defined for plan artifacts as a vocabulary that renderers enforce. For model output core rejects instead of trusting the renderer: outside code spans and fenced blocks, `](`, `![`, a reference definition `[x]: …`, a footnote `[^`, a `<` followed by a letter, `/`, `!`, or `?` (raw HTML and autolinks), and table delimiter rows are problems. This is a conservative lexical check, not a Markdown parser; it can reject harmless text such as `a <b` written without a space, which an advisor can rephrase.
- Alternative: accept anything and rely on the renderer's literal fallback. A model's links and HTML would then reach the page as text that looks like an instruction to click; rejecting keeps the stored record clean.

### 5. Core-stamped fields
`inputDigest` (command path), `generatedAt` (RFC 3339 UTC, the time the command finished or the record was made), and `generator.requestedBy` are set by core and replace anything the advisor wrote. `requestedBy` is `{via: "cli"}`, `{via: "mcp"}`, `{via: "local-review"}`, or `{via: "remote-review", reviewer, login}`. For `--record` and MCP the document's own `inputDigest` must equal the current digest: core cannot know which snapshot an agent read, and validating IDs against a different snapshot would be meaningless.

### 6. Generation without holding the mutation lock
`stele advise` composes the snapshot, builds the input, and runs the command holding a dedicated non-blocking project lock (`lockProject(root, "advisory", LOCK_EX|LOCK_NB)`, `busy` when held) but not the mutation lock, because a model may take minutes and approvals and decisions must not wait. It then validates against the snapshot it composed and writes under the mutation lock with temp-file-and-rename. If the change moved meanwhile the advisory is still stored, bound to the digest it was produced for, and shows as `stale`; the CLI and the host say so. The command runs in its own process group (`Setpgid`), and timeout, Ctrl-C (CLI context), or an aborted request (request context) kills the group, as evidence runs do.
- Alternative: hold the mutation lock throughout. Simpler consistency, but a slow advisor would block every approval in the project.
- Alternative: discard output when the change moved. Wasteful, and a stale label already says what happened.

### 7. Input shape and bounds
`{ schemaVersion: 1, change, phase, snapshot, diffs: [{ path, status, diff, truncated }] }`, `snapshot` without its `advisory` field, `diffs` in `changedFiles` order, built with the host's diff function. Per-file 64 KiB, total 1 MiB; a diff cut or omitted for the total bound keeps its entry with `truncated: true`. Output is read up to 1 MiB; more is a failure. Standard error is kept up to the last 4 KiB for the report.

### 8. Host routes in their own file
`review_host_advisory.go` registers `api/advisory` and `api/advise` in `workspaceHostRoutes` from `init`, like `review_host_archive.go`. Phase is required. `GET` answers the advisory object directly (the renderer already has the current digest from its snapshot), or `404 unavailable` when there is none or the change is not active. `POST` answers the stored advisory object directly; `404 unavailable` covers no configured command and an inactive change; `400 bad_request` a bad body, as the archive routes answer; a failing or timed-out advisor is `422 failed`; `422 invalid` carries `problems`. Whether to offer "Generate" is answered by the session: `api/advise` is listed in the session's routes only when `advisory.command` is configured, so the session route listing gains a per-route availability check (a small predicate map beside `workspaceHostRoutes`). The scoped review host does not get these routes. Remote requests use `hostActor` for `requestedBy`; generation is not a decision, so it needs no reviewer field and no `approval.agents` check.

### 9. Example advisor
`scripts/advisory/claude-advisor.mjs` (Node, no dependencies; shipped in the package through `files`, so a project can run `node_modules/stele-spec/scripts/advisory/claude-advisor.mjs`) reads the input from stdin, runs `claude -p` with the prompt from `advisory-prompt.md` and the input on standard input, `--output-format json`, and no tools, parses the reply's `result` as AdvisoryV1 (tolerating a fenced JSON block), and prints it; any other reply exits non-zero with a message. The guide shows the `stele.config.json` entry. The e2e test runs it through the built `stele` with a stand-in `claude` script on `PATH`, so no model or network is ever used in tests. It lives under `scripts/`, not `docs/public/`, because Stele resolves `@implements` anchors only in its source roots (`scripts` is one; `docs` is not).

## Verification strategy notes

Validation, storage, projection, the exclusions, and generation are tested in Go in process with temporary projects and small advisor scripts as stand-ins (`unit`): the outside world is only a child process whose behavior the test controls. The host routes use `httptest` against the workspace handler, like the existing host tests. The example advisor is the one place where the user-facing entry point matters (an argv in configuration, a real Node child, the packed executable), so it is proven end to end with a stand-in `claude`.

## Risks / Trade-offs

- [Model output quality] → out of scope by design; the guide says the overview can be wrong and is never a verdict.
- [Reserved `advisory/` folder name in changes] → documented; the exclusion predicate is narrow (directly below a change directory).
- [Prompt injection through change content] → the advisor runs with no tools in the example, its output is validated text with no links or HTML, and it can affect nothing deterministic.
- [Stale advisories accumulate in archived history] → intended: they show what the reviewer was told at the time.
- [Renderer lags] → the field is optional; renderers that ignore it keep working.

## Resolved questions (coordinator for Jens, 1 October 2026)

- A change-level label is added as optional `overview.impact` (`high`/`moderate`/`low`), validated like the requirement labels and never used by any verdict.
- `low` is a valid label and the renderer shows it.
- Only the workspace host serves the advisory routes.
- `GET api/advisory` returns the advisory object directly and `404 unavailable` when there is none; `POST api/advise` returns the stored advisory object; problems are `{ code, message, path? }`.

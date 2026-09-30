# Review changes through MCP

Stele reviews a change twice: its plan before implementation and its implementation afterwards. Both reviews use the phase-aware `ReviewSnapshotV1` contract composed from the saved repository. RC.8 exposes the enriched contract through structured local MCP tools. A renderer-enabled build from the `embed-review-ui` integration also exposes the compact MCP Apps review and server-owned full review.

## Start the local server

```bash
npx stele mcp --root /absolute/path/to/project
```

The host starts a standard-input/standard-output MCP server. Standard output carries only MCP protocol messages; diagnostics go to standard error. The configured project root is fixed for the process, and paths or identities outside the selected scope are rejected before anything is read, run, or written.

Stele has no hosted MCP transport. The server runs next to the repository; internet-hosted review, authenticated synchronization, and remote repository authorization are not supported.

## Review tools

| Tool | Result or action |
|---|---|
| `stele_list_reviews` | Lists current specifications and active changes with each review phase's digest, states, and attention total. |
| `stele_get_review` | Returns the canonical snapshot for a phase, scope, and focused selection. |
| `stele_open_review` | Returns the same canonical snapshot. Renderer-enabled builds attach the `ui://stele/review/v1` MCP Apps resource. |
| `stele_get_project` | Read-only: returns the [project snapshot](/reference/project-snapshot) of the whole project, optionally as an outline or for selected capabilities. |
| `stele_run_evidence` | Runs exactly one run action the snapshot offers, reports progress, and returns the refreshed snapshot. |
| `stele_approve_plan` | Approves explicitly named verification-plan entries with `via: mcp-ui`, as one [recorded decision](/reference/cli#decisions-and-the-approval-log). Verification accepts these approvals. A project with `"approval": {"agents": false}` refuses this tool; approve in the browser review or a terminal instead. |
| `stele_record_review` | Records a human `approved` or `changes-requested` decision for the displayed phase and scope. |
| `stele_open_full_review` | Renderer-enabled builds only: exchanges the displayed snapshot digest for an opaque, loopback-only full-review URL. |

Every review tool takes `phase` (`plan` or `implementation`, default `implementation`), `scope` (`{"kind":"change","id":"..."}` or `{"kind":"specs","id":"specs"}`), and an optional `selection` with a specification path, requirement ID, or scenario ID. Schemas are closed, so unknown fields are rejected.

## Plan and implementation review

A plan snapshot is one revision-bound bundle of proposal, delta specifications, design, tasks, and verification-plan entries. It carries both the unchanged artifact text and structured requirements with nested scenarios. The original flat scenario list remains available for RC.7 consumers. Requirement links point only to exact Verification-ID occurrences in the saved design and tasks; Stele does not infer them from titles or prose. Unapproved entries remain suggestions. A stale entry whose approval names a recorded decision carries `approvedAs`: the decision's ID and the level, target, rationale, and scenario wording it approved, so a renderer can show what changed before the entry is approved again. A plan snapshot carries no implementation excerpts or execution outcomes.

The verification plan is the only source of evidence entries and their approval, so a renderer shows each entry beside its scenario from the snapshot alone: every plan scenario lists its `evidenceIds` in plan order, and every entry carries its `scenarioId`, `level`, `rationale`, `placement`, `approval`, `suggestion`, the `approvalRecord` (approver, date, `via`, revision, and the `decision` that approved it) once one exists, `approvedAs` for a stale entry, and its `target` when the specification declares targets. Implementation-phase evidence carries the same `target`, `rationale`, and `approvalRecord`, one record type with its `decision` reference in both phases, beside its linkage and execution. Earlier changes may still have a verification table in `design.md`; it is design text only and never supplies or changes an entry, an approval, or an attention item. A future review surface that proposes a level or rationale will do so through a core operation that validates the plan, writes `linkage-plan.json`, and leaves the entry unapproved; it never writes the plan or Markdown itself.

An implementation snapshot presents implementation sources owned by requirements and evidence sources owned by scenarios. For change scopes, it also lists files changed from the merge base of `HEAD` and the local default branch through the saved worktree. This includes committed, staged, unstaged, removed, and untracked paths. The default branch must resolve through the local `origin/HEAD`; Stele never contacts a remote or guesses a base, and omits `changedFiles` when the base is unavailable. Focused reviews retain the complete change-level list.

It preserves ordered implementation flows, multiple sources, deterministic summaries, exact stored execution state, source freshness comparisons, attention ordering, human decisions, and repository provenance without inventing pull-request fields.

When the scope has a [UI plan](/guide/ui-verification), the `plan` body adds `designCoverage` in the plan phase and the `implementation` body adds it in the implementation phase: one [design coverage matrix](/guide/ui-verification#design-coverage) per selected UI scope, in plan scope order, equal to the `designCoverage` of `stele ui show --json` for that phase. Implementation-phase cells carry their capture states and references; plan-phase cells carry none. Each matrix names the scope and its linked `behavior`. Every `missing-required` cell adds an attention item of class `missing` and code `design-missing`, whose target has kind `ui-design`, the ID `<ui-id>.<member>.<variant>`, and the scope's first linked requirement and scenario; optional gaps add none. A focused review keeps the coverage and design items of the UI scopes that link its selected scenario or that scenario's requirement, its selected requirement or one of its scenarios, or behavior in its selected specification file. Without a UI plan these fields are absent, and `schemaVersion` stays `1`: a renderer that ignores `designCoverage` keeps working. The coverage is part of the snapshot digest, so a human decision recorded before upgrading to a release with design coverage shows as stale once for a change with a UI plan.

## Restricted Markdown version 1

Plan snapshots declare `markdownVersion: 1`. Version 1 permits headings, paragraphs, ordered and unordered lists, code spans, fenced code blocks, emphasis, strong emphasis, and block quotes. Links, images, raw HTML, tables, and footnotes are outside the vocabulary and must render as literal text. Stele preserves the source exactly; downstream renderers own presentation and safe literal fallback.

## Review state and stale actions

Verification-plan approval, linkage, execution, source freshness, and human review remain separate states. A stale evidence entry's `execution` carries `staleReason`, [why its inputs changed](/reference/cli#why-evidence-is-stale), and its `execution-stale` attention item says the same in one line, such as `The last run of scn.todo.591a3b429cf0.unit is stale: src/todo.ts changed`. The snapshot's `repository.inputDigest` covers the repository input set and every file below `openspec/`, so any reviewed input change makes a decision stale. Human decisions are stored in `artifacts/review.json` with phase, scope, reviewer, date, decision, note, snapshot digest, and repository revision. Only a current implementation-phase change-level approval sets the report review stage.

Every mutation names the digest it was shown. Stele recomposes the snapshot under a project lock; if anything changed, it writes nothing and returns a `stale-snapshot` conflict with the current digest. Only one evidence run executes in a project at a time. Cancelling a run stops its test process tree and writes no evidence.

## Rendered review integration

Published RC.8 and ordinary contributor builds have no renderer, `ui://` resource, or full-review URL; their seven structured tools remain available. A release build with `STELE_EMBED_REVIEW_UI=1` fetches one pinned private `@stele/review-ui` asset using `STELE_RELEASE_TOKEN`, verifies its tag, manifest, asset digest, and file digests, then embeds it in the native executables. The token and extracted files are build-time inputs only. Installed users need neither the token nor npm/network access to open the review.

In an MCP Apps-capable host, register the installed native executable as a local stdio MCP server with arguments `mcp --root /absolute/path/to/project`, then call `stele_open_review` for a change scope and `plan` or `implementation` phase. The compact surface uses the returned snapshot and calls Stele's declared tools for evidence, plan approval, and review decisions. Its Open full review control asks the server for a fresh digest-checked target; the browser URL is loopback-only and contains an unguessable process token. The full review runs on the same local review host as [`stele open`](#review-in-the-browser), so plan approvals made there record `via: local-review`. Restart the host's MCP connection after replacing the executable so it advertises the conditional resource and tool set again.

## Review in the browser

Without an MCP Apps host, open the same full review from a terminal:

```bash
npx stele open --change my-change --phase plan
npx stele open --change my-change --scenario scn.example.0123456789ab --no-browser
```

`stele open` composes the selected review, starts a local review host, prints its URL, and opens it in the system browser unless `--no-browser` is given. It runs until Ctrl-C, or until no request arrives for `--idle-timeout` (default `30m`). Release builds embed the renderer; a build without it refuses with exit code `2`. See [`stele open`](/reference/cli#stele-open) for every option.

The host is one process-local server, whether `stele open` or `stele_open_full_review` started it:

- It listens on `127.0.0.1` only, at a port the operating system chooses, and answers only loopback peers whose `Host` is exactly that address, so a DNS-rebound name is refused.
- Every path starts with a 256-bit session token. A request with an `Origin` must come from the host itself; a state change must be a same-origin `POST` with a JSON body of at most 64 KiB. A cross-site fetch or form is refused before any project data is read.
- Responses forbid caching, content sniffing, referrers, and framing, and a content security policy allows scripts, styles, images, media, and connections only from the host.
- The renderer can navigate phases, refresh, run an offered run action, approve chosen plan entries, and record a decision. Each action names the displayed digest and goes through the shared services; plan approvals record `via: local-review` with the reviewer's name. The host grants nothing else, such as UI discovery or capture.

Besides the page, the renderer files, and the review actions, the host serves read-only data for renderers:

| Route | Result |
|---|---|
| `api/snapshot?phase=` | The `ReviewSnapshotV1` of the host's scope and selection. |
| `api/ui?phase=` | The scope's `UiReviewV1`, or `404` when the scope has no UI verification plan. |
| `api/project` | The project's canonical [`ProjectSnapshotV1`](/reference/project-snapshot), the same bytes as `stele project --json`. `outline=1` returns the outline and each `capability=ID` presents that capability in full; an unknown capability is rejected with no snapshot. No renderer view uses it yet. |
| `media/<sha256 hex>` | A capture's screenshot, diff, recording, or JSON attachment, with its declared media type and byte ranges. Only a digest that a stored capture or preview result of the scope references is served, from a file inside `artifacts/ui/` that still matches the digest and its declared size; anything else is `404`. The host reads only local files: a reference whose file exists only in [artifact storage](/reference/cli#stele-artifacts) is `404`. |

## The browser workspace

`stele open --workspace` serves the whole project, not one review, to the `workspace` entry of `@stele/review-ui`: the change list, the plan and implementation review of any change or of the current specifications, and the project snapshot. The host keeps every guard of a review host (loopback peer, exact `Host` and `Origin`, the session token, same-origin JSON `POST`, the content security policy, no CORS) and acts only through the same services.

```bash
npx stele open --workspace --port 7420 --renderer ../stele-ui/packages/review-ui/dist --no-browser
```

Until a pinned renderer release contains the workspace entry, pass `--renderer` with a local build; the embedded renderer without a workspace entry is refused with exit code `2`. The renderer directory's `workspace/` holds `index.js`, `stylex.css`, and an optional `manifest.json` whose `assets` lists further files, each `assets/<name>` with a `.js`, `.css`, `.woff2`, `.svg`, or `.png` extension. The host serves exactly these files; anything else, or a file that leaves the directory through a symbolic link, is refused before listening or answered `404`.

The page loads `workspace/stylex.css` and a host-written module that calls `mount(element, { baseUrl })` from `workspace/index.js`. The renderer requests everything relative to `baseUrl`:

| Route | Result |
|---|---|
| `api/session` | `{ schemaVersion: 1, mode: "workspace", remote, viewer?, routes }`: whether the request is remote, the viewer of a remote request, and every route the host grants, so a renderer shows an honest unavailable state for a missing one. |
| `api/changes` | `{ revision, dirty, changes: [{ id, stage, tasks: { done, total }, archived: false }], archived: [{ id, archivedAs, date, capabilities }] }`: the active changes of the project snapshot by identity and the folders under `openspec/changes/archive/`, newest first. |
| `api/snapshot?change=ID&phase=` | The `ReviewSnapshotV1` of a change, or of the current specifications with `specs=1`, with optional `path`, `requirement`, or `scenario`. |
| `api/ui?change=ID&phase=` | The change's `UiReviewV1`. |
| `media/<sha256 hex>?change=ID` | A capture's media within the named change, as for a review host. |
| `api/project` | The project snapshot, as for a review host. |
| `api/record`, `api/approve`, `api/run` | The review actions; the body's `scope` and `selection` name the reviewed change or the current specifications. |
| `api/source?revision=<40 hex>&path=` | The text of a file at a commit, with `X-Stele-Blob` naming its blob. `path` is relative to the project root and must be a regular file tracked at that commit, of at most 1 MiB of UTF-8 text. `revision=worktree` serves the saved working-tree file, tracked or not ignored and no symbolic link, only while the working tree is dirty. A malformed revision or path is `400`; an unknown commit, an untracked path, a directory, a symbolic link, or a submodule is `404` `unavailable`; binary or larger content is `422` `unsupported`. |
| `api/diff?change=ID&path=` | `{ base, revision, path, status, diff }`: the unified diff of a path in the change's changed-file list against the same merge base core uses for that list; an untracked added file is diffed against an empty file. Any other path is `404` `unavailable`; a diff larger than 1 MiB is `422` `unsupported`. |
| `api/history?change=ID` | An archived change (by identity or archive folder) with `documents` (`proposal`, `design`, `tasks`, `linkagePlan`, `approvalLog`, whichever exist as regular text files) and its delta `specs` by capability. |
| `api/history?capability=ID` | `{ capability, changes }`: the archived changes whose delta specifications include the capability, newest first; an empty list for a current capability no archived change touched, `404` `unavailable` for an unknown one. |

Workspace errors are JSON `{ "error": { "code", "message" } }`. A change that does not exist, an unsupported phase, or a change without a UI plan is `404` with code `unavailable`; a stale digest is `409` with code `stale` and `currentDigest`; a refused guard is `403` with code `forbidden`. A review host started for one scope keeps its own responses.

## Canonical fixtures

`fixtures/review-snapshot/v1/` holds plan and implementation snapshots for change-wide and focused scopes, composed by the real composer from committed fixture projects. `plan-design-coverage.json` and `implementation-design-coverage.json` review the `checkout-ui` project, whose UI plan has a flow and a component set with present, missing, and not-applicable cells, a moved and a removed checkpoint, and stored captures. The fixtures ship in `stele-spec` so `stele-ui` can pin the contract by Stele version.

Regenerate them with:

```bash
go run ./tools/reviewfixtures
go run ./tools/reviewfixtures --check
```

## Review from the command line

```bash
npx stele review --change my-change --json
npx stele review --change my-change --phase plan --json
npx stele review --change my-change --scenario scn.example.0123456789ab --json
npx stele review --specs --path openspec/specs/example/spec.md --output-file review.json
```

See [`stele review`](/reference/cli#stele-review) for every option.

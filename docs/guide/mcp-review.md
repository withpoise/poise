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
| `stele_get_app_map` | Read-only, no input: returns the [app map](/reference/app-map) of the whole project, the same canonical map as `stele ui map --json`. |
| `stele_run_evidence` | Runs exactly one run action the snapshot offers, reports progress, and returns the refreshed snapshot. |
| `stele_approve_plan` | Approves explicitly named verification-plan entries with `via: ui`, as one [recorded decision](/reference/cli#decisions-and-the-approval-log). Verification accepts these approvals. A project with `"approval": {"agents": false}` refuses this tool; approve in the browser review or a terminal instead. |
| `stele_record_review` | Records a human `approved` or `changes-requested` decision for the displayed phase and scope. |
| `stele_record_advisory` | Records an agent's model-authored [advisory](/guide/advisory-review) of a change's phase for the displayed `digest`; it never changes a verdict. |
| `stele_list_events` | Read-only: lists the project's [agent events](/reference/events) after an optional `since` cursor, of an optional `change` and `kinds`, without waiting. |
| `stele_list_annotations` | Read-only: lists the reviewer's open [annotations](/reference/events#annotations), of an optional `change`, each with its anchor, the quoted text, and the text at the anchor now, and a status that flags an anchor whose text moved, changed, or is missing. A note is context for the agent, never a decision. |
| `stele_clear_annotations` | Clears the annotations an agent addressed, by `ids` or all of a `change`'s (exactly one). No MCP tool creates an annotation. |
| `stele_open_full_review` | Renderer-enabled builds only: exchanges the displayed snapshot digest for an opaque, loopback-only full-review URL. |

Every review tool takes `phase` (`plan` or `implementation`, default `implementation`), `scope` (`{"kind":"change","id":"..."}` or `{"kind":"specs","id":"specs"}`), and an optional `selection` with a specification path, requirement ID, or scenario ID. Schemas are closed, so unknown fields are rejected.

## Plan and implementation review

A plan snapshot is one revision-bound bundle of proposal, delta specifications, design, tasks, and verification-plan entries. It carries both the unchanged artifact text and structured requirements with nested scenarios. The original flat scenario list remains available for RC.7 consumers. Requirement links point only to exact Verification-ID occurrences in the saved design and tasks; Stele does not infer them from titles or prose. Unapproved entries remain suggestions. A stale entry whose approval names a recorded decision carries `approvedAs`: the decision's ID and the level, target, rationale, and scenario wording it approved, so a renderer can show what changed before the entry is approved again. A plan snapshot carries no implementation excerpts or execution outcomes.

The verification plan is the only source of evidence entries and their approval, so a renderer shows each entry beside its scenario from the snapshot alone: every plan scenario lists its `evidenceIds` in plan order, and every entry carries its `scenarioId`, `level`, `rationale`, `placement`, `approval`, `suggestion`, the `approvalRecord` (approver, date, `via`, revision, and the `decision` that approved it) once one exists, `approvedAs` for a stale entry, and its `target` when the specification declares targets. Implementation-phase evidence carries the same `target`, `rationale`, and `approvalRecord`, one record type with its `decision` reference in both phases, beside its linkage and execution. Earlier changes may still have a verification table in `design.md`; it is design text only and never supplies or changes an entry, an approval, or an attention item. A future review surface that proposes a level or rationale will do so through a core operation that validates the plan, writes `linkage-plan.json`, and leaves the entry unapproved; it never writes the plan or Markdown itself.

Each requirement planned as evidence carries `statement`: its statement digest, its state (`pending`, `approved`, `test-plan-approved`, `stale`, or `rejected`), the joint `decision` behind that state with its reviewer, date, `via`, and a rejection's `reason`, `approvedAs` with the approved title and wording when it is stale, and its earlier joint decisions in `history`. Core derives the state, and the state is part of the review digest. A renderer that places a checkbox beside a requirement sends a joint decision through `api/approve` with `statements`, never a list of evidence IDs, and shows `test-plan-approved` entries as approved one by one rather than as a joint approval. An entry's `approvalRecord` carries `statementDigest` when a joint decision approved it. The MCP `stele_approve_plan` tool stays evidence-level. See [joint decisions](/reference/cli#approve-a-requirement-together-with-its-test-plan) and the canonical `plan-statements.json` fixture.

An implementation snapshot presents implementation sources owned by requirements and evidence sources owned by scenarios. For change scopes, it also lists files changed from the merge base of `HEAD` and the local default branch through the saved worktree. This includes committed, staged, unstaged, removed, and untracked paths. The default branch must resolve through the local `origin/HEAD`; Stele never contacts a remote or guesses a base, and omits `changedFiles` when the base is unavailable. Focused reviews retain the complete change-level list.

A change's snapshot, in both phases, carries `specChanges`: what the change does to the current specifications, one entry per capability its delta specifications touch, in delta file order. Each requirement has its `id`, `title`, and `kind` (`added`, `modified`, `removed`, or `renamed`), `before`, its Markdown block from the heading through its last scenario in the current specification of the saved state, for every kind but `added`, `after`, its block in the delta, and `renamedFrom` for a rename. A modification of a renamed requirement is one `renamed` entry with both blocks. Removed behaviour always keeps its baseline text, scenarios included, so a reviewer sees exactly what the change takes away. The blocks omit Verification-ID and link lines in either format version. Core computes the projection; a renderer only shows it. It is part of the snapshot digest and is the same for a focused selection; a review of the current specifications has none, and `schemaVersion` stays `1`, so a decision recorded before this release shows as stale once.

Every requirement and scenario of a review snapshot, in both phases, carries `sourceRange`: `{ path, startLine, endLine }`, its specification file, the line of its heading, and the last non-blank line of its block before the next heading (a requirement's block includes its scenarios). It locates text the digest already covers, so it is left out of the digest, and a renderer maps a review comment on a specification line to its Verification-ID the same way [`stele github publish`](/guide/continuous-integration#check-runs-review-comments-and-labels) does.

It preserves ordered implementation flows, multiple sources, deterministic summaries, exact stored execution state, source freshness comparisons, attention ordering, human decisions, and repository provenance without inventing pull-request fields. In the implementation phase, each test's stored `run` lists the `attachments` its execution recorded, such as Playwright videos and traces, with `name`, `contentType`, `path`, and, when recorded, `digest` and `bytes`; never a link or where storage keeps them. A renderer requests an attachment with a digest through the host's `media` route.

When the scope has a [UI plan](/guide/ui-verification), the `plan` body adds `designCoverage` in the plan phase and the `implementation` body adds it in the implementation phase: one [design coverage matrix](/guide/ui-verification#design-coverage) per selected UI scope, in plan scope order, equal to the `designCoverage` of `stele ui show --json` for that phase. Implementation-phase cells carry their capture states and references; plan-phase cells carry none. Each matrix names the scope and its linked `behavior`. Every `missing-required` cell adds an attention item of class `missing` and code `design-missing`, whose target has kind `ui-design`, the ID `<ui-id>.<member>.<variant>`, and the scope's first linked requirement and scenario; optional gaps add none. A focused review keeps the coverage and design items of the UI scopes that link its selected scenario or that scenario's requirement, its selected requirement or one of its scenarios, or behavior in its selected specification file. Without a UI plan these fields are absent, and `schemaVersion` stays `1`: a renderer that ignores `designCoverage` keeps working. The coverage is part of the snapshot digest, so a human decision recorded before upgrading to a release with design coverage shows as stale once for a change with a UI plan.

In a project that uses [sources](/guide/sources), a change's snapshot carries `changeSources`, the references of its proposal's `## Sources` section, and each requirement and scenario, in the plan's structured lists and in the implementation body, carries its own `sources`. A review of the current specifications gives each requirement and scenario the `lineage` and `pending` changes of the [project snapshot](/reference/project-snapshot#sources-and-lineage). Every snapshot that shows a resolved reference carries `sourceEntries`: the lock entries of the references it shows, ordered by source and locator, with their excerpts and, for an entry with drift, the observed excerpt beside the recorded one. References without a resolve part and links have no lock entry and add nothing. A locator of a source with an adapter that has no lock entry adds a `missing` attention item with code `source-unresolved`, and a drifted one a `staleness` item with code `source-drift`; a scenario-focused review keeps the change's sources and their items. These fields are absent without references and are part of the snapshot digest, never of an approval digest.

## Restricted Markdown version 1

Version 1 permits headings, paragraphs, ordered and unordered lists, code spans, fenced code blocks, emphasis, strong emphasis, and block quotes. Links, images, raw HTML, tables, and footnotes are outside the vocabulary and must render as literal text. Stele preserves the source exactly; downstream renderers own presentation and safe literal fallback.

## Restricted Markdown version 2

Version 2 is version 1 with GitHub-flavoured pipe tables:

```markdown
We compared two options:
| Option | Cost |
| :--- | ---: |
| `split \| merge` | **low** |
| keep |
```

- A table is a header row, directly followed by a delimiter row, then body rows up to the first blank line or the start of another block (a heading, fence, quote, list item, or thematic break). Paragraph lines directly above the header row stay a paragraph. Tables may be inside list items and block quotes.
- Rows split into cells at unescaped `|`; the outer pipes are optional and cells are trimmed. Each delimiter cell is `-` characters with an optional `:` on either side for left (`:-`), right (`-:`), or center (`:-:`) alignment, and the delimiter row has as many cells as the header; otherwise the lines are no table and stay a paragraph. Short body rows are padded with empty cells and long ones cut to the header's width.
- A cell holds only version 1 inline constructs, code spans, emphasis, and strong emphasis, and `\|` for a literal pipe, also inside a code span. A cell holds no block content. Links, images, raw HTML, and footnotes stay outside the vocabulary, in cells too.

### Which version a snapshot declares

A snapshot declares version 2 only when one of its Markdown fields holds a table, and version 1 otherwise, so renderers that know only version 1 keep rendering every snapshot without a table. Stele detects a table lexically, outside fenced code and after removing quote and list markers: a line with an unescaped `|` directly followed by a delimiter row of as many cells. It never parses or rewrites the table.

| Snapshot | Field | Markdown it covers |
|---|---|---|
| Plan-phase review | `plan.markdownVersion`, always present: `1` or `2` | Proposal, design, tasks, and delta spec texts, and requirement and scenario texts |
| Implementation-phase review | top-level `markdownVersion`, present only as `2` | Requirement and scenario texts |
| [Project snapshot](/reference/project-snapshot) | top-level `markdownVersion`, present only as `2`, the same on every page | Capability purposes, requirement and scenario texts, folder README texts and purposes |

An absent field means version 1. [Advisories](/reference/advisory) stay at version 1: a table in an advisory summary is refused.

## Review state and stale actions

Verification-plan approval, linkage, execution, source freshness, and human review remain separate states. A stale evidence entry's `execution` carries `staleReason`, [why its inputs changed](/reference/cli#why-evidence-is-stale), and its `execution-stale` attention item says the same in one line, such as `The last run of scn.todo.591a3b429cf0.unit is stale: src/todo.ts changed`. The snapshot's `repository.inputDigest` covers the repository input set and every file below `openspec/`, so any reviewed input change makes a decision stale. Human decisions are stored in `artifacts/review.json` with phase, scope, reviewer, date, decision, note, snapshot digest, and repository revision. Only a current implementation-phase change-level approval sets the report review stage.

Every mutation names the digest it was shown. Stele recomposes the snapshot under a project lock; if anything changed, it writes nothing and returns a `stale-snapshot` conflict with the current digest. Only one evidence run executes in a project at a time. Cancelling a run stops its test process tree and writes no evidence.

## Rendered review integration

Published RC.8 and ordinary contributor builds have no renderer, `ui://` resource, or full-review URL; their eight structured tools remain available. A release build with `STELE_EMBED_REVIEW_UI=1` fetches one pinned private `@stele/review-ui` asset using `STELE_RELEASE_TOKEN`, verifies its tag, manifest, asset digest, and file digests, then embeds it in the native executables. The token and extracted files are build-time inputs only. Installed users need neither the token nor npm/network access to open the review.

In an MCP Apps-capable host, register the installed native executable as a local stdio MCP server with arguments `mcp --root /absolute/path/to/project`, then call `stele_open_review` for a change scope and `plan` or `implementation` phase. The compact surface uses the returned snapshot and calls Stele's declared tools for evidence, plan approval, and review decisions. Its Open full review control asks the server for a fresh digest-checked target; the browser URL is loopback-only and contains an unguessable process token. The full review runs on the same local review host as [`stele open`](#review-in-the-browser), so plan approvals made there record `via: ui`. Restart the host's MCP connection after replacing the executable so it advertises the conditional resource and tool set again.

## Review in the browser

Without an MCP Apps host, open the same full review from a terminal:

```bash
npx stele open --change my-change --phase plan
npx stele open --change my-change --scenario scn.example.0123456789ab --no-browser
```

`stele open` composes the selected review, starts a local review host, prints its URL, and opens it in the system browser unless `--no-browser` is given. It runs until Ctrl-C, or until no request arrives for `--idle-timeout` (default `30m`). Release builds embed the renderer; a build without it refuses with exit code `2`. See [`stele open`](/reference/cli#stele-open) for every option.

The host is one process-local server, whether `stele open` or `stele_open_full_review` started it:

- It listens on `127.0.0.1` only, at a port the operating system chooses, and answers only loopback peers whose `Host` is exactly that address, so a DNS-rebound name is refused.
- Every path starts with a 256-bit session token. A request with an `Origin` must come from the host itself; a state change must be a same-origin `POST` with a JSON body of at most 64 KiB, or a same-origin `DELETE`. A cross-site fetch or form is refused before any project data is read.
- Responses forbid caching, content sniffing, referrers, and framing, and a content security policy allows scripts, styles, images, media, and connections only from the host.
- The renderer can navigate phases, refresh, run an offered run action, approve chosen plan entries, and record a decision. Each action names the displayed digest and goes through the shared services; decisions made there record `via: ui` with the reviewer's name and, when it is Git's own `user.name`, Git's `user.email`. The host grants nothing else, such as UI discovery or capture.
- `POST api/approve` takes `{ "phase", "scope", "selection", "expectedDigest", "reviewer", "evidenceIds", "reject", "skip", "note" }`: the entries to approve, and optionally to reject or skip, as one [decision](/reference/cli#decisions-and-the-approval-log) with the note. A renderer decides a group, such as a requirement's entries, by sending the IDs of the group it shows, minus the ones the reviewer left out in `skip`. An ID named twice or in two lists, or one that is not pending or stale in the displayed review, is refused with nothing written, and so is a stale digest. It answers the refreshed snapshot with `startImplementation`, `true` or `false`: whether the approval's `plan.approved` [event](/reference/events#start-implementation-after-approving) asks an agent to start implementing.

Besides the page, the renderer files, and the review actions, the host serves read-only data for renderers:

| Route | Result |
|---|---|
| `api/snapshot?phase=` | The `ReviewSnapshotV1` of the host's scope and selection. |
| `api/ui?phase=` | The scope's `UiReviewV1`; `404` with a no-plan reason when no UI verification plan exists; `400` with the plan diagnostic naming an invalid field such as `design.digest` when the plan is invalid or unsupported. Invalid plans never return a successful empty review. |
| `api/approvals` | The scope's approval audit, `ApprovalAuditV1`: the same bytes as [`stele approvals --json`](/reference/cli#stele-approvals), plan and UI mapping decisions alike. |
| `api/project` | The project's canonical [`ProjectSnapshotV1`](/reference/project-snapshot), the same bytes as `stele project --json`. `outline=1` returns the outline and each `capability=ID` presents that capability in full; an unknown capability is rejected with no snapshot. No renderer view uses it yet. |
| `api/archive?change=` | The change's [archive eligibility](/reference/cli#stele-archive): the same bytes as `stele archive --change ID --dry-run --json`. |
| `media/<sha256 hex>` | A medium the scope references, by digest: a capture's or preview's expected, actual, diff, recording, accessibility, or interaction file, a design coverage thumbnail, a design image of provider `file`, or an attachment, with a digest, of a stored execution the implementation snapshot shows. Byte ranges are supported. A capture, preview, or thumbnail file must lie inside `artifacts/ui/`, or for a committed expected image inside the plan's `baselineDir`; a design image or attachment anywhere in the project. Every file must match its digest and size bound. UI media keep their declared type; a design image is served only as the PNG, JPEG, or WebP its leading bytes show; an attachment is shown inline only as an image, video, or JSON, and anything else, such as a trace or an HTML report, is `application/octet-stream` with `Content-Disposition: attachment`, so it never runs as a page of the host. When no local file qualifies, the host fetches the object from [artifact storage](/reference/cli#stele-artifacts), as described below. Anything else is `404`. |
| `api/media/<sha256 hex>` | Where the host serves that digest from, as JSON: `source` is `local`, `storage`, or `unavailable`, and an unavailable medium has a `reason` (`storage-not-configured`, `credentials-missing`, `not-stored`, or `storage-failed`), a `message` a renderer can show in its place, and after a failed fetch the storage service's `status` and `code`. It sends no storage request. |

### Media from artifact storage

A reviewer who pulls a branch, or opens a review long after the run, often lacks the files a review references. The host stays local-first: it serves the workspace file whenever one qualifies, and sends nothing to storage, needs no credentials, and works offline. When no local file qualifies, and only then, it fetches the object:

- only when [`artifactStorage`](/reference/cli#artifact-storage) is configured and `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` are set where `stele open` or `stele mcp` runs;
- from the configured endpoint and bucket, at the key of the digest, whatever endpoint a record's `remote` names, so a changed record never sends credentials elsewhere;
- with one `GET` through a presigned link of at most 60 seconds from the same link service as `stele artifacts url`, following no redirect;
- keeping the object only when the service answers `200`, it fits the reference's size, its SHA-256 matches, and it is a type the host serves.

The verified file is served from the host's own address with byte ranges, so the content security policy stays same-origin and video seeking works; the link never reaches the browser, a response, a record, a snapshot, or a log. Fetched files live in a temporary directory of the session, one fetch per digest at a time, and the host removes it when it stops. The first view of a large recording waits for the whole object, because only verified bytes are served. Nothing is ever written into the project. A read-only key for the bucket's prefix is enough to view stored media.

Availability depends on the environment, so it never enters `UiReviewV1`, a review snapshot, or a digest; the `api/media` route reports it per digest instead.

To review what the bucket holds rather than what lies in your workspace, start the host with `--media storage`, or set `"review": { "media": "storage" }` in `stele.config.json`; the option overrides the setting, and `local` is the default. With storage first:

- every medium is fetched from the bucket first, through the same verified path, even when the workspace has a matching file;
- the workspace file is served, still checked against its digest, only when the bucket answers `404`; an object uploaded later in the session, for example by a run action, is fetched on the next request;
- any other failure (`403`, a service error, a network error, a redirect, or bytes that do not match) makes the medium unavailable with `storage-failed`, and the workspace file is not served in its place;
- a fetched object is served from the session's temporary directory for the rest of the host's lifetime, so further views and byte ranges send no request, and the directory is removed when the host stops;
- `stele open` refuses to start, with exit code `2`, when `artifactStorage` is not configured or `AWS_ACCESS_KEY_ID` or `AWS_SECRET_ACCESS_KEY` is unset, instead of quietly serving the workspace.

`api/media/<hex>` then reports `source` as where the medium was or will be served from: `storage` for an object the session holds or has not asked for yet, `local` after the bucket answered `404` and the workspace file qualifies, and otherwise `unavailable` with a `reason`. Once the session has asked the bucket, `stored` is `true` or `false`. The status never sends a storage request. Without storage first, the answer has no `stored` field and is unchanged.

Two more actions go through core services with the displayed digest, on a review host for its own change and on the [workspace host](#the-browser-workspace) for every active change. Each answers errors as `{ "error": { "code", "message" } }`, and a change the host does not serve as `404` with code `unavailable`:

- `POST api/archive` with `{ "change", "digest", "reviewer" }` archives the change as [`stele archive`](/reference/cli#stele-archive) does, only at that digest, and answers the archive result: its archive directory, the current specifications it updated, the digest, and who archived it (`via: ui` and the person's name and email). A stale digest is `409` with code `stale` and `currentDigest`; a change with blockers is `422` with code `blocked` and its `blockers`. An archive in the browser is a human action, so a project with `"approval": { "agents": false }` accepts it.
- `POST api/ui-approve` with `{ "change", "phase", "uiId", "mappings", "digest", "reviewer" }` approves the UI scope `uiId`, and the further UI scopes in `mappings`, through the service behind `stele ui approve`, only when `digest` is the `UiReviewV1` digest of that phase, and answers the refreshed `UiReviewV1`. The approval records the reviewer, the date, the revision, and `via: ui`, with the mapped person's name for a remote request and never the tailnet login, and the request is recorded as one [UI mapping decision](/reference/cli#ui-mapping-decisions) in `approval-log.json`. A stale digest is `409` `stale`; a scope that is not pending or stale is `400` `invalid`, a malformed request `400` `bad_request`, a remote request that names another reviewer `403` `forbidden`, and a change without a UI plan `404` `unavailable`. It never approves plan entries or records a review decision.

## The browser workspace

`stele open --workspace` serves the whole project, not one review, to the `workspace` entry of `@stele/review-ui`: the change list, the plan and implementation review of any change or of the current specifications, and the project snapshot. The host keeps every guard of a review host (loopback peer, exact `Host` and `Origin`, the session token, same-origin JSON `POST`, the content security policy, no CORS) and acts only through the same services.

```bash
npx stele open --workspace --port 7420 --no-browser
```

An installed Stele release embeds the workspace entry of its pinned renderer and serves it offline, so no other option is needed. To develop the renderer, pass `--renderer DIR` with the `dist` directory of a local `@stele/review-ui` build; it replaces the embedded renderer:

```bash
npx stele open --workspace --port 7420 --renderer ../stele-ui/packages/review-ui/dist --no-browser
```

A build without an embedded renderer, such as a contributor build from source, refuses `--workspace` without `--renderer` with exit code `2`, before listening. The renderer directory's `workspace/` holds `index.js`, `stylex.css`, and an optional `manifest.json` whose `assets` lists further files, each `assets/<name>` with a `.js`, `.css`, `.woff2`, `.svg`, or `.png` extension. The host serves exactly these files; anything else, or a file that leaves the directory through a symbolic link, is refused before listening or answered `404`. The `full/` entry that a single review (`stele open`) serves may list assets the same way, such as the Inter fonts its stylesheet names; the host serves a `full/assets/` file only when `full/manifest.json` lists it. The MCP Apps document carries its fonts itself, because an MCP host serves no files.

The page loads `workspace/stylex.css` and a host-written module that calls `mount(element, { baseUrl })` from `workspace/index.js`. The renderer requests everything relative to `baseUrl`:

| Route | Result |
|---|---|
| `api/session` | `{ schemaVersion: 1, mode: "workspace", remote, viewer?, agents?, routes, checkout }`: whether the request came through [Tailscale Serve](#remote-review-through-tailscale-serve), its viewer's `reviewer` and `email` when the mapping has one (never the tailnet login), the project's `agents.onPlanApproved` default (`agents`, left out when the configuration is invalid), every route the host grants, so a renderer shows an honest unavailable state for a missing one, and the `checkout` the session serves: its `kind` (`served`, `review`, or `work`), `path`, `branch`, `head`, `readOnly`, and, for an opened plan, the `originPath` of the session that opened it. |
| `api/plans` | The [plan catalog](/reference/cli#stele-plans) of the repository, the same document as `stele plans --json`. Listing never delays or recomposes the served project's snapshot. |
| `POST api/plans/open` | `{ item, expectedHead, mode }` opens a catalog item: `item` names it by `source` with its `branch`, `remote`, `path`, or `pullRequest` number, and `changeId`; `mode` is `review` or `work`. It answers `{ path, checkout }`, the URL path of the session that serves it. `review` opens the listed revision in a detached, read-only worktree, created with Git hooks turned off, fetching a missing pull request or remote branch head only into a Stele-owned ref (`refs/stele/pull/<n>/head`, `refs/stele/branches/<remote>/<branch>`); uncommitted work opens in the served checkout. `work` opens the branch where it is checked out, or in a new worktree, and creates a local branch tracking the remote branch when there is none; a fork's pull request is review-only. An item whose head moved since it was listed is refused `409` with code `moved` and `currentHead` before anything is fetched or created; a local branch that differs from the selected head is refused `409` `diverged`, naming whether it is ahead, behind, or diverged and both revisions. Nothing switches, stashes, resets, merges, or cleans an existing checkout. |
| `POST api/plans/remove` | `{ path }` removes a clean worktree Stele created, as `stele plans remove` does; anything else is `409` `refused`. |
| `api/changes` | `{ revision, dirty, changes: [{ id, stage, tasks: { done, total }, archived: false }], archived: [{ id, archivedAs, date, capabilities }] }`: the active changes of the project snapshot by identity and the folders under `openspec/changes/archive/`, newest first. |
| `api/snapshot?change=ID&phase=` | The `ReviewSnapshotV1` of a change, or of the current specifications with `specs=1`, with optional `path`, `requirement`, or `scenario`. `path` is a specification file, or a capability folder such as `domain/deals`, which selects every specification of the scope at or below it on a segment boundary. |
| `api/ui?change=ID&phase=` | The change's `UiReviewV1`, with absent-plan `404` (`unavailable`) and invalid-plan `400` (`bad_request`) responses. The latter names the invalid field. |
| `media/<sha256 hex>?change=ID` | A medium the named change (or, with `specs=1`, the current specifications) references, from the workspace or [artifact storage](#media-from-artifact-storage), as for a review host: captures, previews, thumbnails, baselines, design images, and attachments. |
| `api/media/<sha256 hex>?change=ID` | Where the host serves that medium from, or why it cannot, as for a review host. |
| `api/project` | The project snapshot, as for a review host. |
| `api/freshness?digest=&inputDigest=` | `{ schemaVersion: 1, state }` with `state` either `unchanged` or `refresh`: whether the project identity a renderer displays may still be current, taken from the `digest` and `repository.inputDigest` of an `api/project` response, each given once as a lowercase `sha256:` digest of 64 hexadecimal characters, otherwise `400` with a JSON error and no project read. See [Checking whether a displayed project is current](#checking-whether-a-displayed-project-is-current). Listed in `api/session`'s `routes` only on a workspace host. |
| `api/app-map` | The canonical [`ProjectAppMapV1`](/reference/app-map), the same bytes as `stele ui map --json`: the apps of the project with their flows, screens, edges, skeletons, overlays of active changes, and gaps, and the states of the recorded map and the design catalog. |
| `media/<sha256 hex>?map`, `api/media/<sha256 hex>?map` | A medium the app map references (a thumbnail, a capture image, or a recording), served and described as for a project scope. A digest the map does not reference is `404`. |
| `api/record`, `api/approve`, `api/run` | The review actions; the body's `scope` and `selection` name the reviewed change or the current specifications. |
| `api/approvals?change=ID` | The approval audit of a change, or of the current specifications with `specs=1`: the same bytes as `stele approvals --json`. An unknown change or a scope without a version 2 plan is `404` `unavailable`. |
| `api/source?revision=<40 hex>&path=` | The text of a file at a commit, with `X-Stele-Blob` naming its blob. `path` is relative to the project root and must be a regular file tracked at that commit, of at most 1 MiB of UTF-8 text. `revision=worktree` serves the saved working-tree file, tracked or not ignored and no symbolic link, only while the working tree is dirty. A malformed revision or path is `400`; an unknown commit, an untracked path, a directory, a symbolic link, or a submodule is `404` `unavailable`; binary or larger content is `422` `unsupported`. |
| `api/diff?change=ID&path=` | `{ base, revision, path, status, diff }`: the unified diff of a path in the change's changed-file list against the same merge base core uses for that list; an untracked added file is diffed against an empty file. Any other path is `404` `unavailable`; a diff larger than 1 MiB is `422` `unsupported`. |
| `api/history?change=ID` | An archived change (by identity or archive folder) with `documents` (`proposal`, `design`, `tasks`, `linkagePlan`, `approvalLog`, whichever exist as regular text files) and its delta `specs` by capability. |
| `api/history?capability=ID` | `{ capability, changes }`: the archived changes whose delta specifications include the capability, newest first; an empty list for a current capability no archived change touched, `404` `unavailable` for an unknown one. |
| `api/archive?change=ID`, `POST api/archive`, `POST api/ui-approve` | Archive eligibility, archiving, and UI mapping approval of any active change, as for a review host above. |
| `api/events?since=&change=&kind=&limit=` | The [event feed](/reference/events), the same document as `stele events --json`, without waiting. `limit`, a positive whole number, keeps only the newest N of the events the other parameters select, in feed order, with `cursor` the last of them; a malformed `since` or a bad `limit` is `400`. |
| `api/annotations?change=`, `POST api/annotations`, `DELETE api/annotations?id=`, `POST api/annotations/clear` | The reviewer's [annotations](/reference/events#annotations): the notes a person leaves for a coding agent, held outside the project. `GET` answers `{ schemaVersion, notice, annotations }` with each note's `current` text; `POST` takes `{ change?, anchor, note, reviewer? }` and creates one whose author is the host's viewer (the `reviewer` name locally, the mapped name on a remote host); `DELETE` removes one; clearing takes `{ change }` or `{ ids }`, exactly one, and answers `cleared`. A refused note is `400`, an unknown ID `404`, a remote login that maps to nobody `403`. An annotation changes no stage. |
| `api/advisory?change=ID&phase=`, `POST api/advise` | The change's model-authored [advisory](/guide/advisory-review), as its snapshot carries it, and generating one at the displayed digest when `advisory.command` is configured (only then is `api/advise` listed). Never a verdict; see [Workspace routes](/reference/advisory#workspace-routes). |

A session opened for review is read-only: its `api/session` lists no decision, approval, record, run, archive, or note-writing route, and every such request, and every request other than `GET` and `HEAD`, is `403` with code `read_only` before any file is read. It never runs a repository-configured command: language and source adapters and the UI adapter that the revision's `stele.config.json` configures are not started there, so its implementation review is `422` `unsupported` when that configuration names a command. A remote reviewer may list plans and open them for review, but `work` and removal are `403` `local_only`: they create writable state on the host's machine.

Workspace errors are JSON `{ "error": { "code", "message" } }`. A change that does not exist, an unsupported phase, or a change without a UI plan is `404` with code `unavailable`; a stale digest is `409` with code `stale` and `currentDigest`; a refused guard is `403` with code `forbidden`. An invalid or unsupported UI plan is `400` with code `bad_request` and its field diagnostic; it is never a successful empty UI review. A review host started for one scope keeps its legacy `{ "error": "message" }` envelope and the same HTTP status/diagnostic.

### What the workspace host keeps

Composing the project snapshot reads the specifications, plans, anchors, and Git state of every change, so the host does it once and keeps the result. One composition reads each file, lists each directory, and runs each Git query at most once, however many changes the project has; the bytes of every page are exactly those of a composition in which every change reads on its own, and exactly those `stele project --json` writes.

The host keeps the complete project snapshot and the review of each change it composed, together with what the composition read: the size, modification time, change time, and inode of every file and directory it read or looked up, every file it found missing, and the output of every Git query it ran. Before it answers `api/changes`, `api/project`, or `api/snapshot`, it compares that with the project. A project that has not changed is answered from the kept result with no composition, no language adapter process, and no read of file contents, which costs one stat per file and directory it read and a handful of Git queries, the same number for 5 changes and for 50. The outline, the complete snapshot, a capability page, and the change list are all answered from one kept snapshot.

A kept result is never older than the project. An edit, a created, deleted, or renamed file or folder, a commit, a stash, an untracked file, and a changed default branch are all noticed on the next request, whether or not anything told the host. Nothing depends on a file watcher or a timer. An overwrite of the same size with the modification time set back is noticed through the change time and the inode, which no tool can restore. A timestamp that lies within two seconds of the moment it was read cannot prove a file unchanged, so such a file is compared by content, as Git does for its index. A composition during which a file it read changed is composed again, at most three times, and a project that never stands still is answered without keeping the result. A failed composition is never kept.

Requests that need the same result while it is being composed wait for one composition. A request that starts after a change never joins a composition that began reading before it. One request that gives up does not stop the composition for the others. The host keeps at most 128 MiB of file content between compositions, dropping the least recently used file first; a larger project is answered the same way, only more slowly.

Two limits follow from reading the project through its own files. The host does not notice a change to what it asks the machine rather than the project: the Node.js on `PATH` that runs a language adapter, or an adapter's own executable that lies outside the project. Restart the host after such a change. A project that cites sources in a Git repository has those queries run again on every request, because the repository is not part of the project's files.

### Checking whether a displayed project is current

`api/freshness` lets a renderer find out that its displayed project may be outdated without making the host compose another project snapshot. It is optional: a host that does not list it in `api/session`'s `routes` is an older host, and a renderer keeps asking `api/project` as before.

The host answers `unchanged` only when it still keeps the complete project snapshot with both identities the caller supplied and every file, directory, link, and Git query that snapshot was composed from still gives what it gave. It answers `refresh` in every other case: nothing kept (a host that just started, or one that dropped or forgot the snapshot), different identities, a composition still running, or an input that cannot be checked. `refresh` means "read again", not that a particular approval went stale. The answer never carries content, a verdict, or an approval state, and it is a check at one moment, not a lease: `api/project`, `api/snapshot`, and every decision still check the project themselves, and a decision against an outdated digest is still refused as `stale`.

A check is the same comparison that guards a kept snapshot, and nothing more. It starts no composition and does not wait for one, parses no specification, starts no language adapter or OpenSpec process, runs no evidence, fetches nothing, writes nothing, and keeps no new snapshot. It costs one stat per file and directory the snapshot read or looked up, a content comparison for a file whose timestamp cannot be trusted, and each Git query the snapshot ran, at most once per request. That is much less than a composition, but it is not constant: do not shorten a polling interval only because the response is small. Measure the checks on the project, and count them, before choosing a cadence.

A renderer that consumes it should keep the content it shows while it rereads, load the project outline and the selected review separately, keep one check in flight, pause checks while hidden, and say plainly when the displayed content changed or a reread failed. Decisions against content known to be old stay disabled until the replacement snapshot is installed.

## Remote review through Tailscale Serve

To review from another machine of your tailnet, serve the workspace through [Tailscale Serve](https://tailscale.com/kb/1312/serve) on the machine that holds the repository. Map each tailnet login allowed to review to the person its decisions record, in `stele.config.json`: a name, or `{ "name", "email"? }`. The tailnet login is only the key of that lookup; a decision, an event, and the audit never record it.

```json
{ "review": { "remote": { "people": { "jens@example.com": "jensvansteen", "maya@example.com": { "name": "Maya Lee", "email": "maya@example.com" } } } } }
```

Then start the host with the public origin Tailscale Serve will use, and point Tailscale Serve at the loopback port:

```bash
npx stele open --workspace --port 7420 --origin https://mac-mini.example.ts.net:7443 --no-browser --idle-timeout 0
tailscale serve --bg --https=7443 http://127.0.0.1:7420
```

Open the printed URL, which starts with the origin, on the other machine. Tailscale Serve terminates TLS on the tailnet, forwards to the loopback listener with the original `Host`, and sets `Tailscale-User-Login` from the tailnet identity, replacing any copy a client sent. With `--origin`, the host:

- still listens on `127.0.0.1` only, requires a loopback peer and the session token, and keeps its content security policy and same-origin JSON `POST` rule, with no CORS;
- accepts exactly the origin's `Host` and `Origin`, and refuses `127.0.0.1:<port>`, so one host has one origin;
- requires exactly one `Tailscale-User-Login` that `review.remote.people` lists, and refuses anything else with `403` before reading project data;
- records plan approvals, review decisions, and archives with `via: ui` and the mapped person's name and email, never the login; a request that names another reviewer is refused. `api/session` reports `remote: true` and the viewer.

Without `--origin`, identity headers are ignored and decisions record `via: ui` and Git's `user.name` and `user.email`. `--origin` without `--workspace`, an origin that is not `https` or has a path, query, fragment, or credentials, or a project without `review.remote.people` exits with code `2`.

## Canonical fixtures

`fixtures/review-snapshot/v1/` holds plan and implementation snapshots for change-wide and focused scopes, composed by the real composer from committed fixture projects. `plan-design-coverage.json` and `implementation-design-coverage.json` review the `checkout-ui` project, whose UI plan has a flow and a component set with present, missing, and not-applicable cells, a moved and a removed checkpoint, and stored captures. `plan-spec-changes.json` and `implementation-spec-changes.json` review the `revise` project, whose delta adds, modifies, removes, and renames requirements, for `specChanges`. The fixtures ship in `@jensvansteen/stele-spec` so `stele-ui` can pin the contract by Stele version.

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
npx stele review --change my-change --path domain/deals --json
```

A `--path` that names a capability folder relative to `openspec/specs/`, such as `domain/deals`, selects every specification of the scope whose capability is that folder or lies below it, but not `domain/deals-archive`. The snapshot names the folder as its `selection.path`. The MCP review tools accept the same paths.

See [`stele review`](/reference/cli#stele-review) for every option.

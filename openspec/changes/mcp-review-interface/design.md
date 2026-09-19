## Context

See `proposal.md` for motivation. Stele already has a deterministic link index, exact scenario runner, digest-bound execution evidence, verification-plan approval records, and a report field reserved for human review. The linked `editor-review-experience` change adds bounded excerpts and an editor-neutral review composition model, but currently exposes that model through LSP.

The MCP Apps protocol lets a tool result reference a sandboxed HTML resource and lets that resource call declared MCP tools. The same MCP server must also remain usable by clients that only understand structured tool results. ChatGPT and Codex can start local stdio servers, while a hosted web product would need a network transport, authentication, and repository authorization that this repository does not yet provide.

## Goals / Non-Goals

**Goals:**

- Make one Stele-owned review contract usable from CLI, LSP, MCP, and later HTTP adapters.
- Let a reviewer inspect specifications beside bounded code and test evidence, run exact targets, approve selected plan entries, and record human sign-off or requested changes.
- Make every decision revision-bound, explicit, auditable, and safe under two concurrent clients.
- Ship a useful accessible MCP Apps interface while preserving complete structured-tool fallback.
- Keep OpenSpec prose canonical and Stele's linkage, execution, plan approval, and human review states independent.

**Non-Goals:**

- Hosting a public MCP endpoint, managing users, or authorizing remote repositories.
- Editing specification Markdown from the MCP interface.
- Turning human review into a deterministic verification gate in this change.
- Sharing a compiled UI package with `stele-editors` before a second consumer proves the component API.
- Replacing the VS Code custom editor or the planned `stele/review` LSP request.

## Decisions

### 1. Extract a review-domain service before adding adapters

The implementation will introduce an in-process review service that accepts a repository file view, index inputs, execution evidence, review records, and a focused selection. It returns a canonical `ReviewSnapshotV1`. The CLI, LSP handler, MCP tools, and future HTTP handler adapt their transport to this service; none independently joins specs, anchors, and evidence.

The service will own selection validation, deterministic ordering, aggregate states, exact run targets, excerpt availability, and snapshot digests. Disk and LSP open-document overlays remain injected file views. The MCP and CLI adapters use saved disk state.

**Alternative considered:** have MCP call `stele/review` over LSP. Rejected because LSP lifecycle and unsaved-buffer semantics belong to editors, and a local MCP server needs the same data without pretending to be an editor.

### 2. Keep the review JSON additive and separately versioned

`ReviewSnapshotV1` will be a new contract rather than an extension of `stele index`. The index remains the lightweight complete-project relationship graph. A review snapshot adds bounded text, aggregate presentation state, available actions, current human decisions, and a digest for optimistic concurrency.

The snapshot digest will hash canonical saved review inputs and derived state, excluding its own digest, response timestamps, and the review-record file. It includes the selected specification prose, plan entries and approvals, relevant anchors and excerpts, execution state, and repository input digest. A plan approval or evidence run therefore invalidates the displayed snapshot before human sign-off.

**Alternative considered:** reuse only the repository input digest. Rejected because a review action also needs to detect a changed approval or execution record even when source files have not changed.

### 3. Persist human decisions in `artifacts/review.json`

A versioned review record will live beside generated execution evidence at `artifacts/review.json`. Each decision records scope kind and ID, reviewer, UTC date, `approved` or `changes-requested`, optional note, snapshot digest, and repository revision when available. The newest current decision per scope is shown; older decisions remain as history.

The record file is excluded from the snapshot digest to avoid making a decision stale by writing itself. Currentness is recomputed by comparing the stored snapshot digest with a newly composed snapshot that omits human-decision presentation fields from the digest input. A change-level approval populates `Stages.Review`; narrower decisions are displayed but do not imply whole-change sign-off. Review state does not change the deterministic overall verdict in this iteration.

**Alternative considered:** store decisions in `linkage-plan.json`. Rejected because plan approval answers whether the proposed evidence is appropriate, while human review answers whether the reviewed change is acceptable.

### 4. Share one atomic verification-plan approval service

The current CLI approval logic will be split into selection, validation, atomic mutation, and presentation. CLI modes preserve their behavior. The MCP adapter calls the same mutation with explicit entry IDs, reviewer, `via: mcp-ui`, and the displayed snapshot digest. The service rereads current state under a project mutation lock and writes all selected approvals or none.

`changes-requested` is a human review decision; it does not manufacture a rejected plan-entry state. Pending plan entries remain unapproved and can be revised through the normal OpenSpec workflow.

**Alternative considered:** let the UI edit `linkage-plan.json`. Rejected because it would duplicate digest rules and allow partial writes or silent approvals.

### 5. Expose data, view, and mutation tools separately

The server will use the official `github.com/modelcontextprotocol/go-sdk/mcp` package for lifecycle, stdio transport, resources, tools, progress, and cancellation rather than maintaining a private MCP codec. The module version is pinned in `go.mod` and exercised through its matching client in integration tests.

The stdio server will expose:

| Tool | Purpose |
|---|---|
| `stele_list_reviews` | List active changes and current specifications with compact status. |
| `stele_get_review` | Return canonical structured review data without requiring UI support. |
| `stele_open_review` | Return the same data and attach the MCP Apps resource. |
| `stele_run_evidence` | Run exact snapshot-owned targets and return a refreshed snapshot. |
| `stele_approve_plan` | Approve explicitly named evidence entries after digest validation. |
| `stele_record_review` | Record `approved` or `changes-requested` for the selected review scope. |

The server is launched as `stele mcp --root <path>` and serves only that canonical root. Tool schemas do not accept an alternate root. Standard output is reserved for MCP messages, and cancellation is passed to the existing runner.

**Alternative considered:** one generic `stele_action` tool. Rejected because narrow schemas make model intent, host confirmation, authorization, and audit logs easier to understand.

### 6. Bundle one MCP Apps resource with a host-neutral bridge

`stele_open_review` will declare `ui://stele/review/v1` in `_meta.ui.resourceUri`. The resource is returned as `text/html;profile=mcp-app`, initializes through `ui/initialize`, consumes tool input/results, invokes tools with `tools/call`, and may publish concise model context through `ui/update-model-context`. It will not depend on `window.openai`, although compatibility aliases may be isolated in the host adapter.

The UI source will be a small TypeScript application using the stable MCP Apps contract and `@modelcontextprotocol/ext-apps` 2.x for the View bridge. Exact versions are pinned in `package-lock.json`. The application is split into a pure snapshot renderer and an MCP bridge. Generated browser assets are embedded into the Go executable at build time and are not committed. Specification Markdown is rendered through a restricted renderer: no raw HTML, scripts, remote images, or arbitrary links. Code and test excerpts are text-only. Content Security Policy forbids network access and inline dynamic code.

The detailed surface uses full-screen presentation when available and provides an inline summary otherwise. Status never relies on color alone, raw IDs start collapsed, and all controls use semantic elements, visible focus, and host theme variables.

**Alternative considered:** start an ad hoc localhost web server for every review. Rejected because MCP Apps already supplies the resource lifecycle, and a second server complicates permissions, cleanup, and remote-host behavior.

### 7. Keep adapter reuse at the contract boundary for the first release

The VS Code extension and MCP interface will share `ReviewSnapshotV1`, action meanings, status vocabulary, Markdown restrictions, and scenario fixtures. Their host adapters remain separate: VS Code uses webview messages and editor navigation; MCP Apps uses its bridge and cannot assume local file-opening support.

After both surfaces exist, a follow-up may publish a reusable `ReviewView` web component if doing so removes real duplication. This avoids coupling the first MCP release to cross-repository frontend packaging while still preventing domain logic from diverging.

### 8. Treat a real rendered flow as required evidence

Protocol conformance is covered below the UI, but the user journey also needs proof in a real MCP Apps-capable host. The end-to-end evidence will open a change review, expand technical details, run one scenario, approve selected plan entries, request changes or approve the human review, and confirm refreshed state. The implementation task will record this flow to `rec-path stele-mcp-review` and report the `record-url` URL.

When a stable first-party host cannot run unattended in CI, the deterministic browser bridge harness runs in CI and the real-host recording is a required manual release artifact. The evidence entry remains end-to-end because it exercises the installed server through the rendered user interface.

## Risks / Trade-offs

- **[The first host may implement only part of MCP Apps]** → Keep all operations available as structured tools and feature-detect display mode, theme, progress, and model-context notifications.
- **[A stale interface could approve the wrong revision]** → Require the snapshot digest on every mutation and perform atomic reread, validate, and write under one project lock.
- **[Rendered repository text could escape the sandbox or leak data]** → Render escaped text and restricted Markdown, enforce a no-network CSP, keep excerpts bounded, and return no file outside the configured root.
- **[Human-review history could grow indefinitely]** → Use a versioned append-only record with deterministic compaction reserved for a later schema migration; the first release reads all records but returns only relevant history.
- **[MCP UI and VS Code UI may drift visually]** → Share the domain contract and fixture corpus first; consider a shared component only after comparing the two implemented surfaces.
- **[Plan approval and human sign-off may still confuse reviewers]** → Separate them into named sections and actions, and never let one update the other's state.
- **[Real-host end-to-end automation may be brittle]** → Keep protocol and bridge tests deterministic in CI and require a recorded real-host release check.

## Migration Plan

1. Land `editor-review-experience` review composition primitives or move them into the shared review package without changing the planned LSP response.
2. Add the review snapshot and record schemas, CLI JSON command, and report integration behind no existing behavior change.
3. Refactor CLI plan approval and evidence execution into shared atomic services, preserving current CLI fixtures byte-for-byte where specified.
4. Add the local MCP stdio adapter and structured tools.
5. Add and embed the MCP Apps resource, then validate the complete flow and recording.
6. Document local configuration and mark hosted transports as unsupported.

Rollback removes the new `review` and `mcp` commands and ignores `artifacts/review.json`; existing linkage plans, execution evidence, LSP, and CLI behavior remain readable.

## Verification Plan

Proposed, awaiting approval.

| Scenario | Level | Evidence ID | Advisory placement | Why this is the lowest convincing level |
|---|---|---|---|---|
| Review a scenario with its evidence | unit | `scn.reviewservice.7011d5e54483.unit` | `internal/stele/review_test.go` | The composer is deterministic in-process joining; a rich fixture directly proves every field. |
| Review an entire change | unit | `scn.reviewservice.cea247479790.unit` | `internal/stele/review_test.go` | Aggregation and state separation are pure review-model rules. |
| Keep snapshot output deterministic | unit | `scn.reviewservice.486326f92e9b.unit` | `internal/stele/review_test.go` | Repeating identical inputs directly proves canonical bytes and digest stability. |
| Print a focused review snapshot | e2e | `scn.reviewservice.efb2f357ed0c.e2e` | `tests/cli.test.mts` | The installed command, arguments, stdout, and exit code form the user-facing contract. |
| Reject an invalid review selection | e2e | `scn.reviewservice.9d4e8e9e51da.e2e` | `tests/cli.test.mts` | The contract includes the installed executable's diagnostic and exit status. |
| Approve the current change snapshot | unit | `scn.reviewservice.ca2ce4c5180c.unit` | `internal/stele/review_record_test.go` | A temporary repository proves persistence, refresh, and report projection directly. |
| Reject a stale decision | unit | `scn.reviewservice.359322ee3081.unit` | `internal/stele/review_record_test.go` | Optimistic concurrency belongs to the review service and needs no transport. |
| Request changes on a scenario | unit | `scn.reviewservice.c2aca226a7c3.unit` | `internal/stele/review_record_test.go` | Scoping and verdict independence are deterministic state rules. |
| Mark an approval stale after inputs change | unit | `scn.reviewservice.8edfa7db35c4.unit` | `internal/stele/review_record_test.go` | Table-driven input changes exhaustively prove stale calculation. |
| Inspect a project without rendering UI | integration | `scn.mcpreview.b0a2b22b2bf3.integration` | `internal/stele/mcp_server_test.go` | A real MCP exchange proves initialization, schemas, and structured results together. |
| Reject access outside the configured project | unit | `scn.mcpreview.115edbb2130e.unit` | `internal/stele/mcp_tools_test.go` | Injected file access exhaustively proves containment at the owning boundary. |
| Keep protocol output framed | integration | `scn.mcpreview.263fea079ca4.integration` | `internal/stele/mcp_server_test.go` | Protocol and log streams must be exercised together. |
| Open an interactive review | e2e | `scn.mcpreview.b848e5375a77.e2e` | `ui/mcp-review/e2e/review.spec.mts` | Only a rendered MCP Apps flow proves resource loading and visible review behavior. |
| Run evidence from the interface | e2e | `scn.mcpreview.345c7a257004.e2e` | `ui/mcp-review/e2e/review.spec.mts` | The risk crosses UI, bridge, exact runner, persistence, progress, and refresh. |
| Remain useful in a client without Apps support | integration | `scn.mcpreview.8ffc69d75a41.integration` | `internal/stele/mcp_server_test.go` | A non-Apps MCP client directly proves the structured fallback. |
| Operate with keyboard and host theme | e2e | `scn.mcpreview.c22f620b27eb.e2e` | `ui/mcp-review/e2e/accessibility.spec.mts` | Keyboard focus and computed themes require the rendered UI. |
| Approve selected plan entries explicitly | integration | `scn.mcpreview.a600bdb6097f.integration` | `internal/stele/mcp_tools_test.go` | The MCP adapter, approval service, and real plan file must work together. |
| Keep plan approval separate from human sign-off | unit | `scn.mcpreview.98143b94daa2.unit` | `internal/stele/mcp_tools_test.go` | This is a returned-state invariant with no outside dependency. |
| Request changes without approving the plan | integration | `scn.mcpreview.10395bd2b780.integration` | `internal/stele/mcp_tools_test.go` | The tool must write a review record while leaving the real plan untouched. |
| Refuse a stale UI action | integration | `scn.mcpreview.cc87184ed9de.integration` | `internal/stele/mcp_tools_test.go` | Two tool calls against one project prove conflict handling and no-write behavior. |
| Cancel an evidence run | integration | `scn.mcpreview.8dca64f10272.integration` | `internal/stele/mcp_run_test.go` | Cancellation must reach a real child process and evidence-file boundary. |
| Report unapproved entries | unit | `scn.verificationstrategy.7efc234ae03e.unit` | `internal/stele/approve_test.go` | Existing in-process plan validation fully proves the diagnostic. |
| Report entries changed since approval | unit | `scn.verificationstrategy.9f94fdeabd16.unit` | `internal/stele/approve_test.go` | Digest currentness and whitespace normalization are pure rules. |
| Approve entries from the command line | unit | `scn.verificationstrategy.122427afc2f9.unit` | `internal/stele/approve_test.go` | Injected terminal input and a temporary plan prove interactive decisions. |
| Record a confirmation given in the conversation | unit | `scn.verificationstrategy.1eaf664142c0.unit` | `internal/stele/approve_test.go` | Conversation-confirmed mode is directly observable through parsed options and records. |
| Record explicit MCP approval | unit | `scn.verificationstrategy.2a32cdda489a.unit` | `internal/stele/approve_test.go` | Direct service calls isolate selected entries and provenance from transport. |
| Reject stale MCP approval atomically | unit | `scn.verificationstrategy.4988ab3ffb31.unit` | `internal/stele/approve_test.go` | A plan mutation between read and write directly proves atomic rejection. |
| Refuse silent approval | unit | `scn.verificationstrategy.4e5b236cc0c8.unit` | `internal/stele/approve_test.go` | The rule depends only on options and terminal state. |

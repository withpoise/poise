## Context

See `proposal.md` for motivation. Stele already has a deterministic link index, exact scenario runner, digest-bound execution evidence, verification-plan approval records, and a report field reserved for human review. The linked `editor-review-experience` change adds bounded excerpts and an editor-neutral review composition model, but currently exposes that model through LSP.

The MCP Apps protocol lets a tool result reference a sandboxed HTML resource and lets that resource call declared MCP tools. The same MCP server must also remain usable by clients that only understand structured tool results. ChatGPT and Codex can start local stdio servers, while a hosted web product would need a network transport, authentication, and repository authorization that this repository does not provide.

This design was first written around one public MCP Apps renderer that was both the conversational surface and the complete review. Work toward it produced a review core, MCP server direction, and a prototype renderer. This revision keeps the core and server direction, makes the snapshot phase-aware before it ships, and moves final presentation out of the public repository: a compact attention-led surface lives inside the conversation, and the complete Plan Review and Implementation Review live in a private client repository whose built renderer Stele embeds at release time.

## Goals / Non-Goals

**Goals:**

- Make one Stele-owned, phase-aware review contract usable from CLI, LSP, MCP, and later rendered adapters.
- Treat plan review as first-class: review proposal, specifications, design, tasks, and proposed verification as one revision-bound bundle, with suggestions distinct from explicit approval.
- Keep implementation review requirement-owned and scenario-evidenced, with multiple sources, short deterministic summaries, source comparison separate from execution, exact run state, and scoped human decisions.
- Order what needs attention deterministically and explain every surfaced item.
- Make every decision revision-bound, explicit, auditable, and safe under two concurrent clients.
- Keep the MCP contract structured and server-authoritative; rendered handoff is a follow-up integration.
- Keep the RC.7 contract release buildable without a renderer, registry credentials, or network access.
- Keep OpenSpec prose canonical and Stele's linkage, execution, plan approval, and human review states independent.

**Non-Goals:**

- Owning final visual presentation, layout, theming, or accessibility of the review UI in this repository; those are specified and verified in the private client repository.
- Internet-hosted review, authenticated synchronization, user management, or remote-repository authorization.
- Persisting reviews to GitHub or any other remote service, or inventing pull-request provenance.
- Project-wide requirement browsing outside a selected change or specification scope.
- A native Mac client. It lives outside this repository and is written entirely in SwiftUI; it consumes the same contract later.
- Editing specification Markdown from any review surface.
- Turning human review into a deterministic verification gate in this change.
- Replacing the VS Code custom editor or the planned `stele/review` LSP request.

## Decisions

### 1. Stele core owns the deterministic review boundary

The public repository owns, and only owns: the `ReviewSnapshotV1` contract and its canonical fixtures, the review composer, snapshot digest and staleness rules, attention ordering, the review-record store interface and its local file implementation, the shared approval and execution services, the MCP tools and server, the structured review result, and server-authoritative actions. It does not own how a snapshot looks or how a client opens a rendered full review.

The follow-up `embed-review-ui` change and the `stele-ui` repository own the web renderer for the compact MCP surface and the full Plan Review and Implementation Review, including layout, visual status language, theming, keyboard behavior, accessibility specifications, and release embedding. They depend on Stele's published contract and fixtures, never the reverse.

**Alternative considered:** keep the final renderer public, as first planned. Rejected because the product presentation evolves on a different cadence, a fullscreen MCP view cannot be the complete destination on every host, and duplicating presentation in the public core would fork from the native and editor clients.

### 2. Extract a review-domain service before adding adapters

The implementation introduces an in-process review service that accepts a repository file view, index inputs, execution evidence, review records, a phase, and a focused selection. It returns a canonical `ReviewSnapshotV1`. The CLI, LSP handler, and MCP tools adapt their transport to this service; none independently joins specs, anchors, evidence, or plan artifacts.

The service owns selection validation, deterministic ordering, aggregate states, attention items, exact run targets, excerpt availability, and snapshot digests. Disk and LSP open-document overlays remain injected file views. The MCP and CLI adapters use saved disk state.

**Alternative considered:** have MCP call `stele/review` over LSP. Rejected because LSP lifecycle and unsaved-buffer semantics belong to editors.

### 3. Make `ReviewSnapshotV1` phase-aware before it ships

`ReviewSnapshotV1` has not been released, so the phase lands in version 1 rather than as a later breaking change. Every snapshot carries `phase` (`plan` or `implementation`), `scope`, `selection`, optional `revision`, `digest`, the phase-specific body, the attention list with its total, and the server-owned actions valid for that state.

- **Plan body:** proposal, delta specifications, design, and tasks as restricted-Markdown text in canonical order, each marked present or absent, and every linkage-plan entry with scenario, level, rationale, advisory placement, and approval state. Entries without a current approval record are labelled suggestions. No excerpts, execution, or provenance beyond the revision.
- **Implementation body:** specifications, requirements, and scenarios; implementation sources owned by requirements (`@implements`); evidence sources owned by scenarios (`@verifies` against plan entries). A requirement or scenario may list several sources. Each source carries a short deterministic summary built from its location, resolved symbol, and level, never model-generated prose. A requirement also carries the ordered implementation flow authored in Stele's link index: numbered steps in numeric order, repeated-step contributors in deterministic source order, and described unnumbered contributors after numbered steps. Each contributor retains path, line, selector, and description, while the flat source list remains for compatibility and source inspection. Clients consume this order and do not reconstruct it. Execution reports the exact stored state (`passed`, `failed`, `not-run`, `cancelled`) with its run revision, separately from a source comparison that says whether the source changed since that run.
- **Provenance:** only what Stele reads locally, such as the commit revision. There are no pull-request, hosted-review, or branch-hosting fields; absent provenance is omitted.

`stele index` stays the lightweight complete-project relationship graph; the snapshot remains a separately versioned contract.

**Alternative considered:** a separate `PlanSnapshotV1`. Rejected because scope, digest, attention, decisions, and actions are shared, and one contract with a phase discriminator keeps adapters and fixtures single.

### 4. Digest and staleness cover exactly what the reviewer sees

The snapshot digest hashes canonical saved review inputs and derived state, excluding its own digest, response timestamps, and the review-record file. For the implementation phase it covers the selected specification prose, plan entries and approvals, relevant anchors and excerpts, execution state, and repository input digest. For the plan phase it covers every planning artifact's bytes and the linkage plan. The phase itself is part of the digest, so a plan-phase digest can never authorize an implementation-phase action.

Currentness of a human decision is recomputed by comparing its stored digest with a newly composed snapshot for the same phase and scope. A plan approval or evidence run therefore invalidates a displayed implementation snapshot before sign-off.

### 5. Attention is deterministic, explained, and a lens rather than a model

The composer derives attention items only from snapshot state, in fixed class order: deterministic failures (failed runs, validation errors), staleness (stale approvals, stale decisions, sources changed since run), missing linkage or evidence, pending decisions (unapproved entries, unreviewed scopes), then suggestions (proposed levels and placements). Within a class, items follow canonical scope order. Each item carries class, stable reason code, readable reason, and target scope. The snapshot carries the full list and its total; truncating to N and offering Show all is a client concern.

A scenario-focused review is the same composer restricted to one scenario and its owning requirement, so its content equals the matching part of the change snapshot. There is no separate scenario model.

**Alternative considered:** let a model rank items. Rejected for the core: semantic ranking may be added by clients later, but only after deterministic items and never reordering them.

### 6. Persist human decisions through a store interface

The review-record store interface reads and atomically writes versioned decision histories. The only implementation in this change is the local file `artifacts/review.json`, beside generated execution evidence. Each decision records phase, scope kind and ID, reviewer, UTC date, `approved` or `changes-requested`, optional note, snapshot digest, and repository revision when available. The newest current decision per phase and scope is shown; older decisions remain as history.

Only a current implementation-phase change-level approval populates `Stages.Review`. Plan-phase and narrower decisions are displayed but do not imply implementation sign-off. Review state does not change the deterministic overall verdict in this iteration. Remote stores, including GitHub, are deferred and must implement the same interface.

**Alternative considered:** store decisions in `linkage-plan.json`. Rejected because plan-entry approval answers whether proposed evidence is appropriate, while human review answers whether the plan or change is acceptable.

### 7. Share one atomic verification-plan approval service

The CLI approval logic is split into selection, validation, atomic mutation, and presentation. CLI modes preserve their behavior. The MCP approval tool calls the same mutation with explicit entry IDs, reviewer, `via: mcp-ui`, and the displayed snapshot digest. The follow-up rendered client reuses that service through the MCP action. The service rereads current state under a project mutation lock and writes all selected approvals or none. A plan-phase human `approved` decision never writes plan-entry approvals, and `changes-requested` never manufactures a rejected entry state.

### 8. Expose data, view, handoff, and mutation tools separately

The server uses the official `github.com/modelcontextprotocol/go-sdk/mcp` package for lifecycle, stdio transport, resources, tools, progress, and cancellation. The module version is pinned in `go.mod` and exercised through its matching client in integration tests.

| Tool | Purpose |
|---|---|
| `stele_list_reviews` | List active changes and current specifications with compact status per phase. |
| `stele_get_review` | Return the canonical structured snapshot for a phase and scope without UI. |
| `stele_open_review` | Return the same canonical snapshot for clients that want to present a review. |
| `stele_run_evidence` | Run exact snapshot-owned targets and return a refreshed snapshot. |
| `stele_approve_plan` | Approve explicitly named evidence entries after digest validation. |
| `stele_record_review` | Record `approved` or `changes-requested` for the selected phase and scope. |

The server is launched as `stele mcp --root <path>` and serves only that canonical root. Tool schemas do not accept an alternate root. Standard output is reserved for MCP messages, and cancellation is passed to the existing runner.

**Alternative considered:** one generic `stele_action` tool. Rejected because narrow schemas make intent, host confirmation, authorization, and audit logs easier to understand.

### 9. The contract release is structured; rendered review is a follow-up

`stele_open_review` returns the canonical structured snapshot and the server-owned actions. RC.7 does not declare a `ui://` resource, start a browser host, or construct a full-review URL. Those capabilities are added by `embed-review-ui` after `stele-ui` publishes a renderer compatible with `ReviewSnapshotV1`.

The follow-up compact surface will show the selected phase and scope, the four independent states, progress, the leading attention items with reasons and "N of M" disclosure, safe narrow actions (run a scenario, approve named entries, record a decision), and a prominent Open full review action. Its contract is defined in `embed-review-ui`; RC.7 guarantees the structured data and mutation tools.

### 10. Rendered full review is a follow-up boundary

The renderer integration will add `stele_open_full_review` with phase, scope, selection, and expected digest. Its server-owned target and any loopback host will be specified and implemented by `embed-review-ui`; renderer code will never construct repository, pull-request, or local URLs.

A browser opens the target directly. An editor host opens the same server-returned target in a webview; how the VS Code extension discovers and hosts it belongs to `editor-review-experience`. Internet-hosted review and authenticated synchronization are deferred and would add new target kinds without changing the action contract.

**Alternative considered:** a fullscreen MCP Apps view as the full review. Rejected because display-mode support varies by host and the full review needs room and navigation a conversational frame cannot guarantee. **Alternative considered:** let the renderer build a `file://` or repository URL. Rejected because it leaks paths, bypasses digest validation, and cannot preserve server-owned context.

### 11. Publish canonical fixtures for clients

Stele publishes canonical plan-phase and implementation-phase snapshot fixtures generated by the real composer from committed fixture projects under `fixtures/review-snapshot/v1/`; the implementation fixture includes a multi-file ordered flow with repeated and unnumbered contributors. The fixtures are committed in this repository and included in the public `stele-spec` package so `stele-ui` can pin the contract by Stele version.

The follow-up renderer integration will pin an exact `@stele/review-ui` release, verify its manifest and file digests, and embed it only in release artifacts. RC.7 does not require that package and does not advertise rendered UI metadata.

**Alternative considered:** download the renderer at runtime. Rejected because it requires network access, weakens integrity, and breaks offline use.

### 12. Delete the prototype renderer from open Stele

The prototype MCP Apps renderer written for the first plan is deleted from open Stele together with its HTML, CSS, TypeScript, browser build and development scripts, presentation dependencies, DOM fixtures, and presentation tests. Its bridge learnings move into `stele-ui`. The public repository keeps only the fixture projects, generated canonical snapshots, and snapshot generator. Renderer pin verification, embedding, and presentation-level scenarios are specified and proved by the follow-up `embed-review-ui` change.

### 13. Keep adapter reuse at the contract boundary

The VS Code extension, native Mac client, and web renderer share `ReviewSnapshotV1`, action meanings, status and attention vocabulary, Markdown restrictions, and the canonical fixtures. Their host adapters remain separate.

### 14. Evidence proves the contract; the UI change proves presentation

Protocol, service, and action behavior are proved below the UI in this change. Rendered end-to-end evidence, renderer compatibility, offline packaging, and any real-host recording belong to `embed-review-ui` and run after `stele-ui` publishes a compatible renderer.

## Risks / Trade-offs

- **[Open-source contributors cannot build the production UI]** → Keep all review behavior in structured tools, test degradation in public CI, and make the renderer pin and fixtures public so incompatibilities surface in review.
- **[Private package and core drift]** → Pin exact versions and supported snapshot versions, fail builds on mismatch, and share one canonical fixture corpus.
- **[A local HTTP endpoint widens attack surface]** → Loopback only, lazy start, per-process token, `Host`/`Origin` checks, root containment, and the same digest-guarded services as MCP.
- **[A stale interface could approve the wrong revision or phase]** → Digests include the phase; every mutation and handoff validates the digest under one project lock.
- **[Rendered repository text could escape the sandbox or leak data]** → Restricted Markdown, text-only excerpts, no-network CSP, bounded excerpts, and no file outside the configured root.
- **[Attention ordering could hide what matters]** → Fixed deterministic class order, reasons on every item, and total counts so clients can show all.
- **[Plan approval, plan-phase sign-off, and implementation sign-off may confuse reviewers]** → Distinct states and actions; none updates another.
- **[Human-review history could grow indefinitely]** → Versioned append-only record with compaction reserved for a later migration.

## Migration Plan

1. Land `editor-review-experience` composition primitives or move them into the shared review package without changing the planned LSP response.
2. Reconcile the existing review core with the phase-aware `ReviewSnapshotV1`, add plan-phase composition, provenance limits, source comparison, and attention, and regenerate canonical fixtures.
3. Carry the link index's ordered implementation flow into implementation snapshots without making clients infer order.
4. Add the review-record store with phase, the CLI `--phase` option, and report integration.
5. Refactor CLI plan approval and evidence execution into shared atomic services, preserving current CLI fixtures byte-for-byte where specified.
6. Add the MCP stdio adapter and structured tools over the local endpoint.
7. Delete the prototype renderer and its browser implementation from open Stele; keep RC.7 independent of any renderer package.
8. Publish RC.7 with the canonical fixture corpus and structured MCP contract.
9. Implement `embed-review-ui` after `stele-ui` publishes a compatible renderer, including pinning, embedding, compatibility, offline, and rendered journeys.

Rollback removes the `review` and `mcp` commands and ignores `artifacts/review.json`; existing linkage plans, execution evidence, LSP, and CLI behavior remain readable.

## Resolved Decisions

- `--phase` defaults to `implementation`; lifecycle inference is deferred.
- Canonical fixtures live under `fixtures/review-snapshot/v1/`, are committed in open Stele, and ship in the public `stele-spec` package so `stele-ui` can pin them by Stele version.
- `stele-ui` owns the VS Code webview host entry and visual presentation. Open Stele owns the shared review contract, LSP and MCP adapters, and actions.

## Verification Plan

Proposed, awaiting approval. Every requirement and scenario receives its `Verification-ID` from `stele ids --change mcp-review-interface`, and every row below has a matching `linkage-plan.json` entry. Renderer-dependent scenarios are specified in the follow-up `embed-review-ui` change.

| Scenario | Level | Evidence ID | Advisory placement | Why this is the lowest convincing level |
|---|---|---|---|---|
| Review a scenario with its evidence | unit | `scn.reviewservice.7011d5e54483.unit` | `internal/stele/review_test.go` | The composer is deterministic in-process joining; a rich fixture directly proves every field. |
| Review an entire change | unit | `scn.reviewservice.cea247479790.unit` | `internal/stele/review_test.go` | Aggregation and state separation are pure review-model rules. |
| Preserve an ordered implementation flow | unit | `scn.reviewservice.b4ecec656e30.unit` | `internal/stele/review_test.go` | The composer receives an already ordered link index; a multi-file fixture directly proves that it preserves steps, repeated contributors, descriptions, and the compatibility list. |
| Keep snapshot output deterministic | unit | `scn.reviewservice.486326f92e9b.unit` | `internal/stele/review_test.go` | Repeating identical inputs directly proves canonical bytes and digest stability. |
| Carry only repository provenance | unit | `scn.reviewservice.7d8d325fce31.unit` | `internal/stele/review_test.go` | Provenance is copied from injected repository state, so an in-process fixture without a pull request proves nothing is invented. |
| Compare sources separately from execution | unit | `scn.reviewservice.e32a76a85bf4.unit` | `internal/stele/review_test.go` | Stored evidence and a changed source file in a temporary repository directly prove the two states stay separate. |
| Review a change plan as one bundle | unit | `scn.reviewservice.3e95ea8226fb.unit` | `internal/stele/review_plan_test.go` | Plan composition reads artifacts from an injected file view; per-artifact mutations prove content, order, and digest. |
| Keep suggestions distinct from plan approval | unit | `scn.reviewservice.e3029424031e.unit` | `internal/stele/review_record_test.go` | Recording a plan-phase decision and asserting unchanged plan bytes and implementation state needs no transport. |
| Surface deterministic problems before suggestions | unit | `scn.reviewservice.3b2dcf7e7db2.unit` | `internal/stele/review_attention_test.go` | Attention ordering is a pure function of snapshot state. |
| Focus a scenario through the same model | unit | `scn.reviewservice.20b779e4468f.unit` | `internal/stele/review_attention_test.go` | Comparing a focused snapshot with the matching part of the change snapshot is an in-process equality check. |
| Print a focused review snapshot | e2e | `scn.reviewservice.efb2f357ed0c.e2e` | `tests/cli.test.mts` | The installed command, arguments, stdout, and exit code form the user-facing contract. |
| Reject an invalid review selection | e2e | `scn.reviewservice.9d4e8e9e51da.e2e` | `tests/cli.test.mts` | The contract includes the installed executable's diagnostic and exit status. |
| Approve the current change snapshot | unit | `scn.reviewservice.ca2ce4c5180c.unit` | `internal/stele/review_record_test.go` | A temporary repository proves persistence, refresh, and report projection directly. |
| Reject a stale decision | unit | `scn.reviewservice.359322ee3081.unit` | `internal/stele/review_record_test.go` | Optimistic concurrency belongs to the review service and needs no transport. |
| Request changes on a scenario | unit | `scn.reviewservice.c2aca226a7c3.unit` | `internal/stele/review_record_test.go` | Scoping and verdict independence are deterministic state rules. |
| Mark an approval stale after inputs change | unit | `scn.reviewservice.8edfa7db35c4.unit` | `internal/stele/review_record_test.go` | Table-driven input changes exhaustively prove stale calculation. |
| Inspect a project without rendering UI | integration | `scn.mcpreview.b0a2b22b2bf3.integration` | `internal/stele/mcp_server_test.go` | A real MCP exchange proves initialization, schemas, and structured results together. |
| Reject access outside the configured project | unit | `scn.mcpreview.115edbb2130e.unit` | `internal/stele/mcp_tools_test.go` | Injected file access exhaustively proves containment at the owning boundary. |
| Keep protocol output framed | integration | `scn.mcpreview.263fea079ca4.integration` | `internal/stele/mcp_server_test.go` | Protocol and log streams must be exercised together. |
| Remain useful in a client without Apps support | integration | `scn.mcpreview.8ffc69d75a41.integration` | `internal/stele/mcp_server_test.go` | A non-Apps MCP client directly proves the structured fallback. |
| Approve selected plan entries explicitly | integration | `scn.mcpreview.a600bdb6097f.integration` | `internal/stele/mcp_tools_test.go` | The MCP adapter, approval service, and real plan file must work together. |
| Keep plan approval separate from human sign-off | unit | `scn.mcpreview.98143b94daa2.unit` | `internal/stele/mcp_tools_test.go` | This is a returned-state invariant with no outside dependency. |
| Request changes without approving the plan | integration | `scn.mcpreview.10395bd2b780.integration` | `internal/stele/mcp_tools_test.go` | The tool must write a review record while leaving the real plan untouched. |
| Refuse a stale UI action | integration | `scn.mcpreview.cc87184ed9de.integration` | `internal/stele/mcp_tools_test.go` | Two tool calls against one project prove conflict handling and no-write behavior. |
| Cancel an evidence run | integration | `scn.mcpreview.8dca64f10272.integration` | `internal/stele/mcp_run_test.go` | Cancellation must reach a real child process and evidence-file boundary. |
| Degrade to structured review without a renderer | integration | `scn.mcpreview.f84c1dd59d4a.integration` | `internal/stele/mcp_server_test.go` | A real MCP client against a server built without a renderer proves the fallback metadata and tool behavior. |
| Report unapproved entries | unit | `scn.verificationstrategy.7efc234ae03e.unit` | `internal/stele/approve_test.go` | Existing in-process plan validation fully proves the diagnostic. |
| Report entries changed since approval | unit | `scn.verificationstrategy.9f94fdeabd16.unit` | `internal/stele/approve_test.go` | Digest currentness and whitespace normalization are pure rules. |
| Approve entries from the command line | unit | `scn.verificationstrategy.122427afc2f9.unit` | `internal/stele/approve_test.go` | Injected terminal input and a temporary plan prove interactive decisions. |
| Approve entries through the installed CLI workflow | e2e | `scn.verificationstrategy.122427afc2f9.e2e` | `tests/cli.test.mts` | The installed command must persist approval that a later validation run honors; the in-process unit test cannot prove the CLI boundary. |
| Record a confirmation given in the conversation | unit | `scn.verificationstrategy.1eaf664142c0.unit` | `internal/stele/approve_test.go` | Conversation-confirmed mode is directly observable through parsed options and records. |
| Record explicit MCP approval | unit | `scn.verificationstrategy.2a32cdda489a.unit` | `internal/stele/approve_test.go` | Direct service calls isolate selected entries and provenance from transport. |
| Reject stale MCP approval atomically | unit | `scn.verificationstrategy.4988ab3ffb31.unit` | `internal/stele/approve_test.go` | A plan mutation between read and write directly proves atomic rejection. |
| Refuse silent approval | unit | `scn.verificationstrategy.4e5b236cc0c8.unit` | `internal/stele/approve_test.go` | The rule depends only on options and terminal state. |

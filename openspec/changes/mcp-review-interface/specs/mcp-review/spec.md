<!-- stele: spec v1 -->
## Purpose

Expose Stele review, execution, and explicit human decisions to conversational hosts through MCP tools and a compact, attention-led MCP Apps surface that hands off to a full local review, while the local Stele process remains authoritative.

## ADDED Requirements

### Requirement: Serve narrow Stele tools over local MCP
Verification-ID: req.mcpreview.a0f2b658f3db

`stele mcp` SHALL run an MCP server over standard input and output for one explicitly configured project root. It SHALL expose tools to list reviewable scopes, get canonical review data for a phase and scope, open the compact interactive review surface, open the full review, run exact evidence targets, approve selected verification-plan entries, and record a human review decision. Data tools SHALL remain useful to clients that do not render UI resources. Protocol output SHALL contain only MCP messages, and logs SHALL use standard error.

#### Scenario: Inspect a project without rendering UI
Verification-ID: scn.mcpreview.b0a2b22b2bf3
- **WHEN** an MCP client initializes the local server, lists its tools, then requests review data for a scenario
- **THEN** it receives stable tool schemas and the canonical structured snapshot without needing to load the interactive resource

#### Scenario: Reject access outside the configured project
Verification-ID: scn.mcpreview.115edbb2130e
- **WHEN** a tool call supplies another root, an outside-root path, or an identity outside the selected scope
- **THEN** the server rejects the call before reading, executing, or writing outside the configured project

#### Scenario: Keep protocol output framed
Verification-ID: scn.mcpreview.263fea079ca4
- **WHEN** a tool emits progress or encounters a diagnostic
- **THEN** standard output remains valid MCP protocol traffic and human-readable logs appear only on standard error

### Requirement: Render a compact attention-led MCP Apps surface
Verification-ID: req.mcpreview.f38699b957ad

Opening a review SHALL return the canonical snapshot as structured tool content and, when Stele embeds a verified renderer, reference its `text/html;profile=mcp-app` resource through the MCP Apps metadata contract. The surface SHALL initialize through the MCP Apps bridge, render from tool results, call declared Stele tools for actions, and re-render from the authoritative snapshot each action returns. It SHALL NOT require ChatGPT-specific globals, though it MAY use documented compatibility aliases when available.

The surface SHALL be compact and led by the snapshot's attention list. It SHALL show the selected phase and scope; independent plan, linkage, execution, and human review states; progress; the leading attention items with their reasons and a shown-of-total count with a way to show all; only the narrow actions the snapshot offers; and a prominent Open full review action. The compact surface is not the complete review destination: a host's fullscreen display mode MAY be used but SHALL NOT be required, and complete plan and implementation review happen in the full review.

#### Scenario: Open an interactive review
Verification-ID: scn.mcpreview.b848e5375a77
- **WHEN** an MCP Apps-capable host calls the review-opening tool for a change
- **THEN** it renders the embedded compact surface from the returned snapshot with the selected phase and scope, independent status groups, the leading attention items with a shown-of-total count, actions appropriate to the current state, and an Open full review action

#### Scenario: Run evidence from the interface
Verification-ID: scn.mcpreview.345c7a257004
- **WHEN** the reviewer chooses Run scenario in the rendered interface
- **THEN** the interface calls the declared execution tool with the snapshot's exact targets, shows progress when the host supports it, and replaces its state with the refreshed snapshot returned by the server

#### Scenario: Remain useful in a client without Apps support
Verification-ID: scn.mcpreview.8ffc69d75a41
- **WHEN** a client can call MCP tools but cannot render the UI resource
- **THEN** it can inspect the same structured review data and invoke every allowed action through the data and mutation tools

### Requirement: Guard every MCP mutation with explicit intent and current state
Verification-ID: req.mcpreview.2169075054ac

Mutation tools SHALL use narrow schemas and require the phase, selected scope, exact target or entry IDs, expected snapshot digest, and reviewer identity for human decisions. A verification-plan approval call SHALL name every entry being approved and SHALL record `via: mcp-ui`; it SHALL never infer approval from opening a review, running evidence, or recording a human decision in either phase. A request-changes action SHALL record a human review decision and SHALL leave plan entries unapproved. Mutations SHALL fail atomically on a stale digest, unknown target, invalid reviewer, or unauthorized scope, then return enough current state for the client to refresh.

Only one evidence run SHALL execute in a project at a time. Cancellation SHALL stop the active test process tree, start no later batch, and write no partial evidence, matching the existing Stele execution contract.

#### Scenario: Approve selected plan entries explicitly
Verification-ID: scn.mcpreview.a600bdb6097f
- **WHEN** the reviewer selects two pending evidence entries, confirms approval, and the interface calls the approval tool with their IDs and the current digest
- **THEN** only those entries receive current approval records with `via: mcp-ui`, and the returned snapshot reflects their new state

#### Scenario: Keep plan approval separate from human sign-off
Verification-ID: scn.mcpreview.98143b94daa2
- **WHEN** a reviewer approves the verification plan but has not approved the change review
- **THEN** the refreshed snapshot shows the selected plan entries approved and the human review state still not reviewed

#### Scenario: Request changes without approving the plan
Verification-ID: scn.mcpreview.10395bd2b780
- **WHEN** the reviewer chooses Request changes with a note while plan entries are pending
- **THEN** Stele records the human `changes-requested` decision and leaves every pending plan entry unapproved

#### Scenario: Refuse a stale UI action
Verification-ID: scn.mcpreview.cc87184ed9de
- **WHEN** two clients display the same snapshot and one mutates the project before the other submits an action
- **THEN** the second action changes nothing, returns a stale-snapshot conflict, and provides the current digest for refresh

#### Scenario: Cancel an evidence run
Verification-ID: scn.mcpreview.8dca64f10272
- **WHEN** the host cancels an MCP evidence call while a test batch is running
- **THEN** Stele stops that process tree, starts no later batch, writes no execution evidence, and returns a cancelled result

### Requirement: Open the full review through a server-owned action
Verification-ID: req.mcpreview.934577649ea6

Every snapshot SHALL offer an Open full review action owned by the server. Invoking it through its MCP tool SHALL validate the expected snapshot digest and return a target constructed by the server that preserves the phase, scope, focused selection, repository revision, and snapshot digest. Renderer code SHALL NOT construct repository, pull-request, or local URLs; it SHALL open only targets the server returns.

The only target in this change is a local full review served by the running `stele mcp` process on the loopback interface, which a browser or an editor webview can open. It SHALL require an unguessable per-process token, reject requests from other hosts and origins, serve the embedded renderer, and route every action through the same guarded review, execution, and approval services as the MCP tools. When the snapshot is stale, the action SHALL return a conflict with the current digest and no target.

#### Scenario: Open the full review with its context
Verification-ID: scn.mcpreview.0f542a974775
- **WHEN** a reviewer focused on one scenario of a change's plan review chooses Open full review
- **THEN** the server returns a loopback target, and loading it yields a full review for the same phase, scope, focused scenario, revision, and snapshot digest

#### Scenario: Refuse a stale full-review request
Verification-ID: scn.mcpreview.86bfd0f14cdb
- **WHEN** the project changes after the compact surface's snapshot was composed and the reviewer then chooses Open full review
- **THEN** the server returns a stale-snapshot conflict with the current digest and no target

#### Scenario: Reject unauthorized local review requests
Verification-ID: scn.mcpreview.b20631628495
- **WHEN** a request reaches the local full review without the process token, with a foreign host or origin, or from a non-loopback address
- **THEN** Stele rejects it before reading project data or performing any action

### Requirement: Serve only a verified embedded renderer
Verification-ID: req.mcpreview.1b27d18e09f9

A Stele release build SHALL embed the review renderer from one exact version of its renderer package, together with a manifest naming that package version, the digest of every embedded file, and the review snapshot versions the renderer supports. The build SHALL fail when the embedded files do not match the manifest or when the renderer does not support the snapshot version Stele emits. Installed Stele SHALL serve the MCP Apps resource and the local full review from the embedded files without npm, network access, or access to the renderer's source repository.

Stele SHALL publish canonical plan-phase and implementation-phase snapshot fixtures, and release verification SHALL render each fixture with the embedded renderer. A build without an embedded renderer SHALL advertise no UI resource, SHALL answer Open full review with an unavailable result, and SHALL keep every data and mutation tool working.

#### Scenario: Serve the embedded renderer offline
Verification-ID: scn.mcpreview.4c97750e21ee
- **WHEN** installed Stele with no network or npm access opens a compact review and then the full review
- **THEN** both load from embedded files whose digests match the manifest

#### Scenario: Refuse an incompatible renderer bundle
Verification-ID: scn.mcpreview.c3445d2f415a
- **WHEN** a renderer bundle's files do not match its manifest digests, or its manifest does not list the snapshot version Stele emits
- **THEN** the build fails, names the mismatch, and produces no executable

#### Scenario: Render every canonical fixture
Verification-ID: scn.mcpreview.56220f85d117
- **WHEN** release verification runs against the embedded renderer
- **THEN** every canonical plan-phase and implementation-phase fixture renders in both the compact surface and the full review, showing its phase, scope, states, attention items, and offered actions

#### Scenario: Degrade to structured review without a renderer
Verification-ID: scn.mcpreview.f84c1dd59d4a
- **WHEN** Stele is built without an embedded renderer and an MCP client opens a review and requests the full review
- **THEN** the review result advertises no UI resource, Open full review returns an unavailable result, and every data and mutation tool still works

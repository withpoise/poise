<!-- stele: spec v1 -->
# mcp-review Specification

## Purpose

Expose Stele review, execution, and explicit human decisions to conversational hosts through local MCP tools while the local Stele process remains authoritative. Rendered MCP Apps and full-review presentation are specified by the follow-up `embed-review-ui` change.

## Requirements

### Requirement: Serve narrow Stele tools over local MCP
Verification-ID: req.mcpreview.a0f2b658f3db

`stele mcp` SHALL run an MCP server over standard input and output for one explicitly configured project root. It SHALL expose tools to list reviewable scopes, get canonical review data for a phase and scope, open the same structured review data, run exact evidence targets, approve selected verification-plan entries, and record a human review decision. Data tools SHALL remain useful to clients that do not render UI resources. Protocol output SHALL contain only MCP messages, and logs SHALL use standard error.

#### Scenario: Inspect a project without rendering UI
Verification-ID: scn.mcpreview.b0a2b22b2bf3
- **WHEN** an MCP client initializes the local server, lists its tools, then requests review data for a scenario
- **THEN** it receives stable tool schemas and the canonical structured snapshot without needing to load an interactive resource

#### Scenario: Reject access outside the configured project
Verification-ID: scn.mcpreview.115edbb2130e
- **WHEN** a tool call supplies another root, an outside-root path, or an identity outside the selected scope
- **THEN** the server rejects the call before reading, executing, or writing outside the configured project

#### Scenario: Keep protocol output framed
Verification-ID: scn.mcpreview.263fea079ca4
- **WHEN** a tool emits progress or encounters a diagnostic
- **THEN** standard output remains valid MCP protocol traffic and human-readable logs appear only on standard error

#### Scenario: Remain useful in a client without Apps support
Verification-ID: scn.mcpreview.8ffc69d75a41
- **WHEN** a client can call MCP tools but cannot render a UI resource
- **THEN** it can inspect the same structured review data and invoke every allowed action through the data and mutation tools

### Requirement: Keep product presentation out of open Stele
Verification-ID: req.mcpreview.b7f336f20b8c

The public source tree and packed source distribution SHALL contain the versioned review contract, canonical fixtures, and MCP services but SHALL NOT contain product renderer source, styling, browser build pipelines, presentation dependencies, or presentation tests. Those belong in `stele-ui`.

#### Scenario: Exclude product presentation from open Stele
Verification-ID: scn.mcpreview.b7f336f20b8c
- **WHEN** the public source tree and packed source distribution are inspected
- **THEN** they contain no product renderer source, styling, browser build pipeline, presentation dependency, or presentation test

### Requirement: Guard every MCP mutation with explicit intent and current state
Verification-ID: req.mcpreview.2169075054ac

Mutation tools SHALL use narrow schemas and require the phase, selected scope, exact target or entry IDs, expected snapshot digest, and reviewer identity for human decisions. A verification-plan approval call SHALL name every entry being approved and SHALL record `via: mcp-ui`; it SHALL never infer approval from opening a review or recording a human decision in either phase. A request-changes action SHALL record a human review decision and SHALL leave plan entries unapproved. Mutations SHALL fail atomically on a stale digest, unknown target, invalid reviewer, or unauthorized scope, then return enough current state for the client to refresh.

Only one evidence run SHALL execute in a project at a time. Cancellation SHALL stop the active test process tree, start no later batch, and write no partial evidence, matching the existing Stele execution contract.

#### Scenario: Approve selected plan entries explicitly
Verification-ID: scn.mcpreview.a600bdb6097f
- **WHEN** a reviewer selects two pending evidence entries, confirms approval, and the interface calls the approval tool with their IDs and the current digest
- **THEN** only those entries receive current approval records with `via: mcp-ui`, and the returned snapshot reflects their new state

#### Scenario: Keep plan approval separate from human sign-off
Verification-ID: scn.mcpreview.98143b94daa2
- **WHEN** a reviewer approves the verification plan but has not approved the change review
- **THEN** the refreshed snapshot shows the selected plan entries approved and the human review state still not reviewed

#### Scenario: Request changes without approving the plan
Verification-ID: scn.mcpreview.10395bd2b780
- **WHEN** the reviewer records a human `changes-requested` decision while plan entries are pending
- **THEN** Stele leaves every pending plan entry unapproved

#### Scenario: Refuse a stale UI action
Verification-ID: scn.mcpreview.cc87184ed9de
- **WHEN** two clients display the same snapshot and one mutates the project before the other submits an action
- **THEN** the second action changes nothing, returns a stale-snapshot conflict, and provides the current digest for refresh

#### Scenario: Cancel an evidence run
Verification-ID: scn.mcpreview.8dca64f10272
- **WHEN** the host cancels an MCP evidence call while a test batch is running
- **THEN** Stele stops that process tree, starts no later batch, writes no execution evidence, and returns a cancelled result

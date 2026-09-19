<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Offer run actions, status, and summaries as CodeLens
Verification-ID: req.languageserver.a798154d936e
The server SHALL provide scope-specific CodeLens run actions. A specification title with runnable scenarios SHALL show "Run all scenarios" targeting that specification path. A requirement heading with planned evidence or test anchors SHALL show "Run requirement" targeting its requirement ID. A scenario heading with planned evidence or test anchors SHALL show "Run scenario" targeting its scenario ID. A requirement or scenario SHALL show one additional action per evidence level only when more than one distinct level is present. Each test anchor SHALL show "Run test" targeting its own evidence entry. Requirement and scenario headings SHALL retain their status summaries, and code and test anchors SHALL retain a shortened summary of the linked behavior. Every action SHALL be a command the server itself executes, and every run action's arguments SHALL be positional targets accepted by `stele test`. When the client can show documents, a summary action SHALL ask the client to show the heading; otherwise it SHALL show the card as a message.

#### Scenario: Show one specification-level run action
Verification-ID: scn.languageserver.ab6b352f21da
- **WHEN** a specification contains several runnable scenarios
- **THEN** its specification title shows "Run all scenarios" targeting the specification path, and none of its scenario headings says "Run all"

#### Scenario: Name requirement and scenario actions by scope
Verification-ID: scn.languageserver.d6ed56e3f800
- **WHEN** a requirement and one of its scenarios both have planned evidence
- **THEN** the requirement heading shows "Run requirement" targeting the requirement ID and the scenario heading shows "Run scenario" targeting the scenario ID

#### Scenario: Show distinct evidence-level actions
Verification-ID: scn.languageserver.a6a59070dc60
- **WHEN** one scenario has only unit evidence and another has unit and e2e evidence
- **THEN** the first shows no level action, while the second additionally shows "Run unit" and "Run e2e"

#### Scenario: Show run actions and status on a scenario
Verification-ID: scn.languageserver.f584d3ec6c44
- **WHEN** a scenario has unit evidence that passed and e2e evidence that failed, both current
- **THEN** its heading shows "Run scenario", "Run unit", "Run e2e", and the status `unit ✓ · e2e ✗`

#### Scenario: Summarize a requirement
Verification-ID: scn.languageserver.f1cf94d0c1d6
- **WHEN** a requirement has two scenarios, one passed and one never run
- **THEN** its heading shows "Run requirement" with the requirement ID as target and a status that shows one scenario passed and one not run, combined as not run

#### Scenario: Run one evidence entry from a test
Verification-ID: scn.languageserver.cdca0ea9f34c
- **WHEN** a test is anchored with `@verifies scn.….unit`
- **THEN** the anchor line shows "Run test" whose target is `scn.….unit`

#### Scenario: Summarize the linked scenario above a test
Verification-ID: scn.languageserver.28e44f61a51f
- **WHEN** a test is anchored with `@verifies scn.….unit` for a scenario whose steps are a long `WHEN`, a `THEN`, and an `AND`
- **THEN** the anchor line shows a lens with the scenario title and the `WHEN` and `THEN` steps, shortened to the fixed length with an ellipsis and without the `AND` step

#### Scenario: Show the specification from a summary lens
Verification-ID: scn.languageserver.53ed0e506ce6
- **WHEN** the client executes a summary lens's action, once in a session whose client declares support for showing documents and once in a session whose client does not
- **THEN** the first session asks the client to show the scenario heading in its `spec.md`, and the second shows a message with the plain-text card

## ADDED Requirements

### Requirement: Provide structured review details
Verification-ID: req.languageserver.b376e606c553
The server SHALL advertise and answer a versioned `stele/review` request for a requirement or scenario ID and an optional scope. The response SHALL present titles and specification prose separately from stable IDs, include the source location and combined linkage, approval, and execution status, and list the applicable requirement implementations and scenario evidence in deterministic order. Each implementation and test location SHALL include its selector and a bounded source excerpt when current readable text is available. Each evidence item SHALL include its server-owned run targets. Missing, unresolved, unreadable, binary, outside-root, and truncated source SHALL remain visible with an explicit availability state instead of causing the request to fail. A request with a scope SHALL return only that scope; without one it SHALL return every matching scope in normal scope order.

Implementation excerpts for a scenario SHALL be identified as implementations of its parent requirement. An excerpt SHALL omit the anchor comment, identify its language and one-based source range, contain no more than 24 lines, and say when it was truncated. Excerpts SHALL use the open-document snapshot, including unsaved edits, while execution status remains based on saved inputs; the response SHALL identify modified documents. `stele/index` SHALL retain its existing response contract.

#### Scenario: Review a scenario with implementation and test excerpts
Verification-ID: scn.languageserver.b5ae66687039
- **WHEN** a scenario's parent requirement has an implementation anchor and the scenario has a test anchor with current readable source
- **THEN** the response contains the requirement and scenario titles, scenario steps, status, a labelled requirement implementation excerpt, the evidence state, its exact run targets, and the test excerpt, while stable IDs remain structured metadata

#### Scenario: Review a requirement and its scenarios
Verification-ID: scn.languageserver.9be4258f646a
- **WHEN** review is requested for a requirement with multiple scenarios
- **THEN** the response contains the requirement prose and implementation excerpts followed by every scenario and its evidence in specification order

#### Scenario: Keep unavailable and planned evidence visible
Verification-ID: scn.languageserver.6e31d85d6a25
- **WHEN** review includes an unresolved implementation anchor, a source location outside the project, and planned evidence without a test anchor
- **THEN** each item remains in the response with its location or placement and an explicit unavailable or planned state, without exposing outside-project content

#### Scenario: Bound long source excerpts
Verification-ID: scn.languageserver.48d29dc24c00
- **WHEN** a linked implementation or test spans more than 24 lines
- **THEN** its excerpt contains at most 24 lines, identifies the returned range, and is marked truncated

#### Scenario: Reflect an unsaved source edit
Verification-ID: scn.languageserver.a058f797d6ca
- **WHEN** a linked implementation or test is edited in an open document without saving
- **THEN** review shows the unsaved excerpt, marks that document modified, and retains the execution state computed from saved inputs

#### Scenario: Distinguish matching scopes
Verification-ID: scn.languageserver.0a6e740505d6
- **WHEN** an ID is declared in current specifications and an active change
- **THEN** a request naming one scope returns only that scope, while a request without scope returns both in deterministic scope order

#### Scenario: Serve the review contract from the installed executable
Verification-ID: scn.languageserver.0a5b6f9bfc74
- **WHEN** a client initializes a packaged `stele lsp` process and requests review schema version 1
- **THEN** initialization advertises `stele/review` and the process returns a schema-version-1 response without changing the `stele/index` response for the same project

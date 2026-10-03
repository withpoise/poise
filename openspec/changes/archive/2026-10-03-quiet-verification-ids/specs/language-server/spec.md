<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Report Stele findings as diagnostics
Verification-ID: req.languageserver.c4e7f3210359
The server SHALL publish, for every file that has a problem, the findings that `stele verify` reports for each served scope, with the same code and severity, at their location or, without one, at the heading of the identity they name. The current specifications SHALL be checked at the implementation stage, and an active change at the implementation stage once its linkage plan has an approved entry and at the proposal stage before that. `PLAN_UNAPPROVED` SHALL NOT be published. The server SHALL also publish `EXECUTION_FAILED` warnings for failed last outcomes and `EXECUTION_STALE` information for stale ones, on the scenario heading and on the test anchor. Every diagnostic's message SHALL contain the finding's own message, the meaning and the fix step from the diagnostic catalogue that the terminal report uses, with the fix naming the finding's scope. A finding that several scopes report at the same place SHALL be published once. When a problem is fixed, its diagnostic SHALL be cleared.

#### Scenario: Flag an unknown ID in an anchor
Verification-ID: scn.languageserver.e6a664740343
- **WHEN** a source file contains `// @implements req.todo.000000000000` and no specification declares that ID
- **THEN** that line has an error diagnostic with the code `stele verify` reports for an undeclared anchor

#### Scenario: Flag approved evidence without a test
Verification-ID: scn.languageserver.e33a998bdf85
- **WHEN** a scenario's e2e evidence entry is approved and no test carries `@verifies` for it
- **THEN** the scenario heading has a `LINK_EVIDENCE_MISSING` diagnostic with the severity `stele verify` reports, naming the missing evidence ID

#### Scenario: Flag stale results
Verification-ID: scn.languageserver.72a3e3ef9ecb
- **WHEN** a scenario's stored outcome was recorded before one of the verified inputs changed
- **THEN** the scenario heading and its test anchor have an informational diagnostic that says the result is stale

#### Scenario: Clear a fixed problem
Verification-ID: scn.languageserver.106cfbc87c5b
- **WHEN** the unknown ID in an anchor is corrected to a declared ID
- **THEN** the diagnostic on that line is removed

#### Scenario: Explain a finding with the diagnostic catalogue
Verification-ID: scn.languageserver.3efdcf7c5cf2
- **WHEN** an active change has approved evidence without a test anchor
- **THEN** the diagnostic's message contains the finding's message, the catalogue's meaning for `LINK_EVIDENCE_MISSING`, and its fix step, and the fix names `--change` with the change ID

#### Scenario: Show annotation problems in a specification
Verification-ID: scn.languageserver.2d35637c302f
- **WHEN** one delta spec of an active change has no Stele annotation and another starts with `<!-- stele: spec v3 -->`, in a project without an `unannotatedSpecs` policy
- **THEN** the first file has a `SPEC_ANNOTATION_MISSING` warning on line 1 whose fix names `stele annotate --change` with the change ID, and the second has a `SPEC_ANNOTATION_UNSUPPORTED` error on line 1

#### Scenario: Flag a test anchored to removed behavior
Verification-ID: scn.languageserver.8431050348d1
- **WHEN** an active change with an approved plan entry removes a requirement, and a test still carries `@verifies` for one of that requirement's scenarios
- **THEN** the anchor line has a `LINK_REMOVED_BEHAVIOR_ANCHORED` error

#### Scenario: Check a change in planning at the proposal stage
Verification-ID: scn.languageserver.5df656e62280
- **WHEN** an active change has requirements without code anchors and a linkage plan with no approved entry, and then one entry is approved
- **THEN** before the approval neither `LINK_CODE_MISSING` nor `PLAN_UNAPPROVED` is published for the change, and after it the requirement headings have `LINK_CODE_MISSING` diagnostics and still no `PLAN_UNAPPROVED`

### Requirement: Add the Stele annotation from the editor
Verification-ID: req.languageserver.c37c196d0a2e
The server SHALL offer a quick fix named "Add Stele annotation" for every `SPEC_ANNOTATION_MISSING` diagnostic of an open specification file. Its edit SHALL produce exactly the bytes that `stele annotate` writes for the same content: the annotation that `stele annotate` inserts for the file, with the version it chooses, inserted as the first line, after a byte order mark if there is one, ended with the file's first line ending, or with a line feed when the file has none. It SHALL be the preferred fix and name the diagnostic it resolves. The server SHALL NOT offer it for a file with a malformed, unsupported, or misplaced annotation. When the client cannot receive code action literals, the server SHALL offer the same fix as a command that applies the edit through the client.

#### Scenario: Offer the annotation quick fix
Verification-ID: scn.languageserver.4edc5f1a06b4
- **WHEN** code actions are requested for line 1 of an open delta spec that has no annotation
- **THEN** the result contains one preferred quick fix "Add Stele annotation" linked to the `SPEC_ANNOTATION_MISSING` diagnostic, whose edit inserts the annotation at the start of the file

#### Scenario: Write the same bytes as stele annotate
Verification-ID: scn.languageserver.fe68c635aa85
- **WHEN** the quick fix's edit is applied to a specification with CRLF line endings and no final newline, and to one that starts with a byte order mark
- **THEN** each result is byte-for-byte what `stele annotate` writes for the same file

#### Scenario: Leave broken annotations to a person
Verification-ID: scn.languageserver.4b2f05995999
- **WHEN** code actions are requested for a specification whose first line is `<!-- stele: spec -->`, one whose first line is `<!-- stele: spec v3 -->`, and one with the annotation on line 3
- **THEN** no "Add Stele annotation" fix is offered for any of them

#### Scenario: Apply the fix through a command
Verification-ID: scn.languageserver.53c81eb42bf4
- **WHEN** the client does not declare support for code action literals and executes the offered "Add Stele annotation" command
- **THEN** the server asks the client to apply the same edit to the file


#### Scenario: Offer the version that stele annotate chooses
Verification-ID: scn.languageserver.3e1017373b19
- **WHEN** code actions are requested for an unannotated delta spec of a new capability whose headings carry `<!-- id: … -->` comments, and for one whose headings carry `Verification-ID:` lines
- **THEN** the first fix inserts `<!-- stele: spec v2 -->` and the second `<!-- stele: spec v1 -->`, each byte-for-byte what `stele annotate` writes for the file

## ADDED Requirements

### Requirement: Show identities and links on specification headings
Verification-ID: req.languageserver.696723f6204d
Hovering a requirement or scenario heading, or its Verification-ID in either form, in a specification SHALL show the heading's Verification-ID at the top of the card and, for a requirement, each requirement it relies on and each requirement that relies on it, with ID, title, capability path, and scope, as the link index gives them, before the implementation and test locations. A link the index marks `unknown` SHALL be shown with its ID and marked unknown. The server SHALL advertise inlay hint support and answer an inlay hint request for a specification with one hint at the end of each requirement and scenario heading line in the requested range that has a Verification-ID: its label SHALL be the ID, followed, for a requirement with links, by `· relies on <n>` and `· relied on by <m>` for each count that is not zero, and its tooltip SHALL list those links as the hover does. A heading without an ID SHALL get no hint. Hover, hints, go to definition, and find references SHALL answer the same for version 1 and version 2 specifications, and from a metadata comment the server SHALL answer as from its heading. Go to definition and find references from an anchor SHALL return the heading line, never the line that holds the ID.

#### Scenario: Hover a requirement heading of a version 2 specification
Verification-ID: scn.languageserver.a38c78f74cd4
- **WHEN** the cursor is on the heading of a version 2 requirement that relies on a `domain/billing` requirement and on an ID no specification declares, and that a `community/rents` requirement relies on
- **THEN** the hover shows the requirement's ID first, the billing requirement's ID, title, capability path, and scope, the undeclared ID marked unknown, the relying rents requirement with its ID, title, capability path, and scope, and then the implementation and test locations

#### Scenario: Show IDs as inlay hints
Verification-ID: scn.languageserver.4ff8b9cb33d7
- **WHEN** inlay hints are requested for the full range of a version 2 specification with a requirement that relies on one requirement and is relied on by two, one of its scenarios with an ID, and one scenario without an ID, and then for a range holding only the scenario heading with an ID
- **THEN** the first answer has a hint at the end of the requirement heading labelled with its ID, `· relies on 1`, and `· relied on by 2`, and one at the end of the scenario heading labelled with the scenario's ID, and none for the scenario without an ID, and the second answer has only the scenario's hint

#### Scenario: Navigate from anchors and hidden IDs in a version 2 specification
Verification-ID: scn.languageserver.132776ebe7c1
- **WHEN** go to definition is requested on an `@verifies scn.….unit` anchor of a scenario declared in a version 2 specification, and then on that scenario's `<!-- id: … -->` line
- **THEN** the first result is the scenario heading's line, not the comment's line, and the second result is the anchor's location, as from the heading

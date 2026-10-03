<!-- stele: spec v1 -->
# review-service Specification

## Purpose

Provide one transport-neutral, revision-bound, phase-aware model for reviewing a change's plan and its implementation across command-line, editor, conversational, and web adapters.

## Requirements

### Requirement: Compose canonical phase-aware review snapshots
Verification-ID: req.reviewservice.1f30a3764a54

Stele SHALL compose a versioned review snapshot for a declared phase, `plan` or `implementation`, and a selected scope: a change, specification file, requirement, or scenario. Every snapshot SHALL name its phase, scope, and focused selection, SHALL carry the repository revision when one is available, and SHALL carry a digest of the content and state that a reviewer is seeing. It SHALL separate readable titles and prose from stable IDs, keep verification-plan approval, linkage, execution, source freshness, and human review as distinct states, and order all collections deterministically.

An implementation-phase snapshot SHALL present implementation as owned by requirements and evidence as owned by scenarios. A requirement or scenario MAY have several implementation or evidence sources, and each source SHALL carry a short deterministic summary derived from its location, resolved symbol, and evidence level. A requirement's snapshot SHALL preserve Stele's ordered implementation flow: numbered steps in ascending numeric order, every contributor to a repeated step in deterministic source order, described unnumbered contributors after the numbered steps, and each contributor's path, line, selector, and description. The flat implementation-source list SHALL remain available for compatibility and source inspection; clients SHALL NOT need to infer or sort the flow themselves. Execution SHALL report the exact stored run state with the revision it ran at and the exact server-owned run targets. Whether a source changed since its evidence last ran SHALL be reported as a source comparison, separately from the execution outcome.

An implementation-phase change snapshot SHALL carry the repository files changed from the current branch's default-branch merge base through the saved worktree, with each path and its added, modified, or removed status in deterministic path order. Untracked files SHALL be added. When Stele cannot resolve a repository revision and default-branch merge base, the changed-file collection SHALL be omitted rather than guessed. A focused specification, requirement, or scenario review SHALL retain the enclosing change's changed-file collection so a client can offer the complete change without reading Git itself.

A requirement SHALL carry explicit links to the change's design and tasks where those artifacts name its exact Verification ID. Each link SHALL identify the artifact kind, repository-relative path, and source line. Stele SHALL NOT infer a link from prose that does not name the ID, and SHALL carry no link when the repository states none.

A snapshot SHALL contain only provenance that Stele reads from the repository. It SHALL NOT invent pull-request, hosted-review, or branch-hosting context; provenance that is not available SHALL be omitted rather than guessed.

Source excerpts SHALL follow the bounded excerpt and workspace-containment rules of the shared editor review model. Unavailable content SHALL remain visible with its reason rather than making the snapshot fail.

#### Scenario: Review a scenario with its evidence
Verification-ID: scn.reviewservice.7011d5e54483
- **WHEN** an implementation-phase review is requested for a scenario that has a parent implementation, planned unit and end-to-end evidence, one resolved test, one unavailable test, and stored execution outcomes
- **THEN** its snapshot contains readable requirement and scenario content, separately labelled IDs, the requirement implementation, both evidence entries with independent approval and execution state, the available excerpt, the unavailable location and reason, exact run targets, human review state, and one snapshot digest

#### Scenario: Review an entire change
Verification-ID: scn.reviewservice.cea247479790
- **WHEN** an implementation-phase change review is requested
- **THEN** the snapshot contains every specification, requirement, and scenario in canonical order with aggregate state that never treats linkage, passing execution, or plan approval as human review

#### Scenario: Preserve an ordered implementation flow
Verification-ID: scn.reviewservice.b4ecec656e30
- **WHEN** an implementation-phase review contains steps `1` and `2`, two contributors to step `2`, and one described unnumbered contributor
- **THEN** the requirement snapshot contains steps `1` then `2`, both step-`2` contributors in deterministic source order, the unnumbered contributor afterwards, and the same contributors in its compatible flat implementation-source list

#### Scenario: Name the files a change touched
Verification-ID: scn.reviewservice.a5654c5ec0aa
- **WHEN** an implementation-phase change review is composed on a branch where the saved worktree added one file, modified two, and removed one relative to its default-branch merge base
- **THEN** the snapshot lists all four with their repository-relative paths and statuses in deterministic order, and a focused review retains the same list without inspecting Git itself

#### Scenario: Keep snapshot output deterministic
Verification-ID: scn.reviewservice.486326f92e9b
- **WHEN** the same saved repository state and request are composed twice
- **THEN** the canonical JSON and snapshot digest are identical and contain no response time or other volatile field

#### Scenario: Carry only repository provenance
Verification-ID: scn.reviewservice.7d8d325fce31
- **WHEN** an implementation-phase change review is composed in a local repository that has a commit revision and no pull request
- **THEN** the snapshot names the phase, scope, and commit revision and contains no pull-request, hosted-review, or branch-hosting field

#### Scenario: Link a requirement to its design and its tasks
Verification-ID: scn.reviewservice.e983c5d83728
- **WHEN** a change's design names one requirement by its Verification ID and its tasks name the same requirement, while a second requirement is named by neither
- **THEN** the first requirement carries both links with their artifact kind, path, and source line, and the second carries none rather than a guess

#### Scenario: Compare sources separately from execution
Verification-ID: scn.reviewservice.e32a76a85bf4
- **WHEN** a scenario's test passed at an earlier revision and the test source has changed since that run
- **THEN** the snapshot reports the stored passing outcome with its run revision and separately reports that the source changed since the run, without turning either state into the other

### Requirement: Compose a plan review as one revision-bound bundle
Verification-ID: req.reviewservice.09a8452b8e99

A plan-phase snapshot of a change SHALL present the change's proposal, delta specifications, design, and tasks, together with every proposed verification entry and its scenario, level, rationale, advisory placement, and approval state, as one bundle bound to one digest. Artifact prose SHALL be carried as text for restricted Markdown rendering, and a missing artifact SHALL be shown as absent. Proposed verification entries and advisory placements SHALL be labelled as suggestions until the verification-plan approval service records an explicit approval.

The restricted Markdown subset SHALL be versioned by the contract. Version 1 SHALL include headings, paragraphs, ordered and unordered lists, code spans, fenced code blocks, emphasis, strong emphasis, and block quotes. It SHALL exclude links, images, raw HTML, tables, and footnotes. A construct outside the subset SHALL be presented as literal source text, so a renderer never resolves a reference or fetches a resource on a reviewer's behalf.

A plan-phase snapshot SHALL carry the change's requirements and scenarios as structured data beside the canonical specification artifact text. Each requirement SHALL carry its ID, title, text, source location, explicit design/task links, and scenarios. Each scenario SHALL carry its ID, title, text, steps, and source location. A client SHALL NOT need to parse specification Markdown to present one requirement or scenario, and the structured data and artifact text SHALL describe the same saved content.

A plan-phase snapshot SHALL NOT include implementation excerpts, execution outcomes, or pull-request context. A plan-phase human decision SHALL NOT approve any verification entry and SHALL NOT satisfy implementation review.

#### Scenario: Review a change plan as one bundle
Verification-ID: scn.reviewservice.3e95ea8226fb
- **WHEN** a plan-phase review is requested for a change with a proposal, two delta specifications, a design, tasks, and a verification plan with approved and pending entries
- **THEN** one snapshot contains each artifact's readable content in canonical order, every proposed entry with its level, rationale, placement, and approval state, and one digest that changes when any of those artifacts changes

#### Scenario: Carry plan requirements as structured data
Verification-ID: scn.reviewservice.c645058146f8
- **WHEN** a plan-phase review is requested for a change whose delta specification declares two requirements with three scenarios between them
- **THEN** the snapshot carries both requirements with their IDs, titles, text, source locations, links, and nested scenarios with their steps, and a client can present one requirement without parsing the specification artifact text

#### Scenario: Render only the restricted Markdown subset
Verification-ID: scn.reviewservice.d2bce4e8106a
- **WHEN** a plan artifact contains a heading, a list, a fenced code block, a link, and an inline image
- **THEN** the snapshot identifies restricted Markdown version 1, whose contract renders the heading, list, and code block and presents the link and image as literal source text without resolving either resource

#### Scenario: Keep suggestions distinct from plan approval
Verification-ID: scn.reviewservice.e3029424031e
- **WHEN** a reviewer records a plan-phase `approved` decision while verification entries are still pending
- **THEN** the pending entries remain unapproved suggestions, the linkage plan gains no approval record, and the change's implementation review remains not reviewed

### Requirement: Order review attention deterministically
Verification-ID: req.reviewservice.c8e03dfdc63b

Every snapshot SHALL include the ordered list of items that need a reviewer's attention, derived only from the snapshot's own state. Items SHALL be ordered by class: deterministic failures first, then staleness, then missing linkage or evidence, then pending decisions, then suggestions; within a class they SHALL follow canonical scope order. Each item SHALL name its class, a stable reason code, a readable explanation of why it surfaced, and the scope it points to. The snapshot SHALL report the total number of items so that a client showing only the first N can disclose that it shows N of M and offer to show all.

A scenario-focused review SHALL be a lens over the same model: its scenario, owning requirement, sources, states, and attention items SHALL equal the corresponding parts of the enclosing change snapshot for the same phase.

#### Scenario: Surface deterministic problems before suggestions
Verification-ID: scn.reviewservice.3b2dcf7e7db2
- **WHEN** a change has a failing scenario run, a stale plan approval, a scenario without evidence, a pending human review, and a pending proposed verification entry
- **THEN** the attention list orders them failure, staleness, missing evidence, pending decision, and suggestion, each item explains why it surfaced, and the snapshot reports five items in total

#### Scenario: Focus a scenario through the same model
Verification-ID: scn.reviewservice.20b779e4468f
- **WHEN** a scenario-focused review is requested for one scenario of a change
- **THEN** its scenario, requirement implementation, evidence, states, and attention items equal the corresponding parts of the change snapshot, and its attention total counts only items within that focus

### Requirement: Expose review snapshots through the command line
Verification-ID: req.reviewservice.b53b819ebbfa

The `stele review` command SHALL print the canonical review snapshot as JSON for a selected change or the current specifications. It SHALL accept `--phase plan` or `--phase implementation`, defaulting to `implementation`, and an optional specification path, requirement ID, or scenario ID. It SHALL reject an unknown or ambiguous selection, or a plan phase without a change, before returning partial data. `--output-file` SHALL write the same bytes that standard output would contain.

#### Scenario: Print a focused review snapshot
Verification-ID: scn.reviewservice.efb2f357ed0c
- **WHEN** `stele review --change checkout --scenario scn.checkout.example --json` runs for a declared scenario
- **THEN** standard output contains the canonical scenario review snapshot and the command exits with code `0`

#### Scenario: Reject an invalid review selection
Verification-ID: scn.reviewservice.9d4e8e9e51da
- **WHEN** `stele review` receives an identity outside the selected scope, a path outside the project, or a plan phase without a change
- **THEN** it returns no snapshot, names the invalid selection, and exits with code `2`

### Requirement: Record revision-bound human review decisions
Verification-ID: req.reviewservice.958a10cbb96e

Stele SHALL record a human review decision of `approved` or `changes-requested` for a phase and a change, specification file, requirement, or scenario. A record SHALL contain the phase, scope, reviewer, date, decision, optional note, snapshot digest, and repository revision when available. Recording a decision SHALL require the exact current snapshot digest and SHALL fail without changing state if the supplied digest is stale.

Human review records SHALL be stored through a review-record store, separately from linkage plans and execution evidence; the local repository file is the only store in this change. A current implementation-phase change-level approval SHALL set the report's review stage to approved. Plan-phase decisions and requirement, scenario, and specification decisions SHALL remain visible but SHALL NOT satisfy change-level implementation review. Any reviewed input change SHALL make the affected decision stale. A `changes-requested` decision SHALL never change Stele's deterministic linkage, execution, or overall verification verdict.

#### Scenario: Approve the current change snapshot
Verification-ID: scn.reviewservice.ca2ce4c5180c
- **WHEN** a reviewer approves a change's implementation review with its current snapshot digest
- **THEN** Stele records the reviewer and decision, a refreshed snapshot reports current human approval, and the verification report's review stage is approved at that revision

#### Scenario: Reject a stale decision
Verification-ID: scn.reviewservice.359322ee3081
- **WHEN** repository inputs change after a snapshot is displayed and the reviewer submits a decision with the earlier digest
- **THEN** Stele records nothing and returns a conflict with the new snapshot digest

#### Scenario: Request changes on a scenario
Verification-ID: scn.reviewservice.c2aca226a7c3
- **WHEN** a reviewer records `changes-requested` with a note for one scenario
- **THEN** the scenario snapshot shows that current decision and note while the change report remains not reviewed and its deterministic verdicts are unchanged

#### Scenario: Mark an approval stale after inputs change
Verification-ID: scn.reviewservice.8edfa7db35c4
- **WHEN** a change-level human approval exists and a reviewed specification, plan, implementation, test, or execution state changes
- **THEN** the next snapshot and report show the human review as stale and retain who made the earlier decision

### Requirement: Show specification links and upstream impact in reviews
Verification-ID: req.reviewservice.173dddbaa6c2
Plan-phase and implementation-phase review snapshots SHALL give each requirement the `reliesOn` and `reliedOnBy` links that the link index gives it, including relying requirements outside the change with their capability paths. A requirement that the change modifies, as the `spec-links` capability defines it, SHALL carry an `impact` list of the current requirements that directly rely on it and that the change does not declare: exactly the requirements that `SPEC_LINK_UPSTREAM_CHANGED` names, in the same order. Each impact entry SHALL produce one attention item of class `pending-decision` with reason code `upstream-changed`, pointing to the modified requirement and explaining which requirement in which capability relies on it. A plan-phase snapshot SHALL show each relied-on requirement's capability path as the place its behavior is proven, and SHALL list only the evidence entries of the change's own scenarios, never entries for the relied-on requirement. These fields SHALL be absent when empty, and they SHALL be part of the content that the snapshot digest covers.

#### Scenario: Review a change that modifies a relied-on requirement
Verification-ID: scn.reviewservice.eb8639ec8e30
- **WHEN** a plan-phase and an implementation-phase review are composed for a change that modifies a `domain/billing` requirement that requirements of `community/rents` and `admin/rents` rely on
- **THEN** in both snapshots the billing requirement lists both relying requirements in `reliedOnBy` and in `impact`, the attention list holds two `upstream-changed` items of class `pending-decision` after every failure, staleness, and missing item, and a scenario-focused review of a billing scenario keeps both items

#### Scenario: Show where a relied-on rule is proven
Verification-ID: scn.reviewservice.587a3db90b0e
- **WHEN** a plan-phase review is composed for a change that adds a `community/rents` requirement relying on a current `domain/billing` requirement whose scenarios have archived evidence
- **THEN** the change's requirement lists the billing requirement in `reliesOn` with scope `specs` and capability path `domain/billing`, the plan lists no evidence entry for a billing scenario, and the snapshot has no `upstream-changed` item

### Requirement: Carry each scenario's verification plan in review snapshots
Verification-ID: req.reviewservice.405e5406809a

Every evidence entry of a review snapshot SHALL carry what a client needs to present it beside its scenario, read only from the scope's `linkage-plan.json` and the approval records the approval service wrote: its evidence ID, scenario, level, rationale, advisory placement, approval state, the approval record (approver, date, `via`, and revision when recorded) once one exists, and its target when the scenario's specification declares targets. This SHALL hold for plan-phase entries and for implementation-phase evidence alike, and every scenario SHALL list the IDs of its evidence in plan order. The target SHALL be omitted for an untargeted specification, and the approval record SHALL be omitted until one exists, so existing untargeted, unapproved output keeps its fields.

A verification table in `design.md` SHALL appear only as text of the design artifact. It SHALL NOT supply, override, or annotate any entry, approval state, or attention item. The snapshot schema version SHALL remain `1`; the fields are additive.

#### Scenario: Present planned evidence without a design table
Verification-ID: scn.reviewservice.0b0ea0e12cac
- **WHEN** a plan-phase review is requested for a change of a specification with targets `ios` and `android`, whose `design.md` has no verification table and whose plan has an approved `ios` unit entry and a pending `android` e2e entry for one scenario
- **THEN** the scenario lists both evidence IDs, and each entry carries its scenario, target, level, rationale, placement, and approval state, the approved entry also carries its approver, date, and `via`, and the pending entry is marked as a suggestion without an approval record

#### Scenario: Keep a historical design table as prose
Verification-ID: scn.reviewservice.d48d9f27b11d
- **WHEN** a change's `design.md` has a verification table that marks an entry approved at another level, while the plan lists that entry pending
- **THEN** the plan-phase snapshot shows the entry pending at the plan's level with a suggestion attention item, and the table appears only in the design artifact's text

#### Scenario: Carry the plan with implementation evidence
Verification-ID: scn.reviewservice.5a08b0bb34ed
- **WHEN** an implementation-phase review is requested for a scenario with an approved targeted evidence entry, and for a scenario of an untargeted specification with an unapproved entry
- **THEN** the targeted evidence carries its target, rationale, and approval record beside its linkage and execution states, and the untargeted evidence carries its rationale with neither a target nor an approval record

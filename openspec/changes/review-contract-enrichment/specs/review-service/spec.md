<!-- stele: spec v1 -->
## MODIFIED Requirements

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

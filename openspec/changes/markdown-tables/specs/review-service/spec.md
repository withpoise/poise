<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Compose a plan review as one revision-bound bundle
Verification-ID: req.reviewservice.09a8452b8e99

A plan-phase snapshot of a change SHALL present the change's proposal, delta specifications, design, and tasks, together with every proposed verification entry and its scenario, level, rationale, advisory placement, and approval state, as one bundle bound to one digest. Artifact prose SHALL be carried as text for restricted Markdown rendering, and a missing artifact SHALL be shown as absent. Proposed verification entries and advisory placements SHALL be labelled as suggestions until the verification-plan approval service records an explicit approval.

The restricted Markdown subset SHALL be versioned by the contract. Version 1 SHALL include headings, paragraphs, ordered and unordered lists, code spans, fenced code blocks, emphasis, strong emphasis, and block quotes. It SHALL exclude links, images, raw HTML, tables, and footnotes. Version 2 SHALL be version 1 with pipe tables, as `Define restricted Markdown version 2` defines them. A plan-phase snapshot SHALL declare as its `markdownVersion` the version that `Define restricted Markdown version 2` selects for the Markdown it carries. A construct outside the declared version SHALL be presented as literal source text, so a renderer never resolves a reference or fetches a resource on a reviewer's behalf.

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
- **WHEN** a plan artifact contains a heading, a list, a fenced code block, a pipe table, a link, and an inline image
- **THEN** the snapshot identifies restricted Markdown version 2, whose contract renders the heading, list, code block, and table, and presents the link and image as literal source text without resolving either resource, and the artifact text is the saved file byte for byte

#### Scenario: Keep suggestions distinct from plan approval
Verification-ID: scn.reviewservice.e3029424031e
- **WHEN** a reviewer records a plan-phase `approved` decision while verification entries are still pending
- **THEN** the pending entries remain unapproved suggestions, the linkage plan gains no approval record, and the change's implementation review remains not reviewed

## ADDED Requirements

### Requirement: Define restricted Markdown version 2
Verification-ID: req.reviewservice.110b2d1d5994

Restricted Markdown version 2 SHALL be version 1 together with GitHub-flavoured pipe tables. A table SHALL be a header row directly followed by a delimiter row, then zero or more body rows, up to the first blank line or line that starts another block, such as a heading, a fence, a block quote, a list item, or a thematic break. Lines of a paragraph directly above the header row SHALL stay that paragraph, which ends before the header row. A table MAY be inside a list item or a block quote, as other blocks may. A header or body row SHALL be split into cells at unescaped `|`; a leading and a trailing `|` SHALL be optional, and each cell SHALL be trimmed of surrounding whitespace. Each cell of the delimiter row SHALL be one or more `-`, optionally preceded and followed by `:`, which align the column left (`:-`), right (`-:`), or center (`:-:`), and the delimiter row SHALL have as many cells as the header row; otherwise the lines are no table and stay a paragraph. A body row with fewer cells than the header SHALL be padded with empty cells, and one with more SHALL lose the extra cells. A cell SHALL contain only version 1 inline constructs, code spans, emphasis, and strong emphasis, and `\|`, which stands for a literal pipe, also inside a code span; a cell SHALL contain no block content, so heading, list, quote, and fence markers in a cell are literal text. Links, images, raw HTML, and footnotes SHALL stay outside version 2 and be presented as literal text, as in version 1.

A snapshot SHALL declare version 2 exactly when one of its Markdown fields holds a table, and version 1 otherwise, so a renderer that knows only version 1 keeps rendering every snapshot without a table. Stele SHALL detect a table lexically: outside fenced code blocks, and after removing block-quote markers and list-item indentation, a line with an unescaped `|` directly followed by a delimiter row with as many cells. The Markdown fields of a review snapshot SHALL be its plan artifact texts and its requirement and scenario texts. A plan-phase snapshot SHALL carry the version in `plan.markdownVersion`, and an implementation-phase snapshot SHALL carry a top-level `markdownVersion` only when it is `2`, an absent field meaning version 1. Stele SHALL preserve the source of every Markdown field exactly, whatever the version, and SHALL NOT rewrite a table. `AdvisoryV1`'s `overview.summary` SHALL remain restricted Markdown version 1, and its validation SHALL still reject a table with `ADVISORY_MARKDOWN`.

#### Scenario: Declare version 2 only where a table is
Verification-ID: scn.reviewservice.459d607a28fa

- **WHEN** plan-phase and implementation-phase reviews are composed for a change whose design holds a table with an aligned delimiter row, a cell with an escaped pipe inside a code span, and a body row with a missing cell, directly below a paragraph line, and for a second change whose documents hold only a header row without a delimiter row, a table inside a fenced code block, and a delimiter row whose cell count differs from its header
- **THEN** the first change's plan review declares `markdownVersion` `2` and carries the design's text byte for byte, its implementation review declares the top-level `markdownVersion` `2` only when a requirement or scenario text holds a table, and both reviews of the second change declare version 1: `plan.markdownVersion` `1` and no top-level field

#### Scenario: Keep advisories at version 1
Verification-ID: scn.reviewservice.0e8f5604eff9

- **WHEN** an advisory whose `overview.summary` holds a pipe table is validated for a change whose plan review declares version 2
- **THEN** validation reports `ADVISORY_MARKDOWN` naming a table and restricted Markdown version 1, and the advisory is refused

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Summarize every folder with the purpose its README states
Verification-ID: req.projectsnapshot.4fdeaaec4a24

Each entry of the project snapshot's `folders` SHALL carry `purpose` when its `README.md` has a paragraph: the first paragraph of the complete file, as restricted Markdown version 1. Stele SHALL read the README as lines, after replacing every CRLF with LF, and SHALL divide it into blocks, where indentation means up to three leading spaces:

- a fenced code block, from a line that starts, after indentation, with three or more backticks or tildes, to the next line that starts, after indentation, with at least as many of the same character, or to the end of the file;
- an HTML comment, from a line that starts, after indentation, with `<!--`, to the first line from there that contains `-->`, or to the end of the file;
- an ATX heading: one line that starts, after indentation, with one to six `#` followed by a space, a tab, or the end of the line;
- otherwise a run of lines that are not blank, ending before a blank line or a line that starts one of the blocks above.

The purpose SHALL be the first run whose first line does not start, after indentation, with `>`, `|`, `<`, or a list marker (`-`, `*`, or `+`, or one to nine digits followed by `.` or `)`, each followed by a space, a tab, or the end of the line), whose first line is not indented by four or more spaces or a tab, whose first line is not a thematic break (three or more of the same `-`, `*`, or `_`, optionally separated by spaces and tabs), and none of whose lines is a setext underline (only `=` characters, or only `-` characters, optionally followed by spaces and tabs). The purpose SHALL be that run's lines, each without leading and trailing whitespace, joined by line feeds. A purpose longer than 1024 bytes SHALL be cut to at most 1024 bytes at a UTF-8 character boundary, and the entry SHALL then carry `purposeTruncated: true`. `purpose` and `purposeTruncated` SHALL be absent when no run qualifies.

Unlike the README text, `purpose` and `purposeTruncated` SHALL be carried by the complete snapshot, the outline, and every capability page alike, and the digest of the complete snapshot SHALL cover them. A capability's own `purpose` SHALL remain the text of its specification's `## Purpose` section, also when its folder's README has a purpose. A folder whose README has no paragraph SHALL produce the same entry as before this change.

#### Scenario: Show a planned folder's summary on every page
Verification-ID: scn.projectsnapshot.b1480c31f02e

- **WHEN** the planned folder `domain/charges/charge-types` has a README holding the heading `# domain/charges/charge-types`, the blockquote `> Placeholder. Not specified yet.`, an HTML comment, a paragraph written over two lines, and a `## Sources` heading with a list, the specified folder `catalog` has a README with a paragraph and a `spec.md` with a `## Purpose` section, and the complete snapshot, the outline, and a page for `catalog` are composed
- **THEN** all three give `domain/charges/charge-types` the paragraph's two lines joined by a line feed as its `purpose` without `purposeTruncated`, give the `catalog` folder its README paragraph as `purpose` while the `catalog` capability keeps the text of its `## Purpose` section, and carry the same digest

#### Scenario: Find no purpose where a README has no paragraph
Verification-ID: scn.projectsnapshot.996527ecb230

- **WHEN** the folders of a project have READMEs holding, in turn, only a heading and a list; a fenced code block with a sentence inside and a table; the setext heading `Charges` underlined with `=======`; a sentence indented by four spaces; and an HTML comment over three lines with a sentence inside
- **THEN** no folder carries `purpose` or `purposeTruncated`, and every folder entry equals the one composed without this change

#### Scenario: Bound a long purpose
Verification-ID: scn.projectsnapshot.1754d32b8bdd

- **WHEN** a folder's README opens with a paragraph of 1500 bytes in which a multi-byte character crosses byte 1024
- **THEN** its `purpose` holds at most 1024 bytes of valid UTF-8 text ending before that character, the entry carries `purposeTruncated: true`, and its README digest is the digest of the complete file

### Requirement: Show capability links in the project snapshot
Verification-ID: req.projectsnapshot.ca9bc28ba70d

Every current requirement of the project snapshot SHALL carry the `reliesOnCapabilities` that the link index gives it. Every current capability and every planned folder that a capability link resolves to SHALL carry `reliedOnBy`: one entry for each requirement of the current specifications, and of each active change's delta specifications, whose capability link resolves to it, with the relying requirement's ID, scope (`specs` or the change ID), capability path, title, and source location. Entries SHALL be ordered by scope, with `specs` first and then changes by ID, then by path, then by line, listing each requirement of a scope once. A link to a capability SHALL be listed on its capability, and a link to a planned folder on its folder.

Outline and capability pages SHALL carry `reliedOnBy` as the complete snapshot does, and the digest of the complete snapshot SHALL cover it. `reliedOnBy` SHALL be absent when no link resolves to the capability or folder. Requirement-level `reliesOn` and `reliedOnBy` SHALL NOT list capability links, so a project without capability links produces the same snapshot as before this change.

#### Scenario: Navigate between a screen and the capabilities it relies on
Verification-ID: scn.projectsnapshot.401a4f9c8ca1

- **WHEN** a project snapshot is composed for a project where a current requirement of `apps/admin/properties/charges-and-budgets` relies on the capability `domain/charges/property-charges`, whose specification has a `## Purpose` section, and on the planned folder `domain/charges/accounting-labels`, whose README has a paragraph, and the active change `admin-charges` adds a requirement that relies on `domain/charges/property-charges`
- **THEN** the current requirement's `reliesOnCapabilities` lists both paths in line order as `linked`, the first with its `## Purpose` text and the second as planned with its README purpose, the `domain/charges/property-charges` capability's `reliedOnBy` lists the current requirement with scope `specs` and then the change's requirement with scope `admin-charges`, the `domain/charges/accounting-labels` folder's `reliedOnBy` lists the current requirement, neither requirement has a requirement-level `reliesOn` or `reliedOnBy`, and an outline composed from the same state carries both `reliedOnBy` lists and the same digest

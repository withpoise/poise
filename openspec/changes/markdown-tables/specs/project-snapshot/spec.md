<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Declare the restricted Markdown version of the project snapshot
Verification-ID: req.projectsnapshot.9e85d2ddd4d7

The project snapshot SHALL carry a top-level `markdownVersion` of `2` when one of the Markdown fields of the complete snapshot holds a table, as `Define restricted Markdown version 2` detects one, and no `markdownVersion` otherwise, an absent field meaning version 1. Its Markdown fields SHALL be the capability purposes, the requirement and scenario texts, and the folder README texts and purposes. Every page SHALL carry the version of the complete snapshot, and its digest SHALL cover it. The project snapshot SHALL carry each of these fields as its source says, without rewriting a table.

#### Scenario: Declare version 2 on every page
Verification-ID: scn.projectsnapshot.c3f8b150b323

- **WHEN** the complete snapshot and the outline are composed for a project whose planned folder README holds a pipe table only below its first paragraph, and for a project without any table
- **THEN** both pages of the first project declare `markdownVersion` `2` and share one digest, the complete snapshot carries the README text with its table byte for byte, the outline carries the README's purpose but no README text, and neither page of the second project carries `markdownVersion`

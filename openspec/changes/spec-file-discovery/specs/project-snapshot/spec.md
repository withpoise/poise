<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: List capability folders for navigation
Verification-ID: req.projectsnapshot.c4699b7984e9

The project snapshot SHALL carry an optional `folders` list with one entry for every directory below `openspec/specs/`, and for `openspec/specs/` itself as path `.`, that contains a `README.md`, ordered by path. Each entry SHALL carry the directory path relative to `openspec/specs/`, `planned`, and the README as restricted Markdown version 1 text with the `sha256:` digest of the complete file and a `truncated` flag. `planned` SHALL be `true` when the directory is not the specs root and contains no `spec.md`, and `false` otherwise. README text SHALL be cut to at most 16 KiB at a UTF-8 character boundary, with `truncated` set when it was cut. This README text is the one file content the project snapshot carries. Folders SHALL be for navigation only: a folder SHALL NOT be a capability, and SHALL NOT enter verification, counts, attention, or lifecycle stages. The complete snapshot SHALL carry each README's text; an outline or capability page SHALL carry every folder with its path, `planned`, digest, and `truncated` flag but without the text. The digest of the complete snapshot SHALL cover the folders. The list SHALL be left out when no directory has a `README.md`.

#### Scenario: Show planned and specified capability folders
Verification-ID: scn.projectsnapshot.b82cb6dcf197
- **WHEN** a project snapshot is composed for a project whose `openspec/specs/` holds a root `README.md`, nested folders with only a `README.md`, and one folder with a `README.md` and a `spec.md`
- **THEN** `folders` lists the root as `.` and not planned, each README-only folder as planned, and the specified folder as not planned, each with its README text and digest, while `capabilities`, counts, attention, and stages contain only the specified capability

#### Scenario: Bound README text
Verification-ID: scn.projectsnapshot.69379e6fefb6
- **WHEN** a folder's `README.md` is larger than 16 KiB and ends a multi-byte character across the limit
- **THEN** its entry carries at most 16 KiB of valid UTF-8 text, `truncated: true`, and the digest of the complete file

#### Scenario: Cover folders in the digest and keep pages small
Verification-ID: scn.projectsnapshot.f7062a5a724c
- **WHEN** a README under `openspec/specs/` is edited, and an outline is composed from the same state as the complete snapshot
- **THEN** the complete snapshot's digest changes, and the outline lists every folder with its path, `planned`, digest, and `truncated` flag but no README text, and carries the same digest as the complete snapshot

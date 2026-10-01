<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Discover specifications by file name
Verification-ID: req.backend.61e87e5f7061

The OpenSpec backend SHALL treat as a specification only a file named exactly `spec.md` below `openspec/specs/`, below `openspec/changes/<change>/specs/`, or below the `specs/` directory of an archived change. A capability SHALL be the directory path of its `spec.md` relative to that `specs/` directory. Every other file there, including `README.md` and other Markdown files, SHALL NOT be parsed, annotated, given or checked for Verification-IDs, counted as a capability, or listed as a specification artifact of a review. An identity SHALL count as declared only when a specification file declares it. A file directly in a `specs/` directory, such as `openspec/specs/billing.md` or `openspec/specs/spec.md`, SHALL NOT be a specification, because it names no capability.

#### Scenario: Read only spec.md files as current specifications
Verification-ID: scn.backend.91d3cf6d3052
- **WHEN** `openspec/specs/` holds a root `README.md`, a flat `legacy.md`, nested capability folders that contain only a `README.md`, and one folder that contains both a `README.md` and a `spec.md`
- **THEN** verification and the project snapshot read that one `spec.md` as the only current specification, report exactly one capability named by its folder path, and report no `README` or `legacy` capability and no duplicate capability or identity

#### Scenario: Read only spec.md files as change and archived delta specs
Verification-ID: scn.backend.6a9f86eea401
- **WHEN** a change's `specs/` holds a capability folder with `spec.md` and `README.md` and a second folder with only `README.md`, and an archived change has the same shape
- **THEN** the change's delta specs and the review's specification artifacts list only the `spec.md`, the archived change contributes identities only from its `spec.md`, and a change whose `specs/` holds only `README.md` files is rejected as having no delta specs

#### Scenario: Never write identities into other Markdown
Verification-ID: scn.backend.41f33a0e2776
- **WHEN** `stele ids` and `stele annotate` run for the current specifications and for a change whose `README.md` files contain requirement and scenario headings without IDs
- **THEN** IDs and annotations are written only into `spec.md` files and every `README.md` keeps its exact bytes

#### Scenario: Declare identities only in specifications
Verification-ID: scn.backend.2924d9289e3e
- **WHEN** a `README.md` under `openspec/specs/` contains a `Verification-ID:` line and code carries an anchor to that ID
- **THEN** the ID is not declared, and verification reports the anchor as naming an identity that no specification declares

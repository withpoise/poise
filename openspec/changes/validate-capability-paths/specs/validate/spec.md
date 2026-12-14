<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Select capability paths for validation
Verification-ID: req.validate.1f4b66f52926

`stele validate --specs` SHALL accept repeatable `--path PATH`. A capability folder relative to `openspec/specs/` SHALL select every specification at or below that folder on segment boundaries. Exact project-relative specification files and contained absolute specification files SHALL retain review's path semantics, including trailing-slash normalization and lexical rejection of paths outside the project. Every supplied path SHALL match. The selection SHALL be a deterministic union; duplicate or overlapping paths SHALL NOT execute a linked test more than once. Strict validation, test execution, and verification SHALL cover the same selection. `--target` SHALL further narrow applicable evidence using its existing rules.

#### Scenario: Validate one folder
Verification-ID: scn.validate.47ad81710237
- **WHEN** a selected capability has valid strict specifications and passing linked evidence, and another capability has failing evidence
- **THEN** the gate passes and runs only tests linked to the selected capability

#### Scenario: Include direct and deeper specifications
Verification-ID: scn.validate.e010bae03bd4
- **WHEN** a selected parent folder contains a specification directly and specifications in deeper folders
- **THEN** strict validation, execution, and verification cover all of them

#### Scenario: Exclude siblings and similarly prefixed folders
Verification-ID: scn.validate.599034c2c47f
- **WHEN** a nested folder is selected and specifications also exist in its sibling and in a folder sharing only its textual prefix
- **THEN** only specifications at or below the selected folder are covered

#### Scenario: Union repeated and overlapping paths
Verification-ID: scn.validate.ee6962bb8bdf
- **WHEN** repeated paths include distinct folders, duplicate folders, and overlapping parent and child folders with a shared linked test
- **THEN** the gate covers the union and executes each selected linked test at most once

#### Scenario: Normalize supported path forms
Verification-ID: scn.validate.9b695e1e3d9c
- **WHEN** a capability folder with a trailing slash, an exact project-relative specification file, and its contained absolute file path are selected in separate runs
- **THEN** each run covers the same specification when those paths identify it

#### Scenario: Combine paths with targets
Verification-ID: scn.validate.0dee33ed5365
- **WHEN** selected capabilities have evidence for several configured targets and `--target` selects one
- **THEN** only applicable selected-capability evidence runs, with untargeted behavior retaining the existing target rules

### Requirement: Reject invalid validation paths before downstream work
Verification-ID: req.validate.7c1e035759d7

Path selection SHALL require explicit `--specs` and SHALL reject `--change`, `--all`, an empty path value, an unmatched path, or a path outside the project with exit code `2` naming the invalid selection. Every path SHALL be resolved before strict validation, linkage checks, execution, or output writes. One matching path SHALL NOT conceal another invalid path.

#### Scenario: Reject an unknown path
Verification-ID: scn.validate.45083ae2883d
- **WHEN** `validate --specs --path` names no current specification
- **THEN** the command exits with `2`, names the path, and invokes no downstream stage or output write

#### Scenario: Reject a valid path followed by an invalid path
Verification-ID: scn.validate.5e4f7ab0db0e
- **WHEN** one supplied path matches and another is unknown, empty, or outside the project
- **THEN** the command exits with `2` before downstream stages or output writes and identifies the invalid selection

#### Scenario: Reject incompatible scope combinations
Verification-ID: scn.validate.f96303658ddc
- **WHEN** `validate --path` is used without explicit `--specs`, with `--change`, or with `--all`
- **THEN** each invocation exits with `2` before downstream work and explains the unsupported combination

### Requirement: Preserve validation without path selection
Verification-ID: req.validate.221d878d8cf6

Without `--path`, validation SHALL retain its existing scope selection, strict-validation invocation, output formats, evidence behavior, and exit codes. Path selection SHALL NOT change machine-readable schemas. Current selected executions SHALL remain reusable, and `--force` SHALL rerun all selected tests.

#### Scenario: Preserve an unfiltered run
Verification-ID: scn.validate.1647c2b31e0b
- **WHEN** validation runs without path flags against the same inputs and fixed duration as before this change
- **THEN** the same scope and strict-validation arguments are used and human and machine output are byte-identical

#### Scenario: Reuse current results and honor force
Verification-ID: scn.validate.321fd074c488
- **WHEN** path-scoped validation runs with current passing selected executions, then runs with `--force`
- **THEN** the first run reuses the executions and the second reruns every selected test

#### Scenario: Strictly validate selected nested capabilities
Verification-ID: scn.validate.43eba3a7e6a9
- **WHEN** a nested capability is selected while an unselected capability is malformed
- **THEN** bundled OpenSpec strict validation checks the selected capability and passes if it is valid
- **AND** malformed selected specifications fail the gate, with failures from every selected capability reported

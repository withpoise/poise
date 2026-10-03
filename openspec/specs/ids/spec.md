<!-- stele: spec v1 -->
# ids Specification

## Purpose
Give every requirement and scenario a stable Verification-ID without hand-written tokens, and let CI check that none is missing.

## Requirements

### Requirement: Insert missing verification IDs
Verification-ID: req.ids.5cd09e44308f
The `stele ids [--change <id>]` command SHALL insert a Verification-ID directly below every requirement and scenario heading of the change's delta specs that has none, written in the form of the file's format version: an `<!-- id: <id> -->` line in version 2 and a `Verification-ID: <id>` line in version 1. It SHALL leave existing IDs unchanged and preserve every other byte, including line endings and a missing final newline. With `--check` it SHALL write nothing and exit with code `1` while any ID is missing. With `--json` it SHALL print the inserted or missing IDs with their locations.

#### Scenario: Insert IDs below headings that lack them
Verification-ID: scn.ids.83b2e0efd623
- **WHEN** `stele ids` runs for a change with a version 2 delta spec and a version 1 delta spec whose requirement and scenario headings have no IDs
- **THEN** each heading of the version 2 file gets an `<!-- id: … -->` line directly below it, each heading of the version 1 file gets a `Verification-ID:` line directly below it, the command reports each ID with its file and line, and proposal verification then finds no missing ID

#### Scenario: Preserve existing IDs and every other byte
Verification-ID: scn.ids.1f44342aea82
- **WHEN** a delta spec uses CRLF line endings, has no final newline, and already has some IDs, including an invalid one
- **THEN** only missing IDs are added, existing lines are unchanged, and a second run changes nothing

#### Scenario: Check for missing IDs without writing
Verification-ID: scn.ids.9211a14a8ec9
- **WHEN** `stele ids --check` runs while a heading lacks an ID
- **THEN** no file changes, the command lists each missing heading, and it exits with code `1`, or with code `0` once none is missing

#### Scenario: Report IDs as JSON
Verification-ID: scn.ids.0db6a666b9d4
- **WHEN** `stele ids --json` runs
- **THEN** it prints deterministic JSON listing each ID with its kind, title, file, and line

### Requirement: Derive stable and unique IDs
Verification-ID: req.ids.320cb32c3b8a

Derived IDs SHALL be reproducible from the change, capability path, heading kind, titles, and occurrence. They SHALL use the namespace of the first valid ID in the file, or else the capability path reduced to lowercase letters and digits. They SHALL differ from every ID declared under `openspec/` and from every ID named by a code or test anchor, including anchors with evidence-ID suffixes.

#### Scenario: Derive the same IDs for the same draft
Verification-ID: scn.ids.ed0d3d9619a5

- **WHEN** two copies of the same draft change are processed
- **THEN** both receive identical IDs

#### Scenario: Avoid IDs that already exist
Verification-ID: scn.ids.d83366faeaf7

- **WHEN** the first derived ID for a heading already appears in an archived change, in `openspec/specs`, or in a `@verifies <id>.e2e` anchor
- **THEN** the command derives a different, unused ID

### Requirement: Keep the identity of modified behavior
Verification-ID: req.ids.877eabdee0b4

For headings in a `MODIFIED Requirements` section, the command SHALL reuse the ID of the same requirement or scenario in `openspec/specs/<capability>/spec.md`, following `RENAMED` pairs, unless the change already uses that ID. It SHALL insert nothing in `REMOVED` and `RENAMED` sections.

#### Scenario: Reuse the current ID of a modified requirement
Verification-ID: scn.ids.11a49d3afd32

- **WHEN** a `MODIFIED` requirement, renamed in the same change, and one of its scenarios lack IDs, and the living spec declares both under the old requirement title
- **THEN** both receive their IDs from the living spec

#### Scenario: Leave removed and renamed sections alone
Verification-ID: scn.ids.03c9b0ba7536

- **WHEN** a delta spec has `REMOVED` and `RENAMED` sections
- **THEN** no ID is inserted in them

### Requirement: Migrate specifications to hidden identities
Verification-ID: req.ids.66fdbdbfb71a
The `stele ids --migrate` command SHALL convert the current specifications and the delta specs of every active change to format version 2, and SHALL NOT modify any archived change. In each file it SHALL replace the version of a valid annotation with `v2`, keeping every other byte of that line, insert the annotation that `stele annotate` writes, with version `v2`, into a file without one, and replace every `Verification-ID:` line and every `Relies on:` line that verification reads as metadata with its metadata comment, `<!-- id: <value> -->` or `<!-- relies-on: <value> -->` with the value trimmed, on the same line and with the same line ending. It SHALL change no other byte, so every requirement and scenario keeps its source line, text, and ID, and no approval digest, UI mapping digest, or execution input digest changes. It SHALL leave unchanged, and report with its reason, a file whose annotation is malformed, unsupported, or misplaced, and a file with a metadata value that contains `--`, convert the other files, and exit with code `1`. A second run SHALL change nothing. With `--check` it SHALL write nothing and exit with code `1` while any file would change. With `--json` it SHALL print deterministic JSON listing each file with its state, `migrated`, `unchanged`, or `left`, and for a left file its reason and line. `--migrate` SHALL NOT be combined with `--change`, and the command SHALL exit with code `2` when it is.

#### Scenario: Migrate current specifications and active changes
Verification-ID: scn.ids.2428e33398d4
- **WHEN** `stele ids --migrate` runs in a project with a version 1 current specification that has a `Targets:` line and a `Relies on:` line, an unannotated current specification, a version 1 active change with CRLF line endings, and an archived change
- **THEN** both current specifications and the change's delta specs start with a version 2 annotation, keep their `targets` field and their `Targets:` line, have every ID and link as a metadata comment on the line that held the visible line, keep their line endings and every other byte, the archived change is byte-for-byte unchanged, and a second run changes no file

#### Scenario: Keep approvals, digests, and locations through migration
Verification-ID: scn.ids.f66a12f01e2d
- **WHEN** `stele ids --migrate` runs in a version 1 project whose active change has approved plan entries, an approved UI mapping, and a recorded passing execution
- **THEN** afterwards the plan entries and the UI mapping are still approved, the execution is not stale, and `stele index --all` gives the same requirements, scenarios, texts, links, and source lines as before, differing only in each file's and item's version

#### Scenario: Leave a file that cannot be converted
Verification-ID: scn.ids.5db1e2400079
- **WHEN** `stele ids --migrate --json` runs in a project where one delta spec starts with `<!-- stele: spec v3 -->`, one current specification has a `Relies on:` line whose title contains `--`, and the other files are version 1
- **THEN** the two files are unchanged and listed as `left` with their reasons and lines, the other files are listed as `migrated` and converted, and the command exits with `1`

#### Scenario: Check the migration without writing
Verification-ID: scn.ids.4f8911cdd5c5
- **WHEN** `stele ids --migrate --check` runs in a project with one version 1 current specification, and then runs again after `stele ids --migrate`
- **THEN** the first run writes nothing, lists the file, and exits with `1`, and the second run exits with `0`

#### Scenario: Refuse a migration narrowed to one change
Verification-ID: scn.ids.4d28dc7c702b
- **WHEN** `stele ids --migrate --change <id>` runs
- **THEN** it writes nothing, says that a migration covers the current specifications and every active change together, and exits with `2`

<!-- stele: spec v1 -->
# spec-annotation Specification

## Purpose
Let Stele and editors recognize Stele specification files deterministically from a versioned annotation on their first line, keep that annotation in place through authoring and archiving, and expose it to tools.

## Requirements

### Requirement: Declare a Stele specification on the first line
Verification-ID: req.specannotation.331a671f3614
A specification file SHALL be a Stele specification of format version 1 or 2 when its first line, after an optional UTF-8 byte order mark, is an HTML comment of the form `<!-- stele: spec v1 -->` or `<!-- stele: spec v2 -->`. Spaces and tabs SHALL be allowed before and after the comment and around every token, and at least one space or tab SHALL separate `spec` from the version. The words `stele` and `spec` are lowercase. After the version, the comment MAY contain fields, each written as `;` followed by `key: value`, where a key is a lowercase letter followed by lowercase letters, digits, or hyphens, and a value is any text without `;` or `--`, with surrounding whitespace trimmed. Versions 1 and 2 define one field, `targets`, whose value lists the specification's targets as the `verification-targets` capability defines. Every other field SHALL be ignored with a `SPEC_ANNOTATION_FIELD_IGNORED` warning, including a field that does not follow this form, and a repeated `targets` field SHALL be reported as `SPEC_TARGETS_MALFORMED`. The two versions SHALL differ only in how a heading's Verification-ID and a requirement's links are written, as the requirement "Hide identities and links in version 2 specifications" defines. Stele SHALL report a first-line comment that starts with `stele:` but does not match the form as `SPEC_ANNOTATION_MALFORMED`, a version other than `v1` or `v2` as `SPEC_ANNOTATION_UNSUPPORTED`, and a line other than the first that consists only of a Stele annotation as `SPEC_ANNOTATION_MISPLACED`. Malformed and unsupported annotations SHALL be errors.

#### Scenario: Recognize the canonical annotation
Verification-ID: scn.specannotation.0de8bd2cbe54
- **WHEN** one specification's first line is `<!-- stele: spec v1 -->` and another's is `<!-- stele: spec v2 -->`
- **THEN** Stele treats them as Stele specifications of versions `v1` and `v2` and reports no annotation diagnostic

#### Scenario: Tolerate whitespace, line endings, and a byte order mark
Verification-ID: scn.specannotation.0d7c07caa518
- **WHEN** a specification starts with a byte order mark and its first line is `  <!--stele:   spec	v1-->` followed by a CRLF line ending
- **THEN** Stele recognizes version `v1` exactly as for the canonical form

#### Scenario: Ignore fields with a warning
Verification-ID: scn.specannotation.6434ff2d493c
- **WHEN** the first line is `<!-- stele: spec v1; targets: vscode, zed; owner -->` in a project that configures `vscode` and `zed`
- **THEN** Stele recognizes version `v1` with the targets `vscode` and `zed`, reports one `SPEC_ANNOTATION_FIELD_IGNORED` warning for `owner`, and reports no warning for `targets`

#### Scenario: Reject an unsupported version
Verification-ID: scn.specannotation.c1a89d2bc235
- **WHEN** the first line is `<!-- stele: spec v3 -->`
- **THEN** verification reports a `SPEC_ANNOTATION_UNSUPPORTED` error naming the file and the version, and fails

#### Scenario: Reject a malformed annotation
Verification-ID: scn.specannotation.10178af5c550
- **WHEN** the first line is `<!-- stele: spec -->` or `<!-- stele: specification v1 -->`
- **THEN** verification reports a `SPEC_ANNOTATION_MALFORMED` error naming the file, and fails

#### Scenario: Report an annotation below the first line
Verification-ID: scn.specannotation.2681b7fc2880
- **WHEN** a specification's first line is a heading and its third line is `<!-- stele: spec v1 -->`
- **THEN** Stele does not treat the file as annotated and reports `SPEC_ANNOTATION_MISPLACED` for line 3 instead of `SPEC_ANNOTATION_MISSING`, with the severity that the project's policy gives a missing annotation

### Requirement: Report unannotated specifications according to the project policy
Verification-ID: req.specannotation.ec94d82dea47

Stele SHALL keep reading and verifying every specification file of the selected scope, annotated or not, and SHALL never skip a file because it lacks an annotation. For each specification without a valid first-line annotation, verification SHALL report `SPEC_ANNOTATION_MISSING` with the file path and the command that adds it. The `unannotatedSpecs` field of `stele.config.json` SHALL set the severity of `SPEC_ANNOTATION_MISSING` and `SPEC_ANNOTATION_MISPLACED`: `warn` reports a warning and `error` reports an error. Until Stele 0.2.0 the default SHALL be `warn`. Any other value SHALL stop the command with exit code `2`. Archived changes SHALL NOT be checked.

#### Scenario: Warn about an unannotated specification by default
Verification-ID: scn.specannotation.0f1fab2a02b8

- **WHEN** `stele validate --specs` runs in a project without `unannotatedSpecs` whose current specification has no annotation and whose checks otherwise pass
- **THEN** the report contains a `SPEC_ANNOTATION_MISSING` warning that names the file and `stele annotate --specs`, the file's requirements are still verified, and the command exits with `0`

#### Scenario: Fail on an unannotated specification when the policy requires it
Verification-ID: scn.specannotation.3c8b5da99a7e

- **WHEN** `stele verify --change <id>` runs with `unannotatedSpecs` set to `error` and one delta spec of the change has no annotation
- **THEN** it reports a `SPEC_ANNOTATION_MISSING` error for that file and exits with `1`

#### Scenario: Reject an unknown policy value
Verification-ID: scn.specannotation.ee994e1a42b9

- **WHEN** `unannotatedSpecs` is set to `ignore`
- **THEN** `stele verify` exits with `2` before verifying and names the accepted values `warn` and `error`

### Requirement: Annotate specification files
Verification-ID: req.specannotation.c4d7843868f5
The `stele annotate [--change <id> | --specs | --all]` command SHALL insert `<!-- stele: spec <version> -->` as the first line of every specification file in the scope that has no annotation, after a byte order mark if there is one, adding `; targets: …` with the targets of the current specification when the file is a delta spec of a capability whose current specification declares targets, ending it with the file's first line ending, or with a line feed when the file has none. The inserted version SHALL be `v1` when the file's first metadata line is a `Verification-ID:` or `Relies on:` line and `v2` when it is a metadata comment; for a file without metadata lines it SHALL be the version of the current specification of the same capability when the file is a delta spec and that specification is annotated with a supported version, and `v2` otherwise. In every file of the scope with a valid annotation, the command SHALL rewrite each metadata line whose form does not match the file's version into the matching form, as `stele ids --migrate` writes it, keeping the line's ending, and report the file as normalized; a line whose value cannot be written in a comment because it contains `--` SHALL be left unchanged and reported. The command SHALL preserve every other byte and change nothing in a file that has a valid annotation and no line of the other form, so a second run changes nothing. It SHALL leave a file with a malformed, unsupported, or misplaced annotation unchanged, report it, and exit with code `1`, and SHALL also exit with code `1` when it left a line unconverted. With `--check` it SHALL write nothing and exit with code `1` while any file lacks a valid annotation or holds a line of the other form. With `--json` it SHALL print deterministic JSON listing each file of the scope with its state. `--all` covers the current specifications and the delta specs of every active change, never archived changes.

#### Scenario: Annotate the files of a scope and preserve every other byte
Verification-ID: scn.specannotation.c1e6a83408c6
- **WHEN** `stele annotate --change <id>` runs for a change with one delta spec of a new capability, without metadata lines, using CRLF line endings without a final newline, and one delta spec that is already annotated
- **THEN** the first file gains `<!-- stele: spec v2 -->` followed by CRLF as its first line with every other byte unchanged, the second file is unchanged, and the command reports the annotated file

#### Scenario: Annotate a delta spec with its capability's targets
Verification-ID: scn.specannotation.e419861e4e50
- **WHEN** `stele annotate --change <id>` runs for an unannotated delta spec without metadata lines of a capability whose current specification starts with `<!-- stele: spec v1; targets: api, web -->`
- **THEN** the delta spec's new first line is `<!-- stele: spec v1; targets: api, web -->`

#### Scenario: Choose the version from the file's metadata
Verification-ID: scn.specannotation.8c8c986f5527
- **WHEN** `stele annotate --change <id>` runs for three unannotated delta specs of capabilities whose current specifications are version 1: one whose first metadata line is `Verification-ID: req.cart.2b3c4d5e6f7a`, one whose first metadata line is `<!-- id: req.cart.2b3c4d5e6f7a -->`, and one without metadata lines
- **THEN** the first and third files start with `<!-- stele: spec v1 -->` and the second with `<!-- stele: spec v2 -->`

#### Scenario: Normalize metadata lines to the file's version
Verification-ID: scn.specannotation.a4d928d777c6
- **WHEN** `stele annotate --specs` runs after an archive merged a version 1 requirement block, with a `Verification-ID:` line and a `Relies on:` line, into a current specification annotated `<!-- stele: spec v2 -->`, and a second current specification holds a `Relies on:` line whose title contains `--` in a version 2 file
- **THEN** the first file's two lines become `<!-- id: … -->` and `<!-- relies-on: … -->` comments on the same lines with every other byte unchanged, the second file is unchanged and reported with the line, the command exits with `1`, and every requirement and scenario of the first file keeps its text and ID

#### Scenario: Change nothing on a second run
Verification-ID: scn.specannotation.6bd9c9356646
- **WHEN** `stele annotate --all` runs twice on the same project
- **THEN** the second run writes no file, reports every file as already annotated, and exits with `0`

#### Scenario: Check annotations without writing
Verification-ID: scn.specannotation.a518efc1ddd8
- **WHEN** `stele annotate --specs --check --json` runs while one current specification lacks an annotation
- **THEN** no file changes, the JSON output lists that file as missing and the others as annotated, and the command exits with `1`, or with `0` once every file is annotated

#### Scenario: Leave broken annotations for a person to fix
Verification-ID: scn.specannotation.db2f08beff7a
- **WHEN** `stele annotate --all` finds one file with a malformed first-line annotation, one with an unsupported version, and one with an annotation on a later line
- **THEN** it leaves all three files unchanged, names each with its problem, still annotates the other files that lack an annotation, and exits with `1`

### Requirement: Annotate delta specs while assigning identities
Verification-ID: req.specannotation.809d0513cbaa
`stele ids` SHALL add the annotation to every delta spec of the change that lacks one, in the same write as the missing Verification-IDs, following the insertion rules of `stele annotate` for the file as it was before the write, and SHALL write the inserted IDs in the form of the annotation's version. When the current specification of the delta spec's capability declares targets, the inserted annotation SHALL carry the same `targets` field. `stele ids` SHALL report the line numbers of inserted IDs as they are in the written file. It SHALL NOT modify a delta spec whose annotation is malformed or unsupported, and SHALL report it and exit with code `1`. With `--check` it SHALL report missing annotations next to missing IDs, and a missing annotation SHALL fail the check only when `unannotatedSpecs` is `error`. With `--json` it SHALL list the annotated or unannotated files in an `annotations` array.

#### Scenario: Add the annotation together with missing IDs
Verification-ID: scn.specannotation.7a12f1bf3cf0
- **WHEN** `stele ids --change <id>` runs for a delta spec of a new capability without an annotation and without IDs
- **THEN** the file starts with `<!-- stele: spec v2 -->`, every heading has an `<!-- id: … -->` comment directly below it, the reported ID line numbers match the written file, and a second run changes nothing

#### Scenario: Carry the capability's targets into a new delta spec annotation
Verification-ID: scn.specannotation.1aaf0a9528b5
- **WHEN** `stele ids --change <id>` runs for an unannotated delta spec of capability `share`, whose current specification starts with `<!-- stele: spec v1; targets: ios, android -->`
- **THEN** the delta spec starts with `<!-- stele: spec v1; targets: ios, android -->`, and a second run changes nothing

#### Scenario: Check a missing annotation according to the policy
Verification-ID: scn.specannotation.f0d8e6fbaa2d
- **WHEN** `stele ids --check` runs for a change whose delta specs have every ID but one lacks an annotation
- **THEN** it lists the unannotated file and exits with `0` under the default `warn` policy, and with `1` when `unannotatedSpecs` is `error`

### Requirement: Annotate specifications during initialization
Verification-ID: req.specannotation.0784be141698
`stele init` SHALL annotate the current specifications and the delta specs of every active change that lack an annotation, following the insertion rules of `stele annotate`, and list each annotated file in its output. It SHALL NOT modify archived changes, and a repeated run SHALL change no specification. When `stele init` installs or refreshes the `stele` workflow schema, the schema's specification template SHALL start with `<!-- stele: spec v2 -->`.

#### Scenario: Annotate existing specifications once
Verification-ID: scn.specannotation.dfe775967c44
- **WHEN** `stele init` runs in an OpenSpec project with an unannotated current specification, an unannotated active change, and an archived change, and then runs again
- **THEN** the first run annotates the current specification and the active change's delta specs and lists them, the archived change is unchanged, and the second run changes no specification

#### Scenario: Start new delta specs from an annotated template
Verification-ID: scn.specannotation.83d1cca317e3
- **WHEN** `stele init` installs the `stele` schema and OpenSpec prints the instructions for a change's `specs` artifact
- **THEN** the specification template in those instructions starts with `<!-- stele: spec v2 -->`

### Requirement: Restore the annotation after archiving
Verification-ID: req.specannotation.1707277552af

The `stele-archive` skill SHALL run `stele annotate --specs` after the `openspec-archive-change` step and before `stele validate --specs`. The archive guidance that `stele init` merges into `openspec/config.yaml` SHALL name the same step. After a change that creates a new capability is archived, `stele annotate --specs` SHALL restore the annotation on the current specification that the archive created, and SHALL keep a merged current specification's existing annotation as the only one. `stele annotate --specs --targets-from <archived-change-directory>` SHALL also set the `targets` field of each current specification to the `targets` field of the same capability's delta spec in that archived change, adding the annotation when it is missing, removing the field when the delta spec has none, and preserving every other byte. The `stele-archive` skill and the archive guidance SHALL pass `--targets-from` with the directory the archive created.

#### Scenario: Archive through Stele restores the annotation
Verification-ID: scn.specannotation.3baa32066f7a

- **WHEN** an agent follows `stele-archive`
- **THEN** it runs `stele validate --change`, stops if it fails, uses `openspec-archive-change`, runs `stele annotate --specs --targets-from` with the new archive directory, and finishes with `stele validate --specs`

#### Scenario: Direct OpenSpec archiving names the repair step
Verification-ID: scn.specannotation.23d533778e10

- **WHEN** `stele init` merges its guidance into `openspec/config.yaml`
- **THEN** the archive guidance tells the agent to run `stele annotate --specs --targets-from` with the new archive directory before `stele validate --specs`

#### Scenario: Restore the annotation on a new current specification
Verification-ID: scn.specannotation.b7e05fe76741

- **WHEN** OpenSpec archives an annotated change that creates one new capability and modifies another whose current specification is annotated, and `stele annotate --specs` runs afterwards
- **THEN** both current specifications start with exactly one `<!-- stele: spec v1 -->` line, and `stele validate --specs` reports no annotation diagnostic

#### Scenario: Restore the targets of archived delta specs
Verification-ID: scn.specannotation.0020f5fc5ce4
- **WHEN** OpenSpec archives a change whose new capability's delta spec declares `targets: api, web` and whose delta spec of an existing capability changes its targets from `ios` to `ios, android`, and `stele annotate --specs --targets-from` runs with the archive directory
- **THEN** the new current specification starts with `<!-- stele: spec v1; targets: api, web -->`, the existing one's first line declares `targets: ios, android` with every other byte unchanged, and a second run changes nothing

### Requirement: Expose annotation state in the link index
Verification-ID: req.specannotation.a6d30cbac541

`stele index` SHALL list, for every scope, each specification file with its path, its annotation state (`annotated`, `missing`, `misplaced`, `malformed`, or `unsupported`), its declared version, or `null` when there is none, and, only when the file declares targets, its `targets` list in declared order. Each requirement and scenario SHALL carry the version of its file as `specVersion`, or `null` unless the file is annotated with a supported version. The output SHALL stay deterministic.

#### Scenario: Index records the annotation of each file and item
Verification-ID: scn.specannotation.4432e2c478c1

- **WHEN** `stele index --change <id>` runs for a change with one annotated and one unannotated delta spec, next to annotated current specifications
- **THEN** the index lists each file once per scope with state `annotated` and version `v1`, or `missing` and `null`, and each requirement and scenario carries the `specVersion` of its file

#### Scenario: Index the declared targets of a file
Verification-ID: scn.specannotation.f69cc0129044
- **WHEN** `stele index --specs` runs with one specification annotated with `targets: ios, android` and one without targets
- **THEN** the first file's entry has `targets` `["ios", "android"]` and the second file's entry has no `targets` field

### Requirement: Hide identities and links in version 2 specifications
Verification-ID: req.specannotation.cd84e5e20199
In a specification of format version 2, a heading's Verification-ID SHALL be written as a metadata comment `<!-- id: <id> -->` and each link of a requirement as a metadata comment `<!-- relies-on: <requirement-id> -->` or `<!-- relies-on: <requirement-id> (<title>) -->`. A metadata comment SHALL be a whole line: optional spaces or tabs, `<!--`, optional spaces or tabs, the lowercase key `id` or `relies-on`, `:`, the value, optional spaces or tabs, `-->`, and optional spaces or tabs; the value is the text between the key and `-->` with surrounding whitespace trimmed, and SHALL NOT contain `--`. Stele SHALL read an `id` comment exactly as a `Verification-ID:` line with the same value and a `relies-on` comment exactly as a `Relies on:` line with the same value, wherever version 1 reads that line, with the same metadata block, placement rules, exclusion from requirement and scenario text, source line, and diagnostics, so that every behavior Stele specifies for a `Verification-ID:` or `Relies on:` line applies to both forms. Any other HTML comment SHALL be ordinary text. The `Targets:` line SHALL stay a visible line in both versions. A version 1 specification SHALL use the visible lines. Verification SHALL report `SPEC_METADATA_FORM` as an error, naming the file, the line, and `stele ids --migrate`, for a `Verification-ID:` or `Relies on:` line in a version 2 specification and for a metadata comment in a version 1 specification, and SHALL still read that line as metadata. A specification without a valid annotation SHALL be read in the form of its first metadata line.

#### Scenario: Read hidden identities and links like visible ones
Verification-ID: scn.specannotation.b5089df30606
- **WHEN** the same current specification and active change are verified and indexed once in version 1 and once in version 2, where the version 2 files replace each `Verification-ID:` and `Relies on:` line with its metadata comment on the same line and keep a `Targets:` line
- **THEN** `stele verify` reports the same findings and `stele index --all` gives the same requirements, scenarios, texts, digests, links, targets, and source lines, differing only in each file's and item's version

#### Scenario: Report a metadata line in the other version's form
Verification-ID: scn.specannotation.79f9cdfa9110
- **WHEN** a version 2 delta spec has a `Verification-ID:` line below one scenario heading, and a version 1 delta spec has an `<!-- id: … -->` comment below one requirement heading
- **THEN** verification reports `SPEC_METADATA_FORM` for both lines with their files and lines and the fix `stele ids --migrate`, both headings keep their IDs, no missing-ID error is reported, and verification fails

#### Scenario: Reject malformed metadata comments
Verification-ID: scn.specannotation.891dc5981a64
- **WHEN** a version 2 specification has `<!-- id: scn.cart.3c4d5e6f7a8b -->` below a requirement heading, `<!-- relies-on: scn.cart.3c4d5e6f7a8b -->` below a requirement heading, `<!-- relies-on: req.cart.2b3c4d5e6f7a -->` below a scenario heading, and `<!-- note: keep this short -->` below another requirement heading
- **THEN** verification reports the same codes as for the equivalent version 1 lines, `ID_FORMAT`, `SPEC_LINK_MALFORMED`, and `SPEC_LINK_MISPLACED`, with their lines, and treats the `note` comment as requirement text

#### Scenario: Render a version 2 specification as prose
Verification-ID: scn.specannotation.cef3e06a8ba8
- **WHEN** a version 2 specification with IDs, a link, and a `Targets:` line is rendered by the Markdown renderer of the documentation site
- **THEN** the rendered text contains the headings, the requirement and scenario text, and the `Targets:` line, and contains no ID and no `relies-on` value

### Requirement: Keep hidden metadata through OpenSpec
Verification-ID: req.specannotation.e6a0854ce4dd
A version 2 change whose delta specs carry metadata comments in `ADDED`, `MODIFIED`, `REMOVED`, and `RENAMED` sections SHALL pass the bundled OpenSpec's strict validation. Archiving it with the bundled OpenSpec SHALL keep each metadata comment directly below its heading in the current specifications, including in a `MODIFIED` block that replaces a requirement, in a requirement renamed by the same change, and in the current specification of a new capability. After `stele annotate --specs --targets-from` with the archive directory, every current specification the archive wrote SHALL be version 2, and `stele validate --specs` SHALL pass.

#### Scenario: Validate and archive a version 2 change with OpenSpec
Verification-ID: scn.specannotation.4306024a55c2
- **WHEN** a version 2 change that adds a requirement with a link, modifies an existing requirement of a version 2 current specification, renames another, removes a third, and creates a new capability is validated strictly and archived with the bundled OpenSpec, and `stele annotate --specs --targets-from` runs with the archive directory
- **THEN** strict validation passes, every requirement and scenario of both current specifications has its `<!-- id: … -->` comment directly below its heading with the IDs the change declared, the link's comment is kept, the new capability's specification starts with `<!-- stele: spec v2 -->`, and `stele validate --specs` passes

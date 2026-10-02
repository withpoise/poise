<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Declare that a requirement relies on another
Verification-ID: req.speclinks.cf317d8dc9d6
A requirement MAY declare that it relies on another requirement with one or more `Relies on:` lines in the metadata block directly below its heading. Each line SHALL name exactly one requirement ID, optionally followed by whitespace and that requirement's title in parentheses, such as `Relies on: <requirement-id> (Charge rent on the first day of the month)`, or exactly one capability path, as `Rely on a whole capability` defines. The metadata block of a requirement heading SHALL hold its `Verification-ID:` line, at most one `Targets:` line, and any number of `Relies on:` lines, in any order, and a `Relies on:` line SHALL NOT end that block. A `Relies on:` line SHALL NOT be part of the requirement's text, so it never enters the index `text` of the requirement, a scenario's text, or an approval digest. Verification SHALL report, as errors:

- `SPEC_LINK_MALFORMED` for a line whose value is an ID but not a requirement ID, such as a scenario or evidence ID, whose title is not closed by a final `)`, that names the requirement's own ID, or that repeats an ID another `Relies on:` line of the same requirement names;
- `SPEC_LINK_MISPLACED` for a `Relies on:` line outside a requirement heading's metadata block, including one below a scenario heading, because links belong to requirements.

Each diagnostic SHALL name the file and line.

#### Scenario: Declare links with and without titles
Verification-ID: scn.speclinks.bba332c6460c
- **WHEN** a requirement's metadata block holds its `Verification-ID:` line, a `Relies on:` line with a title, a `Targets:` line, and a `Relies on:` line without a title, in that order, in a delta spec that the bundled OpenSpec validates strictly
- **THEN** the requirement relies on both named requirements in line order, the `Targets:` line is accepted as metadata, the requirement text contains neither `Relies on:` line, OpenSpec strict validation passes, archiving the change with the bundled OpenSpec keeps both lines in the current specification, and verification reports no link diagnostic

#### Scenario: Reject malformed and misplaced links
Verification-ID: scn.speclinks.4d4118940ea4
- **WHEN** one requirement has `Relies on:` lines naming a scenario ID, its own ID, a title without a closing parenthesis, and the same requirement ID twice, and another requirement has a `Relies on:` line below one of its scenario headings and one after its body text
- **THEN** verification reports `SPEC_LINK_MALFORMED` for the scenario ID, the own ID, the unclosed title, and the second repeated line, and `SPEC_LINK_MISPLACED` for the two other lines, each with its file and line, and fails

## ADDED Requirements

### Requirement: Rely on a whole capability
Verification-ID: req.speclinks.6e78eed12ab1

A `Relies on:` line MAY name a capability path instead of a requirement ID, such as `Relies on: domain/charges/property-charges`, or `<!-- relies-on: domain/charges/property-charges -->` in format version 2, when a requirement builds on a capability as a whole or on one that is not specified yet. A value whose first token contains a `.` SHALL be read as an ID, as `Declare that a requirement relies on another` describes, and any other value as a capability path: the path of a directory relative to `openspec/specs/`, written as one or more segments separated by `/`, each a lowercase letter or digit followed by lowercase letters, digits, hyphens, or underscores, with nothing after it. Verification SHALL report `SPEC_LINK_MALFORMED` as an error, naming the file and line, for a capability path that is followed by a title or other text, has an empty segment, a leading or trailing `/`, or another character, starts with `openspec/specs/`, in which case the message SHALL show the path without that prefix, names the capability of the requirement's own specification, or repeats a path that another `Relies on:` line of the same requirement names.

Stele SHALL resolve a capability link against the capabilities of its scope and the planned folders. The capabilities of the current specifications are the directories under `openspec/specs/` that hold a specification; a change's are these together with every capability its delta specs declare. A planned folder is a directory under `openspec/specs/` that holds a `README.md` and no specification; a link to it SHALL resolve and be marked planned. Verification SHALL report `SPEC_LINK_UNKNOWN` as an error for a capability path that resolves to nothing, naming the path, the file, and the line; when only another active change's delta specs declare the capability, the message SHALL name that change. Capability links MAY cross targets and form cycles, and their findings SHALL be specification findings, so `--target` never hides them.

A capability link SHALL count among a requirement's `Relies on:` links when a change is checked for modifying a relied-on requirement. Removing or modifying requirements of a capability SHALL NOT report `SPEC_LINK_REMOVED` or `SPEC_LINK_UPSTREAM_CHANGED` for a requirement that relies on the capability as a whole: those diagnostics stay requirement-level.

#### Scenario: Rely on specified, new, and planned capabilities
Verification-ID: scn.speclinks.a0f60436ad64

- **WHEN** the same change is verified once in format version 1 and once in version 2, where a requirement's metadata block holds links to the current capability `domain/charges/property-charges`, to the capability `domain/charges/discounts` that the change's delta specs add, to the planned folder `domain/charges/accounting-labels`, which holds only a `README.md`, and to a current requirement ID
- **THEN** both runs resolve the four links in line order, the third marked planned and the fourth as a requirement link, the requirement text contains no `Relies on:` line, OpenSpec strict validation passes, and verification reports no link diagnostic

#### Scenario: Report unknown and malformed capability links
Verification-ID: scn.speclinks.6608099936e9

- **WHEN** a requirement of `apps/admin/settings/charge-types` has `Relies on:` lines naming `domain/charges/unknown`, `domain/charges/indexation`, which only another active change adds, `openspec/specs/domain/charges/property-charges`, `domain/charges/`, `../billing`, `Domain/Charges`, `apps/admin/settings/charge-types`, `domain/charges/property-charges (Property charges)`, and `domain/billing` twice
- **THEN** verification reports `SPEC_LINK_UNKNOWN` for the first two lines, the second naming the change that adds the capability, and `SPEC_LINK_MALFORMED` for the next six lines and the second `domain/billing` line, the message for the prefixed path showing `domain/charges/property-charges`, each with its file and line, and fails

#### Scenario: Keep capability links out of removal and impact
Verification-ID: scn.speclinks.924b635ea18d

- **WHEN** a current requirement of `community/rents` relies on the capability `domain/billing`, and a change removes one requirement of `domain/billing` and modifies the text of another
- **THEN** verification of the change reports neither `SPEC_LINK_REMOVED` nor `SPEC_LINK_UPSTREAM_CHANGED` for the `community/rents` requirement, and its capability link still resolves

### Requirement: Point prose dependencies to links
Verification-ID: req.speclinks.562028b93a20

A line of a requirement's body or of one of its scenarios whose text, after optional leading whitespace, starts with `Depends-On:` or `Depends on:` in any letter case SHALL stay part of the text it is in, and verification SHALL report `SPEC_LINK_PROSE` as a warning naming the file and line. Its message SHALL show the line rewritten as links to write in the requirement's metadata block: the text after the colon split at commas, each item trimmed, empty items dropped, and one `Relies on: <item>` line per item in the order written, in the metadata form of the file, the visible form in format version 1 or without a format version and `<!-- relies-on: <item> -->` in version 2. Items SHALL be shown as written, without checking them. Such a line outside a requirement SHALL produce no finding. `SPEC_LINK_PROSE` SHALL be a specification finding and SHALL NOT fail verification.

#### Scenario: Suggest links for Depends-On lines
Verification-ID: scn.speclinks.e2ae679729c0

- **WHEN** a version 1 requirement's body text is followed by the line `Depends-On: domain/charges/property-charges, domain/charges/accounting-labels`, one of its scenarios holds the line `depends on: req.domainchargeschargetypes.d6de4b0a7f23`, a version 2 requirement holds the line `Depends-On: domain/charges/allocation-rules`, and a `## Purpose` section holds a `Depends-On:` line
- **THEN** verification reports `SPEC_LINK_PROSE` as a warning for each of the three requirement lines with its file and line, the first message showing `Relies on: domain/charges/property-charges` and `Relies on: domain/charges/accounting-labels`, the second `Relies on: req.domainchargeschargetypes.d6de4b0a7f23`, and the third `<!-- relies-on: domain/charges/allocation-rules -->`, reports nothing for the `## Purpose` line, keeps every line in its text so approval digests do not change, and passes

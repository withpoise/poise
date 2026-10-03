<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Add a note to a reference
Verification-ID: req.specsources.924d632a1024

The value of a source line MAY end with a note: a few words of plain text saying what the source states, written after a separator, such as `notion REF-001 — A short note about the source.` Stele SHALL read the value in the tokens that `Reference sources from requirements and scenarios` defines, and:

- A separator SHALL be a token that is exactly `—` (U+2014 EM DASH) or exactly `--`, and that is not inside a code span. A token SHALL be inside a code span when the tokens before it hold an odd number of backtick characters in total.
- When the first token is not `none`, Stele SHALL split the value at its first separator. The tokens before it SHALL be read as `Reference sources from requirements and scenarios` reads a whole value, including its resolve part, which is therefore the last token before the separator, and its deprecated forms. The tokens after it, joined by single spaces, SHALL be the note.
- When the first token is `none`, every following token SHALL belong to the reason as before, except that a separator directly after `none` SHALL be removed. So `none — inferred from the legacy admin UI` and `none inferred from the legacy admin UI` have the same reason, and a separator after the first word of the reason is part of the reason. The reason SHALL be the reference's note.
- Any other dash, such as `-`, `–`, or a dash joined to a word such as `—note`, and a separator inside a code span, SHALL be reference text. Backtick characters SHALL have no other meaning: they stay in the reference and the note as written.

A note SHALL NOT be resolved, locked, or checked, whatever it holds: a link or a locator in a note is text. A note SHALL NOT change whether a reference is in use, its lock key, whether it satisfies `requireSources`, or whether it repeats another source line of the same heading, which compares source and reference only. Like the rest of a source line, a note SHALL NOT be part of the requirement's or scenario's text or of any approval digest. Verification SHALL report `SOURCE_REF_MALFORMED`, naming the file and line, for a separator without a token after it, including `none —`, and for a separator without a reference before it. A proposal's `## Sources` line SHALL accept a note as a specification's source line does.

A version 2 comment cannot hold `--`. When `stele ids --migrate` or `stele annotate` writes a version 1 source line as a comment, it SHALL write a `--` separator as `—`; a line that holds `--` anywhere else SHALL stay unconverted, as before.

Project and review snapshots SHALL give a reference its note as `note`, the field that carries the reason of a `none` reference, and its `reference` without the note. `sourceCoverage` SHALL identify a reference by source, reference, and resolve part only, and SHALL carry no note. A source line without a separator SHALL be read, and shown in every snapshot, exactly as before.

The `stele-propose` and `stele-plan` skills and the proposal template of the `stele` workflow schema that `stele init` installs SHALL show the note as an optional last part, `<source> <reference> — <note>`, saying in a few words what the source states.

#### Scenario: Read notes in both specification formats
Verification-ID: scn.specsources.f95f601f1115

- **WHEN** the same change is verified once in format version 1 and once in version 2, where a requirement's metadata block holds the references `notion REF-001 — A short note about the source.`, `notion REF-002 https://www.notion.so/acme/REF-002 — Second note — with a separator inside`, `legacy some rule legacy:src/a.rb#L10-L42 -- A short note.`, and ``refactor `item_kind` (`schema/kinds.ts`)``, the version 2 file writes each as a comment with `—` as its separator, and the project snapshot is composed for each
- **THEN** both runs read the reference `REF-001` with the note `A short note about the source.`, `REF-002` with the link as its resolve part and the note `Second note — with a separator inside`, `some rule` with the locator `src/a.rb#L10-L42` and the note `A short note.`, and ``` `item_kind` (`schema/kinds.ts`) ``` with its backticks and no note, report the same findings and no `SOURCE_REF_MALFORMED`, compute the same requirement text and approval digests as for the change without the notes, and both snapshots give each reference its `note`

#### Scenario: Keep other dashes and code spans in the reference
Verification-ID: scn.specsources.a2a22fbee1d3

- **WHEN** a scenario holds the references `notion REF-003 – an en dash`, `notion REF-004 —joined`, `notion REF-005 - a hyphen`, ``refactor `a -- b` helper``, and ``refactor `x — y` — the helper's rule``
- **THEN** the first four have the references `REF-003 – an en dash`, `REF-004 —joined`, `REF-005 - a hyphen`, and ``` `a -- b` helper ``` and no note, the fifth has the reference ``` `x — y` ``` and the note `the helper's rule`, and verification reports no source finding

#### Scenario: Give an assumption its reason after a separator
Verification-ID: scn.specsources.81c0f752724b

- **WHEN** a requirement holds the reference `none — inferred from the legacy admin UI`, one of its scenarios `none inferred — from the admin UI`, another `none -- see https://example.com/admin none:x`, and the project snapshot is composed
- **THEN** the references are `none` with the reasons `inferred from the legacy admin UI`, `inferred — from the admin UI`, and `see https://example.com/admin none:x`, none has a resolve part, verification reports no source finding and reads no lock, and the snapshot gives each reason as its `note`

#### Scenario: Reject an empty note and a repeated reference
Verification-ID: scn.specsources.8b0c1c93ce65

- **WHEN** one scenario holds the references `notion REF-001 —`, `notion — A note`, `none --`, `notion REF-002 — first note`, and `notion REF-002 — second note`
- **THEN** verification reports `SOURCE_REF_MALFORMED` for the first three lines and the fifth, each with its file and line, and fails

#### Scenario: Note the sources of a change
Verification-ID: scn.specsources.e1a99bf7daa8

- **WHEN** a proposal's `## Sources` section holds `- Source: linear ENG-412 — Asked for by a team.` and `<!-- source: notion REF-001 https://www.notion.so/acme/REF-001 — A short note about the source. -->`, and a plan-phase review of the change is composed
- **THEN** OpenSpec strict validation passes, verification reports no source finding, and the review's `changeSources` gives `ENG-412` the note `Asked for by a team.` and `REF-001` its link and the note `A short note about the source.`

#### Scenario: Write a note's separator as a comment
Verification-ID: scn.specsources.d4fb484b0556

- **WHEN** `stele ids --migrate` converts a version 1 delta spec whose requirement holds the visible source line with the value `legacy some rule -- A short note.`
- **THEN** the line becomes `<!-- source: legacy some rule — A short note. -->` on the same line with its line ending, every other byte is unchanged, and verification reads the same reference and note

#### Scenario: Install the note guidance
Verification-ID: scn.specsources.ec7e3c236b7e

- **WHEN** `stele init` installs the skills and the `stele` schema, and OpenSpec prints the instructions for a change's proposal
- **THEN** the installed `stele-propose` and `stele-plan` skills show the optional note after `—`, and the proposal template's `## Sources` section explains it

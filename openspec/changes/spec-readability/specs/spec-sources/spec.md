<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Add a note to a reference
Verification-ID: req.specsources.924d632a1024

The value of a source line MAY end with a note: a few words of plain text saying what the source states, written after a separator, such as `notion ADM-CHG-01 — Create/edit/deactivate charge types without code.` Stele SHALL read the value in the tokens that `Reference sources from requirements and scenarios` defines, and:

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

- **WHEN** the same change is verified once in format version 1 and once in version 2, where a requirement's metadata block holds the references `notion ADM-CHG-01 — Create/edit/deactivate charge types without code.`, `notion ADM-CHG-02 https://www.notion.so/acme/ADM-CHG-02 — VAT treatment — confirm with the accountant`, `legacy rent split legacy:app/models/rent.rb#L10-L42 -- Rent is split by weight.`, and ``refactor `charge_type` (`schema/billing/charge-config.ts`)``, the version 2 file writes each as a comment with `—` as its separator, and the project snapshot is composed for each
- **THEN** both runs read the reference `ADM-CHG-01` with the note `Create/edit/deactivate charge types without code.`, `ADM-CHG-02` with the link as its resolve part and the note `VAT treatment — confirm with the accountant`, `rent split` with the locator `app/models/rent.rb#L10-L42` and the note `Rent is split by weight.`, and ``` `charge_type` (`schema/billing/charge-config.ts`) ``` with its backticks and no note, report the same findings and no `SOURCE_REF_MALFORMED`, compute the same requirement text and approval digests as for the change without the notes, and both snapshots give each reference its `note`

#### Scenario: Keep other dashes and code spans in the reference
Verification-ID: scn.specsources.a2a22fbee1d3

- **WHEN** a scenario holds the references `notion ADM-CHG-03 – an en dash`, `notion ADM-CHG-04 —joined`, `notion ADM-CHG-05 - a hyphen`, ``refactor `a -- b` helper``, and ``refactor `x — y` — the helper's rule``
- **THEN** the first four have the references `ADM-CHG-03 – an en dash`, `ADM-CHG-04 —joined`, `ADM-CHG-05 - a hyphen`, and ``` `a -- b` helper ``` and no note, the fifth has the reference ``` `x — y` ``` and the note `the helper's rule`, and verification reports no source finding

#### Scenario: Give an assumption its reason after a separator
Verification-ID: scn.specsources.81c0f752724b

- **WHEN** a requirement holds the reference `none — inferred from the legacy admin UI`, one of its scenarios `none inferred — from the admin UI`, another `none -- see https://example.com/admin none:x`, and the project snapshot is composed
- **THEN** the references are `none` with the reasons `inferred from the legacy admin UI`, `inferred — from the admin UI`, and `see https://example.com/admin none:x`, none has a resolve part, verification reports no source finding and reads no lock, and the snapshot gives each reason as its `note`

#### Scenario: Reject an empty note and a repeated reference
Verification-ID: scn.specsources.8b0c1c93ce65

- **WHEN** one scenario holds the references `notion ADM-CHG-01 —`, `notion — Create charge types`, `none --`, `notion ADM-CHG-02 — first note`, and `notion ADM-CHG-02 — second note`
- **THEN** verification reports `SOURCE_REF_MALFORMED` for the first three lines and the fifth, each with its file and line, and fails

#### Scenario: Note the sources of a change
Verification-ID: scn.specsources.e1a99bf7daa8

- **WHEN** a proposal's `## Sources` section holds `- Source: linear ENG-412 — Asked for charge types per organisation.` and `<!-- source: notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01 — Create charge types without code. -->`, and a plan-phase review of the change is composed
- **THEN** OpenSpec strict validation passes, verification reports no source finding, and the review's `changeSources` gives `ENG-412` the note `Asked for charge types per organisation.` and `ADM-CHG-01` its link and the note `Create charge types without code.`

#### Scenario: Write a note's separator as a comment
Verification-ID: scn.specsources.d4fb484b0556

- **WHEN** `stele ids --migrate` converts a version 1 delta spec whose requirement holds the visible source line with the value `legacy rent split -- Rent is split by weight.`
- **THEN** the line becomes `<!-- source: legacy rent split — Rent is split by weight. -->` on the same line with its line ending, every other byte is unchanged, and verification reads the same reference and note

#### Scenario: Install the note guidance
Verification-ID: scn.specsources.ec7e3c236b7e

- **WHEN** `stele init` installs the skills and the `stele` schema, and OpenSpec prints the instructions for a change's proposal
- **THEN** the installed `stele-propose` and `stele-plan` skills show the optional note after `—`, and the proposal template's `## Sources` section explains it

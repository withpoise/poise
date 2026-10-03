<!-- stele: spec v1 -->
# spec-links Specification

## Purpose
Let a requirement declare that it relies on another requirement, in the same or another capability, so Stele resolves every link deterministically, guards relied-on behavior against silent removal, reports the impact of changing it, and lets people navigate between a feature and the rules it builds on.

## Requirements

### Requirement: Declare that a requirement relies on another
Verification-ID: req.speclinks.cf317d8dc9d6
A requirement MAY declare that it relies on another requirement with one or more `Relies on:` lines in the metadata block directly below its heading. Each line SHALL name exactly one requirement ID, optionally followed by whitespace and that requirement's title in parentheses, such as `Relies on: <requirement-id> (Charge rent on the first day of the month)`. The metadata block of a requirement heading SHALL hold its `Verification-ID:` line, at most one `Targets:` line, and any number of `Relies on:` lines, in any order, and a `Relies on:` line SHALL NOT end that block. A `Relies on:` line SHALL NOT be part of the requirement's text, so it never enters the index `text` of the requirement, a scenario's text, or an approval digest. Verification SHALL report, as errors:

- `SPEC_LINK_MALFORMED` for a line whose value is not a requirement ID, such as a scenario or evidence ID, whose title is not closed by a final `)`, that names the requirement's own ID, or that repeats an ID another `Relies on:` line of the same requirement names;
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

### Requirement: Resolve every link
Verification-ID: req.speclinks.aca53916780c
Stele SHALL resolve each link against the requirements that its scope declares. For the current specifications, these are the requirements under `openspec/specs`. For a change, these are the change's own requirements together with every current requirement that the change does not remove, so a link to a requirement that the change modifies resolves to the change's version. Links MAY cross capabilities, including nested capability paths such as `domain/billing` and `community/rents`, and MAY cross targets: a requirement of a targeted specification may rely on a requirement of an untargeted or differently targeted specification, and Stele SHALL NOT compare their targets. Links MAY form cycles between different requirements. Verification SHALL report:

- `SPEC_LINK_UNKNOWN` as an error for a link whose ID no requirement of the scope declares, naming the ID, the file, and the line; when only another active change declares the ID, the message SHALL name that change;
- `SPEC_LINK_TITLE_STALE` as a warning for a link whose title differs from the relied-on requirement's title after trimming surrounding whitespace, naming the current title.

Link findings SHALL be specification findings, so `--target` never hides them.

#### Scenario: Resolve links across capabilities and targets
Verification-ID: scn.speclinks.09272a05a3d6
- **WHEN** a requirement of `community/rents`, whose specification declares `targets: community, admin`, relies on a requirement of the untargeted `domain/billing` specification, and two requirements of `domain/cash-accounts` rely on each other
- **THEN** every link resolves to its requirement with the requirement's capability path, and verification reports no link diagnostic

#### Scenario: Report a dangling link
Verification-ID: scn.speclinks.99b0f34c27a6
- **WHEN** one requirement relies on an ID that nothing under `openspec/` declares, and another relies on an ID that only a different active change declares
- **THEN** verification reports `SPEC_LINK_UNKNOWN` for both links with their file and line, the second message names the change that declares the ID, and verification fails

#### Scenario: Warn about a stale link title
Verification-ID: scn.speclinks.4d59d0b0d9e8
- **WHEN** a link carries the title `Charge rent monthly` and the relied-on requirement is titled `Charge rent on the first day of the month`
- **THEN** verification reports `SPEC_LINK_TITLE_STALE` as a warning naming the current title, and the link still resolves

### Requirement: Guard relied-on requirements against removal
Verification-ID: req.speclinks.e792fc9b355a
When a change removes a requirement under `## REMOVED Requirements`, Stele SHALL find every current requirement that relies on it and that the change neither declares again, in an added, modified, or renamed requirement, nor removes. Verification of the change SHALL report one `SPEC_LINK_REMOVED` error for each such relying requirement, in both stages, at the line of the removed name, naming the removed requirement, the relying requirement's ID and title, and its capability path. A relying requirement that the change modifies SHALL be checked through its new version instead, so a link that the new version keeps is reported as `SPEC_LINK_UNKNOWN`. Stele SHALL NOT offer a way to acknowledge a removal without changing the relying requirements.

#### Scenario: Reject removing a relied-on requirement
Verification-ID: scn.speclinks.0e0b59ed27fa
- **WHEN** a change removes a requirement of `domain/billing` that one requirement of `community/rents` and one of `admin/rents` rely on, and the change touches neither of them
- **THEN** verification of the change reports two `SPEC_LINK_REMOVED` errors at the removed name, each naming one relying requirement with its title and capability path, and fails

#### Scenario: Accept a removal whose dependents change with it
Verification-ID: scn.speclinks.713eb0e74ae4
- **WHEN** a change removes a relied-on requirement, modifies one relying requirement so that it no longer relies on it, and removes the other relying requirement
- **THEN** verification of the change reports no `SPEC_LINK_REMOVED` or `SPEC_LINK_UNKNOWN` diagnostic

### Requirement: Report the impact of changing a relied-on requirement
Verification-ID: req.speclinks.fd9c08be768c
A change modifies a relied-on requirement when it declares a requirement whose ID a current requirement declares, and the change's version differs from the current one in its requirement text, its `Relies on:` links, or the titles or text of its scenarios. For each modified requirement and each current requirement that directly relies on it and that the change does not declare, verification of the change SHALL report one `SPEC_LINK_UPSTREAM_CHANGED` warning in both stages, at the modified requirement's heading in the delta spec, naming the relying requirement's ID, title, and capability path. The impact SHALL be direct only: requirements that rely on a relying requirement SHALL NOT be reported. Impact SHALL NOT fail verification, and SHALL NOT make any approval, execution outcome, or human review of the relying requirements stale.

#### Scenario: Report relying requirements across capabilities
Verification-ID: scn.speclinks.2a97be971cd2
- **WHEN** the installed `stele verify --change <change>` runs for an otherwise passing change that modifies the text of a `domain/billing` requirement that one requirement of `community/rents` and one of `admin/rents` rely on
- **THEN** the report lists two `SPEC_LINK_UPSTREAM_CHANGED` warnings, each naming one relying requirement with its title and capability path, the JSON document contains the same two warnings, and the command exits with code `0`

#### Scenario: Stay silent for unchanged and updated dependents
Verification-ID: scn.speclinks.ccca6509963f
- **WHEN** one change modifies a relied-on requirement without changing its text, links, or scenarios, and another change modifies a relied-on requirement together with its only relying requirement, which a third requirement relies on in turn
- **THEN** neither change reports `SPEC_LINK_UPSTREAM_CHANGED`, and no approval of a relying requirement's scenarios becomes stale

### Requirement: Keep projects without links unchanged
Verification-ID: req.speclinks.04949e02b4a8
In a project whose specifications declare no `Relies on:` lines, every command SHALL produce the same standard output, JSON documents, report files, index, and review snapshots, with the same digests, as before this change, byte for byte apart from the Stele version, and every existing approval SHALL stay valid.

#### Scenario: Produce identical output without links
Verification-ID: scn.speclinks.646dd7a196ab
- **WHEN** `stele validate --specs --json`, `stele index --change <change>`, and an implementation-phase `stele review --change <change>` run on a fixture project without links whose outputs were recorded before this change
- **THEN** the outputs, including the review snapshot digest, match the recorded ones byte for byte apart from the Stele version

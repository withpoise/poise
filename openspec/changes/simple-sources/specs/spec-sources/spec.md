<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Reference sources from requirements and scenarios
Verification-ID: req.specsources.5362cfff6707

A requirement or scenario MAY reference the sources of its behavior with one or more source lines in the metadata block directly below its heading. In a specification of format version 2, a source line SHALL be a metadata comment with the key `source`, written `<!-- source: <value> -->` and following the whole-line grammar of the `id` and `relies-on` comments; in format version 1 it SHALL be a visible line `Source: <value>`. Stele SHALL read a `source` comment exactly as a `Source:` line with the same value, and SHALL report a source line in the other version's form as `SPEC_METADATA_FORM`, as for the other metadata keys. `stele ids --migrate` and `stele annotate` SHALL convert source lines between the two forms as they convert links.

The value SHALL be `<source> <reference> [<resolve>]`, or the word `none` optionally followed by a free-text reason, such as `none inferred from the legacy admin UI`, which marks behavior that no source supports, such as an agent's assumption. Stele SHALL split the value into tokens at runs of spaces and tabs and read them as follows:

- When the first token is `none`, every following token SHALL belong to the reason, joined by single spaces, and the reference SHALL have no resolve part, whatever its tokens: `none` is never resolved.

- Otherwise the first token SHALL be the source name: a lowercase letter followed by lowercase letters, digits, or hyphens, other than `none`.
- When the value has at least three tokens and its last token is a resolve part, that token SHALL be the reference's resolve part, and the tokens between the source name and it SHALL be the reference. Otherwise every token after the source name SHALL belong to the reference, so with exactly two tokens the second is always the reference.
- A token SHALL be a resolve part when it is a link, which starts with `http://` or `https://`, or a locator, which starts with the reference's own source name followed by `:`. Any other token, such as `note:pricing`, a locator prefix of another source, or a quoted or parenthesized word, SHALL be reference text.
- The reference SHALL be its tokens joined by single spaces. It is free text: quotes, parentheses, commas, and colons have no meaning to Stele.
- The locator of a resolve part SHALL be the text after `<source>:`, which Stele passes to the source's adapter unchanged. A link SHALL be shown as a link and is never resolved.

Until Stele 0.1.0, Stele SHALL also accept the forms of 0.1.0-rc.18, each with a `SOURCE_REF_DEPRECATED` warning that names the file and line and shows the line rewritten: `none assumption` SHALL be read as `none` without a reason, and when a value of at least three tokens other than `none` ends with `derived-from`, `contradicts`, `dropped`, or `assumption`, that word SHALL be removed before the resolve part is recognized.

The metadata block of a heading SHALL hold its Verification-ID, at most one `Targets:` line, a requirement's links, and any number of source lines, in any order, and a source line SHALL NOT end the block. A source line in the metadata block SHALL NOT be part of the requirement's or scenario's text, so it never enters the index `text`, a scenario's steps, or an approval digest. Verification SHALL report, naming the file and line:

- `SOURCE_REF_MALFORMED`, as an error, for a value without a reference, with a first token that is not a source name or `none`, with a resolve part that starts with `http://` or `https://` but is not an absolute URL with a host, with a locator that is empty, or that repeats the source and reference of another source line of the same heading;
- `SOURCE_REF_MISPLACED`, as a warning, for a source line outside the metadata block of a requirement or scenario heading. The line SHALL stay part of the text it is in, and the message SHALL show it rewritten to be moved directly below the heading: its value unchanged when it starts with a source name or `none`, and otherwise prefixed with `<source>`.

Source findings SHALL be specification findings, so `--target` never hides them.

#### Scenario: Read references in both specification formats
Verification-ID: scn.specsources.e4e5b278cff1

- **WHEN** the same change is verified once in format version 1 and once in version 2, where a requirement's metadata block holds its ID, a link, a `Targets:` line, and the references `notion ADM-CHG-01`, `refactor charge_type (schema/billing/charge-config.ts)`, and `legacy rent split legacy:app/models/rent.rb#L10-L42`, and one of its scenarios holds the reference `none`, and the version 2 files write each metadata line as its comment
- **THEN** both runs read the same references in line order, the second with the reference `charge_type (schema/billing/charge-config.ts)` and no resolve part and the third with the reference `rent split` and the locator `app/models/rent.rb#L10-L42`, report the same findings and requirement and scenario texts, compute the same approval digests as for the change without the references, OpenSpec strict validation passes, and archiving the change with the bundled OpenSpec keeps every reference directly below its heading

#### Scenario: Reject malformed references
Verification-ID: scn.specsources.54e161fd996e

- **WHEN** one scenario holds the references `notion`, `ADM-CHG-01, ADM-CHG-02`, `notion ADM-CHG-01 https://`, `legacy rent split legacy:`, and `notion ADM-CHG-01` twice
- **THEN** verification reports `SOURCE_REF_MALFORMED` for the first four lines and the second repeated line, each with its file and line, and fails

#### Scenario: Convert references between the two forms
Verification-ID: scn.specsources.68c011533a0d

- **WHEN** `stele ids --migrate` converts a version 1 delta spec whose requirement holds the visible source line with the value `legacy rent split legacy:app/models/rent.rb#L10-L42`
- **THEN** the line becomes `<!-- source: legacy rent split legacy:app/models/rent.rb#L10-L42 -->` on the same line with its line ending, every other byte is unchanged, and verification reads the same reference

#### Scenario: Recognize the resolve part
Verification-ID: scn.specsources.319acd1ab6a6
- **WHEN** a scenario holds the references `notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01-3f2a9c`, `notion ADM-CHG-02 notion:3f2a9c`, `notion https://www.notion.so/acme/ADM-CHG-03`, `notion meeting note:pricing`, `linear ENG-412 notion:3f2a9c`, `notion glossary "Charge type"`, and `refactor charge_type (schema/billing/charge-config.ts)`
- **THEN** the first has the reference `ADM-CHG-01` and the link as its resolve part, the second the reference `ADM-CHG-02` and the locator `3f2a9c`, and the others no resolve part and the references `https://www.notion.so/acme/ADM-CHG-03`, `meeting note:pricing`, `ENG-412 notion:3f2a9c`, `glossary "Charge type"`, and `charge_type (schema/billing/charge-config.ts)`, and verification reports no malformed reference

#### Scenario: Give an assumption a reason
Verification-ID: scn.specsources.ca5acc1672b0
- **WHEN** a requirement holds the reference `none inferred from the legacy admin UI`, one of its scenarios `none see https://example.com/admin none:x`, and another `none`, and the project snapshot is composed
- **THEN** the first is `none` with the reason `inferred from the legacy admin UI`, the second `none` with the reason `see https://example.com/admin none:x` and no resolve part, the third `none` without a reason, verification reports no source finding and reads no lock, and the snapshot gives the first two their reasons as `note` and the third no `note`

#### Scenario: Warn about source lines in prose
Verification-ID: scn.specsources.7c17d02a1baf
- **WHEN** a requirement's body text is followed by the lines `Source: ADM-CHG-01, ADM-CHG-02, glossary "Charge type"` and `Source: notion ADM-CHG-03`, and verification runs
- **THEN** it reports `SOURCE_REF_MISPLACED` as a warning for each line with its file and line, the first message shows the line rewritten as `Source: <source> ADM-CHG-01, ADM-CHG-02, glossary "Charge type"` and the second as `Source: notion ADM-CHG-03`, both lines stay part of the requirement's text, and verification passes

#### Scenario: Accept the deprecated relations with a warning
Verification-ID: scn.specsources.6583cb157502
- **WHEN** a scenario holds the references `legacy app/models/rent.rb#L10-L42 contradicts`, `notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01 dropped`, `none assumption`, and `notion contradicts`
- **THEN** the first has the reference `app/models/rent.rb#L10-L42` and no resolve part, the second the reference `ADM-CHG-01` and the link, the third is `none` without a reason, each of the three with a `SOURCE_REF_DEPRECATED` warning showing its line rewritten, the fourth has the reference `contradicts` and no warning, and verification passes

### Requirement: Reference the sources of a change in its proposal
Verification-ID: req.specsources.1afc3ec53695

A change's `proposal.md` MAY have a `## Sources` section: the lines after a level-two heading whose text is exactly `Sources`, up to the next level-one or level-two heading. Every line of the section that is a source line in either form, a `<!-- source: … -->` comment or a `Source: …` line, optionally preceded by a `- ` or `* ` list marker, SHALL be one change-level reference with the value grammar and diagnostics of a specification's source line, naming `proposal.md` and the line. Both forms MAY appear in one proposal. Other lines of the section SHALL be prose for readers, and source lines outside the section SHALL be ordinary text without any finding. Change-level references SHALL apply to every requirement and scenario that the change's delta specs add, modify, or rename, and to no removed requirement. Verification of a change SHALL check its change-level references exactly as it checks a specification's references. A proposal with a `## Sources` section SHALL pass the bundled OpenSpec's strict validation.

#### Scenario: Apply a change's sources to its behavior
Verification-ID: scn.specsources.1980f6ff755c

- **WHEN** a proposal's `## Sources` section holds a prose line, `- Source: linear ENG-412`, `<!-- source: notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01 -->`, and `- Source: notion pricing page notion:3f2a9c`, the change's delta spec adds one requirement and modifies another, and the lock has an entry for the locator `3f2a9c` of `notion`, a `recorded` source
- **THEN** the change has the three change-level references in line order, each applies to every requirement and scenario of the change, the prose line is no reference, OpenSpec strict validation passes, and verification reports no source finding

#### Scenario: Report a malformed change-level reference
Verification-ID: scn.specsources.e8f249a7d09f

- **WHEN** a proposal's `## Sources` section holds `- Source: linear` and its `## Why` section holds a line `Source: customer interviews`
- **THEN** verification reports `SOURCE_REF_MALFORMED` for the first line with `proposal.md` and its line number, reports nothing for the line in `## Why`, and fails

### Requirement: Register sources in the project configuration
Verification-ID: req.specsources.9e29afe95214

The `sources` object of `stele.config.json` is optional. A project without `sources` SHALL accept every source name as attribution and SHALL report no finding about source names. When present, `sources` SHALL map each source name to its configuration. A source name SHALL follow the reference grammar and SHALL NOT be `none`. A configuration MAY have a `title`, a non-empty single-line display name that snapshots show beside the source name, and MAY have an `adapter`, which is `git`, `command`, `mcp`, or `recorded`. A configuration without `adapter` SHALL have no field other than `title`, and its references are attribution only. A configuration with an `adapter` SHALL have the options of that adapter and MAY have `excerpt`, a boolean that defaults to `true`; with `false` the lock stores no excerpt text for the source. The options SHALL be:

- `git`: `repository`, a path relative to the project root or an `https:`, `ssh:`, or `file:` URL; `revision`, a full commit name of 40 or 64 lowercase hexadecimal characters; and an optional `browse` URL template that may use `{revision}`, `{path}`, and `{lines}`;
- `command` and `mcp`: `command`, a non-empty argument list that Stele starts without a shell; an optional `timeout` duration, by default `60s`; and for `command` an optional `options` object that Stele passes to the adapter unchanged;
- `recorded`: no options.

A configuration with an unknown field or an invalid value SHALL stop every command that reads the configuration with exit code `2`, naming the source and the field. When the configuration declares at least one source, verification SHALL report `SOURCE_UNKNOWN` as a warning for a reference whose source name it does not declare, naming the file, the line, and the declared names, and SHALL otherwise treat the reference as attribution, resolving nothing. Credentials SHALL NOT be part of the configuration: Stele starts an adapter with its own environment, from which the adapter reads them.

#### Scenario: Warn about a reference to an undeclared source
Verification-ID: scn.specsources.33106a624df4

- **WHEN** the configuration declares the sources `legacy` and `notion`, and a scenario holds the reference `jira PROJ-12`
- **THEN** verification reports `SOURCE_UNKNOWN` as a warning for that line, naming `jira` and the declared sources `legacy` and `notion`, and passes

#### Scenario: Reject an invalid source configuration
Verification-ID: scn.specsources.f2e6c089417a

- **WHEN** `stele verify` runs, in turn, with a source named `none`, a `git` source whose `revision` is `main`, a `command` source with an empty `command`, a `recorded` source with a field `token`, a source whose `title` is empty, and a source without `adapter` that has `excerpt`
- **THEN** each run prints no report, names the source and the field, and exits with code `2`

#### Scenario: Attribute behavior without registering sources
Verification-ID: scn.specsources.97e54e62d47e
- **WHEN** a project without `sources` has specifications that reference `notion ADM-CHG-01` and `refactor charge_type (schema/billing/charge-config.ts)` and no lock, and then the configuration declares only `notion` as `{"title": "Colochousing Notion"}`
- **THEN** the first verification reports no source finding and reads no lock, the project snapshot gives both references without `sourceTitle`, and after the configuration change the snapshot gives the `notion` reference the `sourceTitle` `Colochousing Notion` and verification reports one `SOURCE_UNKNOWN` warning, for `refactor`, and passes

### Requirement: Resolve Git sources at a pinned revision
Verification-ID: req.specsources.c325666c5961

A `git` source SHALL resolve the locator of a reference's resolve part, such as `legacy:app/models/rent.rb#L10-L42`, when the locator has the form `<path>`, `<path>#L<start>`, or `<path>#L<start>-L<end>`, where the path is repository-relative after percent-decoding, has no empty, `.`, or `..` segment, and does not start with `/`, `start` is at least `1`, and `end` is not below `start`. The path SHALL name a regular file of at most 1 MiB of UTF-8 text without NUL bytes in the commit `revision`, and the lines SHALL exist in it. The resolved text SHALL be the exact bytes of the selected lines including their line endings, or of the whole file without a line range; the title SHALL be the path followed by `:<start>` or `:<start>-<end>` when a range is given; the version SHALL be the revision; the adapter SHALL be named `git` with version `1`; and the URL SHALL be the `browse` template with `{revision}`, `{path}`, and `{lines}` replaced, where `{lines}` is `#L<start>`, `#L<start>-L<end>`, or empty, and absent without a template. A repository given by URL SHALL be fetched at the revision into `.stele/cache/sources/<name>.git` by `stele sources resolve` and `stele sources refresh` only.

Verification SHALL check every lock entry of a `git` source that a reference in its scope uses against the entry's own version, reading only the local repository or cache and never the network. It SHALL report `SOURCE_LOCATOR_UNRESOLVED` as an error when the path or lines do not resolve at that version, and `SOURCE_LOCK_MISMATCH` as an error when the resolved text's digest differs from the entry's digest. When the repository or the version is not available locally, it SHALL report one `SOURCE_REPOSITORY_UNAVAILABLE` warning for the source, naming `stele sources resolve`, and SHALL still check the entries against the lock alone.

#### Scenario: Resolve a legacy codebase and an abandoned branch
Verification-ID: scn.specsources.d790aea6bc2b

- **WHEN** the source `legacy` is a sibling repository pinned at commit `A` with a `browse` template, the source `refactor` is the project's own repository pinned at the last commit `B` of an abandoned branch, and `stele sources resolve` runs for the references `legacy rent split legacy:app/models/rent.rb#L10-L12` and `refactor split helper refactor:lib/split.ts`
- **THEN** the lock records, under the locators `app/models/rent.rb#L10-L12` and `lib/split.ts`, the exact bytes of lines 10 to 12 with their line endings and the whole of `lib/split.ts` as excerpts, their `sha256:` digests, the titles `app/models/rent.rb:10-12` and `lib/split.ts`, the versions `A` and `B`, and the expanded URL for the first only, and later commits to either repository change neither the lock nor the verification result

#### Scenario: Refuse a locator that does not resolve
Verification-ID: scn.specsources.5876f181f3c8

- **WHEN** `stele sources resolve` runs for references to a path that does not exist at the pinned revision, to `#L90-L95` of a 40-line file, and to `../secrets.yml`, and a lock entry was edited by hand to name lines that do not exist at its version
- **THEN** resolve reports the first three with their reasons, writes no entry for them, and exits with code `1`, and verification reports `SOURCE_LOCATOR_UNRESOLVED` for the edited entry and fails

#### Scenario: Check the lock offline
Verification-ID: scn.specsources.fb8d77c34c67

- **WHEN** a lock entry's excerpt and digest are edited by hand, and verification runs once with the source's repository present and once with it moved away and without network access
- **THEN** the first run reports `SOURCE_LOCK_MISMATCH` naming the reference and fails, and the second run reports one `SOURCE_REPOSITORY_UNAVAILABLE` warning for the source and still reports the mismatch from the lock alone

### Requirement: Lock what every reference resolved to
Verification-ID: req.specsources.96f55b00e24d

The lock SHALL be the committed file `openspec/sources.lock.json`, holding `schemaVersion` `1` and an `entries` list with one entry per source and locator, ordered by source name and then locator in byte order. Each entry SHALL hold the source, locator, adapter name and, except for a recorded entry, its version, title, digest, the excerpt and whether it was cut unless the source disables excerpts, the time it was resolved in UTC to the second, and the URL and version when known, and MAY hold drift. Stele SHALL write the lock deterministically, with two-space indentation and a final line feed, and SHALL rewrite an entry only when its content changes.

The references in use SHALL be the references whose resolve part is a locator of a configured source with an adapter, in the current specifications, in the delta specs of every active change, and in the change-level references of every active and archived change's proposal. A reference without a resolve part, a reference whose resolve part is a link, `none`, and a locator of a source without an adapter SHALL never be in use: they never need a lock entry, are never checked against the lock, and never drift. `stele sources resolve [--json]` SHALL add an entry for every reference in use without one, fetching Git sources given by URL as needed, list the references of `recorded` sources without an entry as needing `stele sources record`, remove every entry no reference uses, and leave every other entry byte for byte unchanged. It SHALL report what it added, removed, and could not resolve, SHALL exit with code `0` only when every reference in use has an entry, and SHALL write no lock file when none exists and no reference is in use.

Verification SHALL read only the lock and Git and SHALL NOT start an adapter. It SHALL report, as errors naming the file and line, `SOURCE_UNRESOLVED` for a reference in use of its scope, including the change's change-level references, without a lock entry, naming `stele sources resolve` and `stele sources record`; `SOURCE_LOCK_MISMATCH` for an entry whose excerpt was not cut and whose digest differs from the excerpt's; and `SOURCE_LOCK_MALFORMED`, once, for a lock that is not valid, after which every reference in use of the scope is unresolved. A scope without a reference in use SHALL NOT read the lock. Verification SHALL NOT check archived changes.

#### Scenario: Fill the lock and change nothing on a second run
Verification-ID: scn.specsources.348220ff7a15

- **WHEN** `stele sources resolve` runs in a project whose lock has an entry still in use, an entry no reference uses any more, and no entry for the new reference `notion ADM-CHG-04 notion:7a6b5c` of an active change's delta spec, whose specifications also hold references without a resolve part and with links, and then runs again
- **THEN** the first run adds the entry for `7a6b5c`, removes the unused one, keeps the other byte for byte, adds nothing for the references without a locator, reports both changes, and exits with code `0`, and the second run writes nothing and exits with code `0`

#### Scenario: Verify references against the lock alone
Verification-ID: scn.specsources.cbed124ad940

- **WHEN** a change's proposal has the reference `linear ENG-412 linear:ENG-412` without a lock entry, one of its scenarios has a reference with a locator whose entry's excerpt was edited by hand, and its `command` source's adapter records every time it is started
- **THEN** verification reports `SOURCE_UNRESOLVED` at the proposal's line naming both commands and `SOURCE_LOCK_MISMATCH` for the edited entry, fails, and the adapter was never started

### Requirement: Require sources by policy
Verification-ID: req.specsources.577310ca31fc

The `requireSources` field of `stele.config.json` SHALL be `off`, `warn`, or `error`, and SHALL default to `off`. Under `warn` or `error`, verification of a change SHALL report `SOURCE_MISSING`, with that severity, at the heading of each requirement and scenario that the change's delta specs add, modify, or rename and that has no reference of its own, of its requirement when it is a scenario, or of the change's proposal. Every well-formed reference SHALL count, whether or not it has a resolve part, and so SHALL `none`, with or without a reason. Current specifications SHALL NOT be checked. Any other value SHALL stop the command with exit code `2`, naming the accepted values.

#### Scenario: Report behavior without a source
Verification-ID: scn.specsources.a81b95630d06

- **WHEN** a change adds a requirement with two scenarios, the requirement and one scenario have no reference, the other scenario has `none`, and its proposal has no `## Sources` section, and verification runs under `warn` and then under `error`
- **THEN** both runs report `SOURCE_MISSING` for the requirement and the scenario without a reference, the first as warnings with exit code `0` and the second as errors with exit code `1`, and a third run under `error` after the reference `notion ADM-CHG-01`, without a resolve part, is added to the proposal's `## Sources` section reports no `SOURCE_MISSING`

### Requirement: Guide agents to cite what they read
Verification-ID: req.specsources.5feb257a1c4c

The `stele-propose` and `stele-plan` skills and the `stele` workflow schema that `stele init` installs SHALL tell agents to cite a source as `<source> <reference>`, naming what they read in their own words, such as a requirement code or a file; to put the ticket, document, or message that motivated a change in its proposal's `## Sources` section; to add a reference to a requirement or scenario only for a more specific source; to reference only what they actually read, and to write `none`, optionally followed by a short reason, for behavior they inferred; to add a resolve part only when they have one, the link they opened or `<source>:<locator>` for a source with an adapter; to run `stele sources resolve`, or `stele sources record` with exactly what they read for a source they reached through their own tools, before reporting a plan with a locator; to state a deliberate difference from a source in the requirement's text; and, when verification reports drift, to show the recorded and the observed content and ask the human before running `stele sources accept`. The schema's proposal template SHALL contain an optional `## Sources` section that explains the reference format.

#### Scenario: Install the citation guidance
Verification-ID: scn.specsources.20f8a2796c54

- **WHEN** `stele init` installs the skills and the `stele` schema, and OpenSpec prints the instructions for a change's proposal
- **THEN** the installed `stele-propose` and `stele-plan` skills contain each instruction, and the proposal template in the instructions contains the optional `## Sources` section

## ADDED Requirements

### Requirement: Resolve a reference only through its resolve part
Verification-ID: req.specsources.66dec2ed2552

A reference SHALL be resolved only through its resolve part. A reference without one is attribution: Stele shows its source and reference text and resolves nothing. A link SHALL be shown as the reference's URL and SHALL NOT be resolved, locked, or checked for drift, whatever the source's configuration. A locator SHALL be resolved through the reference's source's adapter and locked as the lock requirement describes. When the reference's source has no adapter, because the configuration declares no sources or declares that source with only a `title`, verification SHALL report `SOURCE_NO_ADAPTER` as a warning naming the file, the line, and the source; for a source that a configuration with sources does not declare, the `SOURCE_UNKNOWN` warning SHALL be its only finding. Either way verification SHALL report neither `SOURCE_UNRESOLVED` nor any other lock finding for the reference, and the reference SHALL be shown as attribution with its resolve part.

#### Scenario: Link a reference without locking it
Verification-ID: scn.specsources.7b2e2f4fa03e
- **WHEN** `notion` is a `recorded` source, a scenario holds the references `notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01-3f2a9c` and `notion ADM-CHG-02`, the project has no lock, and `stele sources resolve`, `stele sources refresh`, and verification run
- **THEN** no lock file is written, verification reports no source finding, and the review snapshot gives the first reference the link as its `url` and neither reference `resolved` or `unresolved`

#### Scenario: Warn about a locator that no adapter resolves
Verification-ID: scn.specsources.53408fc84281
- **WHEN** the configuration declares `notion` with only a title and a scenario references `notion ADM-CHG-01 notion:3f2a9c`, and a project without `sources` has a scenario that references `jira PROJ-12 jira:PROJ-12`
- **THEN** each verification reports one `SOURCE_NO_ADAPTER` warning naming the source and the line, no `SOURCE_UNRESOLVED` and no `SOURCE_UNKNOWN`, and passes, and `stele sources resolve` writes no lock entry

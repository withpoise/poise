<!-- stele: spec v1 -->
## Purpose

Let specifications and change proposals record where their behavior came from, such as tickets, documents, messages, and other codebases, through sources that each project configures and pluggable adapters resolve, so Stele verifies every reference offline against a committed lock, reports when a source changes, and shows provenance in review.

## ADDED Requirements

### Requirement: Reference sources from requirements and scenarios
Verification-ID: req.specsources.5362cfff6707

A requirement or scenario MAY reference the sources of its behavior with one or more source lines in the metadata block directly below its heading. In a specification of format version 2, a source line SHALL be a metadata comment with the key `source`, written `<!-- source: <value> -->` and following the whole-line grammar of the `id` and `relies-on` comments; in format version 1 it SHALL be a visible line `Source: <value>`. Stele SHALL read a `source` comment exactly as a `Source:` line with the same value, and SHALL report a source line in the other version's form as `SPEC_METADATA_FORM`, as for the other metadata keys. `stele ids --migrate` and `stele annotate` SHALL convert source lines between the two forms as they convert links.

The value SHALL be a source name, a locator, and an optional relation, separated by spaces or tabs, or the word `none` followed by the relation `assumption`. A source name SHALL be a lowercase letter followed by lowercase letters, digits, or hyphens. A locator SHALL be non-empty text without whitespace, which Stele passes to the source's adapter unchanged; a locator that needs `--` SHALL write a hyphen as `%2D`. The relation SHALL be one of:

- `derived-from`, the default when no relation is written: the behavior is taken from the source;
- `contradicts`: the behavior deliberately differs from what the source says or does;
- `dropped`: behavior of the source is deliberately not carried over, as the requirement or scenario states;
- `assumption`: the behavior is inferred rather than stated by the source; `none assumption` marks behavior that no source supports.

The metadata block of a heading SHALL hold its Verification-ID, at most one `Targets:` line, a requirement's links, and any number of source lines, in any order, and a source line SHALL NOT end the block. A source line SHALL NOT be part of the requirement's or scenario's text, so it never enters the index `text`, a scenario's steps, or an approval digest. Verification SHALL report, as errors naming the file and line:

- `SOURCE_REF_MALFORMED` for a value without a locator, with an unknown relation or more than three tokens, with `none` not followed by exactly `assumption`, or that repeats the source and locator of another source line of the same heading;
- `SOURCE_REF_MISPLACED` for a source line outside the metadata block of a requirement or scenario heading.

Source findings SHALL be specification findings, so `--target` never hides them.

#### Scenario: Read references in both specification formats
Verification-ID: scn.specsources.e4e5b278cff1

- **WHEN** the same change is verified once in format version 1 and once in version 2, where a requirement's metadata block holds its ID, a link, a `Targets:` line, and the references `legacy app/models/rent.rb#L10-L42` and `notion 3f2a9c contradicts`, and one of its scenarios holds the reference `none assumption`, and the version 2 files write each metadata line as its comment
- **THEN** both runs read the same references in line order, the first with relation `derived-from`, report the same findings and requirement and scenario texts, compute the same approval digests as for the change without the references, OpenSpec strict validation passes, and archiving the change with the bundled OpenSpec keeps every reference directly below its heading

#### Scenario: Reject malformed and misplaced references
Verification-ID: scn.specsources.54e161fd996e

- **WHEN** one scenario holds the references `legacy`, `legacy app.rb copied`, `none`, `none derived-from`, `legacy app.rb derived-from extra`, and `legacy app.rb` twice, and a requirement holds a source line after its body text
- **THEN** verification reports `SOURCE_REF_MALFORMED` for the first five lines and the second repeated line, and `SOURCE_REF_MISPLACED` for the line after the body text, each with its file and line, and fails

#### Scenario: Convert references between the two forms
Verification-ID: scn.specsources.68c011533a0d

- **WHEN** `stele ids --migrate` converts a version 1 delta spec whose requirement holds `Source: legacy app/models/rent.rb#L10-L42 contradicts`
- **THEN** the line becomes `<!-- source: legacy app/models/rent.rb#L10-L42 contradicts -->` on the same line with its line ending, every other byte is unchanged, and verification reads the same reference

### Requirement: Reference the sources of a change in its proposal
Verification-ID: req.specsources.1afc3ec53695

A change's `proposal.md` MAY have a `## Sources` section: the lines after a level-two heading whose text is exactly `Sources`, up to the next level-one or level-two heading. Every line of the section that is a source line in either form, a `<!-- source: … -->` comment or a `Source: …` line, optionally preceded by a `- ` or `* ` list marker, SHALL be one change-level reference with the value grammar and diagnostics of a specification's source line, naming `proposal.md` and the line. Both forms MAY appear in one proposal. Other lines of the section SHALL be prose for readers, and source lines outside the section SHALL be ordinary text. Change-level references SHALL apply to every requirement and scenario that the change's delta specs add, modify, or rename, and to no removed requirement, except that a change-level reference with the relation `dropped` SHALL record source material the change deliberately does not carry over, whether or not a requirement or scenario mentions it, and SHALL apply to no requirement or scenario. Verification of a change SHALL check its change-level references against the registry and the lock exactly as it checks a specification's references. A proposal with a `## Sources` section SHALL pass the bundled OpenSpec's strict validation.

#### Scenario: Apply a change's sources to its behavior
Verification-ID: scn.specsources.1980f6ff755c

- **WHEN** a proposal's `## Sources` section holds a prose line, `- Source: linear ENG-412`, `<!-- source: notion 3f2a9c -->`, and `- Source: legacy app/exports/csv.rb dropped`, and the change's delta spec adds one requirement and modifies another, none of which mentions CSV export, and the lock has entries for the three references
- **THEN** the change has the three change-level references in line order, the first two apply to every requirement and scenario of the change, the `dropped` reference is recorded for the change and applies to none of them, the prose line is no reference, OpenSpec strict validation passes, and verification reports no source finding

#### Scenario: Report a malformed change-level reference
Verification-ID: scn.specsources.e8f249a7d09f

- **WHEN** a proposal's `## Sources` section holds `- Source: linear` and its `## Why` section holds a line `Source: customer interviews`
- **THEN** verification reports `SOURCE_REF_MALFORMED` for the first line with `proposal.md` and its line number, reports nothing for the line in `## Why`, and fails

### Requirement: Register sources in the project configuration
Verification-ID: req.specsources.9e29afe95214

The `sources` object of `stele.config.json` SHALL map each source name to its configuration, and a project without `sources` SHALL have no sources. A source name SHALL follow the reference grammar and SHALL NOT be `none`. Each configuration SHALL have an `adapter`, which is `git`, `command`, `mcp`, or `recorded`, the options of that adapter, and MAY have `excerpt`, a boolean that defaults to `true`; with `false` the lock stores no excerpt text for the source. The options SHALL be:

- `git`: `repository`, a path relative to the project root or an `https:`, `ssh:`, or `file:` URL; `revision`, a full commit name of 40 or 64 lowercase hexadecimal characters; and an optional `browse` URL template that may use `{revision}`, `{path}`, and `{lines}`;
- `command` and `mcp`: `command`, a non-empty argument list that Stele starts without a shell; an optional `timeout` duration, by default `60s`; and for `command` an optional `options` object that Stele passes to the adapter unchanged;
- `recorded`: no options.

A configuration with an unknown field or an invalid value SHALL stop every command that reads the configuration with exit code `2`, naming the source and the field. Verification SHALL report `SOURCE_UNKNOWN` as an error for a reference whose source name the configuration does not declare, naming the file, the line, and the declared names. Credentials SHALL NOT be part of the configuration: Stele starts an adapter with its own environment, from which the adapter reads them.

#### Scenario: Report a reference to an undeclared source
Verification-ID: scn.specsources.33106a624df4

- **WHEN** the configuration declares the sources `legacy` and `notion`, and a scenario holds the reference `jira PROJ-12`
- **THEN** verification reports `SOURCE_UNKNOWN` for that line, naming `jira` and the declared sources `legacy` and `notion`, and fails

#### Scenario: Reject an invalid source configuration
Verification-ID: scn.specsources.f2e6c089417a

- **WHEN** `stele verify` runs, in turn, with a source named `none`, a `git` source whose `revision` is `main`, a `command` source with an empty `command`, and a `recorded` source with a field `token`
- **THEN** each run prints no report, names the source and the field, and exits with code `2`

### Requirement: Resolve Git sources at a pinned revision
Verification-ID: req.specsources.c325666c5961

A `git` source SHALL resolve a locator of the form `<path>`, `<path>#L<start>`, or `<path>#L<start>-L<end>`, where the path is repository-relative after percent-decoding, has no empty, `.`, or `..` segment, and does not start with `/`, `start` is at least `1`, and `end` is not below `start`. The path SHALL name a regular file of at most 1 MiB of UTF-8 text without NUL bytes in the commit `revision`, and the lines SHALL exist in it. The resolved text SHALL be the exact bytes of the selected lines including their line endings, or of the whole file without a line range; the title SHALL be the path followed by `:<start>` or `:<start>-<end>` when a range is given; the version SHALL be the revision; the adapter SHALL be named `git` with version `1`; and the URL SHALL be the `browse` template with `{revision}`, `{path}`, and `{lines}` replaced, where `{lines}` is `#L<start>`, `#L<start>-L<end>`, or empty, and absent without a template. A repository given by URL SHALL be fetched at the revision into `.stele/cache/sources/<name>.git` by `stele sources resolve` and `stele sources refresh` only.

Verification SHALL check every lock entry of a `git` source that a reference in its scope uses against the entry's own version, reading only the local repository or cache and never the network. It SHALL report `SOURCE_LOCATOR_UNRESOLVED` as an error when the path or lines do not resolve at that version, and `SOURCE_LOCK_MISMATCH` as an error when the resolved text's digest differs from the entry's digest. When the repository or the version is not available locally, it SHALL report one `SOURCE_REPOSITORY_UNAVAILABLE` warning for the source, naming `stele sources resolve`, and SHALL still check the entries against the lock alone.

#### Scenario: Resolve a legacy codebase and an abandoned branch
Verification-ID: scn.specsources.d790aea6bc2b

- **WHEN** the source `legacy` is a sibling repository pinned at commit `A` with a `browse` template, the source `refactor` is the project's own repository pinned at the last commit `B` of an abandoned branch, and `stele sources resolve` runs for the references `legacy app/models/rent.rb#L10-L12` and `refactor lib/split.ts`
- **THEN** the lock records the exact bytes of lines 10 to 12 with their line endings and the whole of `lib/split.ts` as excerpts, their `sha256:` digests, the titles `app/models/rent.rb:10-12` and `lib/split.ts`, the versions `A` and `B`, and the expanded URL for the first only, and later commits to either repository change neither the lock nor the verification result

#### Scenario: Refuse a locator that does not resolve
Verification-ID: scn.specsources.5876f181f3c8

- **WHEN** `stele sources resolve` runs for references to a path that does not exist at the pinned revision, to `#L90-L95` of a 40-line file, and to `../secrets.yml`, and a lock entry was edited by hand to name lines that do not exist at its version
- **THEN** resolve reports the first three with their reasons, writes no entry for them, and exits with code `1`, and verification reports `SOURCE_LOCATOR_UNRESOLVED` for the edited entry and fails

#### Scenario: Check the lock offline
Verification-ID: scn.specsources.fb8d77c34c67

- **WHEN** a lock entry's excerpt and digest are edited by hand, and verification runs once with the source's repository present and once with it moved away and without network access
- **THEN** the first run reports `SOURCE_LOCK_MISMATCH` naming the reference and fails, and the second run reports one `SOURCE_REPOSITORY_UNAVAILABLE` warning for the source and still reports the mismatch from the lock alone

### Requirement: Resolve sources through the source adapter protocol
Verification-ID: req.specsources.a77635c2282b

A `command` or `mcp` source SHALL be resolved by its adapter, a command that Stele starts without a shell in the project root, that reads one JSON request from standard input, writes one JSON response to standard output, and exits with code `0`. Stele SHALL describe the adapter with `{"protocolVersion": 1, "operation": "describe"}` and SHALL accept only a response that names the adapter, with a `name` of lowercase letters, digits, `.`, `_`, and `-` and a non-empty `version` without whitespace, and lists the protocol versions it supports including `1`. Stele SHALL resolve with one request per source, `{"protocolVersion": 1, "operation": "resolve", "source": <name>, "options": <options>, "locators": [...]}`, listing each locator once in ascending byte order, where the options are the source's `options` object or `{}` for a `command` source, and the MCP options for an `mcp` source. The response SHALL name the same adapter and list one result per requested locator in the same order: either `locator`, a single-line non-empty `title`, a `text` of at most 1 MiB of UTF-8, and optionally an absolute `http` or `https` `url` and a `version` without whitespace; or `locator` and an `error` with a `code` of `not-found`, `forbidden`, `unavailable`, or `invalid-locator` and a `message`. Stele SHALL decode the response strictly and SHALL reject the whole response, naming the field, when it has an unknown or missing field or breaks one of these rules, and SHALL reject an adapter that exits with another code or does not answer within the source's timeout, which it stops.

Stele SHALL compute each result's digest as `sha256:` followed by the lowercase hexadecimal SHA-256 of the text's bytes, and its excerpt as the text cut to at most 4096 bytes at a UTF-8 character boundary, with a flag telling whether it was cut. A result with an error SHALL be reported with its locator, code, and message, and SHALL NOT be written to the lock.

#### Scenario: Resolve references through an adapter
Verification-ID: scn.specsources.2e0afaa6486e

- **WHEN** a `command` source with options `{"workspace": "acme"}` uses an adapter that describes itself as `stele-source-stub` `0.1.0`, and `stele sources resolve` runs for two of its locators, one of whose texts is 10 KiB long
- **THEN** the adapter receives one resolve request with both locators in byte order and the options unchanged, and the lock records for each the adapter's name and version, title, URL, version, the digest Stele computed, and an excerpt that is the whole short text and the first 4096 bytes of the long text marked as cut

#### Scenario: Reject a response that breaks the protocol
Verification-ID: scn.specsources.cfdb810006bb

- **WHEN** an adapter answers a resolve request, in turn, with its results in reverse order, with a result carrying an unknown field `score`, without the result for one locator, and with text that is not valid UTF-8
- **THEN** each response is rejected with a finding that names the field, nothing is written to the lock, and the command exits with code `1`

#### Scenario: Report the errors of single locators
Verification-ID: scn.specsources.6e0aecf15353

- **WHEN** an adapter answers one locator with a result and another with an error of code `not-found`, and a second adapter does not answer within its source's timeout
- **THEN** the first locator's entry is written, the second is reported with its code and message, the second adapter is stopped and its references are reported as not resolved, and the command exits with code `1`

### Requirement: Validate the options of MCP sources
Verification-ID: req.specsources.76ea7c67112a

An `mcp` source SHALL be a `command` source whose adapter calls a tool of an MCP server, and whose configuration holds, instead of `options`, the generic MCP source adapter contract that Stele validates when it reads the configuration:

- `server`: either `{"command": [...], "env": [...]}` for a server started over standard input and output, with a non-empty argument list and the names of the environment variables passed to it, or `{"url": ..., "headers": {...}}` for a streamable HTTP server, with an `https` URL and header values in which `${NAME}` stands for an environment variable;
- `tool`: the name of the tool to call;
- `arguments`: a JSON object passed to the tool, in whose string values `{locator}` stands for the locator;
- `result`: how a tool result maps to a resolve result, where `text` is a JSON Pointer into the result's structured content or `content` for its text content joined by line feeds, `title` is a JSON Pointer or a template in which `{locator}` stands for the locator, and the optional `url` and `version` are JSON Pointers.

Stele SHALL pass `server`, `tool`, `arguments`, and `result` as the resolve request's `options`. A configuration that breaks the contract SHALL stop the command with exit code `2`, naming the source and the field. The package SHALL ship the contract as a JSON Schema in `fixtures/source-adapter/v1/`.

#### Scenario: Accept the documented connector configurations
Verification-ID: scn.specsources.35028411cd23

- **WHEN** the configuration declares the Notion, Linear, Jira, and Slack sources from the sources guide as `mcp` sources, and `stele sources resolve` runs with a stub adapter for one Notion locator
- **THEN** the configuration is accepted, and the stub receives `server`, `tool`, `arguments`, and `result` as the request's options, unchanged

#### Scenario: Reject a configuration that breaks the MCP contract
Verification-ID: scn.specsources.b52158c67080

- **WHEN** `stele verify` runs, in turn, with an `mcp` source without `tool`, one whose `result.text` is `body` instead of a JSON Pointer or `content`, and one whose server URL starts with `http:`
- **THEN** each run prints no report, names the source and the field, and exits with code `2`

### Requirement: Record sources resolved outside Stele
Verification-ID: req.specsources.4e1bcb72a584

`stele sources record <source> <locator> [--json]` SHALL read one result object with `title`, `text`, and optionally `url` and `version` from standard input, validate it and the locator as it validates an adapter's result, and write the lock entry with the adapter name `recorded` and no adapter version, so that an agent that read a document through its own tools records exactly what it read. It SHALL accept `recorded`, `command`, and `mcp` sources and SHALL refuse a `git` source, whose content Stele reads itself. When the lock already has an entry with the same digest, the command SHALL change nothing; when the digest differs, it SHALL record drift as `stele sources refresh` does. Invalid input, an unknown source, or a `git` source SHALL leave the lock unchanged and exit with code `2`.

#### Scenario: Record what an agent read
Verification-ID: scn.specsources.4d444c751d27

- **WHEN** an agent pipes `{"title": "Rent split PRD", "url": "https://www.notion.so/acme/3f2a9c", "text": "…"}` into `stele sources record notion 3f2a9c` for a `recorded` source, and then runs the same command again
- **THEN** the first run writes an entry with adapter `recorded`, the title, URL, digest, and excerpt, the second run changes nothing, and verification reports no source finding for references to it

#### Scenario: Refuse to record invalid content
Verification-ID: scn.specsources.8bbc0538ac0b

- **WHEN** `stele sources record` runs, in turn, for a `git` source, for an undeclared source, with input without `title`, and with input carrying an unknown field
- **THEN** each run names the problem, leaves the lock unchanged, and exits with code `2`

### Requirement: Lock what every reference resolved to
Verification-ID: req.specsources.96f55b00e24d

The lock SHALL be the committed file `openspec/sources.lock.json`, holding `schemaVersion` `1` and an `entries` list with one entry per source and locator, ordered by source name and then locator in byte order. Each entry SHALL hold the source, locator, adapter name and, except for a recorded entry, its version, title, digest, the excerpt and whether it was cut unless the source disables excerpts, the time it was resolved in UTC to the second, and the URL and version when known, and MAY hold drift. Stele SHALL write the lock deterministically, with two-space indentation and a final line feed, and SHALL rewrite an entry only when its content changes.

The references in use SHALL be the references of the current specifications and of the delta specs of every active change, and the change-level references of every active and archived change's proposal, except `none assumption`. `stele sources resolve [--json]` SHALL add an entry for every reference in use without one, fetching Git sources given by URL as needed, list the references of `recorded` sources without an entry as needing `stele sources record`, remove every entry no reference uses, and leave every other entry byte for byte unchanged. It SHALL report what it added, removed, and could not resolve, and exit with code `0` only when every reference in use has an entry.

Verification SHALL read only the lock and Git and SHALL NOT start an adapter. It SHALL report, as errors naming the file and line, `SOURCE_UNRESOLVED` for a reference of its scope, including the change's change-level references, without a lock entry, naming `stele sources resolve` and `stele sources record`; `SOURCE_LOCK_MISMATCH` for an entry whose excerpt was not cut and whose digest differs from the excerpt's; and `SOURCE_LOCK_MALFORMED`, once, for a lock that is not valid, after which every reference of the scope is unresolved. Verification SHALL NOT check archived changes.

#### Scenario: Fill the lock and change nothing on a second run
Verification-ID: scn.specsources.348220ff7a15

- **WHEN** `stele sources resolve` runs in a project whose lock has an entry still in use, an entry no reference uses any more, and no entry for a new reference of an active change's delta spec, and then runs again
- **THEN** the first run adds the new entry, removes the unused one, keeps the other byte for byte, reports both changes, and exits with code `0`, and the second run writes nothing and exits with code `0`

#### Scenario: Verify references against the lock alone
Verification-ID: scn.specsources.cbed124ad940

- **WHEN** a change's proposal has a reference without a lock entry, one of its scenarios has a reference whose entry's excerpt was edited by hand, and its `command` source's adapter records every time it is started
- **THEN** verification reports `SOURCE_UNRESOLVED` at the proposal's line naming both commands and `SOURCE_LOCK_MISMATCH` for the edited entry, fails, and the adapter was never started

### Requirement: Report source drift without rewriting specifications
Verification-ID: req.specsources.e5c4e56cf55c

`stele sources refresh [--source <name>] [--json]` SHALL resolve every entry in use again, or every entry of the named source, through its adapter, and Git entries at the configured revision. When the digest is unchanged, it SHALL leave the entry unchanged, except that a Git entry at another version SHALL take the configured revision as its version and its URL. When the digest differs, it SHALL keep the recorded content and set the entry's `drift` to the observed title, URL, version, digest, excerpt, and the time it was observed, with status `changed`. When the adapter reports `not-found`, it SHALL set `drift` with status `missing`. It SHALL list the entries of `recorded` sources as needing `stele sources record`, SHALL NOT edit any specification or proposal, and SHALL exit with code `0` when no entry in use has drift and every entry could be resolved, and with code `1` otherwise.

`stele sources accept <source> <locator>` SHALL make the observed content of a `changed` drift the entry's content and remove the drift. It SHALL exit with code `2` without writing for an entry without drift or with `missing` drift, which a person resolves by changing or removing the reference.

Verification SHALL report `SOURCE_DRIFT` as a warning for each reference of its scope whose entry has drift, naming the reference, the drift status, the time it was observed, and `stele sources accept`. Drift SHALL NOT fail verification and SHALL NOT make an approval, an execution outcome, or evidence stale.

#### Scenario: Record drift when sources change
Verification-ID: scn.specsources.01f177490a60

- **WHEN** the adapter of a `notion` source now returns different text for a referenced page and `not-found` for another, and the `legacy` source's revision is moved to a commit where one referenced range changed and another did not, and `stele sources refresh` runs
- **THEN** the entries of the changed page and range keep their recorded content and gain `changed` drift, the missing page's entry gains `missing` drift, the unchanged range's entry takes the new revision as its version, no specification or proposal changes, the command exits with code `1`, and the next verification reports three `SOURCE_DRIFT` warnings and no new error, with every approval still current

#### Scenario: Accept drift after checking the specification
Verification-ID: scn.specsources.0cd756a757a6

- **WHEN** `stele sources accept notion 3f2a9c` runs for an entry with `changed` drift, and then for an entry with `missing` drift and for an entry without drift
- **THEN** the first entry's content becomes the observed content without drift and its `SOURCE_DRIFT` warning is gone, and the other two runs write nothing and exit with code `2`

#### Scenario: Leave the lock unchanged when nothing drifted
Verification-ID: scn.specsources.789808b1fac0

- **WHEN** `stele sources refresh` runs and every adapter returns the recorded text
- **THEN** the lock is byte for byte unchanged and the command exits with code `0`

### Requirement: Require sources by policy
Verification-ID: req.specsources.577310ca31fc

The `requireSources` field of `stele.config.json` SHALL be `off`, `warn`, or `error`, and SHALL default to `off`. Under `warn` or `error`, verification of a change SHALL report `SOURCE_MISSING`, with that severity, at the heading of each requirement and scenario that the change's delta specs add, modify, or rename and that has no reference of its own, of its requirement when it is a scenario, or of the change's proposal. A `none assumption` reference SHALL count as a reference. Current specifications SHALL NOT be checked. Any other value SHALL stop the command with exit code `2`, naming the accepted values.

#### Scenario: Report behavior without a source
Verification-ID: scn.specsources.a81b95630d06

- **WHEN** a change adds a requirement with two scenarios, the requirement and one scenario have no reference, the other scenario has `none assumption`, and its proposal has no `## Sources` section, and verification runs under `warn` and then under `error`
- **THEN** both runs report `SOURCE_MISSING` for the requirement and the scenario without a reference, the first as warnings with exit code `0` and the second as errors with exit code `1`, and a third run under `error` after a `## Sources` reference is added to the proposal reports no `SOURCE_MISSING`

### Requirement: Run source adapters against conformance cases
Verification-ID: req.specsources.bebe16f7f1be

The package SHALL ship the protocol's request and response JSON Schemas, the MCP options schema, and canonical conformance cases under `fixtures/source-adapter/v1/`. A case SHALL be a directory with a `case.json` that states its description, the request to send, and either an expected response or an expected exit code. `stele sources conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] [--json] -- <command> [arguments…]` SHALL describe the adapter, then run every canonical case and every case in the directory `--cases` names. A case SHALL pass when the adapter exits with the expected code and, for an expected response, its response validates and equals the expected one, ignoring the adapter's identity and error messages; a failed case SHALL name each difference by its JSON path with the expected and actual values. Every resolve case SHALL be run twice and SHALL fail unless both runs wrote byte-identical output. The command SHALL exit with code `0` when every case passes, `1` when any fails, and `2` when the arguments are invalid or the adapter cannot be described. Without `--fixtures`, an installed package SHALL read the canonical cases beside its executable.

#### Scenario: Pass a conforming adapter and name the differences of another
Verification-ID: scn.specsources.161d85a82fff

- **WHEN** the conformance command runs against a stub adapter that answers every canonical case and two cases from `--cases` as expected, and then against one that answers a case with the title `Rent Split` where `Rent split` is expected
- **THEN** the first run passes every case and exits with code `0`, and the second fails that case with a difference at the result's `title` showing both values and exits with code `1`

#### Scenario: Refuse an adapter that cannot be described
Verification-ID: scn.specsources.46af2bb863d4

- **WHEN** the adapter command exits with code `1` on the describe request
- **THEN** the command runs no case and exits with code `2`, with the adapter's exit code and standard error in the message

#### Scenario: Ship valid canonical cases
Verification-ID: scn.specsources.9b78d4f67c10

- **WHEN** the canonical cases are loaded with the command's loader, and the packed `stele-spec` package is inspected
- **THEN** every case's request and expected response pass validation, and the package contains `fixtures/source-adapter/v1/` with both schemas and every case

### Requirement: Guide agents to cite what they read
Verification-ID: req.specsources.5feb257a1c4c

The `stele-propose` and `stele-plan` skills and the `stele` workflow schema that `stele init` installs SHALL tell agents to put the ticket, document, or message that motivated a change in its proposal's `## Sources` section; to add a reference to a requirement or scenario only for a more specific source or a relation other than `derived-from`; to reference only what they actually read, and to write `none assumption` for behavior they inferred; to run `stele sources resolve`, or `stele sources record` with exactly what they read for a source they reached through their own tools, before reporting a plan; and, when verification reports drift, to show the recorded and the observed content and ask the human before running `stele sources accept`. The schema's proposal template SHALL contain an optional `## Sources` section that explains the reference format.

#### Scenario: Install the citation guidance
Verification-ID: scn.specsources.20f8a2796c54

- **WHEN** `stele init` installs the skills and the `stele` schema, and OpenSpec prints the instructions for a change's proposal
- **THEN** the installed `stele-propose` and `stele-plan` skills contain each instruction, and the proposal template in the instructions contains the optional `## Sources` section

### Requirement: Keep projects without sources unchanged
Verification-ID: req.specsources.f5acd1d12749

In a project whose configuration declares no sources and whose specifications and proposals hold no source lines and no `## Sources` section, and without `openspec/sources.lock.json`, every command SHALL produce the same standard output, JSON documents, report files, index, and review and project snapshots, with the same digests, as before this change, byte for byte apart from the Stele version, and every existing approval SHALL stay valid.

#### Scenario: Produce identical output without sources
Verification-ID: scn.specsources.b51333a6c9a4

- **WHEN** `stele validate --specs --json`, `stele index --change <change>`, an implementation-phase `stele review --change <change>`, and `stele project --json` run on a fixture project without sources whose outputs were recorded before this change
- **THEN** the outputs, including the review and project snapshot digests, match the recorded ones byte for byte apart from the Stele version

## Context

See proposal.md for the problem. The current state that shapes the approach:

- **The source grammar is token-based.** `parseSourceValue` (`sources_refs.go`) splits a value with `strings.Fields`, reads `none` and its reason, the source name, the deprecated relation word, and the resolve part as the last of at least three tokens. `repeatsSource` compares source, reference, and the `none` reason. `ReviewSourceRef` (`sources_snapshot.go`) already has `note`, used only for the `none` reason.
- **A version 2 comment cannot hold `--`.** `readMetadataLine` (`specmeta.go`) refuses a comment whose value contains `--`, and `metadataText` refuses to write one, so `convertMetadataForm` leaves the whole file unconverted and reports the line.
- **Folders carry the README, the outline does not.** `projectFolders` (`project_folders.go`) reads every README under `openspec/specs/`, bounds it to 16 KiB, and digests the complete file; `withoutReadmeText` strips the Markdown from outline and capability pages. A capability's `purpose` comes from `specificationPurpose` (`project.go`).
- **Links are requirement-only.** `parseSpecLink` (`speclinks.go`) accepts `req.<slug>.<12 hex>` with an optional title. `linkResolver` resolves IDs against a view of requirements, guards removal, and reports impact; `requirementContent` includes each link's ID. The index gives `reliesOn` and `reliedOnBy` (`IndexSpecLink`, `IndexSpecLinkEnd`); `ReviewRequirement` copies them, and `ProjectRequirement` embeds `ReviewRequirement`. `ProjectChange` lists only capability paths, not requirements.
- **In-flight capabilities.** `spec-sources`, `project-snapshot`, and `spec-links` exist only in merged but unarchived changes, so this change adds requirements to them and modifies `req.speclinks.cf317d8dc9d6` by reusing its ID; strict validation reports, as information, that archiving would refuse the `spec-links` delta until `spec-links` is archived.
- **The CI cross-check reads only spec format v1**, so this change's delta specs use visible `Verification-ID:` lines.

## Goals / Non-Goals

**Goals:**

- A converted project keeps what its authors wrote: notes after a source, a summary paragraph in a README, and dependencies on capabilities, without moving any of it into prose that Stele ignores.
- Every rule is syntactic and independent of the configuration, so the same file reads the same everywhere.
- Projects that use none of the new forms produce byte-identical output and keep every approval.

**Non-Goals:**

- Parsing source lists in planned folders' READMEs. A README stays navigation text; its sources become references when an agent turns it into a specification.
- Requirement-level guarantees for capability links: no removal guard, no upstream impact, no evidence. A capability link is navigation plus an existence check.
- Converting `Depends-On:` lines automatically. Stele warns and shows the lines to write.
- A title on a capability link, and capability links in the language server (hover, go to definition). Both can follow without changing these contracts.

## Decisions

### D1. The note separator is a standalone `—` or `--` token outside a code span

The separator is a whole token, so it must stand between whitespace: `ADM-CHG-01 — Create…`. The value is split at the first separator; the part before it is read by the unchanged grammar, so the resolve part stays "the last token", now the last token before the note. Later separators belong to the note.

| Value | Reference | Resolve part | Note |
|---|---|---|---|
| `notion ADM-CHG-01 — Create/edit/deactivate charge types without code.` | `ADM-CHG-01` | none | `Create/edit/deactivate charge types without code.` |
| `notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01 — Create charge types` | `ADM-CHG-01` | link | `Create charge types` |
| `legacy rent split legacy:app/models/rent.rb#L10-L42 -- Rent is split by weight.` | `rent split` | locator | `Rent is split by weight.` |
| `notion ADM-CHG-02 — VAT — confirm with the accountant` | `ADM-CHG-02` | none | `VAT — confirm with the accountant` |
| `notion ADM-CHG-01 — see https://www.notion.so/x` | `ADM-CHG-01` | none: a link in a note is text | `see https://www.notion.so/x` |
| ``refactor `charge_type` (`schema/billing/charge-config.ts`)`` | ``` `charge_type` (`schema/billing/charge-config.ts`) ``` | none | none |
| ``refactor `x — y` — the helper's rule`` | ``` `x — y` ``` | none | `the helper's rule` |
| `notion ADM-CHG-03 – an en dash` | `ADM-CHG-03 – an en dash` | none | none |
| `notion ADM-CHG-04 - a hyphen` | `ADM-CHG-04 - a hyphen` | none | none |
| `none — inferred from the legacy admin UI` | none | never | reason `inferred from the legacy admin UI` |
| `none inferred — from the admin UI` | none | never | reason `inferred — from the admin UI` |
| `notion ADM-CHG-01 —` | | | malformed: empty note |
| `notion — Create charge types` | | | malformed: no reference |

- *Alternative: also accept ` - ` (hyphen).* Colochousing's own notes contain ` - ` ("Options ONE_TIME/MONTHLY/… - inconsistent with charge"), and references such as `Admin - Settings` would split silently.
- *Alternative: also accept ` – ` (en dash), which editors produce from `--`.* Plausible, but it widens the rule on a guess; it can be added later without changing any line that parses today. Listed as open question 1.
- *Alternative: the last separator instead of the first.* A note such as `VAT — confirm with the accountant` would lose its first half into the reference.
- *Alternative: ignore code spans.* Cheap to support and it keeps a reference that quotes code containing `--` or `—` intact; a single backtick count is enough, without Markdown parsing.

`--` is accepted because it is the ASCII spelling people type, but a version 2 comment cannot hold it. Conversion to a comment writes it as `—`. A `--` elsewhere in a value still blocks conversion, as today. A version 2 author writes `—`.

### D2. `none` keeps its reason, and the separator is optional after `none`

`none` never had a reference, so its free text is already a note. Removing only a separator directly after `none` makes `none — reason` and `none reason` equal without dropping text. Splitting `none inferred — from …` at the separator instead would silently drop `inferred`.

### D3. Backticks are text

Stele gives backticks no meaning beyond code spans for the separator. Stripping them (`` `ADM-CHG-01` `` = `ADM-CHG-01`) would make two spellings one reference in coverage, but it changes the reference text people wrote and invites further normalization rules. Renderers may show backtick runs as code; the snapshot contract says the reference and the note are plain text written by people. Repeated-reference detection and `sourceCoverage` compare the reference as written.

### D4. A note is not identity

Two lines with the same source and reference but different notes repeat each other (`SOURCE_REF_MALFORMED`), as they did before notes. `sourceCoverage` groups by source, reference, and resolve part, and carries no note; a note belongs to the place that cites the source. This keeps the lock key, `requireSources`, coverage, and approval digests independent of notes.

### D5. Folder purpose: the first qualifying paragraph, as written, bounded to 1 KiB

The rule is a small, deterministic subset of CommonMark block structure: fences and HTML comments are skipped whole, ATX headings are single lines, and the first run of non-blank lines that does not open with `>`, `|`, `<`, a list marker, indented code, or a thematic break, and has no setext underline, is the purpose. Colochousing's READMEs (`# path`, `> Placeholder…`, then the summary paragraph) produce the summary. Lines are trimmed and joined with LF, keeping the author's hard wraps, which restricted Markdown renders as soft breaks.

The purpose is carried by every page because it is what a tree of 267 planned folders shows; the README text stays on the complete snapshot only. At up to 1 KiB per folder, a large tree's outline grows by at most about 270 KiB, and Colochousing's summaries are 200 to 400 bytes. Every folder gets a purpose, specified or not; the capability's own `purpose` stays its `## Purpose` section, and renderers prefer it.

- *Alternative: compute the purpose in the renderer from README text.* The outline has no README text, and loading the complete snapshot for subtitles defeats paging.
- *Alternative: a heading such as `## Summary` or front matter.* Requires rewriting 268 files; the first paragraph is what the files already have.
- *Alternative: plain text with Markdown stripped.* Lossy and another rule set; restricted Markdown is what renderers already handle.

### D6. A capability link is a `Relies on:` line whose value has no `.` in its first token

IDs always contain dots and capability path segments in OpenSpec are kebab-case, so the first token's dot decides between the two grammars without configuration: `req.billing.0a1b2c3d4e5f` is an ID (and `scn.…` stays a malformed ID), `domain/charges/property-charges` is a path. Path segments are lowercase letters, digits, hyphens, and underscores. A path takes no title: its readable name is the path, and its summary comes from the target.

- *Alternative: a separate key, `Relies on capability:` or `Depends on:`.* A second spelling for one concept, and the misplaced and form rules would have to be duplicated. Colochousing mixes IDs and paths on one `Depends-On:` line; one key keeps the rewrite one line per item.
- *Alternative: capability-level metadata in the specification's `## Purpose` section.* A planned folder has no specification, and Colochousing declares dependencies per requirement, which keeps them precise.

### D7. Capability links resolve against capabilities and planned folders, and stay out of removal and impact

The view is the scope's capabilities (current, plus those a change's delta specs declare) and every README-only folder. An unknown path is an error, like an unknown ID, because a typo would otherwise point at nothing; a planned folder is enough to satisfy it, so authors can link to capabilities that are planned but not specified. A path that only another active change declares names that change, as for IDs.

`SPEC_LINK_REMOVED` and `SPEC_LINK_UPSTREAM_CHANGED` stay requirement-level: almost every change to a domain capability would otherwise warn every screen that relies on it, and removing one requirement does not remove the capability. Adding or removing a capability link on a requirement still counts as modifying it, because `requirementContent` covers all its links.

### D8. Forward links on requirements, reverse links on the target capability or folder

The index, review, and project snapshots give requirements `reliesOnCapabilities` (path, status, scope, planned, purpose), separate from `reliesOn`, so existing renderers see no new entries in a list they already read. Linked entries carry the target's purpose so a review snapshot, which has no capability list, can show it. The project snapshot puts `reliedOnBy` on the target `ProjectCapability` or `ProjectFolder`, including relying requirements of active changes with their scope, because Colochousing's specifications are still all in active changes; ordering follows the index's reverse-link order. The index has no capability object, so it carries no reverse capability links.

- *Alternative: put capability links into `reliesOn` with a `kind`.* Renderers that assume every `reliesOn` entry has an ID would break.
- *Alternative: reverse links only from current specifications.* Correct for archived behavior, but shows nothing for a project whose behavior is still planned.

### D9. `Depends-On:` is a warning with a rewrite, not a link

The spelling is prose in an existing project. Reading it as a link would put a second syntax into the metadata grammar and, because the line sits in the requirement's text today, removing it from the text would change approval digests on upgrade. `SPEC_LINK_PROSE` keeps the text, never fails, and shows the exact lines to write, one per comma-separated item, in the file's metadata form.

## Risks / Trade-offs

- [A reference that legitimately contains a standalone `—` or `--` now gains a note] → Only outside code spans; quote it in backticks. No reference in Stele's fixtures or Colochousing's specifications has one.
- [Folder purpose grows the outline] → Bounded to 1 KiB per folder, and absent for READMEs without a paragraph.
- [Planned folders satisfy capability links, so a link to a folder that is later deleted breaks verification] → That is the intended guard; the message names the path.
- [Capability links carry no impact, so a changed domain rule does not flag the screens relying on it] → Requirement-level links remain for precise guarantees; the reverse list on the capability makes the screens visible to reviewers.
- [`reliedOnBy` from active changes depends on composing every change] → The project snapshot already composes every active change; a change that fails to compose contributes nothing, as for its other fields.

## Migration Plan

Additive. Snapshot and index fields are optional and absent without the new forms; the folder fixtures gain `purpose`, every other fixture stays byte-identical. Colochousing can then rewrite its `Depends-On:` lines with the hints and keep its README notes when converting them to `Source:` lines.

## Open Questions

1. Should ` – ` (en dash) also separate a note? Adding it later changes only lines that contain a standalone en dash.
2. Should a capability link accept an optional title, for readers of the raw file, with a stale-title warning against the folder README's first heading?
3. Should `sourceCoverage` list the notes of each holder, for a source view that shows what each citation says?

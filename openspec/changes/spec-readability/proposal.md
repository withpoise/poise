## Why

Jens's review of Colochousing PR #8, the first real project on Stele 0.1.0-rc.19, showed three places where its specifications already say more than Stele can read:

- **Sources carry a note.** Its 268 capability READMEs cite sources as a reference plus a short note of what the source says, such as `` `ADM-CHG-01` — Create/edit/deactivate charge types without code.`` The simple-sources grammar (`<source> <reference> [<resolve>]`) has no place for the note: written on a `Source:` line, the note becomes part of the reference text, so snapshots show `ADM-CHG-01 — Create/edit/…` as the name of what was read.
- **Planned folders have no subtitle.** The project snapshot lists every folder under `openspec/specs/` with its README, but only the complete snapshot carries the README text. A browser showing the outline of a tree of 267 planned folders has nothing to show beside each path, although every README opens with a one-paragraph summary.
- **Dependencies name capabilities.** Its requirements say `Depends-On: domain/charges/property-charges, domain/charges/accounting-labels`. A `Relies on:` line can only name a requirement ID, and the capability it depends on may still be a planned folder with no requirements to name. The lines stay prose: Stele neither checks them nor lets people navigate them.

Each is small, optional, and lets a converted project keep what its authors already wrote.

## What Changes

- **A source reference may end with a note.** `Source: notion ADM-CHG-01 — Create/edit/deactivate charge types without code.` The separator is an em dash (`—`) standing alone between spaces, or `--` in the same position as an ASCII spelling. Everything before the first separator is read exactly as today, including the resolve part, which stays the last token before the note; everything after it is the note, plain text that is never resolved. `none — inferred from the legacy admin UI` is the same as `none inferred from the legacy admin UI`. A separator inside a backtick code span is reference text, and backticks keep no meaning to Stele. `stele ids --migrate` writes a `--` separator as `—` in a version 2 comment, which cannot contain `--`. Proposal `## Sources` lines take the same grammar. Project and review snapshots give a reference with a note its `note`, the field that already carries the reason of a `none` reference. The `stele-propose` and `stele-plan` skills show the form.
- **Every folder gets a purpose.** Each `folders` entry of `ProjectSnapshotV1` carries `purpose`: the first paragraph of its README that is not a heading, blockquote, list, table, code, HTML block, or HTML comment, as restricted Markdown, bounded to 1 KiB with `purposeTruncated` when cut. Unlike the README text, the purpose is carried by the outline and capability pages too, so a browser can show a subtitle for every planned folder. A capability's own `purpose` still comes from its specification's `## Purpose` section.
- **A requirement may rely on a whole capability.** `Relies on: domain/charges/property-charges` names a capability path under `openspec/specs/`, one per line, in the same metadata block as requirement links (`<!-- relies-on: domain/charges/property-charges -->` in format version 2). It resolves to a specified capability, a capability the change adds, or a planned folder with a README; an unknown path is `SPEC_LINK_UNKNOWN`. Capability links are navigation and existence checks only: they never trigger `SPEC_LINK_REMOVED` or `SPEC_LINK_UPSTREAM_CHANGED`, which stay requirement-level. The link index and review snapshots give requirements `reliesOnCapabilities`, each linked entry with the target's `purpose`; the project snapshot also gives the target capability or planned folder `reliedOnBy`, the requirements of the current specifications and of active changes that rely on it. Requirement-level `reliesOn` and `reliedOnBy` are unchanged.
- **`Depends-On:` lines get a rewrite hint.** A `Depends-On:` or `Depends on:` line in a requirement stays text, and verification warns with the new `SPEC_LINK_PROSE`, showing one `Relies on:` line per comma-separated item to write below the requirement heading.
- **Nothing changes without these.** Projects whose source lines have no separator, whose READMEs have no paragraph, and whose specifications have no capability links or `Depends-On:` lines produce byte-identical output, digests, and approvals.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `spec-sources` (in flight, changes `spec-sources` and `simple-sources`): a new requirement for the note of a reference, its separator, its place after the resolve part, `none`, code spans, form conversion, snapshots, and agent guidance.
- `project-snapshot` (in flight, changes `project-snapshot` and `spec-file-discovery`): a new requirement for the purpose of every folder, and a new requirement for capability links and their reverse on capabilities and planned folders.
- `spec-links` (in flight, change `spec-links`): `Declare that a requirement relies on another` accepts a capability path; new requirements resolve capability links and warn about `Depends-On:` lines.
- `link-index`: a new requirement exports capability links in the index and in review snapshots.

## Impact

- **Go core (`internal/stele`):** `sources_refs.go` (note separator, code spans, `none`), `specmeta.go` and `ids_migrate.go` (separator conversion), `sources_snapshot.go` (`note`), `project_folders.go` (purpose extraction), `speclinks.go` (capability paths, resolution against capabilities and planned folders, `SPEC_LINK_PROSE`), `index.go`, `review.go`, and `project.go` (`reliesOnCapabilities`, `reliedOnBy` on capabilities and folders), `diagnostics.go` (`SPEC_LINK_PROSE`), and `templates/` (skills). No new dependency.
- **JSON:** `ProjectSnapshotV1`, `ReviewSnapshotV1`, and the link index keep schema version 1 and gain optional fields only: `note` on more references, `purpose` and `purposeTruncated` and `reliedOnBy` on folders, `reliedOnBy` on capabilities, `reliesOnCapabilities` on requirements. The folder fixtures gain `purpose`; every other fixture stays byte-identical.
- **Documentation:** the sources guide, the spec-links guide, the project snapshot and link index references, the diagnostics reference, and the changelog.
- **Other changes:** this change adds requirements to capabilities that merged but unarchived changes create, and modifies `req.speclinks.cf317d8dc9d6`, which `spec-links` adds. It must be archived after `spec-sources`, `simple-sources`, `project-snapshot`, `spec-file-discovery`, and `spec-links`. No other active change touches these requirements.

## Sources

- Source: github colochousing/platform PR #8 (branch claude/coloc-stele-refactor-plan-af0287) — Jens's review of the first real project on rc.19.
- Source: github colochousing/platform openspec/specs/domain/charges/charge-types/README.md — Sources listed as a reference and a note after an em dash; the summary paragraph follows a blockquote.
- Source: github colochousing/platform openspec/changes/admin-charges/specs/apps/admin/properties/charges-and-budgets/spec.md — `Depends-On:` lines after the requirement text, mixing capability paths and requirement IDs.

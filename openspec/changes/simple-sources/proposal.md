## Why

`spec-sources` (0.1.0-rc.18) made every source reference a resolved, locked link: each reference needs a registered source with an adapter, a locator that adapter understands, and an entry in a committed lock, and it carries a relation. That is right for a reference someone wants re-checked, but it is too heavy for the most common use. In a rebuild such as Colochousing, a source line only says where an agent got the information it used to write a requirement or a proposal, such as a Notion requirement code, a glossary term, or a file of an abandoned refactor branch. Nobody needs Stele to fetch that, lock it, or report drift on it.

The first upgrade showed the cost. Colochousing PR #8 had 38 prose lines such as `Source: ADM-CHG-01, ADM-CHG-02, glossary "Charge type"` and `Refactor: charge_type (schema/billing/charge-config.ts)`. On rc.18 every `Source:` line outside a heading's metadata block is a `SOURCE_REF_MISPLACED` error, so the checks failed, and the lines could not be fixed without inventing a registry, adapters, and locators for sources nobody wants resolved.

Jens asked to make it smaller, with an optional third part that resolves the source.

## What Changes

- **A reference is a source name and free text, plus an optional resolve part.** `<!-- source: notion ADM-CHG-01 -->` in format version 2 and a visible `Source: notion ADM-CHG-01` line in version 1. The reference is free text after the source name and may hold spaces, quotes, and parentheses, such as `refactor charge_type (schema/billing/charge-config.ts)`. An optional last token resolves it: a link (`https://…`, shown as a link), or a locator written `<source>:<locator>` (`notion:3f2a9c`, `legacy:app/models/rent.rb#L10-L42`), which the source's adapter resolves. Only a locator triggers resolution. The rule that recognizes the resolve part is purely syntactic and stated with examples and edge cases.
- **BREAKING (candidate series): relations are removed.** `derived-from`, `contradicts`, `dropped`, and `assumption` are no longer part of a reference. `Source: none` marks behavior that no source supports, such as an agent's assumption, optionally with a free-text reason (`Source: none inferred from the legacy admin UI`) that snapshots show as its `note`; `none` is never resolved. Until Stele 0.1.0, a trailing relation word and `none assumption` are still accepted, with a `SOURCE_REF_DEPRECATED` warning that shows the line rewritten. A deliberate difference from a source is stated in the requirement's text.
- **The registry is optional.** Without `sources` in `stele.config.json`, any source name is accepted as attribution. With a registry, a source may be just `{ "title": "Colochousing Notion" }`, a display name without an adapter, or have an adapter as today. A name the registry does not declare is a `SOURCE_UNKNOWN` warning, no longer an error.
- **Only locators are locked.** A reference whose resolve part is a locator of a source with an adapter keeps today's lock entry, with title, excerpt, digest, and drift. A reference without a resolve part, or with a link, never needs the lock and never drifts. A locator for a source without an adapter is a `SOURCE_NO_ADAPTER` warning.
- **A `Source:` line in prose is a warning, not an error.** `SOURCE_REF_MISPLACED` becomes a warning whose message shows the line rewritten as a reference to move below the heading. The line stays part of the requirement's text, as it does today.
- **Proposals, lineage, and policy keep working.** A proposal's `## Sources` section uses the same grammar. Inheritance and lineage are unchanged. `requireSources` is unchanged, and an attribution-only reference or `none` satisfies it.
- **Snapshot references are reshaped.** A reference carries `source`, `sourceTitle` from the registry, `reference` (or `note` for `none`), `resolve`, `url`, and, for a locked locator, `resolved` with the lock's title, version, digest, and drift, or `unresolved: true` when its entry is missing. `locator`, `relation`, and the flat lock fields are removed; `sourceCoverage` lists references instead of locators. No released renderer reads the rc.18 fields. The fixtures, the sources guide (now "attribution first, resolution optional"), the references, the proposal template, and the `stele-propose` and `stele-plan` skills follow.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `spec-sources` (in flight, change `spec-sources`): the reference grammar with the optional resolve part, `none`, deprecated relations, and the misplaced-line warning; proposal references without `dropped`; the optional registry with titles and the unknown-source warning; Git locators written as resolve parts; the lock scope limited to locators; `none` in the coverage policy; the agent guidance; and a new requirement that resolves a reference only through its resolve part.
- `project-snapshot` (in flight, change `spec-sources`): `Show the resolved sources of current requirements and scenarios` gets the new reference shape and per-reference coverage.
- `review-service` (in flight, change `spec-sources`): `Show sources and lineage in review snapshots` gets the new reference shape and reports a missing lock entry only for a locator.

## Impact

- **Go core (`internal/stele`):** `sources_refs.go` (tokenizer, resolve part, deprecations, misplaced warning and hint), `sources_config.go` (optional `adapter`, `title`), `sources_verify.go` (unknown-source warning, lock checks only for locators, `SOURCE_NO_ADAPTER`), `sources_lock.go` and `sources_resolve.go` (references in use, locator without the `<source>:` prefix), `sources_snapshot.go` (reference shape and coverage), `diagnostics.go` (severities, `SOURCE_REF_DEPRECATED`, `SOURCE_NO_ADAPTER`), and `templates/` (skills and proposal template). No new dependency.
- **Compatibility:** rc.18 references keep parsing. A two-token rc.18 reference such as `legacy app/models/rent.rb#L10-L42` becomes attribution, and its lock entry is pruned by the next `stele sources resolve`; writing `legacy rent split legacy:app/models/rent.rb#L10-L42` keeps it resolved under the same lock key. The lock format is unchanged.
- **JSON:** `ProjectSnapshotV1` and `ReviewSnapshotV1` keep schema version 1; their source fields change shape, and the source fixtures are regenerated. Fixtures without sources stay byte-identical.
- **Documentation:** the sources guide, the configuration, CLI, diagnostics, and project snapshot references, the MCP review guide, and the changelog.
- **Other changes:** this change modifies requirements that the merged but unarchived `spec-sources` change adds, reusing their Verification-IDs, so it must be archived after `spec-sources`, which itself follows `project-snapshot` and `spec-file-discovery`. No other active change touches these requirements.

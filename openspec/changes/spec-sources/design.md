## Context

See proposal.md for the problem. The current state that shapes the approach:

- **Metadata lines already have a grammar.** `specs.go` (`parseLine`) keeps a heading's metadata block open across blank lines, the Verification-ID, a `Targets:` line, and `Relies on:` lines, and keeps them out of requirement and scenario text. `specmeta.go` reads each metadata line in two forms: visible (`Verification-ID:`, `Relies on:`) in format version 1, and a whole-line comment (`<!-- id: … -->`, `<!-- relies-on: … -->`) in version 2. It reports the wrong form as `SPEC_METADATA_FORM` and converts between forms in `stele ids --migrate` and `stele annotate`. A third key fits this table without new machinery. OpenSpec 1.13 checks the whole requirement body for `SHALL` or `MUST` and keeps unknown lines and comments through archiving, as it does for links.
- **Adapters already speak JSON over standard input and output.** The language adapter protocol (`language_protocol.go`, `language_runtime.go`, `language_conformance.go`) starts a command without a shell, sends one request, strictly decodes one response, and ships canonical cases with a conformance runner. The source adapter protocol copies that shape, including the describe step, the strict decoder, and the double run for determinism.
- **Archive history is already read.** `review_host_changes.go` (`archivedChanges`) lists `openspec/changes/archive/<date>-<id>` folders, and `review_host_history.go` serves their documents and the archived changes per capability. `removed.go` and the spec parser already resolve `ADDED`, `MODIFIED`, `REMOVED`, and `RENAMED` blocks. Lineage reuses both.
- **Snapshots are canonical and digest-bound.** `ProjectSnapshotV1` (`project.go`) and `ReviewSnapshotV1` (`review.go`) are canonical JSON with one digest. A human review decision is stale when the snapshot digest changes (`review_record.go`). Plan approvals are bound to scenario digests that exclude metadata lines. The project snapshot's bound requirement forbids source excerpts and planning artifact text, and leaves excerpts to the review snapshot.
- **Several changes are merged but not archived.** `quiet-verification-ids` (metadata comments), `spec-links` (links), `project-snapshot` and `spec-file-discovery` (the `project-snapshot` capability), and `browser-workspace-host` (history routes) are merged but still live in `openspec/changes`. Their requirements are not in `openspec/specs` yet, so this change cannot MODIFY them. It ADDS requirements with new names that extend them, and states each extension in its own text.

## Goals / Non-Goals

**Goals:**

- A requirement, scenario, or whole change states where its behavior came from, in the files people and agents already read, with one format for every kind of source.
- Any tool can be a source through configuration and an adapter. Core knows Git and a protocol, and no vendor.
- Verification is offline and deterministic. It reads a committed lock and Git, and never a network service.
- When a source changes, people find out, and the specification is never rewritten behind their back.
- The current specifications keep their provenance after archiving. Every requirement can answer "which changes shaped me, and where did they come from?"
- Snapshots give a renderer everything it needs to show provenance inline, without inferring anything.
- Projects without sources are byte-for-byte unchanged.

**Non-Goals:**

- Building the Notion, Linear, Jira, Slack, or generic MCP adapters. Core defines and checks the contract; the adapters belong in `stele-adapters`.
- The browser's source panel and source browser, language-server navigation of references, and pull-request summaries of sources. These are follow-ups that read the snapshot fields.
- Judging whether a requirement faithfully reflects its source. Stele records and shows provenance and drift; people and agents judge.
- Sources for UI scopes, designs, or evidence entries.
- Directory, commit, or symbol locators for Git sources. Files and line ranges cover the rebuild case; more can be added without breaking the grammar.

## Decisions

### D1. A reference is a metadata line, not prose or front matter

A reference is `source: <name> <locator> [relation]`, written in the file's metadata form: a whole-line comment in version 2 and a visible `Source:` line in version 1. It sits in the heading's metadata block, next to the ID and links.

- *Alternative: a Markdown link in the requirement text.* This is readable, but it is part of the text, so adding a source would change approval digests and make approvals stale. Stele also could not tell a provenance link from an ordinary link.
- *Alternative: a separate provenance file per capability, keyed by requirement ID.* This keeps specifications clean, but splits the claim from its origin, which an agent writing a requirement then has to keep in sync by hand. Version 2 comments already make the reference invisible in rendered Markdown.
- *Alternative: YAML front matter.* OpenSpec does not parse it, and it cannot be placed per heading.

The tokens are positional because locators never contain whitespace. That keeps the grammar as small as `relies-on`. The relation is a closed set so renderers and policies can rely on it. `none assumption` is a reference in its own right: an explicit "this was guessed" is more useful to a reviewer than a silent gap, and the coverage policy counts it as provenance. `dropped` on a requirement or scenario states the omission, such as "Stele does not offer CSV export". Dropped source material that no requirement mentions is a `dropped` reference in the proposal's `## Sources` section: it is recorded for the change and applies to none of its items.

### D2. Two levels: the change, and the behavior where it is more specific

Change-level references in the proposal's `## Sources` section apply to everything the change adds, modifies, or renames. Item-level references are for more specific provenance. In feature work, one ticket in the proposal covers the whole change with one line. In a rebuild, the proposal names the product document, and individual rules cite the legacy file range they were taken from, or a `contradicts` note.

- *Alternative: only item-level references.* This forces the same ticket onto every requirement, and repetition invites drift between copies.
- *Alternative: only change-level references.* This cannot express "this rule came from `rent.rb` lines 10–42 and deliberately differs from it", which is the core of a rebuild.

The proposal is not a versioned specification, so both forms are accepted there, with an optional list marker so a rendered proposal shows a list. Only the `## Sources` section is read, so the word "Source:" in other prose never becomes a reference.

### D3. A registry of named sources with four adapter kinds

`stele.config.json` `sources` maps a project-chosen name to an adapter, so references stay short (`legacy app/models/rent.rb#L10`) and a source can move (new revision, new server) without editing specifications.

- `git` is built in, because Git content is addressed by hash. Stele can resolve it itself and re-check it offline on every verification. It covers the legacy codebase, the abandoned refactor branch (the same repository at another pinned commit), and the mobile app. A pinned full commit name is required: a branch name would make verification depend on when it runs.
- `command` is the open extension point: any executable that speaks the source adapter protocol.
- `mcp` is a `command` source whose options follow one generic contract that core validates: an MCP server, a tool, an argument template, and a result mapping. This is the documented path to connectors (D8).
- `recorded` has no adapter. Content arrives through `stele sources record` (D7).

*Alternative: vendor kinds such as `notion` or `jira` in core.* Rejected, because Stele must stay open and dependency-light. *Alternative: only `command`.* Possible, but then every MCP-based connector would invent its own configuration, and core could not tell a user that their Linear source is misconfigured before a network call.

Credentials are never configured: adapters read them from their environment. Header values of an MCP source may name environment variables (`${LINEAR_API_KEY}`), never secrets.

### D4. Stele, not the adapter, computes the digest and the excerpt

An adapter returns `title`, `text` (at most 1 MiB of UTF-8), and optionally `url` and `version`. Stele computes `sha256:` over the text bytes and cuts the excerpt to 4096 bytes at a character boundary.

- *Alternative: the adapter returns the digest and the excerpt.* This is lighter for huge documents, but every adapter would then implement digest and truncation rules, could get them subtly wrong, and Stele could not check a lock entry against its excerpt. Drift detection would depend on adapter quality.

An adapter keeps one responsibility that matters for drift: it normalizes volatile parts out of `text`, such as view counts or "last edited" banners, so that only meaningful changes count as drift. The conformance runner's double run catches an adapter whose output is not stable for the same input.

`resolve` is batched per source (one process, many locators), because an MCP adapter has an expensive session start-up. Results come back in request order, one per locator, with per-locator errors, so one missing page never hides the others.

### D5. A committed lock makes verification offline

`openspec/sources.lock.json` records, per source and locator, what was resolved: adapter, title, URL, version, digest, excerpt, `resolvedAt`, and drift. Verification reads only the lock and, for Git sources, the local repository or cache. It never starts an adapter, so CI needs no credentials, and a verdict cannot depend on a service being up.

```json
{
  "schemaVersion": 1,
  "entries": [
    {
      "source": "legacy",
      "locator": "app/models/rent.rb#L10-L42",
      "adapter": { "name": "git", "version": "1" },
      "title": "app/models/rent.rb:10-42",
      "url": "https://github.com/acme/legacy/blob/4f2a…/app/models/rent.rb#L10-L42",
      "version": "4f2a…",
      "digest": "sha256:…",
      "excerpt": "  def split_rent(…)\n …",
      "excerptTruncated": false,
      "resolvedAt": "2026-10-01T09:12:44Z"
    }
  ]
}
```

- The key is source and locator, not relation: the same Notion page can be `derived-from` for one rule and `contradicts` for another, and it is resolved once.
- One project-wide lock, sorted with one entry per object, rather than one lock per change. *Alternative: per-change locks merged at archive.* This avoids merge conflicts between branches, but archived proposals and current specifications would then need a second merged lock, and Stele would need an archive-time step that OpenSpec's archive does not run. Conflicts in a sorted JSON list are textual and rare. After a bad merge, verification reports `SOURCE_UNRESOLVED` until `stele sources resolve` runs again.
- `resolve` prunes entries no reference uses. References in archived proposals stay in use, because lineage shows them.
- Entries are rewritten only when their content changes, so the lock does not churn and `resolvedAt` is not a volatile field.
- Git sources given by URL are fetched into `.stele/cache/sources/<name>.git` only by `resolve` and `refresh`. Without the repository, verification still checks the lock's own integrity and warns once per source (`SOURCE_REPOSITORY_UNAVAILABLE`). This is a warning and not an error, because a CI job without the legacy repository should not fail on content the lock already pins. The trade-off is in Risks.
- `excerpt: false` per source keeps text out of the repository, for example for private Slack channels. The digest still detects drift.

### D6. Drift is recorded beside the content, and accepted explicitly

`refresh` never overwrites recorded content and never edits specifications. A changed source gains a `drift` object holding the observed title, URL, version, digest, excerpt, and `observedAt`. A deleted source gains `drift` with status `missing`. Verification warns with `SOURCE_DRIFT` and the review attention list shows `source-drift`. `stele sources accept` promotes the observed content after a person checks that the specification still holds. A `missing` source cannot be accepted: the reference must change.

- *Alternative: refresh rewrites the lock.* This is silent: the evidence of what the specification was written against would disappear.
- *Alternative: drift fails verification.* A ticket edited after implementation would then block every unrelated pull request. Drift is information for a decision, not a defect. A project that wants a hard gate can run `stele sources refresh` in a scheduled job, which exits `1` on drift.
- Drift never makes approvals or evidence stale, because neither depends on sources. Drift is part of the snapshot, though, so a human review decision on a change whose sources drifted becomes stale. The reviewer saw the old source and should look again. This is deliberate (see Risks).

Moving a Git source's pinned revision is a refresh: unchanged ranges silently take the new revision, and changed ranges get drift.

### D7. Recorded sources: let agents cite what they actually read

`stele sources record <source> <locator>` takes one adapter result on standard input. An agent that read a Notion page through its own connector pipes exactly that content in. The same validation, digest, and excerpt rules apply, the entry's adapter is `recorded`, and recording different content for an existing entry records drift, exactly like refresh.

This makes the feature useful on the first day, with the connectors Jens's agents already have, before any adapter exists. It also matches the citation rule: the agent records what it read, not what it later fetches. It is not a back door to unverifiable content. The lock's integrity check applies, and a `recorded` source simply has no automatic refresh: `refresh` lists its entries as needing re-recording. *Alternative: require an adapter for every non-Git source.* Correct but blocking: no reference to Linear could exist until someone built and deployed a Linear adapter.

### D8. One generic MCP adapter contract instead of one adapter per vendor

Most tools Jens names already have MCP servers. The `mcp` kind describes, as data, how to fetch one locator from one of them:

```json
"notion": {
  "adapter": "mcp",
  "command": ["stele-source-mcp"],
  "server": { "url": "https://mcp.notion.com/mcp", "headers": { "Authorization": "Bearer ${NOTION_TOKEN}" } },
  "tool": "notion-fetch",
  "arguments": { "id": "{locator}" },
  "result": { "text": "content", "title": "/title", "url": "/url", "version": "/last_edited_time" }
},
"linear": {
  "adapter": "mcp",
  "command": ["stele-source-mcp"],
  "server": { "command": ["npx", "-y", "@linear/mcp-server"], "env": ["LINEAR_API_KEY"] },
  "tool": "get_issue",
  "arguments": { "id": "{locator}" },
  "result": { "text": "/description", "title": "/title", "url": "/url", "version": "/updatedAt" }
}
```

Core validates this shape when it reads the configuration, passes it as the request's `options`, and ships its JSON Schema. The generic adapter, package `@jensvansteen/stele-source-mcp` with the command `stele-source-mcp` (a later `stele-adapters` package), is then a small program: connect, call the tool, map the result. A connector whose result cannot be mapped declaratively uses a `command` adapter instead. *Alternative: Stele itself as an MCP client.* This would add a protocol client, OAuth flows, and network access to a deliberately dependency-light verifier.

### D9. Lineage comes from archived delta specs only

For each current requirement and scenario, lineage lists the archived changes that declared it, in archive-folder order, and the active changes that will change it as `pending`. Requirements are followed by Verification-ID. A `RENAMED` pair without a block is followed by title, using the title map built from the earlier archives, so a rename keeps its history. Scenarios count only when they first appear or their title or text changes, so a `MODIFIED` block that carries an unchanged scenario along does not claim it.

- *Alternative: Git blame or log.* This is not deterministic across rebases, squashes, and file moves, and it answers "who typed this" rather than "which change decided this".
- *Alternative: store the lineage in the current specification at archive time.* This needs an archive step that edits specifications, and Stele is meant to read OpenSpec's archive, not extend it.

Each lineage step carries that change's proposal references, so "Introduced in `rent-split` · modified in `rent-rounding`" links straight to the tickets. Archive folder dates are only day-precise. Two changes archived the same day are ordered by change ID, which is deterministic but may not match wall-clock order (Risks).

### D10. Snapshot shape: references inline, excerpts in the review snapshot

Both snapshots use one reference shape:

```json
{ "source": "legacy", "locator": "app/models/rent.rb#L10-L42", "relation": "contradicts",
  "title": "app/models/rent.rb:10-42", "url": "…", "version": "4f2a…", "digest": "sha256:…",
  "resolved": true, "drift": { "status": "changed", "observedAt": "2026-10-03T07:00:00Z" } }
```

- `ProjectSnapshotV1` puts this on every current requirement and scenario (`sources`, plus `lineage[].sources` and `pending[].sources`), and puts `sourceCoverage` on the complete snapshot for a later source browser. It carries no excerpt text, which keeps the existing bound that the project snapshot holds no excerpts.
- `ReviewSnapshotV1` adds `changeSources`, item `sources`, lineage for the current-specifications scope, and one `sourceEntries` table with excerpts, recorded and observed, de-duplicated by source and locator. A renderer shows the title and relation inline from the project snapshot and fetches excerpts from the review snapshot of the same scope, which the workspace host already serves.
- *Alternative: excerpts in the project snapshot.* The browser could then show text without a second request, but it breaks the existing bound. Jens chose a small project snapshot; the browser fetches excerpts on demand.
- Drift on a reference in use also becomes project attention (`staleness`, `source-drift`), so it is visible without opening a review; it never fails anything.
- Every field is optional and absent without references, so the snapshot schema stays at version 1 and existing fixtures stay byte-identical.

Digest rules: references and lock data are reviewed content and are covered by both snapshot digests. They never enter scenario or approval digests, because metadata lines are excluded from text.

### D11. Coverage policy and agent guidance

`requireSources` is off by default, so adoption is opt-in. When it is on, it checks only the behavior a change adds, modifies, or renames, because back-filling provenance for existing specifications is a separate decision. The skills ask agents to cite exactly what they read and to mark guesses with `none assumption`. In a rebuild, that line is the reviewer's cue to check the behavior against the product owner.

## Risks / Trade-offs

- **Committed excerpts can leak private text.** Notion, Slack, and Jira excerpts in a repository may expose content to people who cannot see the original. Mitigation: `excerpt: false` per source, a 4 KiB bound, and a sources guide section on privacy. Excerpts are on by default for every kind, as Jens decided.
- **Line-range locators are fragile across revisions.** Moving a Git pin can shift lines, which shows up as drift on many ranges. This is the honest outcome, and the excerpt pair shows what moved. Symbol locators are a follow-up.
- **The repository-unavailable warning can become noise in CI.** It is reported once per source, and `stele sources resolve` in CI populates the cache for URL sources. Making it an error would force every CI job to fetch the legacy repository.
- **Drift makes human reviews stale.** This is deliberate for active changes. For current specifications, a scheduled refresh can mark current-spec review decisions stale. Documented, and the reviewer sees exactly which source moved.
- **Lock merge conflicts.** These are mitigated by sorted, one-entry-per-object JSON and by resolve being idempotent. A wrong merge cannot pass silently, because verification reports `SOURCE_UNRESOLVED` or `SOURCE_LOCK_MISMATCH`.
- **Lineage over-attributes for projects whose history predates their archives.** A scenario first seen in a `MODIFIED` block of the earliest archive is reported as `added` by that change. This is documented, and still deterministic.
- **Same-day archive order.** Ordering by folder name sorts same-day archives by change ID.
- **`Source:` prose in version 1 specifications.** A visible `Source:` line in a requirement body is now reported as misplaced. This is rare; version 2 comments avoid it, and the "keep projects unchanged" requirement covers projects without such lines.

## Migration Plan

Nothing migrates. Projects without sources are unchanged. A project adopts sources by adding `sources` to its configuration, references to specifications or proposals, and running `stele sources resolve`. A rebuild can start with `recorded` sources and switch a source to `mcp` later without touching any reference.

## Verification strategy notes

Only where they explain the design. The adapter protocol is proved with a stub adapter process, the test binary re-entering as the adapter, as for the language protocol. A stub is the point of the protocol: real services are what this change avoids depending on. Git resolution and offline checks need real repositories, so those scenarios use the Git fixture helpers. OpenSpec's handling of the new lines is proved with the bundled OpenSpec. The unchanged-output and archive-to-project scenarios run the built executable, because their risk is the whole command path.

## Resolved Questions

Answered by Jens on 2026-10-01:

1. The project snapshot carries no excerpts and stays small. The browser fetches excerpts on demand, from the review snapshot today and from a later workspace route.
2. Excerpts are stored for every source kind by default. A source opts out with `"excerpt": false`, for example for a private Slack channel. The sources guide states plainly that the lock is committed with its excerpts.
3. A proposal may record `dropped` source material that no requirement mentions. A change-level `dropped` reference is recorded for the change and applies to none of its requirements or scenarios.
4. Source drift appears in project attention as a `staleness` item with reason `source-drift`. It is a warning for people, never a failure, and never changes a verdict or lifecycle stage.
5. The generic adapter is published as `@jensvansteen/stele-source-mcp`.

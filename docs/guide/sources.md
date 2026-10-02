# Specification sources

A specification says what the software does, and anchors say where the code does it. Sources say where the behavior came from: the ticket that asked for a change, the product document a rule was written from, the legacy code a rebuild copies. Most of the time that is all a source line does: it records, in the files people and agents already read, where the information came from. Stele needs no configuration for that.

When a reference should also be checked, a third part resolves it: a link that reviews show, or a locator that Stele resolves through an adapter, records in a committed lock, verifies offline, and watches for changes. Attribution comes first; resolution is optional.

## Reference a source

A source line names a source and, in free text, what was read:

```markdown
### Requirement: Charge types
<!-- id: req.billing.4a5b6c7d8e9f -->
<!-- source: notion ADM-CHG-01 -->
<!-- source: refactor charge_type (schema/billing/charge-config.ts) -->
The system SHALL offer the charge types fixed rent, utilities, and one-off costs.
```

The first word is the source name: a lowercase letter followed by lowercase letters, digits, or hyphens. Everything after it is the reference, free text that may hold spaces, quotes, and parentheses: a requirement code, a glossary term, a file. Put source lines in the metadata block below a requirement or scenario heading, next to its ID. A version 1 specification writes the same value on a visible `Source:` line, and `stele ids --migrate` and `stele annotate` convert between the two forms.

Without `sources` in `stele.config.json`, every source name is accepted. References are metadata: they never enter requirement or scenario text or an approval digest, so adding or changing one never makes an approval stale.

## Mark an assumption

`<!-- source: none -->` marks behavior that no source supports, such as a guess an agent made. It may carry a reason, which reviews show as the assumption's note:

```markdown
<!-- source: none inferred from the legacy admin UI -->
```

A `none` reference is never resolved. It is the reviewer's cue to check the behavior with the product owner.

A reference has no relation. When the behavior deliberately differs from what the source says or does, say so in the requirement's text, where it is reviewed and approved.

## Resolve a source (optional)

An optional last word resolves the reference. It is recognized only when the value has at least three words, and only in two forms:

- a **link**, starting with `http://` or `https://`. Reviews show it as the reference's link. Stele never fetches, locks, or checks a link.
- a **locator**, the reference's own source name, a colon, and what the source's adapter resolves: `notion:3f2a9c`, `legacy:app/models/rent.rb#L10-L42`. Stele resolves it through the source's adapter, locks it, and reports when it changes.

| Source line | Reference | Resolve part |
|---|---|---|
| `notion ADM-CHG-01` | `ADM-CHG-01` | none |
| `notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01-3f2a9c` | `ADM-CHG-01` | a link |
| `notion ADM-CHG-01 notion:3f2a9c` | `ADM-CHG-01` | the locator `3f2a9c` |
| `legacy rent split legacy:app/models/rent.rb#L10-L42` | `rent split` | the locator `app/models/rent.rb#L10-L42` |
| `notion https://www.notion.so/acme/ADM-CHG-03` | the URL: with two words, the second is always the reference | none |
| `notion meeting note:pricing` | `meeting note:pricing`: `note` is not the source | none |
| `linear ENG-412 notion:3f2a9c` | `ENG-412 notion:3f2a9c`: another source's prefix is text | none |
| `none see https://example.com/admin` | none; the reason is `see https://example.com/admin` | never |

A link without a host, such as `https://`, and an empty locator, such as `legacy:`, are malformed.

## Add a note

A reference may end with a note: a few words saying what the source states, after an em dash standing alone between spaces. A reviewer reads the claim without opening the source:

```markdown
<!-- source: notion ADM-CHG-01 — Create/edit/deactivate charge types without code. -->
<!-- source: notion ADM-CHG-02 https://www.notion.so/acme/ADM-CHG-02 — VAT treatment and advance-with-settlement flag. -->
```

Stele splits the value at its first separator. The part before it is read as above, so a resolve part is the last word before the note; everything after it is the note, which is never resolved, locked, or checked, even when it contains a link. `--` works as an ASCII separator in a version 1 file and in a proposal; a version 2 comment cannot hold `--`, so `stele ids --migrate` writes it as `—`.

| Source line | Reference | Resolve part | Note |
|---|---|---|---|
| `notion ADM-CHG-01 — Create/edit/deactivate charge types without code.` | `ADM-CHG-01` | none | `Create/edit/deactivate charge types without code.` |
| `legacy rent split legacy:app/models/rent.rb#L10-L42 -- Rent is split by weight.` | `rent split` | the locator | `Rent is split by weight.` |
| `notion ADM-CHG-02 — VAT — confirm with the accountant` | `ADM-CHG-02` | none | `VAT — confirm with the accountant`: only the first separator counts |
| ``refactor `x — y` — the helper's rule`` | ``` `x — y` ``` | none | `the helper's rule`: a separator inside backticks is text |
| `notion ADM-CHG-03 – an en dash` | `ADM-CHG-03 – an en dash` | none | none: only `—` and `--` separate |
| `notion ADM-CHG-04 - a hyphen` | `ADM-CHG-04 - a hyphen` | none | none |
| `none — inferred from the legacy admin UI` | none | never | the reason `inferred from the legacy admin UI` |

A separator with nothing after it, or with no reference before it, is malformed. Backticks have no other meaning: they stay in the reference as written. A note is not part of a reference's identity: two lines with the same source and reference repeat each other whatever their notes, and `sourceCoverage` lists references without notes. Snapshots show the note as the reference's `note`, the field that also carries the reason of `none`.

A capability README that lists its sources as `` - `ADM-CHG-01` — Create/edit/deactivate charge types without code.`` keeps its note when it becomes a specification: `Source: notion ADM-CHG-01 — Create/edit/deactivate charge types without code.`

## Reference the sources of a change

Most changes come from one ticket, thread, or document. Name it once, in the proposal's `## Sources` section. A change-level reference applies to every requirement and scenario the change adds, modifies, or renames.

```markdown
## Sources

The ticket and the product document that asked for this change:

- Source: linear ENG-412
- Source: notion Rent split PRD https://www.notion.so/acme/3f2a9c
```

Each line has the grammar of a specification's source line. A list marker is allowed, and the hidden form `<!-- source: linear ENG-412 -->` works too. Other lines of the section are prose, and a `Source:` line elsewhere in the proposal is ordinary text.

## Lines that stay text

A `Source:` line outside a heading's metadata block, such as one at the end of a requirement's text, stays part of that text. Verification warns with `SOURCE_REF_MISPLACED` and shows the line to write instead, directly below the heading. Prose such as this:

```markdown
The system SHALL offer the charge types fixed rent, utilities, and one-off costs.
Source: ADM-CHG-01, ADM-CHG-02, glossary "Charge type"
Refactor: charge_type (schema/billing/charge-config.ts)
```

becomes metadata below the heading, each line with a source name:

```markdown
### Requirement: Charge types
Verification-ID: req.billing.4a5b6c7d8e9f
Source: notion ADM-CHG-01, ADM-CHG-02, glossary "Charge type"
Source: refactor charge_type (schema/billing/charge-config.ts)
The system SHALL offer the charge types fixed rent, utilities, and one-off costs.
```

Moving a line out of the text changes the text it was in, so an approval bound to that text becomes stale.

## Configure sources

Configuration is optional. Declare a source to give it a display name, or to resolve its locators:

```json
{
  "sources": {
    "notion": { "title": "Colochousing Notion" },
    "refactor": { "title": "Abandoned refactor branch" }
  }
}
```

Once `sources` declares any source, a reference to a name it does not declare is a `SOURCE_UNKNOWN` warning, so a typo shows up. A locator for a source without an adapter is a `SOURCE_NO_ADAPTER` warning: nothing can resolve it.

To resolve locators, give the source an `adapter`:

<!-- connector configurations -->
```json
{
  "sources": {
    "legacy": {
      "adapter": "git",
      "repository": "../legacy-rails",
      "revision": "4f2a0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b",
      "browse": "https://github.com/acme/legacy-rails/blob/{revision}/{path}{lines}"
    },
    "refactor": {
      "adapter": "git",
      "repository": ".",
      "revision": "9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e0d"
    },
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
    },
    "jira": {
      "adapter": "mcp",
      "command": ["stele-source-mcp"],
      "server": { "command": ["npx", "-y", "mcp-atlassian"], "env": ["JIRA_URL", "JIRA_API_TOKEN"] },
      "tool": "jira_get_issue",
      "arguments": { "issue_key": "{locator}" },
      "result": { "text": "/fields/description", "title": "/fields/summary", "version": "/fields/updated" }
    },
    "slack": {
      "adapter": "mcp",
      "command": ["stele-source-mcp"],
      "excerpt": false,
      "server": { "command": ["npx", "-y", "@modelcontextprotocol/server-slack"], "env": ["SLACK_BOT_TOKEN"] },
      "tool": "slack_get_thread_replies",
      "arguments": { "thread": "{locator}" },
      "result": { "text": "content", "title": "Slack thread {locator}" }
    },
    "figma-notes": { "adapter": "recorded" }
  }
}
```

- **`git`** is built in. `repository` is a path relative to the project root or an `https:`, `ssh:`, or `file:` URL, and `revision` a full commit name. Pin the revision: a branch would make verification depend on when it runs. Locators are `path`, `path#L12`, or `path#L12-L40`, written `legacy:app/models/rent.rb#L10-L42`. A legacy codebase, an abandoned refactor branch (the project's own repository at that branch's last commit), and another app all work the same way. `browse` builds the link a review shows.
- **`command`** runs any program that speaks the [source adapter protocol](/reference/source-adapters), with `options` passed to it unchanged.
- **`mcp`** is a command source whose options follow the generic MCP source adapter contract: which MCP server to start or reach, which tool to call with which arguments, and how its result maps to a title, text, URL, and version. The generic adapter is published as `@jensvansteen/stele-source-mcp`.
- **`recorded`** has no adapter program. Content arrives through `stele sources record`.

Any source may also have a `title`. Credentials never go in the configuration. Adapters read them from their environment; an MCP header may name an environment variable as `${NAME}`.

## Record what you read

An agent that read a Notion page or a Linear issue through its own tools, and cited it with a locator such as `figma-notes:onboarding-flow`, records exactly what it read:

```sh
stele sources record figma-notes onboarding-flow <<'EOF'
{"title": "Onboarding flow notes", "url": "https://www.figma.com/board/abc", "text": "…"}
EOF
```

This works for `recorded`, `command`, and `mcp` sources. Recording other content for an existing reference records drift instead of overwriting it.

## The lock

`stele sources resolve` resolves every locator of a source with an adapter that has no lock entry and writes `openspec/sources.lock.json`: per source and locator, the adapter, title, URL, version, a `sha256:` digest of the text, an excerpt of at most 4 KiB, and when it was resolved. It removes entries no reference uses, and it leaves every other entry byte for byte unchanged. References without a resolve part, links, and `none` never need the lock: a project that only attributes has no lock at all.

**The lock is committed, with its excerpts.** Anyone who can read the repository can read the excerpts of every source. For a source whose text must stay private, such as a private Slack channel, set `"excerpt": false`: the lock then keeps only the title, URL, and digest, and drift is still detected.

Verification reads only the lock and Git. It never starts an adapter, so CI needs no credentials, and a verdict never depends on a service being up.

| Situation | Code | Severity |
|---|---|---|
| A malformed source line | `SOURCE_REF_MALFORMED` | Error |
| A source line outside a heading's metadata block | `SOURCE_REF_MISPLACED` | Warning |
| A relation or `none assumption` from 0.1.0-rc.18 | `SOURCE_REF_DEPRECATED` | Warning |
| A source name the configured `sources` do not declare | `SOURCE_UNKNOWN` | Warning |
| A locator of a source without an adapter | `SOURCE_NO_ADAPTER` | Warning |
| A locator without a lock entry | `SOURCE_UNRESOLVED` | Error |
| A lock that is not valid | `SOURCE_LOCK_MALFORMED` | Error |
| A lock entry whose excerpt or Git text does not match its digest | `SOURCE_LOCK_MISMATCH` | Error |
| A Git entry whose path or lines do not exist at its revision | `SOURCE_LOCATOR_UNRESOLVED` | Error |
| A Git repository that is not available locally | `SOURCE_REPOSITORY_UNAVAILABLE` | Warning |
| A source that changed or disappeared | `SOURCE_DRIFT` | Warning |
| Behavior without a source, under `requireSources` | `SOURCE_MISSING` | Warning or error |

A Git source given by URL is fetched into `.stele/cache/sources/<name>.git` by `stele sources resolve`. Ignore `.stele/` in Git, and run `stele sources resolve` in CI before `stele check` when you want the Git text checked there too.

## Drift

Sources change after a specification is written. `stele sources refresh` resolves every entry again. Changed content is recorded as drift beside the recorded content, and a source that no longer exists as `missing` drift. The specification is never touched. Verification then warns with `SOURCE_DRIFT`, and reviews show a `source-drift` attention item, until someone checks the behavior and runs:

```sh
stele sources accept notion 3f2a9c4b1e8d4c0f9a7b2c1d0e9f8a7b
```

Drift never fails verification and never makes an approval or evidence stale. It does make a human review stale, because the reviewer saw the old source. A scheduled CI job can run `stele sources refresh`, which exits with code `1` when anything drifted. Moving a Git source's `revision` is a refresh too: ranges whose text is unchanged move to the new revision, and changed ranges get drift.

## Require sources

`"requireSources": "warn"` or `"error"` reports `SOURCE_MISSING` for every requirement and scenario a change adds, modifies, or renames without a reference of its own, of its requirement, or of its proposal. Every reference counts, with or without a resolve part, and so does `none`. It is `off` by default, and current specifications are never checked.

## Provenance after archiving

Sources stay linked when you read the current specifications. For every current requirement and scenario, the [project snapshot](/reference/project-snapshot#sources-and-lineage) gives its lineage: the archived change that introduced it and every later change that modified or renamed it, in archive order, each with that change's proposal sources. It also gives the active changes about to change it, and its own references. Lineage is derived only from the archived delta specs, never from Git history.

## Upgrade from 0.1.0-rc.18

0.1.0-rc.18 references were `<source> <locator> [relation]`, and every one was resolved. They keep parsing:

- A trailing `derived-from`, `contradicts`, `dropped`, or `assumption` is removed with a `SOURCE_REF_DEPRECATED` warning that shows the rewritten line, and `none assumption` is read as `none`. Stele 0.1.0 stops removing them, and the words then count as reference text.
- A two-word reference such as `legacy app/models/rent.rb#L10-L42` is now attribution only, and the next `stele sources resolve` removes its lock entry. To keep it resolved, add the locator: `legacy rent split legacy:app/models/rent.rb#L10-L42`. The lock key stays the same, so the entry is kept.
- `Source:` lines in prose become warnings instead of errors.

## A rebuild, end to end

1. Plan each change with `stele-propose`. The agent cites what it read, such as `notion ADM-CHG-01` or `refactor charge_type (schema/billing/charge-config.ts)`, puts the product document in the proposal's `## Sources`, and writes `none` with a reason where it guessed.
2. Add a link when the agent has one, and a locator for sources worth re-checking, such as the legacy repository configured as a `git` source.
3. Run `stele sources resolve`, and `stele sources record` for what the agent read through its own tools. Commit the lock.
4. Review: every requirement shows where it came from, and every guess is visible.
5. Later, `stele sources refresh` reports which resolved sources changed, and `stele project` keeps showing each rule's origin after its change is archived.

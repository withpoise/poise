# Specification sources

A specification says what the software does, and anchors say where the code does it. Sources say where the behavior came from: the ticket that asked for a change, the product document a rule was written from, the legacy code a rebuild copies or deliberately departs from. Stele keeps sources in the specifications and proposals people and agents already read, resolves them through configurable adapters, verifies them offline against a committed lock, and reports when a source changes.

Stele knows no vendor. Each project names its sources in `stele.config.json` and picks how each one is resolved: from a Git repository at a pinned commit, through an adapter program, through any MCP server with the generic MCP adapter, or by recording exactly what an agent read.

## Reference the sources of a change

Most changes come from one ticket, thread, or document. Name it once, in the proposal's `## Sources` section. A change-level reference applies to every requirement and scenario the change adds, modifies, or renames.

```markdown
## Sources

The ticket and the product document that asked for this change:

- Source: linear ENG-412
- Source: notion 3f2a9c4b1e8d4c0f9a7b2c1d0e9f8a7b
- Source: legacy app/exports/csv_export.rb dropped
```

Each line is a source name, a locator, and an optional relation. A list marker is allowed, and the hidden form `<!-- source: linear ENG-412 -->` works too. Other lines of the section are prose. A `dropped` reference records material the change deliberately leaves out, even when no requirement mentions it; it applies to no requirement.

## Reference the source of one rule

When a requirement or scenario comes from something more specific than the change, such as a range of the legacy code, put the reference in the metadata block below its heading, next to its ID:

```markdown
### Requirement: Split rent between tenants
<!-- id: req.rent.4a5b6c7d8e9f -->
<!-- source: legacy app/models/rent.rb#L10-L42 -->
The system SHALL split each month's rent equally between the tenants of a home.

#### Scenario: Round to the cent
<!-- id: scn.rent.5b6c7d8e9f0a -->
<!-- source: legacy app/models/rent.rb#L44-L51 contradicts -->
- **WHEN** a rent of 1000.00 is split between three tenants
- **THEN** two tenants pay 333.33 and one pays 333.34
```

A version 1 specification writes the same value on a visible `Source:` line. `stele ids --migrate` and `stele annotate` convert between the two forms.

| Relation | Meaning |
|---|---|
| `derived-from` (default) | The behavior is taken from the source. |
| `contradicts` | The behavior deliberately differs from what the source says or does. |
| `dropped` | Behavior of the source is deliberately not carried over. |
| `assumption` | The behavior is inferred, not stated by the source. |

`<!-- source: none assumption -->` marks behavior that no source supports, such as a guess an agent made. It is a reference in its own right, and the reviewer's cue to check the behavior with the product owner.

References are metadata. They never enter requirement or scenario text or an approval digest, so adding or changing one never makes an approval stale.

## Configure sources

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

- **`git`** is built in. `repository` is a path relative to the project root or an `https:`, `ssh:`, or `file:` URL, and `revision` a full commit name. Pin the revision: a branch would make verification depend on when it runs. Locators are `path`, `path#L12`, or `path#L12-L40`. A legacy codebase, an abandoned refactor branch (the project's own repository at that branch's last commit), and another app all work the same way. `browse` builds the link a review shows.
- **`command`** runs any program that speaks the [source adapter protocol](/reference/source-adapters), with `options` passed to it unchanged.
- **`mcp`** is a command source whose options follow the generic MCP source adapter contract: which MCP server to start or reach, which tool to call with which arguments, and how its result maps to a title, text, URL, and version. The generic adapter is published as `@jensvansteen/stele-source-mcp`.
- **`recorded`** has no adapter. Content arrives through `stele sources record`.

Credentials never go in the configuration. Adapters read them from their environment; an MCP header may name an environment variable as `${NAME}`.

## Record what you read

An agent that read a Notion page or a Linear issue through its own tools records exactly what it read:

```sh
stele sources record figma-notes onboarding-flow <<'EOF'
{"title": "Onboarding flow notes", "url": "https://www.figma.com/board/abc", "text": "…"}
EOF
```

This works for `recorded`, `command`, and `mcp` sources. Recording other content for an existing reference records drift instead of overwriting it.

## The lock

`stele sources resolve` resolves every reference without a lock entry and writes `openspec/sources.lock.json`: per source and locator, the adapter, title, URL, version, a `sha256:` digest of the text, an excerpt of at most 4 KiB, and when it was resolved. It removes entries no reference uses, and it leaves every other entry byte for byte unchanged.

**The lock is committed, with its excerpts.** Anyone who can read the repository can read the excerpts of every source. For a source whose text must stay private, such as a private Slack channel, set `"excerpt": false`: the lock then keeps only the title, URL, and digest, and drift is still detected.

Verification reads only the lock and Git. It never starts an adapter, so CI needs no credentials, and a verdict never depends on a service being up.

| Situation | Code | Severity |
|---|---|---|
| A malformed source line | `SOURCE_REF_MALFORMED` | Error |
| A source line outside a heading's metadata block | `SOURCE_REF_MISPLACED` | Error |
| A source name the configuration does not declare | `SOURCE_UNKNOWN` | Error |
| A reference without a lock entry | `SOURCE_UNRESOLVED` | Error |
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

`"requireSources": "warn"` or `"error"` reports `SOURCE_MISSING` for every requirement and scenario a change adds, modifies, or renames without a reference of its own, of its requirement, or of its proposal. `none assumption` counts. It is `off` by default, and current specifications are never checked.

## Provenance after archiving

Sources stay linked when you read the current specifications. For every current requirement and scenario, the [project snapshot](/reference/project-snapshot#sources-and-lineage) gives its lineage: the archived change that introduced it and every later change that modified or renamed it, in archive order, each with that change's proposal sources. It also gives the active changes about to change it, and its own references. Lineage is derived only from the archived delta specs, never from Git history.

## A rebuild, end to end

1. Configure the legacy repository and the abandoned refactor branch as `git` sources, and the product documents as `mcp` or `recorded` sources.
2. Plan each change with `stele-propose`. The agent puts the product document in the proposal's `## Sources`, cites the legacy file range each rule came from, marks deliberate differences with `contradicts`, and writes `none assumption` where it guessed.
3. Run `stele sources resolve`, and `stele sources record` for what the agent read through its own tools. Commit the lock.
4. Review: every requirement shows where it came from, and every guess is visible.
5. Later, `stele sources refresh` reports which documents changed, and `stele project` keeps showing each rule's origin after its change is archived.

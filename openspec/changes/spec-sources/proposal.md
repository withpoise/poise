## Why

A Stele specification says what the software does, and anchors say where the code does it. Nothing says where the behavior came from. That gap hurts most in two situations:

- **Rebuilds.** A greenfield rebuild draws its behavior from Notion documents, a legacy Rails codebase, an abandoned refactor branch, and a mobile app. Each requirement is a decision: keep what the old system did, deliberately deviate from it, or drop it. Today that decision lives in the head of whoever wrote the requirement, or in an agent's context window that is gone the next day. A reviewer cannot check that a rule was copied faithfully, and nobody notices when the Notion page the rule came from changes later.
- **Everyday feature work.** Most changes come from one ticket, one Slack thread, or one product document. The change, not each requirement, is what that source motivated. When the change is archived, the link from the current specification back to the ticket is lost, so "why does the product do this?" has no answer in the repository.

Agents make this sharper. An agent that writes a requirement from what it read should say what it read, and should say plainly when it guessed.

Stele treats specifications as code in English. Provenance deserves the same treatment as identities and links: declared in the specification, resolved deterministically, verified offline, and shown in review. Because teams use different tools, Stele must stay open: sources are configured per project and resolved by pluggable adapters, never by code for one vendor.

## What Changes

- **Reference a source from a requirement or scenario.** A metadata line below the heading, next to the Verification-ID: `<!-- source: <source> <locator> [relation] -->` in format version 2, `Source: <source> <locator> [relation]` in version 1. One reference per line, any number per heading. The relation is `derived-from` (default), `contradicts`, `dropped`, or `assumption`; `none assumption` marks behavior that no source supports, such as an agent's guess. References are metadata: they never enter requirement or scenario text or approval digests, so adding one never makes an approval stale. Delta specs carry them like other metadata, OpenSpec keeps them through archiving, and `stele ids --migrate` and `stele annotate` convert them between the two forms.
- **Reference the sources of a whole change in its proposal.** An optional `## Sources` section of `proposal.md` lists the ticket, thread, or document that motivated the change, in the same format, one per line. These change-level sources apply to every requirement and scenario the change adds or modifies. Requirement- and scenario-level references are for something more specific, such as a legacy file range a rule was copied from, or a `contradicts` note.
- **Register sources in `stele.config.json`.** `sources` maps a source name to an adapter and its options. Three adapter kinds:
  - `git`, built in: a repository path or URL and a pinned full commit `revision`, with locators `path`, `path#L12`, or `path#L12-L40`. This covers a legacy codebase, a refactor branch, or another app, at an exact commit.
  - `command`: an external adapter that speaks the new, versioned **source adapter protocol**, one JSON request on standard input and one JSON response on standard output, like the language and UI adapter protocols. It has two operations: `describe`, and a batched `resolve` that returns, per locator, a title, an optional URL, an optional version, and the source text. Stele, not the adapter, computes the digest and the bounded excerpt, so every adapter is held to the same rules.
  - `recorded`: no adapter. Content is recorded with `stele sources record`, which reads one resolve result from standard input. An agent that read a Notion page or a Linear issue through its own connectors records exactly what it read. This makes every connector usable today, before any adapter exists.
- **A lock file makes verification offline and deterministic.** `openspec/sources.lock.json`, committed, records what each reference resolved to: source, locator, adapter, title, URL, version, digest, a bounded excerpt, and when it was resolved. Verification reads only the lock and Git and never calls an adapter. It reports an unknown source name, a malformed or misplaced reference, a reference missing from the lock, a lock entry whose content does not match its digest, and a Git locator that does not resolve at the pinned revision.
- **Drift is reported, never silent and never rewritten.** `stele sources resolve` adds lock entries for new references and removes unused ones. `stele sources refresh` resolves every entry again and records changed content as drift beside the recorded content, without touching specification text. Verification then reports `SOURCE_DRIFT` warnings until someone accepts the new content with `stele sources accept`, after checking the specification still holds.
- **Lineage of the current specifications.** For every current requirement and scenario, Stele derives from the archived delta specs which archived change introduced it and which later changes modified or renamed it, in archive order, and which active changes are about to change it. Each step carries that change's proposal sources. Lineage comes only from archived delta specs, never from Git history.
- **Snapshots carry provenance.** `ProjectSnapshotV1` gives each current requirement and scenario its lineage and its own references, resolved from the lock with title, locator, URL, relation, digest, and drift, plus a per-source coverage list of which locators the project references, for a later source browser. `ReviewSnapshotV1` gives a change its proposal sources, each requirement and scenario its references, the current specifications their lineage, and one table of lock entries with their excerpts. Unresolved references and drift become attention items. Every new field is absent in a project without sources.
- **An opt-in coverage policy.** `requireSources` (`off` by default, `warn`, or `error`) reports `SOURCE_MISSING` for a requirement or scenario of a change that has no reference of its own, from its requirement, or from its change.
- **Skills ask agents to cite.** `stele-propose` and `stele-plan` tell agents to record a source for every requirement and scenario they write from what they actually read, and `none assumption` for what they inferred, and to resolve or record it before reporting the plan. The `stele` schema's proposal template gains an optional `## Sources` section.
- **A documented path to connectors.** The protocol ships JSON Schemas, canonical conformance cases, and `stele sources conformance`. It also ships one generic **MCP source adapter** contract: a configuration that maps a locator to a tool call on a configured MCP server, such as a Notion, Linear, Jira, or Slack server, and maps the tool's result to title, URL, version, and text. The adapter itself is built later in `stele-adapters`.

Out of scope, as follow-ups that this contract is designed for: the Notion, Linear, Jira, Slack, and generic MCP adapters themselves, the browser's source panel and source browser, language-server navigation of references, and pull-request summaries of sources.

## Capabilities

### New Capabilities

- `spec-sources`: declaring source references in specifications and proposals, the source registry, the built-in Git adapter, the source adapter protocol and its conformance, recorded sources, the lock, drift, the coverage policy, agent guidance, and the generic MCP source adapter contract.

### Modified Capabilities

- `project-snapshot`: adds requirements for the lineage and resolved sources of current requirements and scenarios, and for per-source coverage.
- `review-service`: adds a requirement for change-level sources, item references, lineage of current specifications, the lock excerpt table, and source attention in review snapshots.

Every requirement is ADDED, so no existing requirement text changes and no archived approval becomes stale.

## Impact

- **Go core (`internal/stele`):** the specification parser (a third metadata key, `source`), proposal reading, configuration, a source registry, the built-in Git resolver, the protocol runner and validator, the lock, the `stele sources` command group (`resolve`, `refresh`, `accept`, `record`, `conformance`), source diagnostics in verification, archive-history lineage, and the project and review snapshot composers. No new dependency: Git is invoked as Stele already does.
- **Diagnostics:** `SOURCE_REF_MALFORMED`, `SOURCE_REF_MISPLACED`, `SOURCE_UNKNOWN`, `SOURCE_UNRESOLVED`, `SOURCE_LOCK_MALFORMED`, `SOURCE_LOCK_MISMATCH`, and `SOURCE_LOCATOR_UNRESOLVED` (errors); `SOURCE_DRIFT` and `SOURCE_REPOSITORY_UNAVAILABLE` (warnings); `SOURCE_MISSING` (by policy).
- **Files:** `openspec/sources.lock.json` (committed), `fixtures/source-adapter/v1/` (schemas and cases, shipped in the package), and a cache of Git sources given by URL under `.stele/cache/sources/`, which is never committed.
- **JSON:** additive, optional fields on `ProjectSnapshotV1` and `ReviewSnapshotV1`; both keep schema version 1. The snapshot fixtures gain a project with sources.
- **Documentation and skills:** a sources guide (rebuild and feature-work examples), the protocol and MCP adapter reference, configuration, CLI, and diagnostics references, the `stele-propose` and `stele-plan` skills, the proposal template, and the changelog.
- **Other changes:** `project-snapshot` and `spec-file-discovery` add the `project-snapshot` capability and are not yet archived, so this change should archive after them. `quiet-verification-ids` and `spec-links` define the metadata grammar this change extends, and `browser-workspace-host` defines the history the lineage mirrors. All four are merged, and this change only adds requirements with new names, so no delta conflicts.

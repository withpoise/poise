## Why

<!-- Explain the motivation for this change. What problem does this solve? Why now? -->

## What Changes

<!-- Describe what will change. Be specific about new capabilities, modifications, or removals. -->

## Capabilities

### New Capabilities
<!-- Capabilities being introduced. Use kebab-case for path segments you introduce
     (e.g., user-auth or identity/user-auth) that follow the project's existing
     spec organization. Each creates specs/<capability-path>/spec.md. -->
- `<capability-path>`: <brief description of what this capability covers>

### Modified Capabilities
<!-- Existing capabilities whose REQUIREMENTS are changing (not just implementation).
     Only list here if spec-level behavior changes. Each needs a delta spec file.
     Use the exact existing path under openspec/specs/. Leave empty if no requirement
     changes. A change with no capabilities at all (pure refactor, tooling, docs)
     must set `skip_specs: true` in its .openspec.yaml - openspec validate rejects
     a zero-delta change without that marker. Do not invent a requirement just to
     satisfy validation. -->
- `<existing-capability-path>`: <what requirement is changing>

## Impact

<!-- Affected code, APIs, dependencies, systems -->

## Sources

<!-- Optional. What this change came from: the ticket, message, or document that asked for it,
     one reference per line as `- Source: <source> <reference>`, such as `- Source: linear ENG-412`.
     The reference is free text naming what you read. Add a third part only when you have one:
     the link you opened, or `<source>:<locator>` for a source with an adapter in stele.config.json.
     A note after ` — ` says in a few words what the source states:
     `- Source: notion ADM-CHG-01 — Create charge types without code.`
     `- Source: none <reason>` marks an assumption. Cite only what you actually read. -->

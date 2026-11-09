## Why
The Stele product repositories moved to the stele-build organization. Build pins and repository references must follow the move while npm packages remain under @jensvansteen on GitHub Packages.

## What Changes
- Update references to moved repositories, including Go module identity, release pins, owner validation, workflow clones, metadata and documentation.
- Preserve npm names, scope, registry, stele-examples and stele-legacy ownership, and release publishing authentication.

## Capabilities
### New Capabilities
- `repository-ownership`: release pins resolve only the moved first-party repositories.

## Impact
Repository metadata, build tooling, tests, workflows and documentation. No release or publication is authorized.

## Sources
- Source: chat jensvs approval relayed by Stele PM, 2026-11-09 15:19 Europe/Brussels: “yes start with that”. The user explicitly authorizes recording that approval and pushing only codex/stele-build-owner.

- Source: chat jensvs update relayed by Stele PM, 2026-11-09 15:30 Europe/Brussels: allow only the codex branch-prefix addition, then commit through normal hooks, push codex/stele-build-owner and open a PR against main.

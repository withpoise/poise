## Why

Real products describe one rule once and build several features on it. The Coloc platform, for example, keeps domain specifications such as `billing-and-charges` and `cash-accounts`, and feature specifications such as `rental` for its community, admin, and marketplace apps. The Rents screen of the community app relies on the billing rules, but nothing in the specifications says so. A change that rewrites a billing rule cannot see which features it affects, a reviewer cannot jump from the Rents requirement to the rule it depends on, and removing the rule leaves feature specifications pointing at nothing. Teams then either copy the rule into every feature specification, and prove it several times, or keep the dependency in their heads.

Stele already treats specifications as code in English, with identities, anchors, and deterministic checks. A dependency between requirements is the English equivalent of an import, and it deserves the same treatment: declared in the specification, resolved deterministically, and shown in navigation and review.

## What Changes

- **Declare links.** A requirement MAY declare that it relies on another requirement with a `Relies on: <requirement-id>` line in the metadata block below its heading, next to its `Verification-ID:` and `Targets:` lines, optionally followed by the relied-on requirement's title in parentheses for human readers. One link per line; a requirement may have several lines. The line is metadata: it never enters requirement text, scenario text, or approval digests.
- **Resolve links deterministically.** Every link must name a requirement that the scope declares. For a change, that is the change's own requirements plus the current requirements it does not remove. A dangling link is an error, like a dangling anchor, and a link to a requirement that only another active change declares names that change. A title that no longer matches is a warning. Links may cross capabilities and targets, and may form cycles; only a requirement relying on itself is rejected.
- **Guard removal.** A change that removes a requirement that current requirements rely on fails, naming each relying requirement, unless the same change modifies or removes those requirements. There is no acknowledgment switch: an acknowledged removal would only leave a dangling link in the archived specifications.
- **Report impact.** A change that modifies a relied-on requirement reports each directly relying requirement it does not itself change as a `SPEC_LINK_UPSTREAM_CHANGED` warning, across capabilities, and its review snapshot shows the same set as `upstream-changed` attention items. Impact is one hop, and it never makes approvals or evidence stale.
- **Navigate both ways.** The link index gives each requirement its `reliesOn` and `reliedOnBy` links, with scope and location, from one in-process link graph component. Review snapshots (plan and implementation) carry the same links, plus the impact of a modified requirement. A future project-wide snapshot can read the same component. The fields are absent when a project has no links, so existing output is byte-for-byte unchanged.
- **Prove once.** A relying requirement proves its own behavior. The relied-on rule stays proven in its own capability. The plan review shows where a relied-on rule lives, and the `stele-plan` skill tells agents not to plan evidence that re-proves it.
- **Organize by convention.** The guide documents one `openspec/specs` tree with nested capability paths, such as `domain/billing` and `community/rents`, as the default organization. Stele does not enforce it.
- **Future work, design only:** links across repositories through a pinned OpenSpec store, and navigation of links in the language server.

## Capabilities

### New Capabilities

- `spec-links`: declaring, resolving, guarding, and reporting the impact of links between requirements, and keeping projects without links unchanged.

### Modified Capabilities

- `link-index`: adds a requirement to export the links of each requirement in both directions.
- `review-service`: adds a requirement to show links and upstream impact in plan and implementation review snapshots.

Both are ADDED requirements, so no existing requirement text changes and no archived approval becomes stale.

## Impact

- **Go core (`internal/stele`):** the specification parser (a new metadata line), a link graph component, link diagnostics in the specification stage, the removal and impact checks of a change, the index, and the plan and implementation review snapshots. No new dependency.
- **Diagnostics:** `SPEC_LINK_MALFORMED`, `SPEC_LINK_MISPLACED`, `SPEC_LINK_UNKNOWN`, and `SPEC_LINK_REMOVED` (errors); `SPEC_LINK_TITLE_STALE` and `SPEC_LINK_UPSTREAM_CHANGED` (warnings).
- **JSON:** additive, optional fields on index requirements and review snapshot requirements. `ReviewSnapshotV1` keeps schema version 1.
- **Documentation and skills:** a new guide for links and spec organization, the link index and CLI references, the diagnostic catalogue, the `stele-plan` skill, and the changelog.
- **Other in-flight changes:** `project-snapshot` may include the link graph; `scoped-staleness` is unaffected because links never make evidence stale; `pr-summary` may list the new warnings. None of them is required first. This change adds requirements to `link-index` and `review-service` by name only, so it archives in any order with `ordered-implementation-anchors`, `mcp-review-interface`, and `review-contract-enrichment`.

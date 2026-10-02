# Specification links

A feature usually builds on rules that are written down elsewhere. A Rents screen in a tenant app relies on the billing rules of the platform; an admin report of overdue rents relies on the same rules. Stele lets a requirement say so with a link, checks every such link deterministically, and shows the links in both directions in the [link index](/reference/link-index) and in review snapshots.

Links are the English counterpart of an import: they say which rule a behavior builds on, never how the code is organized.

## Declare a link

Write one link per relied-on requirement in the metadata block directly below the requirement heading, next to its Verification-ID and, in a targeted specification, its `Targets:` line. The order of these lines does not matter. A [version 2 specification](/concepts/spec-format#version-2-hidden-identities-and-links) writes the link as an `<!-- relies-on: … -->` comment, so the rendered specification reads as prose; a version 1 specification writes the same value on a visible `Relies on:` line. The language server shows links in both directions when you hover a requirement heading, and counts them in an inlay hint.

```markdown
<!-- stele: spec v2; targets: community, admin -->
### Requirement: Show the rents of a tenant
<!-- id: req.communityrents.4a5b6c7d8e9f -->
Targets: community
<!-- relies-on: req.domainbilling.1a2b3c4d5e6f (Charge rent on the first day of the month) -->
<!-- relies-on: req.domaincashaccounts.2b3c4d5e6f7a -->

The Rents screen SHALL list each charge of the tenant with its due date and whether it is paid.
```

- A line names exactly one requirement ID. The title in parentheses is optional and is there for people reading the Markdown; the ID is the link.
- Links belong to requirements. A scenario or evidence ID, a line below a scenario heading, or a line after the requirement's text is reported.
- The line is metadata: it is not part of the requirement text, a scenario, or an approval digest. Adding or removing a link never makes an approval stale.
- Links may cross capabilities and targets. A `community` requirement may rely on an untargeted domain rule; Stele never compares the targets of the two ends.
- Two requirements may rely on each other. A requirement may not rely on itself.

## Rely on a whole capability

A screen often builds on a domain capability as a whole, or on one that is planned but not specified yet. Name its path under `openspec/specs/` instead of a requirement ID, one per line, in the same metadata block:

```markdown
### Requirement: Show what the property charges
<!-- id: req.appsadminpropertieschargesandbudgets.74cb5aad1ce2 -->
<!-- relies-on: domain/charges/property-charges -->
<!-- relies-on: domain/charges/accounting-labels -->
<!-- relies-on: req.domainchargeschargetypes.d6de4b0a7f23 (Keep one catalogue of charge types per organisation) -->
```

- A value whose first word contains a `.` is an ID; any other value is a capability path. A path is one or more segments of lowercase letters, digits, hyphens, and underscores separated by `/`, relative to `openspec/specs/`, with nothing after it: a capability link has no title.
- It resolves to a capability with a specification, a capability the change itself adds, or a planned folder, a directory with only a `README.md`. A link to a planned folder lets a feature name the capability it will rely on before that capability is specified.
- A capability link is navigation and an existence check. Removing or modifying requirements of the capability never reports `SPEC_LINK_REMOVED` or `SPEC_LINK_UPSTREAM_CHANGED` for it; link the requirement ID when you want that guarantee. Adding or removing a capability link still counts as modifying the requirement that holds it.

## Lines written as prose

Specifications written before Stele often state dependencies in prose, such as `Depends-On: domain/charges/property-charges, domain/charges/accounting-labels` after the requirement's text. Such a line in a requirement or one of its scenarios stays text, and verification warns with `SPEC_LINK_PROSE`, showing the links to write instead, one per comma-separated item, in the form of the file: `Relies on: domain/charges/property-charges` and `Relies on: domain/charges/accounting-labels` in version 1, `<!-- relies-on: … -->` comments in version 2. Move them below the heading and delete the prose line.

## What Stele checks

Links are checked in the specifications stage of `stele verify`, `stele validate`, and `stele check`, for every scope, and `--target` never hides them.

| Situation | Code | Severity |
|---|---|---|
| A line that names neither one requirement ID nor one capability path, has an unclosed title, names its own requirement or capability, or repeats an ID or path | `SPEC_LINK_MALFORMED` | Error |
| A line outside a requirement heading's metadata block | `SPEC_LINK_MISPLACED` | Error |
| A link to an ID the scope does not declare, or to a path that is neither a capability nor a planned folder | `SPEC_LINK_UNKNOWN` | Error |
| A change removes a requirement that current requirements rely on | `SPEC_LINK_REMOVED` | Error |
| A link title that no longer matches the relied-on requirement | `SPEC_LINK_TITLE_STALE` | Warning |
| A change modifies a requirement that current requirements rely on | `SPEC_LINK_UPSTREAM_CHANGED` | Warning |
| A `Depends-On:` or `Depends on:` line in a requirement or scenario | `SPEC_LINK_PROSE` | Warning |

### What a link resolves against

For the current specifications, a link resolves against every requirement under `openspec/specs`. For a change, it resolves against the specifications as they will be once the change is archived: the change's own requirements, and every current requirement the change does not remove. A link to a requirement the change modifies resolves to the change's version.

Other active changes are not part of that view. When only another active change declares the ID, `SPEC_LINK_UNKNOWN` names that change: archive it first, or plan the rule and the feature that relies on it in one change. A change may span several capabilities.

### Removing a relied-on requirement

A change that lists a requirement under `## REMOVED Requirements` fails with one `SPEC_LINK_REMOVED` per current requirement that still relies on it. Fix it in the same change: modify each relying requirement to drop or retarget the link, or remove it too. There is no way to acknowledge the removal instead, because the archived specifications would then hold a dangling link.

### Modifying a relied-on requirement

A change modifies a requirement when its version differs from the current one in its text, its links, or its scenarios. Each current requirement that directly relies on it, and that the change does not touch, is reported once as `SPEC_LINK_UPSTREAM_CHANGED`. The human report groups these warnings under the modified requirement:

```text
Warnings
  SPEC_LINK_UPSTREAM_CHANGED ×2  The change modifies a requirement that other requirements rely on.
    → Fix: check that each relying requirement still holds, and change it in this change if it does not
    req.domainbilling.1a2b3c4d5e6f  Charge rent on the first day of the month  openspec/changes/reprice/specs/domain/billing/spec.md:4
      relied on by req.adminrents.3c4d5e6f7a8b "List overdue rents" (admin/rents)
      relied on by req.communityrents.4a5b6c7d8e9f "Show the rents of a tenant" (community/rents)
```

The warning never fails verification and never makes an approval, an execution outcome, or a human review stale. The review snapshot lists the same requirements as the modified requirement's `impact`, each with an `upstream-changed` attention item for the reviewer to decide on. Impact is one hop: a requirement that relies on a relying requirement is only reported when that requirement changes in turn.

## Prove each rule once

A requirement proves its own behavior. The relied-on rule stays proven where it is specified. For the Rents screen, plan evidence that the screen shows the charges the billing rule produces, with the billing computation real or stubbed; do not plan a second proof of the billing rule. The plan review shows each relied-on requirement with its capability path, so a reviewer can see where its evidence lives.

## Organize specifications by capability path

Stele does not enforce a layout, but links read best in one `openspec/specs` tree whose first path segment groups capabilities:

```text
openspec/specs/
  domain/billing-and-charges/spec.md   untargeted rules of the platform
  domain/cash-accounts/spec.md
  community/rents/spec.md              <!-- stele: spec v2; targets: community -->
  admin/rents/spec.md                  <!-- stele: spec v2; targets: admin -->
  marketplace/listings/spec.md
```

Domain specifications describe rules the whole platform shares and are usually untargeted. Feature specifications declare the app [targets](/guide/targets) that build them and rely on the domain rules.

## Navigate links

`stele index` gives each requirement a `reliesOn` list, with each link's status and the relied-on requirement's scope, capability path, title, and location, and a `reliedOnBy` list of the requirements whose links resolve to it. Review snapshots carry the same lists, and a modified requirement's `impact`. Capability links are listed separately, as `reliesOnCapabilities`, and the [project snapshot](/reference/project-snapshot#capability-links) lists the requirements that rely on each capability and planned folder as its `reliedOnBy`. See the [link index reference](/reference/link-index#specification-links).

## Future work: links across repositories

Links resolve within one repository. A later version is planned to resolve links to a shared specification store pinned at a revision, and to report upstream changes when a repository moves its pin.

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
### Requirement: Show the fees of an account
<!-- id: req.appsadminaccountsfeesandbudgets.8d3b6f0e2a71 -->
<!-- relies-on: domain/fees/recurring-fees -->
<!-- relies-on: domain/fees/ledger-codes -->
<!-- relies-on: req.domainfeesfeetypes.5c2e8a1f9b04 (Keep one catalogue of fee types per organisation) -->
```

- A value whose first word contains a `.` is an ID; any other value is a capability path. A path is one or more segments of lowercase letters, digits, hyphens, and underscores separated by `/`, relative to `openspec/specs/`, with nothing after it: a capability link has no title.
- It resolves to a capability with a specification, a capability the change itself adds, or a planned folder, a directory with only a `README.md`. A link to a planned folder lets a feature name the capability it will rely on before that capability is specified.
- A capability link is navigation and an existence check. Removing or modifying requirements of the capability never reports `SPEC_LINK_REMOVED` or `SPEC_LINK_UPSTREAM_CHANGED` for it; link the requirement ID when you want that guarantee. Adding or removing a capability link still counts as modifying the requirement that holds it.

## Lines written as prose

Specifications written before Stele often state dependencies in prose, such as `Depends-On: domain/fees/recurring-fees, domain/fees/ledger-codes` after the requirement's text. Such a line in a requirement or one of its scenarios stays text, and verification warns with `SPEC_LINK_PROSE`, showing the links to write instead, one per comma-separated item, in the form of the file: `Relies on: domain/fees/recurring-fees` and `Relies on: domain/fees/ledger-codes` in version 1, `<!-- relies-on: … -->` comments in version 2. Move them below the heading and delete the prose line.

## What Stele checks

Links are checked in the specifications stage of `stele verify`, `stele validate`, and `stele check`, for every scope, and `--target` never hides them.

| Situation | Code | Severity |
|---|---|---|
| A line that names neither one requirement ID nor one capability path, has an unclosed title, names its own requirement or capability, or repeats an ID or path | `SPEC_LINK_MALFORMED` | Error |
| A line outside a requirement heading's metadata block | `SPEC_LINK_MISPLACED` | Error |
| A link to an ID the scope does not declare, or to a path that is neither a capability nor a planned folder | `SPEC_LINK_UNKNOWN` | Error |
| A link of a change to an ID that several other active changes declare, and neither the change nor the current specifications | `SPEC_LINK_AMBIGUOUS` | Error |
| A change removes a requirement that current requirements rely on | `SPEC_LINK_REMOVED` | Error |
| A link title that no longer matches the relied-on requirement | `SPEC_LINK_TITLE_STALE` | Warning |
| A change modifies a requirement that current requirements, or requirements of another active change, rely on | `SPEC_LINK_UPSTREAM_CHANGED` | Warning |
| A change removes a current requirement that another active change relies on | `SPEC_LINK_REMOVED_ELSEWHERE` | Warning |
| A `## Depends on` entry names the change itself, or no active or archived change | `CHANGE_DEPENDENCY_UNKNOWN` | Warning |
| Active changes depend on each other | `CHANGE_DEPENDENCY_CYCLE` | Warning |
| A `Depends-On:` or `Depends on:` line in a requirement or scenario | `SPEC_LINK_PROSE` | Warning |

### What a link resolves against

For the current specifications, a link resolves against every requirement under `openspec/specs`; when only an active change declares the ID, `SPEC_LINK_UNKNOWN` names that change. For a change, a link resolves in three layers, each used only when the ones before it do not declare the ID:

1. the change's own requirements, so a link to a requirement the change modifies resolves to the change's version;
2. every current requirement the change does not remove;
3. the requirements that other active changes declare. Exactly one such change resolves the link to its requirement, with that change as the link's scope; several make it `SPEC_LINK_AMBIGUOUS`.

Because IDs survive archiving, a link to another change's requirement resolves to the current specifications once that change is archived, without an edit.

## Links between active changes

A feature change can rely on rules that another active change is still planning, like "blocked by" between issues. A domain change `charges` adds `domain/charges/fee-kinds`; the app change `admin-charges` relies on it before `charges` is archived:

```markdown
### Requirement: Show the fees of a property
<!-- id: req.appsadminfees.2b3c4d5e6f7a -->
<!-- relies-on: req.domainchargesfeekinds.1a2b3c4d5e6f (Keep one list of fee kinds) -->
```

The link makes `admin-charges` depend on `charges`. Stele derives the dependency from the links on every run and never stores it:

- `stele index --change admin-charges` lists the link as `linked` with scope `charges`; `stele index --change charges` lists the `admin-charges` requirement in `reliedOnBy`. The language server's hover names the upstream change.
- Review snapshots of both changes, and every change of the project snapshot, carry `dependsOn` and `dependedOnBy`: the other change, its lifecycle stage, and the links between them. See the [project snapshot reference](/reference/project-snapshot#changes).
- Only archive is ordered: `stele archive --change admin-charges` is refused with `UPSTREAM_UNARCHIVED` while `charges` is active. Archive `charges` first; the links of `admin-charges` then resolve to the current specifications. Planning, implementation, and verification of both changes stay independent, and the evidence of `admin-charges` may use the real rule or a stub, as for any link.
- A change that modifies a current requirement another active change relies on reports `SPEC_LINK_UPSTREAM_CHANGED`, and one that removes it `SPEC_LINK_REMOVED_ELSEWHERE`, both naming the relying change. When `charges` drops a requirement from its delta, the link in `admin-charges` becomes `SPEC_LINK_UNKNOWN`. None of these makes an approval, evidence, or human review stale, and a change that starts or stops relying on `charges` never changes the review digest of `charges`.
- Changes that depend on each other report `CHANGE_DEPENDENCY_CYCLE`, and none of them can be archived (`DEPENDENCY_CYCLE`): move the requirements into one change, or drop a link.

### Declare a dependency in the proposal

Some dependencies have no link to carry them, such as relying on the new behavior of a current requirement that `charges` modifies: that link resolves to the current version. Name the change in an optional `## Depends on` section of the proposal, one change per list item:

```markdown
## Depends on

- charges
```

A declared dependency joins the derived ones in `dependsOn`, with `declared: true`, and in the archive order. An entry that names an archived change (`openspec/changes/archive/<date>-charges`) is satisfied. One that names the change itself, or no active or archived change, is reported as `CHANGE_DEPENDENCY_UNKNOWN`. Other lines of the section are prose.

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
  domain/billing/spec.md               untargeted rules of the platform
  domain/cash-accounts/spec.md
  community/rents/spec.md              <!-- stele: spec v2; targets: community -->
  admin/rents/spec.md                  <!-- stele: spec v2; targets: admin -->
  admin/reports/spec.md
```

Domain specifications describe rules the whole platform shares and are usually untargeted. Feature specifications declare the app [targets](/guide/targets) that build them and rely on the domain rules.

## Navigate links

`stele index` gives each requirement a `reliesOn` list, with each link's status and the relied-on requirement's scope, capability path, title, and location, and a `reliedOnBy` list of the requirements whose links resolve to it. Review snapshots carry the same lists, and a modified requirement's `impact`. Capability links are listed separately, as `reliesOnCapabilities`, and the [project snapshot](/reference/project-snapshot#capability-links) lists the requirements that rely on each capability and planned folder as its `reliedOnBy`. See the [link index reference](/reference/link-index#specification-links).

## Future work: links across repositories

Links resolve within one repository. A later version is planned to resolve links to a shared specification store pinned at a revision, and to report upstream changes when a repository moves its pin.

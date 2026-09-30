## Context

See proposal.md for the problem. The current state that shapes the approach:

- **Metadata lines already exist.** The specification parser (`specs.go`, `parseLine`) keeps a heading's metadata block open while lines are blank, a `Verification-ID:` line, or a `Targets:` line, and keeps those lines out of requirement and scenario text. Any other non-blank line closes the block, so today a `Targets:` line after an unknown metadata line is reported as `SPEC_TARGETS_MISPLACED`. OpenSpec 1.13 (bundled) checks the whole requirement body for `SHALL` or `MUST` (`requirement-text.js`, `extractRequirementBody`), so an extra metadata line under a heading does not break strict validation, as it did not for `Targets:`.
- **Removed behavior is already resolved.** `removed.go` resolves every name under `## REMOVED Requirements` against the current specification of its capability and knows which identities a change declares again. The removal guard reuses it.
- **Change scopes already see the current specifications.** The index of a change includes the current specifications with scope `specs`, and verification of a change reads current specifications for removed names and target comparisons. The link view of a change is built from the same inputs.
- **Nested capability paths work.** The OpenSpec backend maps `specs/platform/auth/spec.md` to capability `platform/auth`, and `stele ids` reduces a path to the namespace `platformauth`. Nothing in Stele assumes a flat layout.
- **Review attention has fixed classes.** `review_attention.go` orders `failure`, `staleness`, `missing`, `pending-decision`, and `suggestion`, and the `review-service` requirement "Order review attention deterministically" fixes that order. This change adds a reason code inside an existing class, so that requirement stays as it is.
- **`links` already means something in a review.** `ReviewRequirement.Links` lists the design and task lines that mention a requirement ID. The new fields are named `reliesOn`, `reliedOnBy`, and `impact` so the two never mix.
- **In-flight changes.** `review-contract-enrichment` MODIFIES two `review-service` requirements, `mcp-review-interface` ADDS `review-service` requirements, and `ordered-implementation-anchors` ADDS a `link-index` requirement. This change only ADDS requirements with new names to those capabilities, so every archive order works. `project-snapshot` is designing a project-wide snapshot; this change gives it a component to read, not a contract. `scoped-staleness` changes what makes evidence stale; this change makes nothing stale.

## Goals / Non-Goals

**Goals:**

- A requirement states what it relies on, in the specification, where both people and agents read it.
- Every link is checked deterministically, in the same stage and with the same severity model as identities and targets.
- Removing relied-on behavior cannot pass silently, and changing it shows who is affected.
- Navigation in both directions through the index and the review snapshots, from one component.
- Projects without links are byte-for-byte unchanged.

**Non-Goals:**

- Links between scenarios, links to code, or typed links (such as "extends" or "conflicts with"). One relation, requirement to requirement.
- Transitive impact, and any effect of links on approvals, evidence freshness, or human review.
- Enforcing a specification layout. Nested capability paths are a documented convention.
- The project-wide snapshot contract (`project-snapshot`), and language server navigation of links (a follow-up that reads the same component).
- Links across repositories (future work, below).

## Decisions

### 1. One `Relies on:` line per link, in the requirement's metadata block

**Chosen:** `Relies on: <requirement-id>` with an optional ` (<title>)`, one link per line, any number of lines, in the metadata block with `Verification-ID:` and `Targets:`, in any order.

```markdown
<!-- stele: spec v1; targets: community, admin -->
### Requirement: Show the rents of a tenant
Verification-ID: req.communityrents.4a5b6c7d8e9f
Targets: community
Relies on: req.domainbilling.1a2b3c4d5e6f (Charge rent on the first day of the month)
Relies on: req.domaincashaccounts.2b3c4d5e6f7a (Record every payment on the cash account)

The Rents screen SHALL list each charge of the tenant with its due date and whether it is paid.
```

- **Diffs are per link.** Adding or dropping a dependency is one added or removed line, which is exactly what a reviewer needs to see.
- **Titles need no escaping.** Requirement titles contain commas, so a comma-separated list with titles would need a quoting rule. The title is closed by the final `)` of the line.
- **The ID is the link; the title is for humans.** Plain Markdown readers, including GitHub and OpenSpec's own views, see what the ID means without Stele. A stale title is a warning (`SPEC_LINK_TITLE_STALE`), never an error, because a RENAMED requirement keeps its ID and must not break every requirement that relies on it.
- **Metadata, not text.** The line never enters requirement text, scenario text, or approval digests, so adding a link never makes an approval stale. It does enter the review snapshot, as structured fields, so the snapshot digest covers it.
- The metadata block is extended in the `spec-links` requirement rather than by modifying the `verification-targets` requirement that defines it. Modifying that requirement would re-plan its five archived scenarios for no behavioral reason.

*Alternative: one comma-separated `Relies on:` line, like `Targets:`.* Rejected for the diff and escaping reasons above. Target names are short tokens; links carry titles.

*Alternative: inline Markdown links in the requirement text, such as `[billing](../domain/billing/spec.md#…)`.* Rejected. Prose links are ambiguous (is every mention a dependency?), headings are not stable anchors, and they would enter the text and the approval digests.

### 2. Links are between requirements only

**Chosen:** a link names a requirement ID and belongs to a requirement. A scenario or evidence ID on the line is `SPEC_LINK_MALFORMED`, and a line under a scenario heading is `SPEC_LINK_MISPLACED`.

- A requirement is the unit that owns implementation (`@implements`) and states the rule. Scenarios are examples of it; relying on one example is relying on its requirement.
- One kind of edge keeps the graph, the index, and impact simple and predictable.

*Alternative: scenario-level links.* Deferred. If a real case needs "this scenario relies on that rule", it can be added later without changing requirement links.

### 3. Resolution view: the specifications as they will be after the change

**Chosen:** for `--specs`, the current specifications. For a change, the change's own requirements plus every current requirement it does not remove; a requirement the change declares again (modified or renamed) resolves to the change's version.

- This is the view that archiving produces, so a change that verifies clean leaves no dangling link behind.
- **Other active changes are not part of the view.** A link to a requirement that only another active change declares is `SPEC_LINK_UNKNOWN`, and the message names that change. The fix is to archive that change first, or to plan both requirements in one change: a change may span several capabilities, so a domain rule and the feature built on it can be planned together. This keeps each change verifiable on its own and avoids ordering-dependent results in `check --all`.

*Alternative: resolve against every active change too.* Rejected. The result would depend on which other changes happen to exist, a change could merge while its link target is later abandoned, and CI would stop checking each change independently.

### 4. Removing relied-on behavior fails; there is no acknowledgment

**Chosen:** `SPEC_LINK_REMOVED` (error) for each current requirement that relies on a removed requirement and that the change neither declares again nor removes. The fix is in the same change: modify the relying requirement to drop or retarget the link, or remove it.

- An acknowledged removal would archive a dangling link, which `--specs` verification then reports as `SPEC_LINK_UNKNOWN`. Acknowledgment would only move the failure to the next pull request.
- The diagnostic sits at the removed name, the line the author wrote, and names every relying requirement with its capability path, so the fix is mechanical.
- A relying requirement that the change modifies is checked through its new version (Decision 3), so keeping the link there is `SPEC_LINK_UNKNOWN` on that line.

*Alternative: a recorded acknowledgment, like approvals.* Rejected for the reason above, and because it would add a second approval mechanism for a purely structural fact.

### 5. Changing relied-on behavior is a warning and review attention, one hop

**Chosen:** a change modifies a relied-on requirement when it declares an ID that a current requirement declares and its version differs in requirement text, links, or scenario titles or text (whitespace-normalized as the approval digest normalizes it). For each current requirement that directly relies on it and that the change does not declare, verification reports `SPEC_LINK_UPSTREAM_CHANGED` (warning), and the review snapshot lists it in the modified requirement's `impact` with one `upstream-changed` attention item of class `pending-decision`.

- **A warning, not an error.** Most changes to a rule are compatible with the features built on it; only a person can judge. Failing would push authors to touch unrelated requirements just to silence the check.
- **Pending decision.** The reviewer decides whether the relying behavior still holds. The change-level human review covers that decision; no new record type is needed.
- **Silence when the author already acted.** A relying requirement that the change also declares is not reported: the author has touched it. A MODIFIED block with identical content is not a modification.
- **One hop.** Only direct dependents are reported. A requirement that relies on a relying requirement is affected only if that requirement changes, and then its own change reports it. Transitive impact would flood reviews and is not deterministic in any useful sense beyond the graph itself, which the index already exposes.
- **Nothing becomes stale.** Approvals digest scenario text, and execution freshness digests inputs; neither involves links. A relying requirement's evidence proves its own behavior (Decision 7), so an upstream change does not invalidate it. The `scoped-staleness` change is unaffected.

*Alternative: require an acknowledgment per relying requirement.* Rejected: it adds state that must be kept fresh, for a judgment the human review already records.

*Alternative: error unless the relying requirements are modified.* Rejected: it forces meaningless edits.

### 6. Cycles are allowed; self-links are not

**Chosen:** links between different requirements may form cycles. A requirement naming its own ID is `SPEC_LINK_MALFORMED`.

- Nothing in the semantics needs an order: resolution is per link, and impact is one hop, so a cycle terminates by construction.
- A contract that two sides rely on, such as an API and its client, is naturally mutual. Forbidding cycles would force Stele's view of layering on the project, and Stele does not prescribe structure.
- A self-link carries no information and is always a mistake.

*Alternative: reject cycles (`SPEC_LINK_CYCLE`).* Rejected for the reasons above. A project that wants layering can check the graph from the index.

### 7. Prove once: links never create or move evidence

**Chosen:** a relying requirement plans evidence for its own scenarios only. The relied-on rule stays proven in its own capability. The plan snapshot shows each relied-on requirement with its capability path, so the reviewer sees where the rule is proven, and the `stele-plan` skill gains a short section: plan the relying behavior (for example, that the Rents screen shows the charges the billing rule produces, with the billing computation real or stubbed), never a second proof of the billing rule.

- Stele cannot decide deterministically whether two tests prove the same thing, so this is guidance, not a check. What is deterministic is shown: the plan of a change lists only its own scenarios, and the relied-on requirement's evidence stays where it is.

*Alternative: let a relying scenario borrow the relied-on scenario's evidence.* Rejected: it would couple verdicts across capabilities and make a rule's failure appear as a feature's failure without any test of the feature.

### 8. One link graph component, additive fields

**Chosen:** a pure in-process component builds the link graph from parsed specifications of one or more scopes: resolved and unknown `reliesOn` edges, `reliedOnBy` reverse edges, and, for a change, modified requirements with their impact. Verification, the index, and both review phases call it; a later project-wide snapshot can call it too.

- **Index:** `IndexRequirement` gains `reliesOn` (`id`, `title` or `null`, `status`, and for a linked entry `scope`, `capability`, `requirementTitle`, `source`) and `reliedOnBy` (`id`, `scope`, `capability`, `title`, `source`). Both are omitted when empty.
- **Review:** `ReviewRequirement` and `ReviewPlanRequirement` gain the same two lists and `impact` (the relying requirements, as `reliedOnBy` entries). All omitted when empty, so snapshots without links keep their bytes and digests. `ReviewSnapshotV1` keeps `schemaVersion` 1: the fields are additive.
- **`--target`** does not narrow links. Links are specification facts, and selections already keep every specification finding.
- **Order:** `reliesOn` in line order; `reliedOnBy` and `impact` in index scope order (`specs` first, then changes by ID), then path, then line. Diagnostics follow the existing diagnostic key order.

*Alternative: a top-level edge list in the index.* Not needed now: per-requirement fields serve navigation directly, and a flat list is a projection a consumer, such as a project-wide snapshot, can build from the same component.

### 9. Targets and links are independent axes

**Chosen:** Stele never compares the targets of the two ends of a link. A `community`-only requirement may rely on an untargeted domain rule or an `api` requirement.

- Targets say where behavior is built and proven; links say which rules a behavior builds on. The Coloc case needs exactly this: three app targets relying on one domain specification.

*Alternative: require the relied-on requirement to apply to every target of the relying one.* Rejected: a domain rule proven once in the back end is precisely what the apps rely on.

### 10. Organize specifications by nested capability paths (documented, not enforced)

**Chosen:** the new guide recommends one `openspec/specs` tree whose first path segment groups capabilities: `domain/billing-and-charges`, `domain/cash-accounts`, `community/rents`, `admin/rents`, `marketplace/listings`. Domain specifications are usually untargeted; feature specifications declare the app targets they apply to. Stele checks nothing about the layout.

## Future work: links across repositories

Not part of this change; recorded so a later change can plan it.

- **Problem.** In a multi-repository product, the domain specification may live in a shared OpenSpec store while each app repository holds its feature specifications. A link from `community/rents` to `domain/billing` then crosses repositories.
- **Direction.** Build on the pinned spec store outlined as phase 2 of the `verification-targets` design: a repository pins a store at a revision, and Stele reads the store's current specifications at that revision as an additional, read-only resolution view. A link to a store requirement uses the same `Relies on:` syntax (IDs are already globally unique by namespace and token); resolution records the store ID and pinned revision in the index and snapshot entries.
- **Impact across repositories.** A change in the store cannot see the consuming repositories deterministically. Instead, each consuming repository reports `SPEC_LINK_UPSTREAM_CHANGED` when it moves its pin and a relied-on requirement differs between the old and new pinned revisions, and `SPEC_LINK_UNKNOWN` when the new revision removed it.
- **Open points for that change:** where the pin lives (`stele.config.json` or `openspec/config.yaml`), how evidence proven in the store's repository is shown (read-only reference, Decision 7 still applies), and offline behavior.

## Risks / Trade-offs

- [OpenSpec drops or rejects the line in a future version] → The planned integration evidence runs the bundled OpenSpec's strict validation and archive on a spec with `Relies on:` lines, so an OpenSpec upgrade that breaks it fails `npm run verify`. The OpenSpec upgrade checklist already requires that gate.
- [A `Relies on:` line placed after the body text is silently ignored] → It is reported as `SPEC_LINK_MISPLACED`, never read as text only.
- [Warnings get ignored] → The same set is a `pending-decision` attention item in the review, where a reviewer signs off; the `pr-summary` change can surface it too.
- [Cross-change links block parallel work] → The message names the declaring change, and the guide recommends planning a rule and its first consumer in one change. Revisit only with evidence of real friction.
- [Stale titles accumulate after renames] → Warnings name the current title; a later `stele annotate`-style fixer can rewrite them deterministically (not in this change).
- [Byte-for-byte compatibility regresses] → Every new field is omitted when empty, and the compatibility scenario compares outputs recorded from the build before this change.

## Migration Plan

Nothing to migrate. Existing specifications have no `Relies on:` lines and produce identical output. Adoption is per requirement. Rollback is removing the lines.

## Open Questions

- Should a later version offer `stele links --fix-titles` to rewrite stale titles? It changes no semantics here.
- Should the human report group `SPEC_LINK_UPSTREAM_CHANGED` warnings by relied-on requirement rather than list them flat? The JSON and review shapes do not depend on it.

## Verification plan (proposed, awaiting approval)

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
|---|---|---|---|---|
| `scn.speclinks.bba332c6460c` Declare links with and without titles | unit | `scn.speclinks.bba332c6460c.unit` | `internal/stele/speclinks_test.go`, beside the parser tests in `specs_test.go` | Parsing, metadata order, and text exclusion are pure over a spec string; no I/O is needed. |
| `scn.speclinks.bba332c6460c` Declare links with and without titles | integration | `scn.speclinks.bba332c6460c.integration` | `internal/stele/speclinks_test.go`, using the `openSpec` helper of `workflowschema_test.go` | Distinct risk the unit test cannot cover: the real bundled OpenSpec rejecting the line in strict validation or dropping it on archive. |
| `scn.speclinks.4d4118940ea4` Reject malformed and misplaced links | unit | `scn.speclinks.4d4118940ea4.unit` | `internal/stele/speclinks_test.go`, table-driven | Each malformed or misplaced form is a pure parser case with an exact code and line. |
| `scn.speclinks.09272a05a3d6` Resolve links across capabilities and targets | unit | `scn.speclinks.09272a05a3d6.unit` | `internal/stele/speclinks_test.go`, temporary project with nested capabilities | Resolution across nested paths, targets, and a cycle is in-process over temporary files. |
| `scn.speclinks.99b0f34c27a6` Report a dangling link | unit | `scn.speclinks.99b0f34c27a6.unit` | `internal/stele/speclinks_test.go` | Unknown IDs and the naming of another active change are deterministic over temporary files. |
| `scn.speclinks.4d59d0b0d9e8` Warn about a stale link title | unit | `scn.speclinks.4d59d0b0d9e8.unit` | `internal/stele/speclinks_test.go` | Title comparison and warning severity are pure logic. |
| `scn.speclinks.0e0b59ed27fa` Reject removing a relied-on requirement | unit | `scn.speclinks.0e0b59ed27fa.unit` | `internal/stele/speclinks_test.go`, beside `removed_test.go` fixtures | The guard reuses in-process removed-behavior resolution over a temporary change and current specs. |
| `scn.speclinks.713eb0e74ae4` Accept a removal whose dependents change with it | unit | `scn.speclinks.713eb0e74ae4.unit` | `internal/stele/speclinks_test.go` | Same in-process fixture; proves the modify and remove escapes. |
| `scn.speclinks.2a97be971cd2` Report relying requirements across capabilities | e2e | `scn.speclinks.2a97be971cd2.e2e` | `tests/cli.test.mts`, running the built `dist/stele` on a temporary project | The scenario is about what the installed CLI prints, puts in JSON, and exits with; only the real executable proves the warning does not fail it. |
| `scn.speclinks.ccca6509963f` Stay silent for unchanged and updated dependents | unit | `scn.speclinks.ccca6509963f.unit` | `internal/stele/speclinks_test.go` | Content comparison, the self-updated escape, one-hop impact, and unchanged approval digests are in-process logic. |
| `scn.speclinks.646dd7a196ab` Produce identical output without links | e2e | `scn.speclinks.646dd7a196ab.e2e` | `tests/cli.test.mts`, with outputs recorded from the pre-change build under `tests/fixtures/spec-links-compatible/` | Any shared path (parser, index, review, report) could change bytes; comparing the built CLI's output with recordings from the previous build, version normalized, is the only convincing proof. |
| `scn.linkindex.b2a2eb482b8f` Index links in both directions | unit | `scn.linkindex.b2a2eb482b8f.unit` | `internal/stele/index_test.go`, beside the change index tests | The index is an in-process component over temporary files; both directions, scopes, and unknown status are asserted on its JSON. |
| `scn.reviewservice.eb8639ec8e30` Review a change that modifies a relied-on requirement | unit | `scn.reviewservice.eb8639ec8e30.unit` | `internal/stele/review_test.go` and `review_attention_test.go` | Snapshot composition, attention order, and the scenario lens are in-process over a temporary repository. |
| `scn.reviewservice.587a3db90b0e` Show where a relied-on rule is proven | unit | `scn.reviewservice.587a3db90b0e.unit` | `internal/stele/review_plan_test.go` | The plan snapshot is composed in process; the assertion is on its links and entries. |

## Context

See proposal.md for the problem; the request it follows is `2026-10-02-cross-change-links.md`. The current state that shapes the approach:

- **Links resolve in two layers.** `linkResolver` (`speclinks.go`) builds a view of the change's own requirements and the current requirements it neither declares nor removes. `resolveOwn` reports `SPEC_LINK_UNKNOWN` for anything else, and `declaringChange` already parses every other active change lazily, only to name it in the message.
- **Impact is current-only.** `resolveUntouched` and `reportImpact` look at current requirements that rely on what the change removes or modifies. Requirements of other active changes are never considered.
- **Reverse links come from indexed scopes.** `indexReliedOnBy` collects edges of the scopes being indexed. `stele index --change upstream` indexes one scope, so a relying requirement in `downstream` never appears there.
- **Stages are a project-level computation.** `projectComposition.change` derives a change's stage from its tasks, plan approval, verdicts, and human review. `ProjectChange.blockedBy` names stage conditions.
- **Archive eligibility** (`archive.go`) concatenates blocker lists from the review snapshot, the check, the review record, and the worktree.
- **Capability links** (`spec-readability`) resolve against capabilities and README-only planned folders and are navigation only.
- The CI cross-check reads only spec format v1, so the delta specs use visible `Verification-ID:` lines.

## Goals / Non-Goals

**Goals:**

- A feature change can rely on rules another active change plans, and the order is derived, shown on both sides, and enforced only at archive.
- Everything is computed from saved files on each run: no stored dependency, no network, the same bytes for the same state.
- Projects without cross-change links or `## Depends on` sections produce byte-identical output.

**Non-Goals:**

- Gating plan, implementation, or verified stages on the upstream change, archiving several changes at once, stale approvals or evidence on upstream edits, and dependencies derived from code (all out of scope in the request).
- Cross-change resolution of capability links (D7).

## Decisions

### D1. One dependency graph per run, built from a single parse of the active changes

`changeGraph` parses every active change's delta specs and proposal once: its declared requirement IDs, the current IDs it removes, its links, and its `## Depends on` entries. An edge `A → B` exists when a link of `A` names an ID that `A` does not declare, that is not a current requirement `A` keeps, and that exactly `B` among the other active changes declares; or when `A`'s proposal names `B`. This is exactly the third layer's rule, so verification, the index, reviews, the project snapshot, and archive eligibility agree without each running the full resolver of every change. The graph is loaded lazily, only when a scope has a link the first two layers do not resolve, a proposal has `## Depends on`, or a review or the project snapshot asks for dependencies, so projects without cross-change links never pay for it.

- *Alternative: resolve every change with the full resolver to find edges.* Quadratic work, and the resolver's diagnostics are not needed for edges.

### D2. Cycles are strongly connected components

A cycle is a strongly connected component of more than one change (links inside a change never make an edge, so a single change cannot form a cycle). Verification of each member reports one `CHANGE_DEPENDENCY_CYCLE` warning naming the component's members in ID order; archive reports `DEPENDENCY_CYCLE` for each member. Tarjan's algorithm over IDs visited in sorted order keeps the output deterministic.

- *Alternative: report each elementary cycle.* There can be exponentially many, and the fix (merge or drop a link) is per component.

### D3. `links` is a list of requirement pairs; `declared` marks a `## Depends on` edge

`dependsOn` and `dependedOnBy` entries are `{ changeId, stage, links: [{ requirement, reliesOn }], declared }`, the request's `{ changeId, stage, links }` with the open choice of what a link is resolved as the pair of the relying and the relied-on requirement IDs. A renderer can look both up in the snapshots it has. A declared-only edge has no `links` and `declared: true`; an edge with both has both. `links` is ordered by relying and then relied-on ID.

### D4. Reviews compute stages through the project stage derivation, one level deep

The review of a change carries `dependsOn` and `dependedOnBy` with each other change's stage, derived exactly as the project snapshot derives it. To avoid recursion, only the top-level `ComposeReviewSnapshot` attaches them; the review composed inside a stage derivation does not. A review of a change without dependencies composes nothing extra. The project snapshot attaches the lists after all changes are composed, from their stages in the same snapshot.

- *Alternative: carry only change IDs in reviews and let renderers read stages from the project snapshot.* The request asks for the stage in reviews, and a scoped review (`stele open --change`) has no project snapshot.

### D5. The upstream change's index lists dependents by ID

A requirement of change `B` lists, in `reliedOnBy`, every requirement of another active change whose link names its ID and whose change does not declare that ID itself, scope set to that change, after the entries of the indexed scopes. This covers both a requirement `B` adds (the dependent resolves to it) and a current requirement `B` modifies (the dependent resolves to the current version, but `B`'s edit affects it), which is the same audience `SPEC_LINK_UPSTREAM_CHANGED` and `SPEC_LINK_REMOVED_ELSEWHERE` warn about.

### D6. `## Depends on` grammar

List items only, `- upstream` or ``- `upstream` ``, one change per item; prose and other lines are ignored, mirroring `## Sources`. An entry naming the change itself is `CHANGE_DEPENDENCY_UNKNOWN`, like a name that is neither active nor archived: neither adds an edge. An archived change is recognized by its archive folder `openspec/changes/archive/<YYYY-MM-DD>-<name>`. Declared edges join the same graph, archive gate, and cycle detection as derived ones.

### D7. Capability links stay out of the dependency graph

A capability link resolves to a planned folder when the capability is not specified yet, which is how a feature names a domain capability that another change is still writing; it stays valid in either archive order, so it creates no order to enforce. Extending it to other changes' delta capabilities would make a navigation link an archive gate. A capability declared only by another change, without a README, stays `SPEC_LINK_UNKNOWN`, whose message already suggests adding a README.

### D8. Ambiguity is decided after the first two layers

An ID declared by the change itself or kept from the current specifications always wins, so a current requirement that two changes modify resolves to the current version and is not ambiguous. Only an ID that neither layer has and that several other changes declare is `SPEC_LINK_AMBIGUOUS`, naming them in ID order.

### D9. Edits elsewhere are warnings on the upstream change

`SPEC_LINK_UPSTREAM_CHANGED` gains entries for relying requirements of other active changes, with the change ID in the message and the grouped detail line (`relied on by <id> "<title>" (<capability>, change <id>)`). A removal gets the new `SPEC_LINK_REMOVED_ELSEWHERE` warning rather than the `SPEC_LINK_REMOVED` error, because the dependent change is not the upstream change's to fix; the dependent will fail with `SPEC_LINK_UNKNOWN` when it is verified after the archive.

### D10. Dependents never change the upstream change's review digest

The upstream change's review lists its dependents in `reliedOnBy` and `impact`, but the review digest leaves out entries whose scope is another active change. A change that starts or stops relying on `upstream` therefore never makes the human review recorded against `upstream` stale; `dependsOn` and `dependedOnBy`, which carry volatile stages, are outside the digest too. The dependent's own links stay covered as before. Archiving the upstream change edits `openspec/`, which the reviewed digest of every change covers, so the dependent's human review is recorded again after it, as after any archive; no dependency-specific step is needed.

- *Alternative: digest links only as written.* It would keep the dependent's digest across the upstream archive only if the archive did not already change the reviewed inputs, and it would change the digest of every existing review with links.

## Risks / Trade-offs

- [Every verification of a change with an unresolved link parses all active changes] → One parse per run, lazily, and only when the first two layers fail; `declaringChange` already did the same parse for the error message.
- [Reviews compute other changes' stages, which verifies them from stored evidence] → Only for changes in a dependency with the reviewed change, and one level deep (D4).
- [A link to an ID that two changes declare stops resolving when a second change starts declaring it] → It becomes `SPEC_LINK_AMBIGUOUS` with both names, which says exactly what to fix.
- [A declared `## Depends on` entry can drift from the links] → It only adds edges; derived edges never need declaring, and an unknown name is reported.

## Migration Plan

Additive. A change that failed with `SPEC_LINK_UNKNOWN` because another active change declares the ID now passes and gains an archive blocker. No file format changes, and no stored state.

## Open Questions

None. The request's open choices are recorded in D3 (`links` shape), D4 (stages in reviews), D6 (`## Depends on` grammar and self-reference), and D7 (capability links).

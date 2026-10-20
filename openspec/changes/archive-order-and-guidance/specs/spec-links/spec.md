<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Depend on the change that adds an edited requirement
Verification-ID: req.speclinks.a2f6ba34444e

An active change SHALL also depend on another active change when one of its delta specs modifies, removes, or renames a requirement by a name that the current specification of that capability does not have, and a delta spec of the other change adds a requirement of that name to the same capability. Such dependencies SHALL be computed with the others, take part in dependency cycles, and appear in `dependsOn` and `dependedOnBy` with an `edits` list of `{ "capability", "requirement", "operation" }` (`modified`, `removed`, or `renamed`), ordered by capability, requirement, and operation, and absent when empty. The `UPSTREAM_UNARCHIVED` blocker SHALL name each edited requirement and its capability. An edit of a requirement that the current specification has SHALL add no dependency.

#### Scenario: Wait for the change that adds a removed requirement
Verification-ID: scn.speclinks.312c892f4663
- **WHEN** the active change `rules` adds the requirement "Keep values positive" to the capability `rules`, which has no current specification, and the active change `example` removes a requirement of that name from `rules`
- **THEN** `example` depends on `rules` with one edit `{ "capability": "rules", "requirement": "Keep values positive", "operation": "removed" }` and no links, and `stele archive --change example --dry-run` lists `UPSTREAM_UNARCHIVED` targeting `rules`, saying that the change removes "Keep values positive" of `rules`, which `rules` adds

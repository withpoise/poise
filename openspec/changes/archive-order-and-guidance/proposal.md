## Why

A team archiving 24 changes in a pilot project could not archive one with `stele archive`, through the terminal, the browser, or an agent, and fell back to `openspec archive`, which skips Stele's checks and record. Three things stood in the way:

- **Hidden archive order.** A change that modifies, removes, or renames a requirement that only another active change adds cannot be archived first: OpenSpec refuses ("MODIFIED and RENAMED operations require an existing spec"). Stele derives dependencies only from `Relies on:` links and `## Depends on`, so it reported such a change as eligible, and the archive then failed inside OpenSpec with a bare error. In the pilot this hid the order of 7 of 23 changes.
- **No way forward from the dry run.** `stele archive --dry-run` printed one line per blocker (101 for one change) and never said what clears a blocker. Nothing said that the implementation review can only be approved in the browser, or that test results stay on the machine that ran them.
- **The archive skill bypasses `stele archive`.** The installed `stele-archive` skill validates, then archives with OpenSpec and repairs the annotation itself, so an agent never meets Stele's archive checks or writes `archived-by.json`.

## What Changes

- An active change depends on another active change when it modifies, removes, or renames a requirement by a name that the current specification of that capability does not have and the other change adds. The dependency appears in `dependsOn` and `dependedOnBy` with the new `edits` list, makes `UPSTREAM_UNARCHIVED` name the edited requirement, and takes part in cycles.
- `stele archive --dry-run` groups blockers by code, shows at most five of each, and says under each code what clears it, in order: plan approval, tests and UI captures on this machine, then the implementation review in the browser. An eligible change lists its blockers as `[]`, not `null`.
- The `stele-archive` skill runs `stele archive --dry-run`, stops on blockers, and after the person's explicit yes archives with `stele archive --confirmed-in-chat --expect-digest`, which runs OpenSpec's archive and the annotation repair itself.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `spec-links`: a new requirement derives a dependency from an edit of a requirement another active change adds.
- `change-archive` (in flight, change `change-archive`): a new requirement says what clears each archive blocker.
- `lifecycle`: the `stele-archive` skill archives through `stele archive`.
- `spec-annotation`: the annotation repair after archiving runs inside `stele archive`; the skill no longer runs it.

## Depends on

- cross-change-links
- change-archive

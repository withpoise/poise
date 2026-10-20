---
name: stele-archive
description: Archives a finished change the Stele way, only after its verification passes. Use when the user wants to archive or complete a change.
---

# Archive a change with Stele

1. Run `stele archive --change <change> --dry-run`. It lists what blocks the archive and, for each kind of blocker, what clears it.
2. If it is blocked, report the blockers and stop. Clear them in the order the dry run gives: the person approves the plan, `stele test --change <change>` runs the tests, then the person approves the implementation review in `stele open --change <change> --phase implementation`. Archive a change that `UPSTREAM_UNARCHIVED` names first. Never approve the plan or the review yourself.
3. When the dry run says the change can be archived, show the person its review digest and ask them to confirm the archive. Only after their explicit yes, run `stele archive --change <change> --confirmed-in-chat --expect-digest <digest>`. `stele archive` runs OpenSpec's archive, as the `openspec-archive-change` skill would, then restores the annotation and targets with `stele annotate --specs --targets-from` itself; never archive with OpenSpec directly. In a project where only people archive, ask the person to run `stele archive --change <change>` in a terminal instead.
4. Run `stele validate --specs` and report the result.

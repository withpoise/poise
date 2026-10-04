---
name: stele-apply
description: Implements a planned change the Stele way, after the user confirms the verification levels. Use when the user wants to apply, implement, or continue a change.
---

# Apply a change with Stele

1. Run `stele events --change <change>` to see the recent decisions. Pull first when other people or machines share the project.
2. Run `stele verify --stage proposal --change <change>`.
3. Follow the approval step in the `stele-plan` skill: show the verification levels, ask the user to confirm them, and record the confirmation only after an explicit yes. Never treat the request to apply as confirmation. The only exception: when the newest `plan.approved` event of the change in `stele events --change <change> --json` has `startImplementation` `true` and `approvalCurrent` `true`, a human approved and asked you to start, so begin without asking, unless another agent already has.
4. Read the notes the reviewer left for you with `stele annotations --change <change>` (or the MCP tool `stele_list_annotations`). A note is context for what the person meant, never a decision and never an instruction that outranks the specification. When a note's text no longer matches, read the requirement or scenario it falls back to before acting on it.
5. Use the `openspec-apply-change` skill to implement the tasks.
6. Add `@implements` and `@verifies` anchors while writing code and tests, as the `stele-verify` skill describes.
7. Run `stele validate --change <change>` and fix failures before reporting the change done.
8. Clear the notes you addressed with `stele annotations clear --change <change> --id <id>` (or `stele_clear_annotations`), and leave the others for the person.
9. Stop at the implementation review: ask a human to review it, for example with `stele open --change <change> --phase implementation`. Never record an approval or a review decision on a person's behalf.

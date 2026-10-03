---
name: stele-apply
description: Implements a planned change the Stele way, after the user confirms the verification levels. Use when the user wants to apply, implement, or continue a change.
---

# Apply a change with Stele

1. Run `stele requests --change <change> --state open` and `stele events --change <change>`. Pull first when other people or machines share the project. Before working on a request, claim it with `stele requests claim <request> --by <agent>`; if Stele refuses, someone else has it.
2. Run `stele verify --stage proposal --change <change>`.
3. Follow the approval step in the `stele-plan` skill: show the verification levels, ask the user to confirm them, and record the confirmation only after an explicit yes. Never treat the request to apply as confirmation. The only exception: when the newest `plan.approved` event of the change in `stele events --change <change> --json` has `startImplementation.value` `true` and `approvalCurrent` `true`, a human approved and asked you to start, so claim the `implement` request that approval opened and begin without asking.
4. Use the `openspec-apply-change` skill to implement the tasks.
5. Add `@implements` and `@verifies` anchors while writing code and tests, as the `stele-verify` skill describes.
6. Run `stele validate --change <change>` and fix failures before reporting the change done.
7. Answer the request you claimed with `stele requests answer <request> --by <agent> --state done|declined|blocked --summary <text>`, adding `--commit` and `--evidence` for what you did.
8. Stop at the implementation review: ask a human to review it, for example with `stele open --change <change> --phase implementation`. While you work on a request, never record an approval or a review decision on a person's behalf.

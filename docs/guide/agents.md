# Work with coding agents

Stele is a coordination and verification layer next to coding agents such as Claude Code or Codex, not an agent harness. It publishes what happened in a project as [events](/reference/events), holds the notes a reviewer leaves for an agent as [annotations](/reference/events#annotations), and leaves running the agent to you. Only a person approves a plan or signs off an implementation.

## Be woken by events

An agent or a loop reads the feed:

```bash
cursor=""
while true; do
  feed=$(npx stele events --wait --since "$cursor" --json)
  cursor=$(echo "$feed" | jq -r .cursor)
  # act on the new events
done
```

`stele events --wait` returns as soon as a new event exists and after at most `--timeout` (default 10 minutes) otherwise. Events are notifications: after every wake-up, read the state you act on, such as the plan review or `stele approvals`, because events committed on another machine can arrive with an earlier time than your cursor.

## Start implementing after approving

When a reviewer approves a plan with "start implementation" (`stele approve --start`, the browser's choice, or `"agents": {"onPlanApproved": "start"}` in `stele.config.json`), the `plan.approved` event says `startImplementation: true`. Nothing else happens: the event opens no task. A listening agent checks that the event's `approvalCurrent` is still `true` and that nobody has started, implements, and stops at the implementation review for a person. If you run several agents on one project, let one of them listen.

## Leave a note for the agent

While reviewing in the browser workspace, a person selects text and leaves a note: on a change, a requirement, a scenario, a step, or any text. It works like the annotators in the Claude and Codex browsers. The note is context the agent picks up while you work with it; it is not a task, not a decision, and not a record in Git.

- Notes are held by the host, per project, in your user state directory (`~/Library/Application Support/Stele/annotations/` on macOS, `$XDG_STATE_HOME/stele/annotations/` on Linux), never inside the project and never committed. They live on the machine whose host you used.
- A note is anchored to the Verification-ID it belongs to and the quoted text with the text around it, so it follows the text when it moves. When the text changed, the agent is told, and sees the requirement or scenario as it is now.
- A note changes no digest, verdict, approval, or stage.

An agent reads them with `stele annotations --change <change>` or the MCP tool `stele_list_annotations`, treats each as context for what the person meant, re-reads the specification it points at, and clears the notes it addressed (`stele annotations clear --id <id>`, or `stele_clear_annotations`). A person can clear their notes the same way, or in the browser.

## Only people decide

An event and a note never approve anything. Agents do not record approvals or review decisions on a person's behalf: `--confirmed-in-chat` is for a human's explicit yes in a conversation, and for a project where agents never approve, set `"approval": {"agents": false}`. The `agents` object only says what an agent may do after an approval.

The `stele-apply` skill follows these steps.

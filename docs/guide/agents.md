# Work with coding agents

Stele is a coordination and verification layer next to coding agents such as Claude Code or Codex, not an agent harness. It publishes what happened in a project as [events](/reference/events), accepts requests that people make of agents, and leaves running the agent to you. Only a person approves a plan or signs off an implementation.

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

`stele events --wait` returns as soon as a new event exists and after at most `--timeout` (default 10 minutes) otherwise. Events are notifications: after every wake-up, read the state you act on, such as `stele requests --state open` or the plan review, because events committed on another machine can arrive with an earlier time than your cursor.

## Ask an agent from the review

In the browser workspace, or with `stele requests create`, a person asks an agent to fix an attention item, implement a requirement, a scenario, or the whole change, address a changes-requested review, or plan a change. The request records the digest the person saw and who asked.

An agent then:

1. pulls, when the project is shared;
2. claims the request: `stele requests claim <request> --by claude-code`. Exactly one claim succeeds; a refusal names who has it;
3. does the work, and answers: `stele requests answer <request> --by claude-code --state done --summary "…" --commit <sha> --evidence <id>`, or `declined` or `blocked` with the reason.

The person who asked can withdraw a request until it is answered.

## Start implementing after approving

When a reviewer approves a plan with "start implementation" (`stele approve --start`, the browser's choice, or `"agents": {"onPlanApproved": "start"}` in `stele.config.json`), the `plan.approved` event says so and Stele opens one `implement` request for the change. A listening agent claims it, checks that the event's `approvalCurrent` is still `true`, implements, and stops at the implementation review for a person.

## Only people decide

A request never approves anything. While a request of a change is claimed, Stele refuses every approval, review decision, UI mapping approval, and archive of that change that an agent records (`--confirmed-in-chat`, the MCP tools, a non-interactive terminal, and `stele decide` without a valid proof). The person decides in a terminal or in the browser review. For a project where agents never approve, set `"approval": {"agents": false}`; the `agents` object only says what agents may do after an approval.

The `stele-apply` skill follows these steps.

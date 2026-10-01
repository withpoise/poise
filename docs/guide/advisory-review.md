# Advisory review overview

A large change puts many requirements, scenarios, and files in front of a reviewer, all with the same weight. An **advisory** is a short, model-authored overview of where to look first: a summary, a few things to check, and an impact label (`high`, `moderate`, or `low`) with reasons for each requirement it assesses. The browser review shows it beside the change, labelled as model-authored.

::: warning An advisory is never a verdict
Stele's verdicts stay deterministic. An advisory is guidance written by a model for a human. It can be wrong, incomplete, or stale. It never changes a verification result, a diagnostic, an exit code, a plan approval, a human review decision, the attention list or its order, a pull request summary, or whether a change may be archived. Stele never runs a model by itself: it runs an advisor only when a person or agent asks for an advisory.
:::

## What Stele guarantees

- **Model-authored, and labelled so.** The advisory records which generator and model wrote it, and how it was requested (`cli`, `mcp`, `local-review`, or `remote-review` with the reviewer and login).
- **Input-bound.** Every advisory names the digest of the whole-change [review snapshot](/guide/mcp-review) it was produced for. When the change moves on, the snapshot shows the advisory as `stale`, still visible, so a reviewer knows it describes an earlier state.
- **Validated.** Stele accepts only the [AdvisoryV1](/reference/advisory) contract: known fields, size limits, plain text, and restricted Markdown without links, images, raw HTML, tables, or footnotes. Every requirement it names must be a requirement of that snapshot, and every file it points to must be one of the snapshot's changed files (or, for a plan, one of its planning artifacts). Anything else is refused, and nothing is written.
- **Stored with the change.** The latest advisory of each phase lives in `openspec/changes/<change>/advisory/<phase>.json`, so you can commit it, and it moves to the archive with the change as history. Writing it never changes the review digest: Stele leaves the `advisory/` folder of every change out of what a review covers.

## Configure an advisor

An advisor is any command that reads Stele's advisor input on standard input and prints an AdvisoryV1 document on standard output. Name it in `stele.config.json`, as an argument list run without a shell:

```json
{
  "advisory": {
    "command": ["node", "tools/advisor.mjs"],
    "timeoutSeconds": 600
  }
}
```

`timeoutSeconds` is 1 to 3600 and defaults to 300. Without `advisory`, Stele works exactly as before and the browser offers no overview to generate.

The input is `{ schemaVersion: 1, change, phase, snapshot, diffs }`: the whole-change review snapshot of the phase and, for an implementation review, the unified diff of each changed file against the merge base Stele uses, at most 64 KiB per file and 1 MiB in total, each cut diff marked `truncated`. See [the input reference](/reference/advisory#advisor-input). The advisor may leave out `inputDigest`, `generatedAt`, and `generator.requestedBy`: Stele sets them.

### The example Claude Code advisor

The package ships an example advisor in [`scripts/advisory/`](https://github.com/jensvansteen/stele/tree/main/scripts/advisory): `claude-advisor.mjs` and its prompt, `advisory-prompt.md`. It runs the [Claude Code](https://docs.claude.com/en/docs/claude-code/overview) CLI non-interactively (`claude -p --output-format json --tools ""`) with the prompt and the input, takes the JSON object from the reply, and prints it as an AdvisoryV1 document; a reply that is not one exits non-zero with a message. Point the command at the installed copy, or copy both files into your project to adapt them:

```json
{
  "advisory": {
    "command": ["node", "node_modules/@jensvansteen/stele-spec/scripts/advisory/claude-advisor.mjs"],
    "timeoutSeconds": 600
  }
}
```

`STELE_ADVISOR_MODEL` passes `--model`, `STELE_ADVISOR_CLAUDE` names another executable, and `STELE_ADVISOR_PROMPT` another prompt file. It is an example, not a dependency: adapt the prompt, or replace the advisor with your own.

## Generate an advisory

```bash
npx stele advise --change add-todo --phase implementation
```

Stele composes the whole-change review, runs the advisor from the project root, sets the input digest, the time, and `requestedBy`, validates the result, and stores it. A failing advisor, a timeout, more than 1 MiB of output, or output that fails validation is reported with the reason and the end of the advisor's standard error, writes nothing, and keeps the previous advisory. Ctrl-C stops the advisor and its child processes. Only one advisor runs in a project at a time. If the change moved while the advisor ran, the advisory is stored for the review it saw and shows as stale.

In the browser workspace (`stele open --workspace`), the change overview offers to generate an advisory when an advisor is configured, at the digest the reviewer is looking at. Closing the request stops the advisor.

## Record an advisory from an agent

An agent can write the advisory itself instead of running a configured command:

```bash
npx stele advise --change add-todo --phase implementation --print-input > /tmp/advisor-input.json
# the agent reads the input and writes advisory.json, with inputDigest set to snapshot.digest
npx stele advise --record advisory.json
```

`--record` stores the advisory only when its `inputDigest` is the current digest of its change and phase; otherwise it is refused as stale. MCP hosts use the `stele_record_advisory` tool with the displayed `digest`. Recording an advisory decides nothing, so `"approval": { "agents": false }` does not restrict it.

## Read an advisory

The review snapshot of a change carries the advisory of its phase as `advisory`: the stored fields beside `state` (`current` or `stale`), or `{ "state": "invalid", "problems" }` when the stored file cannot be read or breaks the contract. The workspace serves the same object at `api/advisory?change=&phase=`. See [the reference](/reference/advisory) for every field and limit.

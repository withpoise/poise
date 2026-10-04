# Approve small changes by policy

Every plan approval is a person's today, whatever the size of the change. A small, routine addition waits for the same approval as a change that rewrites a rule other behavior relies on. The safeguard that matters most is the person's review of what got built, the implementation review before the archive. An **approval policy** lets a project say which plans may skip the plan approval, and who or what approves them, without Stele ever asking a model while it verifies.

## How it decides

Two things are kept apart. A **classifier**, a command the project chooses that is not the implementing agent, rates a change `high` or `routine` once, with a reason, and Stele records that rating with the change. The **policy** then decides deterministically from the recorded rating and from explicit rules over facts Stele computes from the change's own files: how many requirements and scenarios it adds, whether it modifies or removes anything that exists, the evidence levels and targets it uses, its capabilities, and whether it has UI scopes.

- `high` and a missing or outdated rating (`unrated`) need a person, by default.
- A rating is bound to the plan content: the proposal, the design, the delta specifications, and the plan's entries. Reword a scenario and the rating counts as missing; tick a task and it does not.
- A person can override a rating either way with `stele classify --override`, at a terminal, with a reason. An agent cannot.
- `approval.agents: false` is checked first and cannot be widened by the policy: with it, `agent-confirmed` and `policy` approve nothing.

The reference lists every field: [Approval policy](/reference/cli#approval-policy).

## Set it up

1. Move the pinned Stele to a release that contains this feature, in every project and tool that reads the repository. An older Stele refuses an approval log that holds a rating or a `policy` decision instead of rewriting it, and does not know `via: policy`.
2. Write a classifier, a command that reads the plan-phase input on standard input and prints a rating (see below), and add the policy to `stele.config.json`:

```json
{
  "approvalPolicy": {
    "version": 1,
    "classifier": { "command": ["node", "scripts/classify-change.mjs"] },
    "ratings": { "routine": ["ui", "cli", "agent-confirmed", "policy"] },
    "rules": [{ "id": "small-additions", "maxScenarios": 8 }],
    "never": { "capabilities": ["accounts", "payments"] }
  }
}
```

3. Have a person review the policy and commit it. `stele classify` and `stele approve --policy` read the policy at `HEAD` and refuse a loosened one that is only in the working tree.
4. For a change, run `stele classify --change ID`, then `stele approve --change ID --show` to read the rating and which provenances are allowed. When `policy` is allowed, `stele approve --change ID --policy` approves the plan without a terminal and records `via: policy`, reviewer `Stele policy`, with the rating, its source, the rule met, and the facts. With `agents.onPlanApproved` set to `"start"`, the `plan.approved` event tells a listening agent to start.

## The classifier

A classifier is any command. It receives the plan-phase input that `stele classify --change ID --print-input` prints, the same as `stele advise` gives an advisor, and prints one document:

```json
{
  "schemaVersion": 1,
  "rating": "routine",
  "reason": "Adds one small rule that no other behavior relies on.",
  "generator": { "name": "my-classifier", "model": "my-model" }
}
```

An outline of a script that asks a model:

```js
// scripts/classify-change.mjs
import { stdin } from "node:process";

const chunks = [];
for await (const chunk of stdin) chunks.push(chunk);
const input = JSON.parse(Buffer.concat(chunks).toString("utf8"));
// Ask your model about input.snapshot.plan: the requirements, the scenarios, and the design.
// Rate "high" for a change to a rule other behavior relies on, to money, access, or data; otherwise "routine".
const answer = await askMyModel(input);
console.log(JSON.stringify({
  schemaVersion: 1,
  rating: answer.rating,
  reason: answer.reason,
  generator: { name: "my-classifier", model: answer.model },
}));
```

Only `stele classify` runs the classifier. Verification, review, and approval read the stored `classification.json`, so the same repository always gives the same verdict. The classifier is not the advisor: the classification is a separate record, and `stele advise` output is never read as a rating, so an advisory still never changes a verdict.

## What it does not prove

- **It does not authenticate the classifier or the person who committed the policy.** Stele records the classifier's identity and the digest of its command, and refuses an uncommitted policy. It cannot tell a careful review of the policy from a careless one.
- **An agent can still commit a loosened policy or write `classification.json` by hand.** Both are visible commits in the pull request diff. The classification records the command digest and a digest of itself, and verification checks them; every decision records the rating, its source, and the policy version and digest; changing the policy makes the approvals it allowed `PLAN_POLICY_NOT_MET`. Pair the policy with required review of `stele.config.json`.
- **Splitting a big change into small routine ones is not detected.** Each change is rated and checked on its own.
- **The human gates stay.** The implementation review, UI mapping approval, a rating override, and the archive confirmation are never recorded or waived by the policy. The implementation review shows that the plan was approved by an agent or by policy, so the reviewer knows to read the plan too.

When a plan outgrows what allowed its approval, verification reports `PLAN_POLICY_NOT_MET` for the entries, counts them unapproved, and a person approves them again.

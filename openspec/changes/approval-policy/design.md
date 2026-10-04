## Context

See proposal.md for the reason. What this change builds on:

- **`approval-at-scale` (active in this repository).** `ApprovePlanEntries` in `approve.go` is the one decision service. It composes the review under the project mutation lock, refuses a stale digest, appends a decision to `approval-log.json` (its `id` is the digest of its content, so an edit marks it `altered`), then writes each approval naming it. `approval.agents: false` is parsed in `approval_policy.go`, any other key under `approval` is a configuration error, and verification reports `PLAN_APPROVAL_NOT_ALLOWED` for current `agent-confirmed` approvals in such a project.
- **`agent-events` (core pull request 128, unmerged).** The event writer records `plan.approved` with an actor, the decision ID, the review digest, and `startImplementation`, the intent resolved from `--start`/`--no-start` or `agents.onPlanApproved` as `true` or `false`; `api/approve` answers the same boolean; the feed derives `approvalCurrent`. Agent requests were removed (head 76e3700): there is no `implement` request, claim, or lock, so a policy approval opens nothing.
- **`reviewer-identity` (unmerged, reworked at commit f810973 of `stele-core-followups`).** A decision names the person (`reviewer`, with `email` and `login` where known) and one `via` of exactly three values, `ui`, `cli`, and `agent-confirmed`, defined in one list; earlier `local-review`, `remote-review`, and `mcp-ui` are read as `ui` and never rewritten; a human-only project accepts `ui` and `cli` and refuses `agent-confirmed`; the log is `schemaVersion` 3 once it holds an email, request reference, or proof. It says the planned `approval-policy` change adds `policy` to that list, which is what this change does to that model: a fourth value with a policy instead of a person.
- **`advisory-assessment` (active in this repository).** `stele advise` runs a configured command with a bounded input on standard input, reads a document from standard output, stamps `inputDigest`, `generatedAt`, and `requestedBy`, validates, and stores it under a dedicated non-blocking project lock, with the command in its own process group and a timeout. Its rule, "keep advisories out of every verdict", is a requirement of that active change.
- Verification does not read the approval log for ordinary approvals: an approval is current while its digest matches. Facts about a change are already derived by the plan review composition (`review_plan.go`, delta specification reading in `review_spec_changes.go`, the UI plan in `ui_plan.go`, targets in `targets.go`).

## Why this change declares dependencies

`## Depends on` names `agent-events`, `reviewer-identity`, and `approval-at-scale`. None is archived, and the first two are not on `main`, so `stele verify` reports `CHANGE_DEPENDENCY_UNKNOWN` as a warning here until they land; the dependency is real, not a link.

- `approval-at-scale` supplies the decision service, the log, `approvals`, and the human-only policy that this change extends. It is active on `main`; this change must archive after it, because it adds a provenance to the list that `Record and enforce approvals` and `Enforce a human-only approval policy` define.
- `agent-events` supplies the `plan.approved` event, its actor, and the `startImplementation` boolean of the event and of `api/approve`. Requirement "Tell a listening agent to start when a policy approves" has nothing to attach to without it. The rest of this change does not need it, so implementation can begin once `approval-at-scale` is on the branch and land the event requirement when `agent-events` merges.
- `reviewer-identity` supplies the one provenance table (`ui`, `cli`, `agent-confirmed`), the person fields (`reviewer`, `email`, `login`) that the rating override uses, the reading of earlier values as `ui`, and the human-only rule. This change adds `policy` to that table and chooses what its reviewer is (`Stele policy`, no email, no login). It must merge after `reviewer-identity` so the table is extended once and the log schema version it raises is not claimed twice.

`advisory-assessment` is not a dependency: `stele classify` reuses its runner, so implementation needs that code, but this change only needs it on the branch, and the two share no requirement. If the runner is not on `main` when this is implemented, it lands first or the shared function is extracted in this change.

The specification names only `ui`, `cli`, `agent-confirmed`, and `policy`. `local-review`, `remote-review`, `mcp-ui`, `hosted`, and `host` appear nowhere in it; where the code on `main` still stores the earlier values, the implementation follows `reviewer-identity`'s reading of them as `ui`.

## Goals / Non-Goals

**Goals:** a project can delegate the plan approval of routine changes by a rule it committed; a person can always step in and say otherwise; nothing a model says is ever read while verifying, only a rating that was recorded earlier by an explicit command; every approval says who or what approved it and why it was allowed; the human implementation review, UI mapping approval, and archive stay a person's; every default is the cautious one.

**Non-Goals:** see proposal.md.

## Decisions

### 1. Two layers: a master switch, then a policy that can only narrow it

`approval.agents` keeps its meaning and stays the first check. `false` refuses `agent-confirmed` and `policy` outright, whatever the policy says: this is the "like requiring signed commits" switch, one yes/no a project owner understands. Everything in `approvalPolicy` can only narrow what `true` allows; there is no field that allows an agent what `approval.agents` forbids, and no opt-in to override it. (An earlier draft had `allowWhenHumanOnly`; the simpler switch replaces it. Open question 2.)

`policy` is treated as an approval by an agent for this switch because it carries no person's identity: a project that decided agents do not approve has decided that nothing approves without a person.

### 2. The configuration

```json
{
  "approval": { "agents": true },
  "approvalPolicy": {
    "version": 3,
    "classifier": {
      "command": ["node", "scripts/classify-change.mjs"],
      "timeoutSeconds": 300
    },
    "ratings": {
      "high": ["ui", "cli"],
      "routine": ["ui", "cli", "agent-confirmed", "policy"],
      "unrated": ["ui", "cli"]
    },
    "rules": [
      {
        "id": "small-additions",
        "maxRequirements": 3,
        "maxScenarios": 8,
        "requirementChanges": ["added"],
        "levels": ["unit", "integration"],
        "ui": "none",
        "capabilities": { "allow": ["catalog", "reports"] },
        "targets": ["web"]
      }
    ],
    "never": { "capabilities": ["accounts", "payments"] }
  }
}
```

Every field except `version` is optional. The defaults are the safe side: `ratings.high` and `ratings.unrated` are `["ui", "cli"]`; `ratings.routine` is `["ui", "cli", "agent-confirmed"]`; `policy` is never allowed unless a project lists it. `ui` and `cli` must stay in every list, because a person must always be able to approve: a policy that could lock the people out would be a bug in the configuration, not a policy. Rules default to the cautious side too (`requirementChanges` is `["added"]`, `ui` is `"none"`).

A rule is a conjunction of conditions; the list is a disjunction in file order, and the first met is recorded. No expressions, no negation other than `deny` and `never`, no derived values: a reader can predict the result from the file. `maxScenarios` is required so no rule is unbounded. Rules are the optional extra: a project that wants only the classifier writes no `rules`, and one that wants only counting writes no `classifier`.

- Alternative: a numeric complexity score with weights. Opaque, and invites tuning until a plan qualifies. Rejected.
- Alternative: an expression language. Needs a parser, a test matrix, and a security story. Rejected.
- Alternative: classify per change only. A change that mixes a trivial and a risky requirement would be rated as a whole by a model that has to average them. The optional per-requirement ratings let the classifier say "the change is routine but this one requirement is not", and the change's rating is the higher of the two, so a `high` requirement is never hidden.

### 3. The classifier is a configured command through the advisor's runner, and its output is a separate record

`stele classify --change ID` composes the plan-phase input (the same input `stele advise --print-input` gives for the plan phase), runs `approvalPolicy.classifier.command` through the existing runner (no shell, own process group, timeout, one run at a time per project, 1 MiB output bound, failure reporting), decodes strictly a `ClassificationV1`, stamps the fields core owns, validates, and writes `openspec/changes/<change>/classification.json` atomically. A rating, a reason of one plain line, a generator identity (`name`, `model`, `version?`), and optional per-requirement ratings and reasons come from the command. Core stamps `change`, `planDigest`, `generatedAt`, `requestedBy`, and `commandDigest` (SHA-256 of the canonical command argument vector and, as for configured language adapters, of the content of each element that names a regular file in the project, so editing the classifier script changes it).

It is a different record from an advisory on purpose. `advisory-assessment` guarantees "an advisory SHALL NOT change any verification result, plan approval, or archive eligibility"; reading a rating from an advisory would break that sentence of an active change. A separate file and a separate command, with a rating that is explicitly allowed to influence which provenance may approve, keep both guarantees: advisories stay advisory, and classification is a fact the policy reads. A project may point both at the same script; `stele classify` says so in its help. The classification file is excluded from every digest and from the uncommitted-path check like advisory and event files, so recording it never changes what it is bound to.

The classifier runs only on `stele classify`. Nothing else starts it: verification, review composition, `stele approve`, and the event feed read the stored file. That is the "Stele never runs a model while verifying" rule, made testable by a marker-file test.

- Alternative: reuse `advisory.command` and read `overview.impact` or a requirement's `impact` from `AdvisoryV1`. It has the labels `high`, `moderate`, `low` and the reasons, but its validity is bound to the whole-change review digest, which includes approval states and so goes stale at every approval, and reading it would modify the advisory guarantee. If you prefer one command for both, the classifier script can simply be the advisor script and its output mapped; open question 1.
- Alternative: let the implementing agent record a rating (`stele advise --record`). That is the agent grading its own work. Rejected: the point is a second opinion that is not the author.

### 4. The rating is bound to the plan content, not to the review digest

"The plan digest it saw" cannot be the plan review digest: that digest covers approval states, so it changes with every approval, including the policy approval the rating is meant to allow, and the rating would be stale the moment it was used. The plan content digest covers only what a rating is about: the proposal, the design, the delta specifications, and the plan's evidence entries (identity, target, level, rationale, whitespace-normalized scenario wording, the same inputs as an entry's approval digest). It excludes approvals, `placement` (advisory), `tasks.md` (it changes as work is ticked off, which would make every rating stale during implementation), and the advisory, event, and classification files. The same normalization as the plan review composition makes it deterministic.

A rating (or override) is current only while its `planDigest` equals the content digest now; otherwise it counts as missing and the effective rating is `unrated`, which needs a person. This is exactly the stale rule: an edit that changes what the plan is makes the old judgment moot. An editorial change to the design also invalidates, which is conservative; rewording a design to be clearer costs one `stele classify`, and a person can override.

### 5. The override is a decision in the approval log

A rating override is a decision like any other, written through the same locked, atomic path to `approval-log.json`, with `kind: "rating"`, the person (name, email, login where known, from the same identity source as every decision), `via` `cli` or `ui`, the rating, a one-line reason, and the `planDigest` it applies to. The decision `id` covers it, so an edited record is `altered`. It works in either direction: `high` forces a person even when the classifier said `routine`, and `routine` lets an agent or the policy approve a plan the classifier called `high` when a person has read it and disagrees. An override expires with the plan content like a rating. The latest current override in log order wins over the classification.

Only `ui` and `cli` may override. Not `agent-confirmed`: an agent whose approval a rating blocks must not be able to unblock it with a confirmation from chat, because the override is the human judgment the gate exists to obtain. A person who agrees an agent may proceed overrides the rating, or approves the plan.

An override needs a policy to exist (nothing is rated without one) but not a classifier: a project may rate by hand only (`ratings` with no `classifier`), which makes the policy "an agent may approve what a person has marked routine". That is a legitimate and small configuration.

### 6. One pure evaluation answers "may this provenance approve this plan?"

`ui` and `cli` are always allowed. For `agent-confirmed` and `policy`, all of these must hold, and the evaluation lists each with its actual value: `approval.agents` is not `false`; the change touches no `never` capability; the provenance is in `ratings[effective rating]`; when `rules` exist, one rule is met. `policy` additionally needs to be listed by the project (a `ratings` list) or the policy would never approve anything on its own; an `approvalPolicy` that lists `policy` nowhere never allows it. The result prints per condition the limit and the actual, so a refusal says what to change or who to ask.

The facts for rules are derived once from the same composition the plan review uses (counts of requirements added, modified, removed, renamed; scenarios under added and modified requirements; capabilities of the change's delta folders; levels and targets of the plan; UI scope count). Nothing about the rating enters the facts, and nothing about the facts enters the rating: the two inputs stay separately explainable.

Design files are not a separate fact: they are referenced only through UI scopes, so `ui: "none"` excludes any change that touches designs (open question 4).

### 7. The gate runs where agents approve, and again in verification

Decision time: `stele approve --confirmed-in-chat`, a non-interactive `stele approve`, and the MCP approval tool call the evaluation for their provenance before they write. The refusal addresses the person, prints the rating with its reason and source, and names the human ways (`stele approve` in a terminal, the browser review, or an override). It names no command an agent could use to widen the policy. An allowed decision records the evidence it was allowed on in a `policy` object of the decision (policy version and digest, effective rating and source, plan content digest, the rule met, the facts), so the log explains itself, and the decision `id` covers it.

Verification time: an approval's digest says the entry has not changed; it does not say the plan did not get a high-impact neighbor. So when a policy is set, verification re-evaluates every current `agent-confirmed` and `policy` approval over the policy, rating, and facts as they are now, and reports `PLAN_POLICY_NOT_MET`, counting the entry unapproved, when it no longer holds. For `policy` approvals it also requires the decision in the log, intact, with its `policy` object, so a hand-edited `via: policy` fails. For `agent-confirmed` approvals made before a policy existed there is no `policy` object; they are judged on the current evaluation alone. A person's approvals are never re-checked. Archived approvals are history and are not reported.

Cost: the classification and facts come from a composition verification does anyway for plans, and nothing is read when no policy is set.

`PLAN_APPROVAL_NOT_ALLOWED` stays for the master switch (`approval.agents: false`) because that is the reason an agent should hand over to a person; `PLAN_POLICY_NOT_MET` is the policy-specific reason and says what to do.

### 8. The committed policy, and what that does not protect

The agent that plans a change runs the commands and the policy file sits in its checkout. `stele classify` and `stele approve --policy` therefore read the policy from the committed `stele.config.json` and refuse, writing nothing, when the working tree's `approvalPolicy` differs from the one at `HEAD` (or the project is not a Git repository). Verification and the gate on `--confirmed-in-chat` use the working configuration, as the human-only policy does, because they must also work without Git; the classifier and the `policy` approval, which is the path that needs no person at all, get the stronger rule.

What this does not stop, honestly stated in the reference: an agent can commit a loosened policy, or hand-write `classification.json` with a rating of `routine`. The protections are that both are visible commits in the pull request diff; that the classification records the command digest and verification rechecks it against the committed command, so a hand-written file has to name the right command to avoid an obvious mismatch; that every decision records the rating, its source, and the policy version and digest; that changing the policy invalidates the approvals it allowed; and the human implementation review, which still reads the result. A signed classification (the classifier's output signed with a key pinned in configuration, as `reviewer-identity`'s optional proof does for decisions) would close the hand-written case and is left as open question 3.

### 9. The model boundary

`stele classify` is the only place a model may run, because a project configured it and a person or an agent invoked it. A test configures a classifier that writes a marker file and runs verification, review, `approve --show`, `approve --policy`, and the feed, and asserts the marker is never written. The rating read by verification is the stored fact, which is why a stale one is missing and not re-run. This is also why `classify` is a separate command: a verification that could silently re-run a model would not be deterministic.

### 10. Human gates

`policy` is accepted by the plan approval service and rejected by every other writer: review records, UI mapping approvals, the rating override, and archive, and by their validators when reading a hand-edited file. The implementation review is always a person's, whatever approved the plan; the implementation review snapshot says how the plan was approved (`planApprovedBy`: the provenance and policy version) so the reviewer knows to read the plan too. UI mappings stay pending after a policy approval, even if a rule allows UI scopes. The archive gate is untouched.

### 11. Display and events reuse the existing channels

- `stele approvals`/`ApprovalAuditV1`: a decision shows `via` and its `policy` object; a rating override is listed with its person, how, reason, and currency; an approval whose policy is not met is `not-met` (a state beside `current` and `stale`).
- `stele approve --show`: when a policy is set, the effective rating with reason, source, and currency, the facts, each provenance's verdict with the reason, and the command to record an allowed approval. Never written to the log.
- Plan review snapshot: optional `policy` assessment; implementation snapshot: optional `planApprovedBy`; excluded from the snapshot digest so adding a policy invalidates no approval.
- Events: `plan.approved` carries the actor (`via` `policy` and `name` `Stele policy`, no `login`) and the `policy` object in its data, with `startImplementation` and the rest unchanged. `approvalCurrent` follows decision 7.

### 12. The start intent

A policy approval goes through the same request type as every approval, with `StartImplementation` resolved by `--start`/`--no-start` or `agents.onPlanApproved`. The resolved boolean is written in the `plan.approved` event and answered by `api/approve`, and nothing else is written or opened. A listening agent that reads `startImplementation: true` on an event whose `approvalCurrent` is `true` starts, and because `approvalCurrent` follows decision 7, an agent that polls stops trusting a policy approval the moment the plan outgrows it. The agent still stops at the implementation review. No policy setting starts implementation by itself.

### 13. Anchor placement

Each requirement is implemented by its own entry function: configuration parsing (`approval_rules.go`), the master switch and the evaluation and gate (`approval_policy.go`), the classifier (`approval_classify.go`), the plan content digest, facts, and override (`approval_facts.go`, `approval_classify.go`), the policy approval (`approve.go`, `approve_cli.go`), the re-check, the human-gate refusals in the provenance validators, display (`approvals.go`, `approve_summary.go`, `review_plan.go`), events (`events.go`), and the skill template. No declaration needs more than six stacked anchors.

## Risks / Trade-offs

- [A model's rating is wrong, and a risky change is rated routine] -> `high` is the default for missing or stale; a requirement rated `high` raises the change; rules and `never` are checked beside the rating, so a routine rating alone never approves a change that touches a `never` capability or exceeds a limit; the implementation review reads the result and says how the plan was approved; a person can override.
- [An agent writes `classification.json` or loosens the policy] -> See decision 8: the committed-policy guard, the command digest, the visible commits, and the recorded evidence; the honest limit is stated. Signing is open question 3.
- [A rating goes stale after harmless edits] -> Conservative by design: it costs one `stele classify` or a person's approval, and task ticking does not count.
- [An agent splits a big change into small routine ones] -> Each is rated and reviewed on its own, and `never` and the rules apply to each; not detectable deterministically without relating changes (open question 5).
- [Verification re-evaluates facts] -> Bounded to agent and policy approvals when a policy is set.
- [An older Stele meets `via: policy`, a rating decision, or the newer log] -> It refuses; the CHANGELOG and reference tell a project to move its pinned core before setting a policy.
- [Merge order] -> After `approval-at-scale`, `agent-events`, and `reviewer-identity`; see above.

## Migration Plan

Additive. A project without `approvalPolicy` behaves exactly as before. To use it: move the pinned Stele to a release with this change, add the policy (a classifier command and, if wanted, rules) in a reviewed commit, and run `stele classify` for open changes. Existing `agent-confirmed` approvals of an active plan are judged by the policy as soon as it is set, so a project that adds a policy should expect open plans with agent approvals to show `PLAN_POLICY_NOT_MET` until they are rated; a person's approvals are unaffected. Rollback: remove the key; approvals recorded with `via: policy` then verify as agent approvals subject only to `approval.agents`, and a core that predates this change reports them invalid until a person approves again, which is the safe direction.

## Open Questions (for Jens)

1. **Separate `stele classify`, or reuse `stele advise`?** This plan uses a separate command and file that share the advisor's runner, because `advisory-assessment` says an advisory never changes a verdict, and because an advisory's digest includes approval states. If you want literally one command, the classifier can be the advisor script and its `impact` mapped (`high` to `high`, `moderate` and `low` to `routine`), but then that active change's sentence has to be modified and the digest question solved.
2. **No opt-in for human-only projects now.** `approval.agents: false` refuses `policy` and `agent-confirmed`, per your "core switch stays simple". The earlier brief wanted an explicit opt-in (`allowWhenHumanOnly`) for policy approvals in a human-only project. Keep it dropped?
3. **Signed classification?** Hand-writing `classification.json` is the weak point of an unauthenticated classifier. Optional: the classifier signs its output and the project pins its key (like `reviewer-identity`'s proof), required for rating to count when agents are allowed. Now, later, or never?
4. **Design files as their own fact?** Today `ui: "none"` excludes them; a separate "adds or edits a design source" fact is cheap if you want UI-allowed rules to exclude design changes.
5. **Splitting a change to qualify.** Not detectable without relating changes. Accept, or add a cap such as "at most N policy- or agent-approved changes with unarchived implementation per capability"?
6. **Per-requirement ratings.** Included (the change is `high` if any requirement is). Keep, or rate only the change?
7. **Which provenances an override accepts.** `ui` and `cli` only; a person's conversational yes to an agent does not count. Right?
8. **What the plan content digest covers.** Proposal, design, delta specs, and plan entries; not tasks, not approvals. Should the design be left out too, so editorial design edits do not make a rating stale?
9. **Reviewer string for a policy approval.** `Stele policy` with no email, and the rule only in the `policy` object. Fine, or the rule id in the name?
10. **Override from the browser.** The service and `stele classify --override` are in this plan; a renderer route and a button follow. OK as a follow-up?

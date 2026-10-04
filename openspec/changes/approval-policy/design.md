## Context

See proposal.md for the reason. What this change builds on:

- **`approval-at-scale` (active in this repository).** `ApprovePlanEntries` in `approve.go` is the one decision service. It composes the review under the project mutation lock, refuses a stale digest, appends a `PlanDecision` to `approval-log.json` (its `id` is the digest of its content, so an edit marks it `altered`), then writes each approval naming it. `approval.agents: false` is parsed in `approval_policy.go`, and any other key under `approval` is a configuration error. Verification reports `PLAN_APPROVAL_NOT_ALLOWED` for current `agent-confirmed` approvals in such a project.
- **`agent-events` (core pull request 128, unmerged).** The event writer records `plan.approved` with an actor, the decision ID, the review digest, and `startImplementation`, the intent resolved from `--start`/`--no-start` or `agents.onPlanApproved` as `true` or `false`; `api/approve` answers the same boolean; the feed derives `approvalCurrent`. Agent requests were removed from the change (head 76e3700): there is no `implement` request, claim, or lock, so a policy approval opens nothing.
- **`reviewer-identity` (unmerged, being reworked).** Decides who and how a decision records (commit f810973 of `stele-core-followups`). A decision names the person (`reviewer`, with `email` and `login` where known) and one `via` of exactly three values, `ui`, `cli`, and `agent-confirmed`, defined in one list; the earlier `local-review`, `remote-review`, and `mcp-ui` are read as `ui` and never rewritten; a human-only project accepts `ui` and `cli`, refuses `agent-confirmed`, and requires an optional proof (`decisionKeys`) for `stele decide`; the log is `schemaVersion` 3 once it holds an email, request reference, or proof. It states that the planned `approval-policy` change adds `policy` to that list, which is all this change does to that model: a fourth value, with a rule instead of a person.
- Verification does not read the approval log for ordinary approvals: an approval is current while its entry digest matches. Facts about a change are already derived by the plan review composition (`review_plan.go`, delta spec reading in `review_spec_changes.go`, UI plan in `ui_plan.go`, targets in `targets.go`).

## Why this change declares dependencies

`## Depends on` names `agent-events`, `reviewer-identity`, and `approval-at-scale`. None is archived, and the first two are not on `main`, so `stele verify` reports `CHANGE_DEPENDENCY_UNKNOWN` as a warning here until they land; the dependency is real, not a link.

- `approval-at-scale` supplies the decision service, the log, `approvals`, and the human-only policy that this change extends. It is active on `main`; this change must archive after it, because it adds a provenance to the list that `Record and enforce approvals` and `Enforce a human-only approval policy` define.
- `agent-events` supplies the `plan.approved` event, its actor, the start-implementation intent, and the `startImplementation` boolean of the event and of `api/approve`. Requirement "Tell a listening agent to start when a policy approves" has nothing to attach to without it. The rest of this change (rules, facts, recording, verification, display in `stele approvals` and the review snapshot) does not need it, so implementation can begin once `approval-at-scale` is on the branch and land the event requirement when `agent-events` merges.
- `reviewer-identity` supplies the one provenance table (`ui`, `cli`, `agent-confirmed`), the person fields (`reviewer`, `email`, `login`), the reading of earlier values as `ui`, and the human-only rule that accepts `ui` and `cli`. This change adds `policy` to that table and chooses what its reviewer is (`policy:<rule id>`, no email, no login). It must merge after `reviewer-identity` so the table is extended once and the log schema version it raises is not claimed twice.

The specification text names only `ui`, `cli`, `agent-confirmed`, and `policy`. `local-review`, `remote-review`, `mcp-ui`, `hosted`, and `host` appear nowhere in it; where the code on `main` still stores the earlier values, the implementation follows `reviewer-identity`'s reading of them as `ui`.

## Goals / Non-Goals

**Goals:** a project can delegate the plan approval of small changes by a rule it committed; nothing a model says is ever an input; the approval is recorded, attributable to a rule and its version, replayable, and visible wherever decisions are; the human keeps the implementation review, UI mapping approval, and archive; the default for every option is the cautious one.

**Non-Goals:** see proposal.md.

## Decisions

### 1. The policy is a small ordered list of rules, with a size bound that is mandatory

```json
{
  "approvalPolicy": {
    "rules": [
      {
        "id": "small-additions",
        "version": 1,
        "maxRequirements": 3,
        "maxScenarios": 8,
        "requirementChanges": ["added"],
        "levels": ["unit", "integration"],
        "ui": "none",
        "capabilities": { "allow": ["catalog", "reports"] },
        "targets": ["web"]
      },
      {
        "id": "tiny-edits",
        "version": 2,
        "maxRequirements": 1,
        "maxScenarios": 3,
        "requirementChanges": ["added", "modified"],
        "levels": ["unit"]
      }
    ],
    "never": { "capabilities": ["accounts", "payments"] },
    "allowWhenHumanOnly": false
  }
}
```

A rule is a conjunction of conditions; the list is a disjunction, in file order; the first rule met applies and is the one recorded. There are no expressions, no negation other than the `deny` list and `never`, and no values computed from other values, so a reader can predict the outcome by looking.

`maxScenarios` is required so that no rule is unbounded: a rule that states no size could approve any plan, and the cheapest mistake in a config file is to forget a limit. Scenario count is the size that tracks the review burden (each is one thing to read) and the planned evidence (each needs an entry). `maxRequirements` is optional because scenarios already bound it.

Defaults are the safe side: `requirementChanges` is `["added"]` (a modified or removed requirement changes behavior someone relied on, so it needs a person unless the project says otherwise), and `ui` is `"none"` (UI verification involves design sources and mapping approvals, which stay human). `levels` and `targets` are constraints only when stated: a project that says nothing accepts any, because they restrict what proof is planned, not how much.

- Alternative: a numeric "complexity score" with weights. Opaque, hard to review in a diff, and a score invites tuning until a plan qualifies. Rejected.
- Alternative: a conditions expression language (`when: "added <= 3 && level == unit"`). Powerful and exactly what Stele's "small and composable" should avoid; it needs a parser, a test matrix, and a security story. Rejected.
- Alternative: classification by changed-line count of code. Plan approval happens before implementation, so no code exists. Rejected: the only facts available at plan time are those of the specifications and the plan.
- Alternative: per-capability rules (`capabilities: { catalog: { maxScenarios: 8 } }`). More expressive but it multiplies configuration; `allow` per rule plus several rules already express it.

Capability paths follow the existing selection rule (`--capability`): a path names itself and its nested capabilities on a segment boundary.

### 2. Facts come from the plan review composition and nothing else

`approval_facts.go` derives one `PolicyFacts` value for a change from the pieces the plan review already composes:

| Fact | Source |
|---|---|
| requirements added, modified, removed, renamed | `deltaItems` of the change's delta specs (the same reader as `reviewSpecChanges`) |
| scenarios | scenarios under the added and modified requirements of the delta specs |
| capabilities | the capability path of each delta spec folder of the change |
| levels, targets | the entries of `linkage-plan.json` |
| UI scopes | scopes of `ui-verification-plan.json` |

It is printed as canonical JSON (sorted lists, the shared deterministic marshaller), so the same files give the same bytes and the record can be compared. A scenario of a requirement that is only RENAMED, or one that is removed, is not counted: the size that matters is what a person must read and Stele must prove.

Design files are not a separate fact. They are referenced only through UI scopes (design providers, locators, inventories), so `ui: "none"` already excludes any change that touches designs; a project that wants some UI changes to qualify says `ui: "allow"` and the mapping approval stays human regardless (decision 7). If Jens wants a distinct "design files changed" fact, it would read the UI plan's design sources; see open question 5.

The advisory assessment is deliberately not an input and the configuration has no field that could name one (decision 9).

### 3. A command records the approval; nothing is automatic and verification never writes

`stele approve --change ID --policy` is the one trigger. Verification and review are pure reads and keep that property; "auto-approval" is a command that an agent (the skill), CI, or a host runs after planning, so the write is a visible, logged act with a digest, not a side effect of looking. It composes the review under the project mutation lock and calls the existing `ApprovePlanEntries` with `AllShown: true`, `Via: "policy"`, approver `policy:<rule id>`, and the digest it composed (or `--expect-digest`). All-or-nothing: no `--skip`, `--requirement`, or other narrowing is accepted with `--policy`, because a policy that approves half of a plan would not be a statement about the plan.

It refuses, writing nothing, with exit `2` and the evaluation printed, when: no rule applies; the project has no policy; the plan has any diagnostic beyond unapproved or stale entries (a scenario without planned evidence is not a plan to approve unseen); the digest is stale; the project is human-only without the opt-in; or the committed policy check of decision 5 fails.

### 4. The record: one decision, `via: policy`, with the rule and the facts

`PlanDecision` gains an optional `policy` object: `{ rule, version, digest, facts, matched }` where `digest` is `sha256:` over the canonical JSON of the rule as configured, and `matched` lists each condition with its limit and the actual value. The decision `id` covers it, so editing any of it marks the decision `altered`. Each approval written with it has `via: policy` and approver `policy:<rule id>`, and names the decision like every approval. The `reviewer` of the decision is the same string. No person's name appears because no person decided: the person is whoever committed the rule, and that is in Git.

`version` is the project's statement of meaning ("I changed what this rule allows"); `digest` is the machine's. Both are recorded because the version is what a human reads in the audit and the digest is what verification compares, so a rule edited without a version bump still invalidates. A log that holds a policy decision is written with a new schema version (the next unused number when this is implemented; `reviewer-identity` or others may have taken one), so an older Stele refuses instead of rewriting the log without the field, as for UI mapping decisions.

Replays: the same plan, config, and digest give the same bytes (no clock beyond the date, which the decision service already records). A second run when the plan is already approved decides nothing and writes nothing, as for every approval.

### 5. The policy that applies is the one a person reviewed and committed

The agent that plans a change is the agent that would run `--policy`, and the file that defines the policy lives in the same checkout. Without a guard, loosening a rule in the working tree is the shortest path to approval, which would turn the policy into the "agent approves its own plan" path the human-only setting exists to stop. The human-only policy's own limits are documented the same way ("honest about what it cannot prevent"), and this change closes the obvious hole cheaply: `--policy` evaluates only the `approvalPolicy` of the working `stele.config.json` if it is byte-equal, as a policy object, to the one at `HEAD`, and refuses otherwise ("commit the policy after review"). A project not under Git gets no policy approval.

This is deterministic and offline. It does not authenticate the committer: an agent can commit a loosened rule and then approve. The protection is that the loosening is a visible commit in the pull request diff, that the decision records the rule's version and digest, and that `PLAN_POLICY_NOT_MET` invalidates the approvals if the rule changes afterwards. A stronger variant, evaluating the rule as it is on the default branch rather than `HEAD`, closes the commit-then-approve path for projects with required review; it needs remote knowledge and a notion of the default branch and is left as open question 3.

- Alternative: sign the policy or pin its digest in a second file. More ceremony, the same trust root (a commit). Rejected.
- Alternative: no guard, document the risk. Cheap but leaves the sharpest edge unmarked. Rejected.

### 6. Verification re-checks policy approvals, so a plan that outgrew the policy loses them

"A plan edit that no longer meets the policy makes those entries stale" cannot come from the entry digests alone: adding a modified requirement leaves the old entries' digests intact. So verification re-checks each current `via: policy` approval: it finds its decision in the log beside the plan (the approval already names it), checks the decision's content `id`, finds the rule by `id` in the current configuration with the same `version` and canonical digest, and evaluates the change's facts now against that rule and `never`. Any failure is `PLAN_POLICY_NOT_MET` (error, plan stage), the entry counts as unapproved, and the message names the rule and the first condition that failed. The entry shows as pending in the plan review so the human sees it and can approve it, or `--policy` can be run again if some rule applies.

Cost: the facts come from a composition verification does anyway for plans, and the log is read only when a policy approval is current, so projects without one are unchanged.

A policy approval is therefore stronger than "an entry whose digest matched": it holds only while the project still says yes. Removing a rule invalidates; this is the safe direction, and archived plans are not re-checked (as for `agent-confirmed` under the human-only policy; archived approvals are history).

`PLAN_APPROVAL_NOT_ALLOWED`, the code the human-only policy uses, stays for the project-level refusal (`approval.agents: false` without the opt-in), because that is the reason an agent should hand over to a human; `PLAN_POLICY_NOT_MET` is the policy-specific reason and says what to do (a human approves, or re-run `--policy` after a rule applies).

### 7. Human gates: `policy` is a provenance of plan approvals only

`policy` is accepted by the plan approval service and rejected by every other writer: review records (`review_record.go`), UI mapping approvals (`ui_approve.go`), and archive (`archive.go`), and by their validators when reading a file edited by hand. The implementation review is therefore always a person's, whatever approved the plan. The archive gate (`stele archive` needs the implementation review and a human confirmation) is untouched, and no condition of the policy is read there. UI mappings stay pending after a policy approval of the plan; the policy never approves a mapping, even with `ui: "allow"`. `never.capabilities` lists capabilities where the plan itself must always be a human's.

### 8. Human-only projects: opt-in, and why `policy` is not an agent provenance

`approval.agents: false` means "agents never approve"; an agent that runs `stele approve --policy` is exactly an agent causing an approval, but not recording a decision of its own: the decision is the project's standing rule, committed by a person. The two are different claims, and the project chooses: by default a human-only project refuses policy approvals (conservative; the same message family as the other agent paths, naming only a human path), and `allowWhenHumanOnly: true` accepts them. The setting is under `approvalPolicy`, not `approval`, because the human-only requirement makes any other key under `approval` a configuration error and this change modifies no unarchived requirement. A reader of the project sees both facts in one place: the policy and whether it applies despite the human-only setting.

`policy` is a fourth value in the one provenance list of `reviewer-identity`, and is neither an agent provenance nor a human one: its reviewer and approver are `policy:<rule id>` with no email and no login. Where that rework accepts `ui` and `cli` and refuses `agent-confirmed` in a human-only project, `policy` is accepted only by the opt-in. Nothing else reads it as a person, and `stele decide` and its optional proof stay for `ui` decisions of a service: a policy approval is never made through `stele decide`.

### 9. The advisory assessment is shown, never read

`stele advise` output is the model's opinion and `advisory-review` guarantees it never changes a verdict. The policy follows: it has no field naming an advisory, the evaluation does not open `advisory/`, and a test compares the evaluation and the written bytes with no, current, stale, and invalid advisory files. Reviews may show the assessment next to the policy's evaluation (a person may weigh a model's "high impact" label against a rule that says yes), which is the intended use, and the person's remedy is a rule edit or `never`, not a model call.

### 10. Display and events reuse the existing channels

- `stele approvals`/`ApprovalAuditV1`: a decision with `policy` lists the rule, version, digest, facts, and matched conditions, and an entry whose policy is not met is `not-met` (a new entry state beside `current`, `stale`).
- `stele approve --show`: when a policy is set, a final section with the evaluation and the command. Never written to the log.
- Plan review snapshot: optional `policy` assessment (applying rule, each rule's result, the facts) and the rule and version in an entry's `approvalRecord`; excluded from the snapshot digest because it is derived from inputs the digest already covers plus configuration it does not, and because adding a policy must not invalidate any approval. This is the review UI data.
- Events: `plan.approved` carries the actor `{ via: "policy", name: "policy:<rule id>" }` (no `login`), `startImplementation`, and `policy: { rule, version, digest }` in its data. `approvalCurrent` in the feed follows decision 6, so an agent that polls sees a policy approval stop being current without anything else changing.

### 11. The start intent

A policy approval goes through the same request type as every approval, with `StartImplementation` resolved by `--start`/`--no-start` or `agents.onPlanApproved`. The resolved boolean is written in the `plan.approved` event and answered by `api/approve`, and nothing else is written or opened for it. A listening agent that reads `startImplementation: true` on an event whose `approvalCurrent` is `true` starts, as for any approval, and because `approvalCurrent` follows decision 6, an agent that polls stops trusting a policy approval the moment the plan outgrows its rule. The agent still stops at the implementation review, which is the point of the whole feature: plan approval is delegated, review of the result is not. The policy has no key that starts implementation by itself; starting stays a project-wide agent setting or an explicit flag.

### 12. Anchor placement

Each requirement is implemented by its own entry function: configuration parsing (`approval_rules.go`), fact derivation (`approval_facts.go`), rule evaluation (same file or `approval_rules.go`), the policy approval (`approve.go` and `approve_cli.go`), the verification re-check (`approval_policy.go`), the human-only and human-gate refusals (the provenance validators), display (`approvals.go`, `approve_summary.go`, `review_plan.go`, `events.go`), and the skill template. No declaration needs more than six stacked anchors.

## Risks / Trade-offs

- [A loosened rule approves a plan nobody read] -> The committed-policy guard (decision 5), the rule version and digest in every record, `PLAN_POLICY_NOT_MET` after a rule changes, and the human implementation review. The honest limit is stated in the docs: Stele records which rule approved and cannot judge the review of the commit that wrote it.
- [A small plan hides a risky change] -> The cautious defaults (only additions, no UI), `never` for sensitive capabilities, `levels` to require proof strength, and the implementation review that sees the actual code. A rule is a delegation of plan approval, not of trust in the result.
- [An agent splits a big change into many small ones to qualify] -> Each is still a change with its own implementation review; `never` and capability allow lists apply to each. A project that cares can lower `maxScenarios`. Not detectable deterministically without a notion of related changes; noted in open question 4.
- [A policy approval is mistaken for a human's] -> Approver `policy:<id>`, `via: policy` everywhere it is displayed, and the event actor; the audit never shows a person's name for it.
- [Verification now re-evaluates facts for policy approvals] -> Bounded to those approvals and the same composition verification already does.
- [An older Stele meets `via: policy` or the newer log] -> Refuses; the CHANGELOG and reference tell a project to move its pinned core before setting a policy.
- [Merge order] -> After `approval-at-scale`, `agent-events`, and `reviewer-identity`; see "Why this change declares dependencies".

## Migration Plan

Additive. A project without `approvalPolicy` behaves exactly as before. To use it: move the pinned Stele to a release with this change, add rules in a reviewed commit, and (in a human-only project) decide on `allowWhenHumanOnly`. Rollback: remove the key; existing policy approvals report `PLAN_POLICY_NOT_MET` until a human approves, which is the safe direction.

## Open Questions (for Jens)

1. **Top-level `approvalPolicy` or `approval.policy`?** This plan uses the top-level key because the human-only requirement makes any other key under `approval` an error and this change does not modify an unarchived requirement (the choice `reviewer-identity` made for `decisionHosts`). If you prefer `approval.policy` (and `approval.agents` next to it), the requirement would be modified once `approval-at-scale` is archived.
2. **Does a human-only project accept policy approvals by default?** Recommended: no, only with `allowWhenHumanOnly: true` (decision 8). The alternative reads "a human-only project that wrote a policy meant it".
3. **Which committed policy counts?** Recommended now: the policy at `HEAD`, unchanged in the working tree (decision 5). Stronger: the policy on the default branch, which closes commit-then-approve but needs a remote and a default-branch notion. Which do you want for the first release?
4. **Splitting a change to qualify.** Not detectable without relating changes. Accept as is, or add a deterministic cap such as "at most N policy-approved changes with unarchived implementation per capability"?
5. **Design files as their own fact?** Today UI scopes cover designs (decision 2). Do you want a separate fact, for example "the change adds or edits a design source", so a UI-allowed rule can still exclude design changes?
6. **Approver string.** `policy:<rule id>` as the approver of each approval, with no person. Do you prefer a fixed `Stele policy` and the rule only in the `policy` object, so the reviewer column of `stele approvals` is uniform?
7. **Trigger.** This plan requires a command (`stele approve --policy`) that the skill, CI, or a host runs. Do you want a project setting that makes `stele verify --stage proposal` print the command, or that makes the review host run it when a plan is created? Both stay deterministic; neither is in this plan.
8. **Should policy-approved changes show in the implementation review as such?** The review would say "plan approved by rule X, not by a person" at the top, so the reviewer knows the plan itself was never read. The plan includes this display (`planPolicy` in the implementation review snapshot); say if you want it stronger (for example requiring the review to confirm the plan too).

## Why

Every plan approval is a human decision today, whatever the size of the change. A one-requirement addition with unit evidence waits for the same approval as a change that modifies a billing rule, so small work idles, agents hand the human a table to read at every step, and a plan that is obviously within what the project is happy to delegate still costs the most expensive thing Stele has: a person's attention. The human's real safeguard is not the plan, it is the review of what got built: the implementation review that precedes archive.

A project should therefore be able to say, in a reviewed and committed rule, which plans may go straight to implementation, and keep the human where the evidence is. This must not become a model's opinion. Stele never asks a model whether a change is "simple"; it can only count what it already computes (requirements and scenarios added or modified, whether anything existing is changed or removed, the evidence levels planned, UI scopes, the capabilities and targets touched) and compare it with limits the project wrote down.

## What Changes

- **A small, explicit rule set in `stele.config.json`.** A top-level `approvalPolicy` holds an ordered list of rules, each with an `id`, a `version`, a required size bound (`maxScenarios`) and optional conditions (`maxRequirements`, `requirementChanges`, `levels`, `ui`, `capabilities.allow` and `deny`, `targets`), a `never` list of capabilities that no rule may approve, and an explicit opt-in for human-only projects. A plan meets a rule when every condition it states holds; the first rule met applies. Defaults are the safe side: only added requirements, no UI scopes.
- **Facts, not judgement.** The conditions are evaluated over facts that the plan review composition already derives from the change's files. The evaluation reads no model, no advisory assessment, no clock, and no network, and prints per rule and per condition its limit and the actual value.
- **Recorded policy approval.** `stele approve --change ID --policy` records one decision through the same decision service as every other surface, bound to the review digest, with `via: policy`, the approver `policy:<rule id>`, and a `policy` object holding the rule's id, version, canonical digest, the facts, and the matched conditions. It approves the whole plan or nothing, replays byte for byte, and reads the policy as committed at `HEAD`, so an agent cannot qualify a plan by loosening the rule in the working tree.
- **Stale as usual, and stricter where it must be.** An edit to an entry makes its approval stale by its digest, as always. A policy approval also counts only while the change still meets the rule that approved it: verification reports the new `PLAN_POLICY_NOT_MET` and counts the entry unapproved when the plan grew out of the policy, or the rule changed or was removed.
- **Human gates stay.** The implementation review, UI mapping approval, and the archive confirmation cannot be recorded or waived by the policy; `policy` is a provenance of plan approvals only. A project can name capabilities that the policy never applies to.
- **Human-only projects opt in explicitly.** `via: policy` carries no person's identity. A project with `"approval": { "agents": false }` refuses policy approvals unless `approvalPolicy.allowWhenHumanOnly` is `true`; the agent paths stay refused either way.
- **Visible everywhere a decision is.** `stele approvals`, `stele approve --show`, the plan review snapshot (an optional `policy` assessment, outside the digest), and the `plan.approved` event (actor via `policy`, with the rule) show it. The assessment of `stele advise` may be displayed beside it and never decides.
- **Start without a human step.** A policy approval resolves the start-implementation intent as every approval does (`--start`, `--no-start`, `agents.onPlanApproved`), so the `plan.approved` event carries `startImplementation` `true` and a listening agent starts at once, and stops at the implementation review. Nothing is opened or claimed: agent requests were removed from `agent-events`.
- The `stele-plan` skill gains the policy steps. Docs: the configuration and `stele approve --policy` in `docs/reference/cli.md`, the diagnostic, the events reference, the approval guide, and `CHANGELOG.md`.

## Non-goals

- Deciding with a model, or reading `stele advise` output to decide. The advisory assessment is shown, never consulted.
- Weakening any human gate: the implementation review, UI mapping approval, and the archive stay human, and no rule counts toward them.
- Per-person policy, time windows, or approval quotas. Rules look at the change only.
- A rule language: no expressions, no scripting, no regular expressions. Counts, lists, and two switches.
- Authenticating who edited the policy. Stele makes the rule travel through a reviewed commit and records which rule approved; it cannot tell a careless review from a careful one (see design).
- Applying the policy to several changes at once, or automatically on a file watch. A command records the approval, and callers (the skill, CI, a host) decide when to run it.

## Capabilities

### New Capabilities

- `approval-policy`: the configuration and its validation, the derived facts, rule evaluation, the recorded `policy` approval and its replay, verification of policy approvals and `PLAN_POLICY_NOT_MET`, the human-only opt-in, the human gates, display in approvals, review data, and events, the start intent, the advisory boundary, and the skill steps.

### Modified Capabilities

None. The human-only policy and the provenance list belong to `approval-at-scale` and `verification-strategy` additions that are not archived yet, and the event actor and start intent to the unarchived `agent-events`. As `reviewer-identity` and `agent-events` did, this change adds its own requirements and says in its design which sentences it extends.

## Impact

- **Go core (`internal/stele`):** the `approvalPolicy` key (`types.go`, strict decoding in a new `approval_rules.go`, beside `approval_policy.go`), the fact derivation (a new `approval_facts.go` over the plan review composition and the delta spec reader of `review_spec_changes.go`), `stele approve --policy` (`approve_cli.go`, `approve.go`: `policy` provenance and a `Policy` field of the decision, the committed-config read via the Git helpers of `review_git.go`), the verification re-check and `PLAN_POLICY_NOT_MET` (`approval_policy.go`, `diagnostics.go`), `approvals.go` and `approve_summary.go` output, the plan review snapshot's `policy` field (`review_plan.go`), and the event actor and policy object (`events.go`, from `agent-events`). Standard library only.
- **Approval log and plan:** a log holding a policy decision has a newer schema version, so a Stele that does not know it refuses instead of rewriting it; an older Stele also reports `via: policy` as invalid, so a project moves its pinned core before it sets a policy, which the reference says.
- **Snapshots and fixtures:** an optional, digest-excluded field; `fixtures/review-snapshot/v1` is regenerated only if a fixture sets a policy.
- **Embedded skill:** `stele-plan` gains the policy steps. **Docs:** as above. **Consumers:** the `stele-ui` renderer may show the assessment and the policy approvals when it adopts the fields; Stele Cloud can show the same facts. Neither is needed for this change.

## Depends on

- agent-events
- reviewer-identity
- approval-at-scale

## Sources

- Source: conversation 2026-10-04 brief from Jens Van Steen — depending on how complex a change is, a project may let it go from plan to implementation without a human plan approval; the human then reviews only the end result in the implementation review, which stays mandatory before archive; Stele never asks a model whether a change is simple, the rules are explicit and evaluated over facts Stele computes, and the approval is recorded with `via: policy`.
- Source: conversation 2026-10-04 message from Jens Van Steen — the decision's "how" values are `ui`, `cli`, and `agent-confirmed`, with the earlier `local-review` and `mcp-ui` read as `ui` and no `hosted` or `host` concept; this change adds `policy` as the fourth.
- Source: reviewer-identity design.md decisions 1 to 4 (commit f810973) — who (name, optional email and login) and how (one table of three values, earlier ones read as `ui`), left open for `policy`.
- Source: openspec approval-at-scale design.md decisions 1 to 8 — the decision service, the digest binding, `approval-log.json`, and the human-only policy `approval.agents`.
- Source: core pull request 128 (`feat/agent-events`), agent-events design.md (head 76e3700) — the event model, the resolved `startImplementation` boolean of `plan.approved` and of the `api/approve` answer, and `agents.onPlanApproved`.

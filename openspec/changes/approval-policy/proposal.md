## Why

Every plan approval is a person's today, whatever the size of the change. A small, routine addition waits for the same approval as a change that rewrites a rule other behavior relies on, so small work idles and an agent hands the person a table to read at every step. The real safeguard is the person's review of what got built, the implementation review before archive. A project should be able to say which plans may skip the plan approval, and who or what may approve them.

Two things make that hard. Stele cannot tell by counting whether a change is risky: a three-line addition can touch the one rule that matters. And Stele must never ask a model to decide while it verifies: verification is deterministic. The answer is to separate the two. A configured classifier, a command a project chooses and that is not the implementing agent, rates the change once, and that rating is recorded with the change like any other fact. The policy then decides deterministically from the recorded rating and from explicit rules, and a person can override a rating either way.

## What Changes

- **The core switch stays simple, like requiring signed commits.** `approval.agents: true | false` decides whether approvals recorded by an agent are allowed at all. Nothing in the new policy widens it; `policy` counts as an agent approval and is refused when `false`.
- **An optional classifier rates each change.** `approvalPolicy.classifier` configures a command run by `stele classify` through the mechanism of `stele advise` (same input, bounds, timeout, process handling). It returns `high` or `routine` and a one-line reason, and optionally a rating per requirement, and Stele stores it in `openspec/changes/<change>/classification.json` with the advisor's identity, the command's digest, who ran it, and the plan content digest it saw. Stele never runs a model on its own: only `stele classify` runs the command, never verification, review, or approval.
- **A stale rating is a missing rating.** The rating is bound to the plan content (proposal, design, delta specifications, plan entries) and not to approvals or task progress. If that content changes, the rating counts as missing, the effective rating is `unrated`, and a person is required.
- **A person can override a rating either way.** `stele classify --override high|routine --reason …` records a decision in `approval-log.json` with who (name and email, as Git has them) and how (`cli`, or `ui` from a review UI), bound to the plan content. Agents and the policy cannot override.
- **The policy decides from the recorded rating plus explicit rules.** `ratings` says which provenances (`ui`, `cli`, `agent-confirmed`, `policy`) may approve a plan of each effective rating. Defaults are safe: `high` and `unrated` need a person (`ui` or `cli`), `routine` also allows `agent-confirmed`, and `policy` only if the project lists it. Optional explicit rules over facts Stele already computes (requirements and scenarios added or modified, whether anything existing is modified or removed, evidence levels, UI scopes, capabilities allowed or denied, targets) and a `never` list of capabilities add conditions on top.
- **The gate applies to every approval an agent records, and is re-checked when verifying.** `stele approve --confirmed-in-chat` and the MCP tool are refused when the policy does not allow `agent-confirmed`, with the rating and its reason. Verification reports the new `PLAN_POLICY_NOT_MET` and counts an agent or policy approval unapproved when the plan outgrew what allowed it, so an approval of a routine plan does not outlive an edit that makes it high, unrated, or outside the rules.
- **Recorded policy approval.** `stele approve --change ID --policy` records one decision with `via: policy` (reviewer `Stele policy`, no email or login) when the policy allows it, bound to the review digest, holding the rating and its source, the classifier's identity, the policy version and digest, the rule met, and the facts. It replays deterministically, reads the policy as committed at `HEAD`, and is visible in `stele approvals`, the review snapshots, and `plan.approved`.
- **Human gates stay.** The implementation review, UI mapping approval, the rating override, and the archive confirmation cannot be recorded or waived by the policy. The implementation review shows that the plan was approved by an agent or by policy.
- **Start without a human step.** A policy approval resolves `startImplementation` as every approval does (`--start`, `--no-start`, `agents.onPlanApproved`) and writes it in `plan.approved`; a listening agent that sees `true` while the approval is current starts, and stops at the implementation review. Nothing is opened or claimed: agent requests were removed from `agent-events`.
- The `stele-plan` skill gains the policy steps. Docs: the configuration, `stele classify`, `stele approve --policy`, the diagnostic, the events reference, the approval guide, and `CHANGELOG.md`.

## Non-goals

- Running a model while verifying or at any time but `stele classify`. The classifier is configured, explicit, and its output is stored.
- Reading `stele advise` output as a rating. The classification is a separate record, so "an advisory never changes a verdict" (`advisory-assessment`) holds unchanged.
- Weakening any human gate, and agent requests, which `agent-events` removed.
- Per-person policy, time windows, quotas, a rule language with expressions, or applying the policy to several changes at once.
- Authenticating the classifier or the person who committed the policy. Stele records the advisor's identity and the command's digest, and refuses an uncommitted policy; it cannot tell a careful review of the policy from a careless one, and says so (see design).
- A browser route to override a rating; the service and the command line come first, the renderer follows.

## Capabilities

### New Capabilities

- `approval-policy`: the configuration and its validation, the master switch, the classifier and the stored rating, its binding to the plan content and the stale rule, the person's override, the facts and the explicit rules, the evaluation of who may approve, the gate on every agent approval, the recorded policy approval, verification of those approvals and `PLAN_POLICY_NOT_MET`, the human gates, display, the start intent, the model boundary, and the skill steps.

### Modified Capabilities

None. The human-only policy and the provenance list belong to unarchived additions of `approval-at-scale`, `verification-strategy`, and `reviewer-identity`, and the event actor and start intent to the unarchived `agent-events`; `advisory-assessment` is also unarchived. As `reviewer-identity` and `agent-events` did, this change adds its own requirements and says in its design which sentences it extends.

## Impact

- **Go core (`internal/stele`):** the `approvalPolicy` key (`types.go`, strict decoding in a new `approval_rules.go`), the plan content digest and facts (`approval_facts.go`, over the plan review composition and `review_spec_changes.go`), `stele classify` and the classification file (`approval_classify.go`, `approval_classify_cli.go`, reusing the advisory runner), the override decision, the evaluation and gate (`approval_policy.go`), `stele approve --policy` and the `policy` provenance and field (`approve.go`, `approve_cli.go`), the verification re-check and `PLAN_POLICY_NOT_MET` (`diagnostics.go`), the output of `approvals.go` and `approve_summary.go`, the optional snapshot fields (`review_plan.go`, `review_implementation.go`), the digest exclusion of `classification.json` (`inputs.go`, `review_git.go`, `archive.go`, next to the advisory predicate), and the event actor and data (`events.go`, from `agent-events`). Standard library only.
- **Approval log:** a log that holds a policy decision or a rating decision has a newer schema version, so a Stele that does not know them refuses instead of rewriting; the reference tells a project to move its pinned core before setting a policy.
- **Snapshots and fixtures:** optional, digest-excluded fields; `fixtures/review-snapshot/v1` is regenerated only if a fixture sets a policy.
- **Embedded skill:** `stele-plan` gains the policy steps. **Consumers:** the `stele-ui` renderer may show the rating, the allowed provenances, and the override; Stele Cloud can show the same.

## Depends on

- agent-events
- reviewer-identity
- approval-at-scale

## Sources

- Source: conversation 2026-10-04 brief from Jens Van Steen — depending on how complex a change is, a project may let it go from plan to implementation without a human plan approval; the human reviews the end result in the implementation review, which stays mandatory before archive; Stele never asks a model whether a change is simple; the approval is recorded with `via: policy`.
- Source: conversation 2026-10-04 direction from Jens Van Steen — the core switch stays `approval.agents`, like requiring signed commits; a project may configure a classifier, run through the `stele advise` mechanism and not the implementing agent, that rates a change high or routine with a reason, recorded with the advisor's identity, the rating, and the plan digest it saw; the policy decides deterministically from the recorded rating plus explicit rules, high always needing a person, a stale rating counting as missing, and a person able to override either way; identity is name and email plus how (`ui`, `cli`, `agent-confirmed`, `policy`); the explicit facts stay as optional extra rules.
- Source: reviewer-identity design.md decisions 1 to 4 (commit f810973) — who (name, optional email and login) and how (one table of three values, earlier ones read as `ui`), left open for `policy`.
- Source: openspec approval-at-scale design.md decisions 1 to 8 — the decision service, the digest binding, `approval-log.json`, and the human-only policy `approval.agents`.
- Source: openspec advisory-assessment design.md decisions 5 to 7 — the advisor command, its input, stamped fields, and runner behavior that `stele classify` reuses.
- Source: core pull request 128 (`feat/agent-events`) agent-events design.md (head 76e3700) — the event model, the resolved `startImplementation` boolean of `plan.approved` and of the `api/approve` answer, and `agents.onPlanApproved`.

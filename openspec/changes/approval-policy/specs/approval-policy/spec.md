<!-- stele: spec v1 -->
## Purpose

Let a project say, in explicit rules that its owners reviewed and committed, which small plans may go from planning to implementation without a human approving the plan, record every such approval as a policy decision that replays deterministically, and keep the human implementation review and the archive gate mandatory.

## ADDED Requirements

### Requirement: Declare the approval policy in configuration
Verification-ID: req.approvalpolicy.44ba58861d8d
`stele.config.json` SHALL accept a top-level `approvalPolicy` object with a `rules` list, an optional `never` object, and an optional boolean `allowWhenHumanOnly` that defaults to `false`. A rule SHALL be an object with these fields and no others:

- `id`: 1 to 63 lower-case letters, digits, and hyphens that starts with a letter, unique among the rules;
- `version`: a positive integer that the project raises when it changes what the rule means;
- `maxScenarios`: a required positive integer, the most scenarios the added and modified requirements of the change may hold;
- `maxRequirements`: an optional positive integer, the most requirements the change may add, modify, remove, or rename;
- `requirementChanges`: an optional list of `added`, `modified`, `removed`, and `renamed`, the kinds of requirement change the rule accepts, `["added"]` when absent;
- `levels`: an optional list of `unit`, `integration`, and `e2e`, the only evidence levels the plan may use;
- `ui`: `"none"` or `"allow"`, `"none"` when absent, where `"none"` accepts only a change without UI verification scopes;
- `capabilities`: an optional object with optional lists `allow` and `deny` of capability paths, where a path names its nested capabilities too, every capability the change touches must be allowed when `allow` is given, and none may be denied;
- `targets`: an optional list of target names, the only targets the plan may use.

`never` SHALL be an object with an optional `capabilities` list of capability paths, and a change that touches one of them SHALL meet no rule. A rule without `maxScenarios`, with an unknown field, with a value of another shape, or with a duplicate `id`, a `never` with an unknown field, or a policy of more than 20 rules SHALL be a configuration error that names the rule and the field and exits with code `2` wherever the approval policy is read. A project without `approvalPolicy` SHALL behave as without the key.

#### Scenario: Reject an invalid policy configuration
Verification-ID: scn.approvalpolicy.a2342ecb4b1a
- **WHEN** `approvalPolicy` holds a rule with no `maxScenarios`, a rule with a duplicate `id`, a rule with an upper-case `id`, a rule with an unknown field, a rule with `ui` set to another value than `none` or `allow`, or a `never` with an unknown field
- **THEN** each makes `stele approve` exit with code `2` and the message names the rule and the invalid field

#### Scenario: Keep projects without a policy unchanged
Verification-ID: scn.approvalpolicy.7cd20c07d3c7
- **WHEN** a project has no `approvalPolicy`
- **THEN** every command prints the same output and writes the same files as before this requirement, and `stele approve --policy` exits with code `2` and says that the project sets no approval policy

### Requirement: Derive the policy facts from what Stele already computes
Verification-ID: req.approvalpolicy.a491207f59da
Stele SHALL derive the facts a rule is evaluated over from the change's own files and nothing else: the number of requirements the delta specifications add, modify, remove, and rename; the number of scenarios under the added and modified requirements; the capabilities whose delta specification folders the change holds; the evidence levels and the targets of the entries of the change's plan; and the number of scenarios of the change's UI verification plan, zero without one. The facts SHALL be computed by the same composition that the plan review uses, SHALL be printed as one canonical JSON object with sorted lists, and SHALL be identical for identical files. The derivation SHALL read no model, no advisory assessment, no clock, no network, and no environment value.

#### Scenario: Count requirement changes and scenarios
Verification-ID: scn.approvalpolicy.6a5d26d2f0ac
- **WHEN** a change adds two requirements with three scenarios each, modifies one requirement with two scenarios, and removes one requirement
- **THEN** the facts report two added, one modified, one removed, and no renamed requirements and eight scenarios, and a second run over the same files prints the same bytes

#### Scenario: Take capabilities, levels, targets, and UI scopes from the change
Verification-ID: scn.approvalpolicy.c737d6e13a32
- **WHEN** a change holds delta specifications for two capabilities, one nested, plans unit and integration entries for two targets, and has a UI verification plan with two scopes
- **THEN** the facts list both capability paths, the two levels, the two targets, and two UI scopes, each in sorted order

### Requirement: Evaluate the rules in order and name the first that is met
Verification-ID: req.approvalpolicy.d5fee0aea26a
A change SHALL meet a rule when it touches no capability of `never` and every condition the rule states holds over the facts: its scenario count and requirement count do not exceed the limits, each requirement change is of a kind the rule accepts, each planned level and target is in the rule's lists, there is no UI scope unless `ui` is `"allow"`, and the touched capabilities satisfy `allow` and `deny`. The first rule of the list that the change meets, in the order of the file, SHALL be the one that applies, and a change that meets none SHALL have no applicable rule. The evaluation SHALL give, for every rule, whether it is met and for each condition its limit and the actual fact, and SHALL be a pure function of the facts and the configuration, with no side effect.

#### Scenario: Apply the first rule that is met
Verification-ID: scn.approvalpolicy.be2fc909782d
- **WHEN** a change meets the second and third rules of a policy and not the first
- **THEN** the evaluation names the second rule as the one that applies and reports, for the first rule, the condition that failed with its limit and the actual value

#### Scenario: Refuse everything for a capability on the never list
Verification-ID: scn.approvalpolicy.bd0f8275bb76
- **WHEN** a change that otherwise meets a rule also touches a capability, or a nested capability, named in `never`
- **THEN** no rule applies and the evaluation names the capability

#### Scenario: Count a modified or removed requirement against a rule that accepts only additions
Verification-ID: scn.approvalpolicy.cff183335ed2
- **WHEN** a change of one added and one modified requirement is evaluated against a rule that states no `requirementChanges`, and then against a rule that lists `added` and `modified`
- **THEN** the first rule is not met and names the kind `modified`, and the second is met

### Requirement: Record an approval under the policy
Verification-ID: req.approvalpolicy.79f08861333d
`stele approve --change ID --policy [--expect-digest DIGEST] [--start | --no-start] [--root PATH]` SHALL, when a rule applies to the change, record one plan decision through the same decision service as every other surface, under the project mutation lock, with provenance `policy`, that approves every pending or stale entry of the plan and decides no entry otherwise. The command SHALL need no terminal and no network, SHALL refuse a digest that differs from the plan review it composes, and SHALL compose the digest itself when `--expect-digest` is absent. The decision and each approval it writes SHALL record `via: policy` and the approver `policy:` followed by the rule's `id`, and the decision SHALL hold a `policy` object with the rule's `id` and `version`, the SHA-256 digest of the rule's canonical JSON, the facts, and the conditions that matched, each with its limit and actual value, and the date. The decision's ID SHALL cover the `policy` object, so an edited record is marked `altered`. The command SHALL read the policy from the committed `stele.config.json` and SHALL refuse, writing nothing, when the file holds an `approvalPolicy` that differs from the one of `HEAD`, when the project is not a Git repository, or when the plan has a diagnostic other than an unapproved or stale entry. When no rule applies, the command SHALL exit with code `2`, write no file, and print the evaluation. A log that holds a `policy` decision SHALL have a schema version that a Stele without this capability refuses instead of rewriting.

#### Scenario: Approve a plan that meets a rule
Verification-ID: scn.approvalpolicy.846069e1cc31
- **WHEN** a plan of unit evidence for two added requirements meets a rule and `stele approve --change ID --policy` runs from a script without a terminal, once in process and once with the installed executable
- **THEN** every entry has a current approval with `via: policy` and the approver `policy:` and the rule's ID, the log holds one decision whose `policy` object names the rule, its version and digest, the facts, and the matched conditions, the printed digest is the one the next review composes, and proposal verification reports no `PLAN_UNAPPROVED`

#### Scenario: Refuse a plan that meets no rule
Verification-ID: scn.approvalpolicy.d70bcc2418e4
- **WHEN** the plan modifies a requirement while the only rule accepts additions, and `stele approve --change ID --policy` runs
- **THEN** it exits with code `2`, writes no file, and prints each rule with the condition that failed

#### Scenario: Refuse a policy that is not committed
Verification-ID: scn.approvalpolicy.7a188a1ca925
- **WHEN** a rule is added or loosened in the working tree of `stele.config.json` and not committed, and `stele approve --change ID --policy` runs, and then the same runs in a directory that is not a Git repository
- **THEN** both exit with code `2`, write nothing, and the first tells the human to commit the policy after review

#### Scenario: Refuse a changed plan and an incomplete plan
Verification-ID: scn.approvalpolicy.8cb7946bd7e7
- **WHEN** `--expect-digest` names a digest older than the plan, and separately a scenario of a plan that meets a rule has no planned evidence
- **THEN** each exits with code `2`, writes nothing, and the first names the current digest

### Requirement: Re-check policy approvals when verifying
Verification-ID: req.approvalpolicy.7daed9aa5b48
Verification SHALL count a current approval recorded with `via: policy` only when the decision it names in the approval log beside the plan has an ID that matches its content, its `policy` object names a rule of the current configuration with the same `version` and the same canonical digest, the change no longer touches a capability of `never`, and the change still meets that rule over the facts computed now. Otherwise it SHALL report `PLAN_POLICY_NOT_MET` for the entry, naming the rule and the first condition that no longer holds, count the entry as unapproved, and show the entry as pending in the plan review so that a human, or a policy approval, can approve it again. Verification SHALL read only the log and the working configuration, and a missing or unreadable log SHALL make the entry unapproved with a clear message and never a crash. Approvals in archived plans are history and SHALL NOT be reported. An approval that is not `policy` SHALL be verified as before.

#### Scenario: Make policy approvals unapproved when an edit leaves the policy
Verification-ID: scn.approvalpolicy.b6bde561cbc0
- **WHEN** a plan approved under a rule gets one more modified requirement with its own entry, and the rule accepts only additions
- **THEN** the old entries still match their approval digests, yet verification reports `PLAN_POLICY_NOT_MET` for each entry the policy approved, names the rule and the failed condition, and counts them unapproved

#### Scenario: Reject a hand-edited policy approval
Verification-ID: scn.approvalpolicy.43625fcbe918
- **WHEN** an approval of a plan is edited to `via: policy`, or its decision in the log is edited, or the decision is missing
- **THEN** verification reports `PLAN_POLICY_NOT_MET` for the entry and counts it unapproved

#### Scenario: Invalidate approvals when a rule is changed or removed
Verification-ID: scn.approvalpolicy.1b6b0691189b
- **WHEN** the rule that approved a plan gets a different limit, or is removed, and verification runs again
- **THEN** its approvals are reported `PLAN_POLICY_NOT_MET` and the plan can be approved again by a human or, when a rule applies, by `stele approve --policy`

### Requirement: Accept policy approvals under the human-only policy only by opt-in
Verification-ID: req.approvalpolicy.124807baf29a
In a project that sets `"approval": { "agents": false }`, `stele approve --policy` SHALL approve nothing and exit with code `2`, and verification SHALL report `PLAN_APPROVAL_NOT_ALLOWED` for each current approval with `via: policy`, unless `approvalPolicy.allowWhenHumanOnly` is `true`. With the opt-in, a policy approval SHALL be recorded and counted as in every other project, and `stele approve --confirmed-in-chat`, a non-interactive `stele approve`, `stele ui approve`, and the MCP approval tool SHALL stay refused with their present messages. Provenance `policy` SHALL be a fourth value of the one list of provenance values beside `ui`, `cli`, and `agent-confirmed`, SHALL NOT be treated as an agent provenance, and SHALL carry no person's identity: the decision's reviewer and each approver SHALL be `policy:` followed by the rule's `id`, with no email and no login, and every surface that shows how a decision was given SHALL show `policy` as such.

#### Scenario: Refuse a policy approval in a human-only project
Verification-ID: scn.approvalpolicy.f44c400a7cb9
- **WHEN** the project sets `"approval": { "agents": false }` without the opt-in, a rule applies to a change, and `stele approve --change ID --policy` runs, and a plan carrying an edited `via: policy` approval is verified
- **THEN** the command exits with code `2` and writes nothing, and verification reports `PLAN_APPROVAL_NOT_ALLOWED` for the entry

#### Scenario: Accept a policy approval in a human-only project that opts in
Verification-ID: scn.approvalpolicy.43cecd38b603
- **WHEN** the project sets `"approval": { "agents": false }` and `allowWhenHumanOnly` `true`, and `stele approve --policy` runs, and then `stele approve --confirmed-in-chat` and a non-interactive `stele approve --all --yes` run
- **THEN** the first records the decision and verification reports no `PLAN_UNAPPROVED` or `PLAN_APPROVAL_NOT_ALLOWED`, and the other two exit with code `2` and write nothing

### Requirement: Keep the implementation review and the archive human
Verification-ID: req.approvalpolicy.cdcdfb2a7dcd
The provenance `policy` SHALL be valid only for the plan approvals of this capability. A review record of the plan or the implementation, a UI mapping approval, and an archive SHALL NOT be recordable with `via: policy`, and no policy setting SHALL waive, shorten, or pre-answer the implementation review or the archive confirmation. Verification and archive of a change whose plan was approved under the policy SHALL need the same implementation review record and archive confirmation as any other change, and SHALL report the same diagnostics when they are missing. `stele approve --policy` SHALL decide plan evidence entries only and SHALL leave the UI mappings of the change pending.

#### Scenario: Require the implementation review after a policy approval
Verification-ID: scn.approvalpolicy.6b943e909811
- **WHEN** a change approved under the policy is implemented and verified, and then archived with `stele archive` without a recorded implementation review
- **THEN** the archive is refused with the diagnostic a plan approved by a human gets, and after a human records the implementation review and confirms the archive, it succeeds

#### Scenario: Refuse the policy provenance outside plan approvals
Verification-ID: scn.approvalpolicy.a9e1a2f678ea
- **WHEN** a review record, a UI mapping approval, or an archive is written, or edited by hand, with `via: policy`
- **THEN** the command refuses a `policy` provenance with exit code `2` and verification reports the record as invalid, and a change with a UI scope keeps its UI mappings pending after a policy approval

### Requirement: Show policy decisions to the human
Verification-ID: req.approvalpolicy.6abac7671625
`stele approvals` and its `--json` document SHALL list a `policy` decision with its `via`, the approver `policy:` and the rule ID, the rule's version and digest, the facts, and the matched conditions, and SHALL mark an approval whose policy is no longer met as `not-met`. `stele approve --show` SHALL print, when the project sets a policy, the evaluation of the plan: the applying rule, or each rule with the condition that failed, and the command that records the approval. The plan review snapshot SHALL carry, when the project sets a policy, an optional `policy` assessment with the applying rule, each rule's result, and the facts, and each entry approved under the policy SHALL carry the rule and version in its approval record. The implementation review snapshot of a change that has entries approved under the policy SHALL carry `planPolicy` with the rule and version, so the reviewer knows that no person read the plan. The assessment and `planPolicy` SHALL NOT be part of the snapshot digest, and the digest of a plan SHALL NOT change because a policy is added, changed, or removed. A project without a policy SHALL produce the same snapshots and output as before.

#### Scenario: List a policy decision
Verification-ID: scn.approvalpolicy.a97f754338a1
- **WHEN** `stele approvals --change ID --json` runs over a log with one decision under a rule and one `cli` decision
- **THEN** the first lists `via` `policy` with its rule, version, digest, facts, and matched conditions, the second lists no `policy`, and an approval whose rule has since been removed is `not-met`

#### Scenario: Show the evaluation before deciding
Verification-ID: scn.approvalpolicy.00f57130c3e4
- **WHEN** `stele approve --change ID --show` and a plan review snapshot are produced for a plan that meets a rule, again after a policy is added to a project that had none, and an implementation review snapshot is produced after a policy approval
- **THEN** the first two name the applying rule, the digest is the same with and without the policy, a project without a policy prints and snapshots the same as before, and the implementation snapshot carries `planPolicy` with the rule and version

### Requirement: Tell a listening agent to start when a policy approves
Verification-ID: req.approvalpolicy.d73b2ece8994
A policy approval SHALL write its `plan.approved` event through the same writer as every approval, with the actor `{ "via": "policy", "name": "policy:<rule id>" }`, no `login`, and the `policy` object `{ "rule", "version", "digest" }` in the event's data. The event's `startImplementation` SHALL be resolved as for every approval: `--start` or `--no-start`, otherwise `agents.onPlanApproved` of the project, `true` or `false`, so a listening agent that sees `true` while the approval is current starts without a human step. A policy approval SHALL write no other record for the intent and SHALL open nothing, and the hosts' `api/approve` answer for it SHALL carry the same `startImplementation` boolean. The event feed SHALL report the approval as current only while verification counts the policy approval, and a change whose policy approval is not met SHALL NOT report `approvalCurrent` `true`. The agent SHALL still stop at the implementation review. The intent SHALL NOT be stored in `linkage-plan.json` or `approval-log.json`, SHALL NOT change the decision's ID, and the policy SHALL have no setting that starts implementation by itself.

#### Scenario: Start implementation when the project default says so
Verification-ID: scn.approvalpolicy.b5c7dcec29fa
- **WHEN** `agents.onPlanApproved` is `"start"` and `stele approve --policy` approves a plan, and then another plan is approved with `--no-start`
- **THEN** the first `plan.approved` event has the actor `via` `policy`, the rule, and `startImplementation` `true`, the second records `startImplementation` `false`, `approval-log.json` is the same for both apart from the decisions' content, and no other file is written for the intent

#### Scenario: Report a policy approval that is no longer current
Verification-ID: scn.approvalpolicy.b6f765a2ecd4
- **WHEN** a policy-approved plan is edited so that its rule is no longer met, and the event feed is read
- **THEN** the `plan.approved` event of the approval reports `approvalCurrent` `false`, and no event, digest, or verdict changes because of the feed

### Requirement: Never let an advisory assessment decide
Verification-ID: req.approvalpolicy.14b1c4b0c8b6
No rule, fact, or condition of `approvalPolicy` SHALL read an advisory assessment, a model's output, or the result of `stele advise`, and the configuration SHALL have no field that names one. The evaluation and every command of this capability SHALL give the same result and write the same files whether an advisory assessment of the change exists, is current, is stale, or is invalid. The advisory assessment MAY be shown beside the policy evaluation in a review.

#### Scenario: Ignore the advisory assessment
Verification-ID: scn.approvalpolicy.f02f63bf8be3
- **WHEN** the policy is evaluated for a change with no advisory, with a current advisory that labels a requirement high impact, and with an invalid advisory file
- **THEN** the three evaluations and a policy approval give identical facts, results, and written bytes

### Requirement: Guide agents through the policy in the stele-plan skill
Verification-ID: req.approvalpolicy.febfe84b8606
The installed `stele-plan` skill SHALL tell an agent, as steps that name only Stele commands: when the project sets `approvalPolicy`, to run `stele approve --change ID --show` after the proposal check and to run `stele approve --change ID --policy` only when the evaluation names an applying rule; to tell the human which rule approved the plan and that the implementation review and the archive stay with a human; to follow the human approval steps when no rule applies; and never to edit `approvalPolicy` or `allowWhenHumanOnly`, or to loosen a rule, in order to make a plan qualify. The skill SHALL stay an ordered list of steps without plan-format details.

#### Scenario: Install the policy steps
Verification-ID: scn.approvalpolicy.f6d72fc424dc
- **WHEN** `stele init` installs the skills into a temporary project
- **THEN** the installed `stele-plan` skill contains the policy steps, names the evaluation and `--policy` commands, and forbids editing the policy to qualify

<!-- stele: spec v1 -->
## Purpose

Let a project decide, deterministically and in a reviewed configuration, which plans an agent may approve or Stele may approve by policy and which need a person, using a recorded impact rating from a configured classifier and explicit rules over facts Stele computes, while the implementation review and the archive stay with a person.

## ADDED Requirements

### Requirement: Declare the approval policy in configuration
Verification-ID: req.approvalpolicy.44ba58861d8d
`stele.config.json` SHALL accept a top-level `approvalPolicy` object with these fields and no others:

- `version`: a required positive integer that the project raises when it changes what the policy means;
- `classifier`: an optional object `{ "command": [<argv>], "timeoutSeconds": <1-3600> }`, decoded as the `advisory` command is, whose command is an argument vector run without a shell;
- `ratings`: an optional object whose keys are `high`, `routine`, and `unrated`, each a list of the provenances `ui`, `cli`, `agent-confirmed`, and `policy` that may approve a plan with that effective rating, defaulting to `["ui", "cli"]` for `high` and `unrated` and `["ui", "cli", "agent-confirmed"]` for `routine`, where `ui` and `cli` SHALL always be listed;
- `rules`: an optional list of at most 20 explicit rules, each an object with `id` (1 to 63 lower-case letters, digits, and hyphens that starts with a letter, unique), a required positive integer `maxScenarios`, and optionally `maxRequirements`, `requirementChanges` (a list of `added`, `modified`, `removed`, `renamed`, `["added"]` when absent), `levels` (the only evidence levels the plan may use), `ui` (`"none"` by default, or `"allow"`, where `"none"` accepts only a change without UI verification scopes), `capabilities` (`{ "allow", "deny" }` lists of capability paths, each naming its nested capabilities too), and `targets` (the only targets the plan may use);
- `never`: an optional object with a `capabilities` list of capability paths.

An unknown field, a value of another shape, a missing `version` or `maxScenarios`, a duplicate rule `id`, a `ratings` list that omits `ui` or `cli`, or a `ratings` or `classifier` entry that is not understood SHALL be a configuration error that names the field and exits with code `2` wherever the policy is read. A project without `approvalPolicy` SHALL behave as without the key.

#### Scenario: Reject an invalid policy configuration
Verification-ID: scn.approvalpolicy.a2342ecb4b1a
- **WHEN** `approvalPolicy` has no `version`, a rule without `maxScenarios`, two rules with one `id`, a `ratings` list for `routine` that omits `cli`, a classifier whose command is not a list of strings, or an unknown field
- **THEN** each makes `stele approve` exit with code `2` and the message names the invalid field

#### Scenario: Keep projects without a policy unchanged
Verification-ID: scn.approvalpolicy.7cd20c07d3c7
- **WHEN** a project has no `approvalPolicy`
- **THEN** every command prints the same output and writes the same files as before this requirement, and `stele approve --policy` and `stele classify` exit with code `2` and say that the project sets no approval policy

### Requirement: Let approval.agents decide first whether agents may approve at all
Verification-ID: req.approvalpolicy.e1a9ef39aa0f

The existing `"approval": { "agents": false }` SHALL stay the one switch that decides whether approvals recorded by an agent are allowed at all, and no `approvalPolicy` field SHALL widen it. With `false`, `stele approve --confirmed-in-chat`, a non-interactive `stele approve`, `stele ui approve`, the MCP approval tool, and `stele approve --policy` SHALL approve nothing and exit with code `2`, and verification SHALL report `PLAN_APPROVAL_NOT_ALLOWED` for each current approval with `via: agent-confirmed` or `via: policy` and count it unapproved, whatever the rating or the rules say. With `true` or without the key, the approvals of the `agent-confirmed` and `policy` provenances SHALL be subject to the rating and the rules of the policy, as the following requirements define. `policy` SHALL count as an approval by an agent for this requirement: it carries no person's identity and the project that refuses agents refuses it.

#### Scenario: Refuse policy and agent approvals when agents are not allowed
Verification-ID: scn.approvalpolicy.06b324890dfb
- **WHEN** the project sets `"approval": { "agents": false }`, a rating of `routine` is recorded and every rule is met, and `stele approve --policy` and `stele approve --confirmed-in-chat` run, and a plan with an edited `via: policy` approval is verified
- **THEN** both commands exit with code `2` and write nothing, and verification reports `PLAN_APPROVAL_NOT_ALLOWED` for the edited entry

### Requirement: Rate a change through a configured classifier
Verification-ID: req.approvalpolicy.9ce6dad42ce8

`stele classify --change ID [--print-input] [--json] [--root PATH]` SHALL, when `approvalPolicy.classifier` is configured, run the configured command from the project root through the mechanism of `stele advise` (the same input shape, bounds, process group and timeout handling, one run at a time per project, and failure reporting), with the plan-phase input of the change, and read a ClassificationV1 document from standard output: `{ "schemaVersion": 1, "rating": "high" | "routine", "reason", "generator": { "name", "model", "version"? }, "requirements"?: [{ "id", "rating", "reason" }] }`, strictly decoded, where `reason` is one line of at most 500 characters of plain text and each `id` is a requirement of the change. Stele SHALL stamp `change`, `planDigest` (the plan content digest of the change), `generatedAt`, `requestedBy`, and the digest of the configured command, replacing anything the command wrote, validate the document, and store it as canonical JSON in `openspec/changes/<change>/classification.json` by writing a new file and renaming it into place. The rating of the change SHALL be `high` when the document's `rating` is `high` or any requirement is rated `high`, and `routine` otherwise. A missing classifier, a command that cannot start, a non-zero exit, a timeout, more than 1 MiB of output, and invalid output SHALL each be reported with the reason, SHALL write nothing, and SHALL keep the previous classification, with exit code `1`, or `2` for a usage error. The classifier SHALL be a configured command and not the implementing agent: `stele classify` SHALL read the policy from the committed `stele.config.json` and SHALL refuse, writing nothing, when the working tree's `approvalPolicy` differs from the one of `HEAD`. A classification file SHALL move with the change when it is archived.

#### Scenario: Record a rating from a configured classifier
Verification-ID: scn.approvalpolicy.fa63123a7320
- **WHEN** `stele classify --change ID` runs a configured command that reads the input and prints a rating `routine` with a reason, with a stale `planDigest`
- **THEN** `classification.json` holds the rating, the reason, the generator, the stamped plan content digest of the change, a time, who requested it, and the command digest, and the command received the plan-phase input of the change

#### Scenario: Rate the change high when one requirement is high
Verification-ID: scn.approvalpolicy.afb87c87eaa6
- **WHEN** the command rates the change `routine` and one requirement `high`
- **THEN** the stored classification's effective change rating is `high`

#### Scenario: Report a failing classifier without writing
Verification-ID: scn.approvalpolicy.71d15b54dcf6
- **WHEN** the command exits non-zero, outlives its timeout, or prints a rating that is neither `high` nor `routine` or a requirement the change lacks, while an earlier classification is stored
- **THEN** `stele classify` exits `1` naming the failure, the earlier file is byte-identical, and a timed-out command's processes are stopped

#### Scenario: Refuse an uncommitted classifier
Verification-ID: scn.approvalpolicy.b2148bbe4bcf
- **WHEN** the classifier command in the working tree of `stele.config.json` differs from the committed one
- **THEN** `stele classify` exits with code `2`, runs nothing, writes nothing, and tells the human to commit the policy after review

### Requirement: Bind a rating to the plan it saw and treat a stale rating as missing
Verification-ID: req.approvalpolicy.5f64e194c814

The plan content digest SHALL be the digest of the content a rating is about: the proposal, the design, the delta specifications, and the plan's evidence entries (identity, target, level, rationale, and the whitespace-normalized scenario wording), and nothing else: not approval states and not the task list, which change as the plan is approved and the work is done. A recorded rating or override SHALL be current only while its plan content digest equals the one computed now, and otherwise it SHALL count as missing, as a rating that was never recorded. A classification file, like an advisory or an event file, SHALL NOT be part of any review digest, any plan content digest, or the uncommitted-path check of archive, so recording a rating never changes what it is bound to. An edit to the plan content SHALL make the rating missing, a tick in the task list SHALL NOT, and a missing rating SHALL have the effective rating `unrated`.

#### Scenario: Make the rating missing when the plan changes
Verification-ID: scn.approvalpolicy.d060b8ec766b
- **WHEN** a current `routine` rating exists, and then a scenario of the plan is reworded, and separately only a task is ticked off
- **THEN** after the reworded scenario the rating counts as missing and the effective rating is `unrated`, and after the tick the rating is still current

#### Scenario: Keep the digests unchanged by recording a rating
Verification-ID: scn.approvalpolicy.9870529e274f
- **WHEN** the plan review is composed and the archive eligibility is checked before and after an uncommitted `classification.json` is written
- **THEN** the review digest, the plan content digest, and the archive eligibility are identical

### Requirement: Let a person override a rating in either direction
Verification-ID: req.approvalpolicy.0e278e600201

`stele classify --change ID --override high|routine --reason TEXT [--by NAME] [--json]` SHALL record one rating override as a decision in `approval-log.json` beside the plan, through the same locked, atomic write as every decision, with `kind` `rating`, the person who decided (name, and email and login where known, as every decision records them), `via` of `cli`, the rating, the one-line reason, and the plan content digest it applies to. The same override SHALL be recordable from a review UI with `via: ui`. An override SHALL be refused with exit code `2`, writing nothing, when it comes by `agent-confirmed` or `policy`, when no `approvalPolicy` is configured, or when the reason is empty or longer than one line. The effective rating SHALL be the latest override of the log whose plan content digest is current, else the stored classification when current, else `unrated`. A log that holds a rating decision SHALL have a schema version that a Stele without this capability refuses instead of rewriting.

#### Scenario: Lower a high rating by a person
Verification-ID: scn.approvalpolicy.079d0e33f6ed
- **WHEN** a current classification rates a change `high`, and a person overrides it to `routine` with a reason at the terminal, and a person later overrides it back to `high`
- **THEN** the log holds two rating decisions with the person's name and email and `via` `cli`, the effective rating is `routine` after the first and `high` after the second, and the stored classification is unchanged

#### Scenario: Refuse an override by an agent and expire one with the plan
Verification-ID: scn.approvalpolicy.5dce25b7a24f
- **WHEN** an agent runs the override with `--confirmed-in-chat`, and separately a person's `routine` override exists and the plan is edited
- **THEN** the first is refused with exit code `2` and nothing is written, and after the edit the override counts as missing and the effective rating is `unrated`

### Requirement: Derive the policy facts from what Stele already computes
Verification-ID: req.approvalpolicy.a491207f59da

Stele SHALL derive the facts that the explicit rules are evaluated over from the change's own files and nothing else: the number of requirements the delta specifications add, modify, remove, and rename; the number of scenarios under the added and modified requirements; the capabilities whose delta specification folders the change holds; the evidence levels and the targets of the plan's entries; and the number of scenarios of the change's UI verification plan, zero without one. The facts SHALL be computed by the composition that the plan review uses, printed as one canonical JSON object with sorted lists, and identical for identical files. The derivation SHALL run no model and read no advisory, classification, clock, network, or environment value.

#### Scenario: Count requirement changes and scenarios
Verification-ID: scn.approvalpolicy.6a5d26d2f0ac
- **WHEN** a change adds two requirements with three scenarios each, modifies one requirement with two scenarios, and removes one requirement
- **THEN** the facts report two added, one modified, one removed, and no renamed requirements and eight scenarios, and a second run over the same files prints the same bytes

#### Scenario: Take capabilities, levels, targets, and UI scopes from the change
Verification-ID: scn.approvalpolicy.c737d6e13a32
- **WHEN** a change holds delta specifications for two capabilities, one nested, plans unit and integration entries for two targets, and has a UI verification plan with two scopes
- **THEN** the facts list both capability paths, the two levels, the two targets, and two UI scopes, each in sorted order

### Requirement: Decide who may approve from the rating and the rules
Verification-ID: req.approvalpolicy.755815349869

The policy SHALL answer, for a change and a provenance, whether that provenance may approve its plan, as a pure function of the effective rating, the facts, and the configuration: a person's `ui` and `cli` SHALL always be allowed. `agent-confirmed` and `policy` SHALL be allowed only when `approval.agents` is not `false`, the change touches no capability of `never` (or a nested one), the provenance is in the `ratings` list of the effective rating (`unrated` when the rating is missing or stale, `high` forcing a person by default), and, when `rules` is not empty, the change meets at least one rule: every condition it states holds over the facts, namely its scenario and requirement counts within the limits, each requirement change of an accepted kind, each planned level and target in its lists, no UI scope unless `ui` is `"allow"`, and the capabilities satisfying `allow` and `deny`. The first rule met in file order SHALL be the one recorded. `policy` SHALL be allowed only when the project also names it explicitly, in a `ratings` list or by having a classifier or rules that approve: an `approvalPolicy` with nothing that lists `policy` SHALL never allow it. A project without a classifier or `ratings` SHALL treat every rating as `unrated`. The evaluation SHALL print, for each condition, its limit and the actual value, and SHALL have no side effect.

#### Scenario: Require a person for a high rating
Verification-ID: scn.approvalpolicy.49a7c7cc7b8f
- **WHEN** the effective rating is `high` and the change meets every rule, and `agent-confirmed` and `policy` are evaluated
- **THEN** both are refused, the reason names the rating and its reason, and `ui` and `cli` are allowed

#### Scenario: Allow a routine rating through the listed provenances
Verification-ID: scn.approvalpolicy.8fc404a2f9ea
- **WHEN** the effective rating is `routine`, `ratings.routine` lists `agent-confirmed` and `policy`, and the change meets the second of two rules but not the first
- **THEN** both provenances are allowed, the second rule is the one recorded, and the first rule's report names the failed condition with its limit and the actual value

#### Scenario: Treat a missing or stale rating as unrated
Verification-ID: scn.approvalpolicy.5c01ba4012aa
- **WHEN** a classification exists for an earlier plan content digest, or none exists, and `agent-confirmed` is evaluated
- **THEN** the effective rating is `unrated`, `agent-confirmed` is refused with a message that a rating is needed or a person must approve, and `ui` and `cli` are allowed

#### Scenario: Refuse everything for a capability on the never list
Verification-ID: scn.approvalpolicy.87c61f011d09
- **WHEN** a change that is rated `routine` and meets a rule also touches a nested capability of `never`, and then one whose path only shares a prefix with it
- **THEN** the first allows only `ui` and `cli` and names the capability, and the second is not affected

#### Scenario: Count a modified or removed requirement against a rule that accepts only additions
Verification-ID: scn.approvalpolicy.02464d796e9d
- **WHEN** a change of one added and one modified requirement is evaluated against a rule without `requirementChanges`, and then against a rule that lists `added` and `modified`
- **THEN** the first is not met and names the kind `modified`, and the second is met

### Requirement: Apply the policy to every approval an agent records
Verification-ID: req.approvalpolicy.7d8a552b111a

When `approvalPolicy` is set and `approval.agents` is not `false`, `stele approve --confirmed-in-chat`, a non-interactive `stele approve`, and the MCP approval tool SHALL, before they write, evaluate the policy for the provenance they record, SHALL refuse when it is not allowed with exit code `2` or the tool's error, writing nothing, and SHALL print the evaluation, the rating with its reason and source, and how a person approves: `stele approve` in a terminal, the browser review, or an override of the rating by a person. An allowed decision SHALL record a `policy` object in its decision, with the policy `version` and canonical digest, the effective rating with its source (`classifier` with the generator and the command digest, `override` with the person, or `none`), the plan content digest, the rule that was met, and the facts, and the decision's ID SHALL cover it. A person's `ui` and `cli` decisions SHALL NOT be gated and SHALL record no `policy` object. Messages SHALL address the human and SHALL NOT name a command that an agent could use to widen the policy.

#### Scenario: Refuse an agent's approval of a high-rated change
Verification-ID: scn.approvalpolicy.13cf921318ae
- **WHEN** the policy is set, the change is rated `high`, and an agent runs `stele approve --confirmed-in-chat --expect-digest` with the current digest
- **THEN** it exits with code `2`, writes nothing, and names the rating, its reason, and the human ways to approve

#### Scenario: Record an agent-confirmed approval of a routine change with its rating
Verification-ID: scn.approvalpolicy.d5eca802bceb
- **WHEN** the change is rated `routine` by a current classification and an agent runs `stele approve --confirmed-in-chat --expect-digest` after a person's yes
- **THEN** the approval records `via: agent-confirmed` and the person's name, and its decision holds a `policy` object with the rating, the classifier's identity, the plan content digest, and the policy version and digest

### Requirement: Record an approval under the policy
Verification-ID: req.approvalpolicy.79f08861333d

`stele approve --change ID --policy [--expect-digest DIGEST] [--start | --no-start] [--root PATH]` SHALL, when the policy allows `policy` for the change, record one plan decision through the same decision service as every other surface, under the project mutation lock, that approves every pending or stale entry of the plan and decides no entry otherwise, with `via: policy`, the reviewer and each approver `Stele policy` with no email and no login, and the `policy` object of the previous requirement. The command SHALL need no terminal and no network, SHALL refuse a digest that differs from the plan review it composes, composing the digest itself when `--expect-digest` is absent, and SHALL refuse, writing nothing, when the policy of the working tree differs from the one of `HEAD`, when the project is not a Git repository, when the plan has a diagnostic other than an unapproved or stale entry, or when `--policy` is combined with an option that narrows the decision. When the policy does not allow `policy`, the command SHALL exit with code `2`, write no file, and print the evaluation. A log that holds a `policy` decision SHALL have a schema version that a Stele without this capability refuses instead of rewriting.

#### Scenario: Approve a routine plan under the policy
Verification-ID: scn.approvalpolicy.95762d47cfdd
- **WHEN** a plan rated `routine` by a current classification meets a rule, `ratings.routine` lists `policy`, and `stele approve --change ID --policy` runs from a script without a terminal, once in process and once with the installed executable
- **THEN** every entry has a current approval with `via: policy` and the approver `Stele policy`, the log holds one decision whose `policy` object names the rating, its source, the rule, the policy version and digest, and the facts, the printed digest is the one the next review composes, and proposal verification reports no `PLAN_UNAPPROVED`

#### Scenario: Refuse a plan the policy does not allow
Verification-ID: scn.approvalpolicy.bc74845c5876
- **WHEN** the plan is rated `high`, or has no current rating, or meets no rule, and `stele approve --change ID --policy` runs
- **THEN** it exits with code `2`, writes no file, and prints the evaluation with the reason

#### Scenario: Refuse a policy that is not committed
Verification-ID: scn.approvalpolicy.7a188a1ca925
- **WHEN** a rule is loosened in the working tree of `stele.config.json` without being committed, and `stele approve --change ID --policy` runs, and then the same runs outside a Git repository
- **THEN** both exit with code `2`, write nothing, and the first tells the human to commit the policy after review

#### Scenario: Refuse a changed plan and an incomplete plan
Verification-ID: scn.approvalpolicy.8cb7946bd7e7
- **WHEN** `--expect-digest` names a digest older than the plan, and separately a scenario of an otherwise allowed plan has no planned evidence
- **THEN** each exits with code `2`, writes nothing, and the first names the current digest

### Requirement: Re-check agent approvals when verifying
Verification-ID: req.approvalpolicy.b09760209079

When `approvalPolicy` is set, verification SHALL count a current approval recorded with `via: agent-confirmed` or `via: policy` only while the policy allows that provenance for the change now, evaluated over the committed policy's rating, rules, and facts as they are now, and, for `via: policy`, only when the decision the approval names in the approval log beside the plan has an ID that matches its content and holds a `policy` object. Otherwise it SHALL report `PLAN_POLICY_NOT_MET` for the entry, naming the rating or the first condition that no longer holds, count the entry as unapproved, and show it as pending in the plan review so that a person can approve it. Approvals of `ui` and `cli` SHALL be verified as before. Verification SHALL read only the log, the classification, and the working configuration, SHALL run no model and no network, and SHALL NOT report approvals in archived plans. A missing or unreadable log or classification SHALL make the entry unapproved with a clear message and never a crash.

#### Scenario: Make agent approvals unapproved when the plan outgrows the policy
Verification-ID: scn.approvalpolicy.8ae708b22ac0
- **WHEN** a plan approved through `agent-confirmed` and another through `policy` while rated `routine` gets one more modified requirement with its own entry, so its rating is missing and a rule that accepts only additions is no longer met
- **THEN** the old entries still match their approval digests, yet verification reports `PLAN_POLICY_NOT_MET` for each, names the rating or the failed condition, and counts them unapproved, while an entry a person approved is unaffected

#### Scenario: Reject a hand-edited policy approval or classification
Verification-ID: scn.approvalpolicy.e039b6ca33de
- **WHEN** an approval is edited to `via: policy`, or its decision in the log is edited or missing, or `classification.json` is edited so that its content no longer matches its recorded digest or the committed classifier command
- **THEN** verification reports `PLAN_POLICY_NOT_MET` for the entry and counts it unapproved

#### Scenario: Invalidate approvals when the policy changes
Verification-ID: scn.approvalpolicy.c960dbb50ce7
- **WHEN** the policy that allowed an approval gets a lower limit, drops `policy` from its `ratings`, or is removed
- **THEN** its approvals are reported `PLAN_POLICY_NOT_MET`, or, when the policy is removed, are verified as before, and the plan can be approved again by a person

### Requirement: Keep the implementation review, the UI mappings, and the archive with a person
Verification-ID: req.approvalpolicy.857a9e702d14

The provenance `policy` SHALL be valid only for plan approvals. A plan or implementation review record, a UI mapping approval, a rating override, and an archive SHALL NOT be recordable with `via: policy`, and no policy setting, rating, or rule SHALL waive, shorten, or pre-answer the implementation review or the archive confirmation. A change whose plan was approved by `agent-confirmed` or `policy` SHALL need the same implementation review record and archive confirmation as any other change and SHALL report the same diagnostics when they are missing. `stele approve --policy` SHALL decide plan evidence entries only and leave the UI mappings pending.

#### Scenario: Require the implementation review after a policy approval
Verification-ID: scn.approvalpolicy.c30e4e7e2205
- **WHEN** a change approved under the policy is implemented and verified and then archived without a recorded implementation review
- **THEN** the archive is refused with the diagnostic that a plan approved by a person gets, and after a person records the implementation review and confirms the archive it succeeds

#### Scenario: Refuse the policy provenance outside plan approvals
Verification-ID: scn.approvalpolicy.051109e9999f
- **WHEN** a review record, a UI mapping approval, a rating override, or an archive is written, or edited by hand, with `via: policy`
- **THEN** the command refuses a `policy` provenance with exit code `2` and verification reports the record invalid, and a change with a UI scope keeps its UI mappings pending after a policy approval

### Requirement: Show the rating, the rules, and how a plan was approved
Verification-ID: req.approvalpolicy.3b7dfa683de5

`stele approvals` and its `--json` document SHALL list a decision's `via` and its `policy` object (rating and source, the classifier's identity, the plan content digest, the policy version, the rule, the facts) and every rating override with the person's name and email, how, reason, and whether it is current, and SHALL mark an approval whose policy is no longer satisfied as `not-met`. `stele approve --show` SHALL print, when the project sets a policy, the effective rating with its reason and source, whether it is current, the facts, and for each provenance whether it is allowed with the reason, and the command that records an allowed approval. The plan review snapshot SHALL carry, when the project sets a policy, an optional `policy` assessment with the rating, its source and currency, the facts, and the allowed provenances, and the implementation review snapshot SHALL carry `planApprovedBy` with the provenance and the policy version when the plan was approved by `agent-confirmed` or `policy`, so the reviewer knows no person read the plan. These fields SHALL NOT be part of the snapshot digest, and the digest of a plan SHALL NOT change because a policy is added, changed, or removed. A project without a policy SHALL produce the same output and snapshots as before.

#### Scenario: List a policy decision and an override
Verification-ID: scn.approvalpolicy.7a5c43057fc8
- **WHEN** `stele approvals --change ID --json` runs over a log with one decision under the policy, one `cli` decision, and one rating override, and the plan has since been edited
- **THEN** the policy decision lists its `policy` object, the override lists its person, how, and reason, the approval is `not-met`, and the override is not current

#### Scenario: Show the evaluation before deciding
Verification-ID: scn.approvalpolicy.0903ac65d460
- **WHEN** `stele approve --change ID --show` runs for a rated plan, a plan review snapshot is produced, and an implementation review snapshot is produced after an agent-confirmed approval
- **THEN** the summary names the rating, its source and currency, and each provenance's verdict, the plan digest is the same with and without the policy, the implementation snapshot carries `planApprovedBy`, and a project without a policy prints and snapshots as before

### Requirement: Tell a listening agent to start when a policy approves
Verification-ID: req.approvalpolicy.d73b2ece8994

A policy approval SHALL write its `plan.approved` event through the same writer as every approval, with the actor `{ "via": "policy", "name": "Stele policy" }` and no `login`, and the `policy` object in the event's data. The event's `startImplementation` SHALL be resolved as for every approval: `--start` or `--no-start`, otherwise `agents.onPlanApproved` of the project, `true` or `false`, so a listening agent that sees `true` while the approval is current starts without a human step. A policy approval SHALL write no other record for the intent and SHALL open nothing, and the hosts' `api/approve` answer for it SHALL carry the same boolean. An `agent-confirmed` approval under the policy SHALL resolve the intent the same way. The feed SHALL report an approval as current only while verification counts it, and a change whose policy approval is not met SHALL NOT report `approvalCurrent` `true`. The agent SHALL still stop at the implementation review. The intent SHALL NOT be stored in `linkage-plan.json` or `approval-log.json` or change the decision's ID, and the policy SHALL have no setting that starts implementation by itself.

#### Scenario: Start implementation when the project default says so
Verification-ID: scn.approvalpolicy.b5c7dcec29fa
- **WHEN** `agents.onPlanApproved` is `"start"` and `stele approve --policy` approves a plan, and then another plan is approved with `--no-start`
- **THEN** the first `plan.approved` event has the actor `via` `policy` and `startImplementation` `true`, the second records `false`, and no other file is written for the intent

#### Scenario: Report a policy approval that is no longer current
Verification-ID: scn.approvalpolicy.b6f765a2ecd4
- **WHEN** a policy-approved plan is edited so that its rating is missing, and the event feed is read
- **THEN** the `plan.approved` event of the approval reports `approvalCurrent` `false`, and no event, digest, or verdict changes because of the feed

### Requirement: Run a model only when asked and never let an advisory decide
Verification-ID: req.approvalpolicy.ee2f185307e6

Stele SHALL run the classifier only when a person or an agent runs `stele classify`, and never during verification, review composition, `stele approve`, or any other command: those commands read the stored classification and the log, and the rating they use is a recorded fact. The classification SHALL be a separate record from an advisory assessment: no rule, fact, or rating SHALL be read from an advisory file or the output of `stele advise`, and the configuration SHALL have no field that names one, so the guarantee that an advisory never changes a verdict holds unchanged. The evaluation and every command of this capability SHALL give the same result and write the same files whether an advisory assessment of the change exists, is current, is stale, or is invalid.

#### Scenario: Never run the classifier outside stele classify
Verification-ID: scn.approvalpolicy.4c1c4cb0f007
- **WHEN** verification, review composition, `stele approve --show`, `stele approve --policy`, and the event feed run in a project whose classifier command would record a marker file
- **THEN** no command runs the classifier and the marker file is never created

#### Scenario: Ignore the advisory assessment
Verification-ID: scn.approvalpolicy.f713808c973f
- **WHEN** the policy is evaluated for a change with no advisory, with a current advisory that labels a requirement high impact, and with an invalid advisory file
- **THEN** the three evaluations and a policy approval give identical results and written bytes

### Requirement: Guide agents through the policy in the stele-plan skill
Verification-ID: req.approvalpolicy.febfe84b8606

The installed `stele-plan` skill SHALL tell an agent, as steps that name only Stele commands: when the project sets `approvalPolicy`, to run `stele approve --change ID --show` after the proposal check and read the rating and the allowed provenances; to run `stele classify --change ID` when the rating is missing and a classifier is configured; to run `stele approve --change ID --policy` only when the evaluation allows `policy`, and to use the conversational approval only when it allows `agent-confirmed`; to hand the approval to a person when only `ui` and `cli` are allowed; to tell the person which rule or rating allowed the plan and that the implementation review and the archive stay with a person; and never to edit `approvalPolicy`, the classifier command, or a classification, to override a rating, or to loosen a rule in order to make a plan qualify. The skill SHALL stay an ordered list of steps without plan-format details.

#### Scenario: Install the policy steps
Verification-ID: scn.approvalpolicy.f6d72fc424dc
- **WHEN** `stele init` installs the skills into a temporary project
- **THEN** the installed `stele-plan` skill contains the policy steps, names the evaluation, `stele classify`, and `--policy`, and forbids editing the policy, the classifier, or a rating to qualify

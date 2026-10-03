<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Guide planning and approval with the stele-plan skill
Verification-ID: req.verificationstrategy.ace39f5009c6

The `stele-plan` reference skill SHALL:

- define the three levels by what a test reaches;
- have the agent propose one or more levels per scenario, with a rationale that names the risk and why that level is the lowest convincing one;
- have the agent suggest advisory placement from the project's `AGENTS.md`, `CLAUDE.md`, skills, and existing layout;
- describe the v2 plan format, including targets and targeted evidence IDs;
- explain targets: that behavior differences belong in the specification, as separate scenarios narrowed with `Targets:` under one shared requirement, and testing differences belong in the plan, as evidence levels per target;
- give a short worked example of each of the three target patterns: replicas (the same behavior built for several targets, each needing its own evidence), split (requirements divided by responsibility with `Targets:`, and a contract requirement that lists both sides, each proving its own side), and journey (an end-to-end flow narrowed to a `system` target);
- name `linkage-plan.json` as the only place where the change records its evidence entries and their approval, and let `design.md` discuss verification strategy only where it explains a design decision, without a verification table, a copy of the entries, or an approval state.

It SHALL also describe the apply-time approval step:

1. Show every pending or stale entry (scenario, level, why) in the conversation.
2. Ask "Approve these levels and start implementing?".
3. Only after an explicit yes, run `stele approve --confirmed-in-chat`.
4. Otherwise, revise the plan with the update-change workflow and ask again.
5. Never approve silently.

The approval step SHALL NOT ask the agent to record the approval anywhere other than through `stele approve`.

#### Scenario: Install planning guidance
Verification-ID: scn.verificationstrategy.f60e81cbfa96

- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill contains the level definitions, the per-scenario rationale rule, the instruction to read project conventions for advisory placement, and the v2 plan format

#### Scenario: Install guidance for targets
Verification-ID: scn.verificationstrategy.1ca6af4620e9
- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill explains where behavior and testing differences between targets belong, the targeted evidence ID form, and a worked example of the replica, split, and journey patterns

#### Scenario: Describe the conversational approval step
Verification-ID: scn.verificationstrategy.17786fd23375

- **WHEN** an agent reads the `stele-plan` skill at the start of applying a change
- **THEN** the skill tells it to show the pending levels, ask the approval question, run `stele approve --confirmed-in-chat` only after an explicit yes, revise through update-change otherwise, and never approve silently

#### Scenario: Keep project placement skills
Verification-ID: scn.verificationstrategy.9dad8263a6c0

- **WHEN** a project has its own placement skill beside `stele-plan` and `stele init` runs again
- **THEN** the project skill and the existing Stele skills are left unchanged

#### Scenario: Keep the plan out of the design
Verification-ID: scn.verificationstrategy.4377fdfc72bc
- **WHEN** `stele init` installs the `stele-plan` skill and an agent reads its plan and approval sections
- **THEN** the skill names `linkage-plan.json` as the only record of evidence entries and their approval, allows verification strategy in `design.md` only where it explains a design decision, and asks for no verification table in `design.md` and no marking of a design table as approved

## ADDED Requirements

### Requirement: Keep the verification plan the only source of evidence proposals and approvals
Verification-ID: req.verificationstrategy.e6a2f9170bc7

A change's `linkage-plan.json` SHALL be the only source from which Stele reads scenario-level evidence proposals (level, rationale, advisory placement, and target) and their approval state. Stele SHALL NOT require, read, or write a verification table in `design.md`. A verification table in the `design.md` of an existing or archived change SHALL be tolerated as design prose: it SHALL NOT change any approval state, diagnostic, or verdict, and Stele SHALL NOT rewrite it. Guidance that asks a human to approve planned evidence SHALL point to the structured plan, not to `design.md`. Approval SHALL remain recorded only through the shared approval service.

#### Scenario: Ignore a verification table in the design
Verification-ID: scn.verificationstrategy.417f1b5fbda8
- **WHEN** a change's `design.md` has a verification table that gives an entry another level and marks it approved, while `linkage-plan.json` lists that entry without an approval record
- **THEN** proposal verification reports the same `PLAN_UNAPPROVED` finding and verdict as for the same change without the table, and `design.md` is left byte-for-byte unchanged

#### Scenario: Point approval guidance to the structured plan
Verification-ID: scn.verificationstrategy.db32a6eec740
- **WHEN** a report shows `PLAN_UNAPPROVED`
- **THEN** its fix line asks a human to review the planned levels in `linkage-plan.json` and approve them with `stele approve`, and does not mention `design.md`

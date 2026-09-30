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
- give a short worked example of each of the three target patterns: replicas (the same behavior built for several targets, each needing its own evidence), split (requirements divided by responsibility with `Targets:`, and a contract requirement that lists both sides, each proving its own side), and journey (an end-to-end flow narrowed to a `system` target).

It SHALL also describe the apply-time approval step:

1. Run `stele approve --show` and show every pending or stale entry (scenario, level, why, and for a stale entry what changed) in the conversation, together with the review digest it printed; offer the browser review for a large plan.
2. Ask "Approve these levels and start implementing?".
3. Only after an explicit yes, run `stele approve --confirmed-in-chat --expect-digest <digest>` with the digest that was shown, adding `--skip` for each entry the human left out.
4. When Stele refuses because the project requires a human to approve, ask the human to approve in a terminal or the browser review, wait, and check again; never work around the refusal.
5. Otherwise, revise the plan with the update-change workflow and ask again.
6. Never approve silently.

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
- **THEN** the skill tells it to show the pending levels from `stele approve --show` with their digest, ask the approval question, run `stele approve --confirmed-in-chat --expect-digest` with that digest only after an explicit yes, hand the approval to the human when the project requires human approval, revise through update-change otherwise, and never approve silently

#### Scenario: Keep project placement skills
Verification-ID: scn.verificationstrategy.9dad8263a6c0

- **WHEN** a project has its own placement skill beside `stele-plan` and `stele init` runs again
- **THEN** the project skill and the existing Stele skills are left unchanged

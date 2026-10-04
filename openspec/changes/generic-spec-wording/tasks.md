## 1. The rule in the skill

- [ ] 1.1 Add the "Specification wording" section of the design to `internal/stele/templates/stele-plan.md` between "Identities" and "Levels", with the text of design decision 2; verify `TestPlanningSkillGuidesGenericWording` and `TestPlanningSkillKeepsExampleDataOutOfSpecs` pass and the existing `TestPlanningSkill…` tests still pass.
- [ ] 1.2 Apply the same section to `.agents/skills/stele-plan/SKILL.md`; verify `diff internal/stele/templates/stele-plan.md .agents/skills/stele-plan/SKILL.md` prints nothing.
- [ ] 1.3 Anchor the requirement: add `@implements req.verificationstrategy.0cc83c74c5bb` to the comment of `installSkills` in `internal/stele/init.go`; verify `stele verify --change generic-spec-wording` reports no `ANCHOR_*` or `LINK_*` diagnostics for it.

## 2. Tests

- [ ] 2.1 Add `TestPlanningSkillGuidesGenericWording` to `internal/stele/init_test.go`, anchored `@verifies scn.verificationstrategy.ae3908d7cf45.unit`: assert the four role examples and the list of concrete values that stay; verify with `go test ./internal/stele -run TestPlanningSkill`.
- [ ] 2.2 Add `TestPlanningSkillKeepsExampleDataOutOfSpecs`, anchored `@verifies scn.verificationstrategy.b730dc74e02a.unit`: assert fixtures, tests, and documentation walkthroughs, the reason, and that the section comes after "## Identities" and before "## Levels"; verify with `go test ./internal/stele -run TestPlanningSkill`.

## 3. Documentation and gate

- [ ] 3.1 Add a `CHANGELOG.md` entry under a new "Unreleased" heading that says the `stele-plan` skill tells planning agents to write specifications without mock data, and that an existing project adopts it by removing its `stele-plan` skill and running `stele init`; verify `npm run docs:build` passes.
- [ ] 3.2 Run `npm run verify` and `stele validate --change generic-spec-wording`; verify both pass.

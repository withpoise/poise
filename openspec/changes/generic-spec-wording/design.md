## Context

See proposal.md for the problem. The state that shapes the approach:

- **Two copies of one skill.** `internal/stele/templates/stele-plan.md` is embedded and written by `stele init` (`installSkills` in `internal/stele/init.go`, only when the file is missing). `.agents/skills/stele-plan/SKILL.md` is this repository's own installed copy, byte for byte equal to the template today, and `.claude/skills` links to it.
- **Tests read the installed text.** `installedSkill` in `internal/stele/init_test.go` runs `Initialize` in a temporary project and returns the installed `stele-plan` file; the existing `TestPlanningSkill…` tests assert phrases and section order against it.
- **The governing requirement is contested.** `approval-at-scale` and `verification-plan-source` both carry a `MODIFIED` block for "Guide planning and approval with the stele-plan skill".

## Goals / Non-Goals

**Goals:**

- Every planning agent that reads the installed `stele-plan` skill writes specifications that describe behavior generically.
- The rule is short, and a reader can tell a value that is the behavior from one that is only an example.

**Non-Goals:**

- Checking wording. No diagnostic, no verification rule, no change to the verifier: the skill guides, and review catches the rest.
- Rewriting existing specifications, or the examples inside the skill's other sections.
- Updating projects that already installed the skill.

## Decisions

### 1. A new requirement, not a modification

Adding the rule to the existing requirement would be a third `MODIFIED` block for it, and OpenSpec replaces the whole requirement at archive, so the later archive would silently drop the earlier changes' edits. An `ADDED` requirement of `verification-strategy` holds only the new rule, shares no text with the others, and archives in any order. The cost is that the skill's behavior is described by two requirements; its title says which part each governs.

### 2. A section of its own, placed after "Identities"

The skill's section order follows the order of work: identities, levels, placement, the plan. Wording comes first in the work: the agent writes the specification before it plans evidence, and `stele ids` runs on text already written. The section sits right after "Identities" and before "Levels". It does not touch the approval, targets, links, sources, or UI sections the two in-flight changes edit.

The text, exactly:

> ## Specification wording
>
> Write requirement and scenario text that describes the system's behavior generically, with no mock domain data. Name things by their role: "a change C", "screens A and B", "a flow of three steps", "a key K", not an invented person, product, or screen.
>
> Keep a concrete value only when its exact value is the behavior: file names, routes, flags, field names, status names, labels, event names, exit codes, and counts that a test asserts.
>
> Invented example data belongs in test fixtures, tests, and documentation walkthroughs, never in the specification. A fixture's domain is test detail: in a specification it adds noise and lets unrelated or private naming leak in.

### 3. Evidence is the installed text

The behavior is "the installed skill says X", so the proof is a unit test that installs the skill into a temporary project and asserts the rule's phrases, as every other skill-text scenario does. One test per scenario: the first asserts the generic examples and the list of values that may stay concrete, the second asserts where example data belongs and the reason, and that the section comes before "Levels". Nothing outside the process is involved, so a higher level would prove nothing more.

### 4. Both copies change in one step

The template and `.agents/skills/stele-plan/SKILL.md` receive the same section. The test reads the installed copy of the template, so it proves the template; the repository copy is covered by keeping the two equal, which the implementation checks with `diff`.

## Risks / Trade-offs

- [An agent reads "no mock data" as "no concrete values at all" and drops a value that is the behavior] → the second paragraph lists what stays, by kind, and says the test is whether the exact value is the behavior.
- [A conflicting edit of the template by `approval-at-scale` or `verification-plan-source`] → the new section is inserted between two existing headings that neither change touches; whichever lands second rebases a clean hunk.
- [Projects with an installed skill never see the rule] → accepted: `stele init` never overwrites a skill, a project adopts a new skill by removing the file and running `stele init` again, and the CHANGELOG entry says so.
- [The skill's own older examples, such as the "Rents screen" in the Links section, use invented names] → they illustrate other rules and are not specification text; left alone to keep this change small.

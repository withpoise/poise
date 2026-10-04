## Why

Planning agents invent example data to make a requirement feel concrete: a made-up product, a user with a name, a screen with a plausible title. That data is test detail. The test's fixture needs some domain, and any domain will do, so a specification that copies it carries noise a reader has to ignore, and it lets unrelated or private naming leak into a document that outlives the test. The maintainer asked on 3 October 2026 that the `stele-plan` skill, which `stele init` installs into every project, tell planning agents everywhere to write specifications that describe behavior generically.

## What Changes

- The `stele-plan` skill gains a short section, "Specification wording", that tells a planning agent to describe the system's behavior generically and to carry no mock domain data in requirement or scenario text: write "a change C", "screens A and B", "a flow of three steps", "a key K".
- The section names what may stay concrete, because its exact value is the behavior: file names, routes, flags, field names, status names, labels, event names, exit codes, and counts that a test asserts.
- The section says where invented example data belongs: in test fixtures, tests, and documentation walkthroughs, never in the specification, and why: the fixture's domain is test detail, so it adds noise and lets unrelated or private naming leak into specifications.
- The embedded template that `stele init` installs and this repository's own installed copy under `.agents/skills` change together.
- The rule is a new requirement of `verification-strategy`, added beside the existing `stele-plan` requirement, not a modification of it (see the design).
- Nothing about verification changes: Stele does not check wording. The rule guides agents; it is not a diagnostic.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `verification-strategy`: adds "Guide agents to write specifications without mock data". No existing requirement is modified.

## Impact

- **Code:** none beyond the embedded skill template `internal/stele/templates/stele-plan.md`; the installer is unchanged. The new requirement is anchored where the installer is (`installSkills` in `internal/stele/init.go`), beside the requirements for the other installed guidance.
- **Installed copy:** `.agents/skills/stele-plan/SKILL.md` in this repository (`.claude/skills` links to it).
- **Tests:** two unit tests of the installed skill text in `internal/stele/init_test.go`.
- **Documentation:** a `CHANGELOG.md` entry. The skill is not described line by line in the guides, so no guide changes.
- **Existing projects:** `stele init` installs a skill only when it is missing, so a project that already has `stele-plan` keeps its copy; it adopts the rule by removing the file and running `stele init` again, as for every earlier change to a skill.
- **In-flight changes:** `approval-at-scale` and `verification-plan-source` both modify "Guide planning and approval with the stele-plan skill". This change leaves that requirement alone, so they archive in any order; the template file is the only shared artifact and this change touches a different section of it.

## Sources

- Source: none Maintainer request of 3 October 2026 (Jens Van Steen), given in the conversation that opened this change.

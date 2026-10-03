<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Guide agents to write specifications without mock data
Verification-ID: req.verificationstrategy.0cc83c74c5bb

The `stele-plan` reference skill SHALL tell a planning agent to write requirement and scenario text that describes the system's behavior generically and carries no mock domain data. It SHALL:

- have the agent name things by their role, such as "a change C", "screens A and B", "a flow of three steps", or "a key K", instead of by invented example data;
- have the agent keep a concrete value only when its exact value is the behavior: a file name, route, flag, field name, status name, label, event name, exit code, or a count that a test asserts;
- have the agent put invented example data in test fixtures, tests, and documentation walkthroughs, never in the specification;
- give the reason for the rule: a fixture's domain is test detail, so it adds noise to a specification and lets unrelated or private naming leak into it.

#### Scenario: Install the generic wording rule
Verification-ID: scn.verificationstrategy.ae3908d7cf45

- **WHEN** `stele init` installs the `stele-plan` skill
- **THEN** the skill tells the agent to describe behavior generically and to name things by role, with "a change C", "screens A and B", "a flow of three steps", and "a key K" as examples, and it lists the concrete values that may stay: file names, routes, flags, field names, status names, labels, event names, exit codes, and counts that a test asserts

#### Scenario: Keep example data out of the specification
Verification-ID: scn.verificationstrategy.b730dc74e02a

- **WHEN** an agent reads the `stele-plan` skill before it writes a requirement or a scenario
- **THEN** the skill tells it that invented example data belongs in test fixtures, tests, and documentation walkthroughs and never in the specification, and it gives the reason that a fixture's domain is test detail that adds noise and lets unrelated or private naming leak into specifications

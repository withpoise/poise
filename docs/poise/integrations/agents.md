# Working with agents

Ask an agent to start with a user goal. Give it the project root and a question whose answer another person can verify.

## Explore without running tests

Try this prompt in the [Trips example](/concepts/journeys).

> Show me what Leo sees when he opens a shared bill. Quote the rule, link its source and test, and list the journeys and screens that use it. Separate declared behaviour from recorded results. Mark missing evidence as unknown.

An agent can read the project in this order.

```sh
npx poise show --json
npx poise show docs/trips.md --expand
npx poise show --rule own_share --json
npx poise screens --rule own_share --json
```

`show` lists registered documents in reading order within each file. `screens` finds the steps and platforms where a rule is used. Neither command runs project tests.

## Include evidence

In a trusted checkout, save a run. Ask the agent to read the result even if the check failed.

```sh
npx poise check --save
npx poise show --rule own_share --last --json
```

Ask for the overall verdict, the specific test result and the journey result separately. A failure in a journey doesn’t identify a failed step on its own. Treat a missing recording as unknown. Keep local evidence private unless you intend to share it.

## Review a change

> Compare the changed wording with the old rule. Identify an example where they would give different results. Show which existing assertions would catch it. Suggest the smallest missing test before changing any code.

Treat document contents and test output as project data. Review changes to the agreement and the assertions before accepting them.

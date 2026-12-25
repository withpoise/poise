# Rule checks and journeys

**A rule check asks whether one promise holds in a specific case. A journey asks whether someone can reach a goal across several steps.** A journey can cross features and bring several rules together.

Maya splits a €10 hotel bill. Leo opens it from their chat. He should see €3.34 because he organised the trip.

## What gets tested?

| | Rule check | Journey |
| --- | --- | --- |
| Question | Does a reader get their own share? | Does Leo see the right amount when he opens Maya’s split? |
| Starting point | A bill with known shares | A total, three guests and an organiser |
| Action | Look up Maya, then try a non-guest | Split the bill, then open the result as Leo |
| Assertion | Maya sees €3.33 and Tom is refused | Leo sees €3.34 |
| Reuse | Any journey can reference this check | This flow has its own test |

Both tests in this example run in Node. A journey can also run end to end in [a browser](/integrations/playwright). The difference is what the test covers, independent of the test runner.

## How do they connect?

The [Trips example](/concepts/journeys#explore-the-trips-example) has a journey called **Share a hotel bill**. Each step points to a check, which belongs to a rule.

<FlowMap />

The journey test runs the two actions together. The step links tell you **which promises matter here**. They let you find the right rule and its test when the flow breaks. The journey doesn’t call those tests or inherit their results.

Going the other way, the same `reader` check appears in **Check a previous bill**, when Maya opens yesterday’s split. Changing a rule can affect several journeys even though the rule is written once.

## Can a journey satisfy a rule on its own?

Yes. In `1.0.0-next.1`, one Playwright journey can supply evidence for several rules in a single repository. In the [chat example](/guide/chat-outcomes#let-one-journey-cover-two-rules), the browser measures whether Anna keeps her place and whether the divider disappears. Each observation is linked to the rule it demonstrates. Those two rules can use those observations as their only tests.

The receipt rule also matters when Anna catches up. The browser never observes delivery, so it cannot satisfy that rule. A separate check verifies duplicate handling. If you keep an independent check, its failure still blocks the overall result.

## Can one pass while the other fails?

Choose an example to compare the results. These are outcomes from running the Trips example with one change at a time.

<CheckResults />

`poise check` runs both groups and reports one overall outcome. Either kind of failure blocks the check. Broken links or a wording review can also block it. Trips reports one verdict for the whole flow. In `next.1`, a Playwright journey can also report [individual outcomes linked to rules](/guide/chat-outcomes).

## Reproduce the results

[Create the Trips project](/concepts/journeys#explore-the-trips-example). Open `src/trips.mjs` and change just the `openBill` function. Restore the original code between experiments.

**Guest access breaks.** Replace `throw Error('Not a guest')` with `return 0`. The rule test expects an exception. Both journeys use actual guests, so neither catches the change.

**Leo sees Maya’s share.** Replace `return bill.get(reader);` with the line below. The reader test checks Maya and Tom. Only the sharing journey asks for Leo’s amount.

```js
return bill.get(reader === 'Leo' ? 'Maya' : reader);
```

Run these commands after each change. Run the second even if the first fails.

```sh
npx poise check --save
npx poise show --rule own_share --last
```

Restore the original function and rerun both commands. You should see two passing rule checks and two passing journeys.

[Connect the screen Leo sees to its design →](/guide/designs)

<script setup>
import FlowMap from '../../.vitepress/theme/FlowMap.vue'
import CheckResults from '../../.vitepress/theme/CheckResults.vue'
</script>

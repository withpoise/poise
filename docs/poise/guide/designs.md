# Link a design

A **screen** connects a design to the journey step where a person sees it. Start with Leo’s goal. He opens a shared bill from chat and wants to know what he owes.

[![Example design for Bill details showing Leo’s €3.34 share, including the extra cent](/examples/bill.svg)](/examples/bill.svg)

[Open the example design](/examples/bill.svg) · This is an illustration of the intended screen. It was drawn for this guide.

## Follow the link

| From | To |
| --- | --- |
| **Rule** · Each reader sees their own share | `reader` checks the `own_share` rule |
| **Journey** · Share a hotel bill | Step 2, `open_message`, refers to `reader` |
| **Screen** · Bill details | A web visit ties `bill` to `open_message` |
| **Design** · The intended Bill details view | `bill.design` holds the HTTPS URL |

One design can serve several journeys. Maya visits the same screen when she checks an earlier bill. Store the link once on the screen. The actions, data and expected amounts belong to their respective journeys.

## Attach a frame or mockup

Start in the [Trips example](/concepts/journeys#explore-the-trips-example). It already has the `bill` screen and visits. Preview the change first.

```sh
npx poise screen bill --design https://docs.withpoise.dev/examples/bill.svg --dry-run
```

For your own project, copy the HTTPS link to the specific screen or frame in Paper, Figma or your design tool. Substitute that URL in both commands. Quote links containing `&` or `?`. Check that the people reviewing the change have access and that it’s safe to commit the URL.

```sh
npx poise screen bill --design https://docs.withpoise.dev/examples/bill.svg
npx poise screens --screen bill --journey share --platform web --json
```

In `next.1`, run `npx poise screens --rule own_share` to see the source and URL under each screen. Other HTTPS links work too. These examples show the shape of the links. Replace the sample IDs with links copied from your own design.

| Source | Example link |
| --- | --- |
| Figma frame | `https://www.figma.com/design/EXAMPLE/Trip?node-id=12-34` |
| Paper artboard | `https://app.paper.design/file/EXAMPLE/p-1` |

Inspect `.poise/screens/bill.json`. The URL is in `design` and the existing step links are under `visits`. Commit this file with the change. To replace a different URL later, edit the field directly and run `npx poise inspect`.

## Open the design from a rule

```sh
npx poise check --save
npx poise show --rule own_share --last --markdown
```

Find **Share a hotel bill** in the output. Under step 2, **Bill details** is now a clickable link when you render the Markdown. The same link appears under **Check a previous bill**. An agent can read `rules[].steps[].screens[].design` on the rule in the JSON view.

## Follow a design into a recorded journey

In the [chat project](/guide/chat-outcomes), use the link to your own Conversation design in place of the sample URL.

```sh
npx poise screen thread --design 'https://app.paper.design/file/EXAMPLE/p-1'
npx poise screens --journey read_history --platform web
npx poise check --save
npx poise show --rule unread_boundary --last --markdown
```

Look for the linked Conversation screen and the recording under the step where Anna catches up. Changing the link changes the saved inputs. Run the check again to see a current recording.

## What if mobile looks different?

There’s one design URL per screen. For a common layout, keep the same screen and add visits for each platform. For different designs, use separate screen IDs such as `bill_web` and `bill_ios`. Associate each with its own design and platform visit. They can still point at the same journey step and rule.

## What does the link prove?

The link shows **what was intended**. The rule check tests the amount returned by the code. A [browser recording](/integrations/playwright) shows what appeared during one run. All tests could pass while the interface clips Leo’s amount.

The CLI preview stores the design URL without fetching the frame or comparing pixels. For a visual review, open the design beside the recording. Compare the layout, labels and states. Treat the values as example data unless an assertion checks them. Record the visual verdict separately.

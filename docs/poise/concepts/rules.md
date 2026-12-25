# Rules and evidence

A rule describes something that should stay true. A test shows what happened in a particular case. Poise links the two so a reviewer can judge how much the result tells them.

## From prose to a check

> When an equal split leaves one cent, the trip organiser covers it.

A useful test makes Maya the payer and Leo the organiser. If Leo both paid and organised the trip, the test could pass even if the implementation picked the wrong person.

| Link | What it tells you |
| --- | --- |
| Rule → source paragraph | Where the agreement lives |
| Rule → exported function | Where to investigate the implementation |
| Rule → check | Which independent test checks this rule |
| Rule → journey outcome | Which observation in a specific step demonstrates this rule |
| Check → result | Whether that test passed for the recorded inputs |

A function can still exist after the app stops calling it. Use the code link for navigation. Read the assertion and follow a [journey](/concepts/checks-and-journeys) to see how the behaviour reaches a user.

## Keep the identity when wording moves

A short Markdown comment such as `<!--p:a7f3-->` identifies the rule. The link file stores a fingerprint of its wording. Moving a paragraph within the document with its marker preserves the ID. Copying that marker to a second paragraph creates a conflict.

Change “organiser” to “payer” in the [hotel example](/guide/quickstart) without changing the implementation. The old test can still pass. Poise flags the new wording for review. Review the intended outcome and update the code and tests together. The preview has no command to approve a new baseline. Repeating the same link preserves the previous fingerprint.

## Organise the work

A feature groups related rules. A journey can span features. A blueprint can be an ordinary Markdown document that explains a feature and its decisions. In the preview the CLI uses documents, paragraphs and links. There is no separate blueprint file format.

## Read the last run

```sh
npx poise check --save
npx poise show --rule a7f3 --last
```

The saved result covers declared inputs. If those change, Poise hides stale results and recordings. Changes in a remote service or an undeclared dependency can escape that comparison. Rerun the check whenever the environment matters.

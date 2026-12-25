# Follow a chat message from rule to evidence

Anna is reading older messages. A new message arrives. She keeps her place, sees a shortcut and chooses when to jump. The unread divider disappears. **Did the app also send a read receipt?** The browser test can tell us what happened to the divider. It never observes receipt delivery.

::: info Poise 1.0.0-next.1
Outcome links require `1.0.0-next.1`. The earlier `1.0.0-next.0` CLI reports whole journeys only. The example uses a small local chat page and synthetic messages.
:::

## What did the browser check?

Each row is a named **outcome**. A reviewer sees the description and result. Expand the files below to see how Poise connects each description to one Playwright expression.

| Step | Outcome | Rule receiving evidence |
| --- | --- | --- |
| Find unread messages | The divider is visible | `unread_boundary` |
| Stay put | The shortcut is visible | `reading_position` |
| Stay put | Scroll movement is under two pixels | `reading_position` |
| Catch up | The new message comes into view | `reading_position` |
| Catch up | The divider disappears | `unread_boundary` |

The last step lists three relevant rules in `step.rules`. Each outcome names the subset it tests in `outcome.rules`. The third rule, `receipts`, has its own check for duplicate reads. The browser contributes no receipt evidence.

## Read the journey file

Open `.poise/journeys/read_history.json`. The **Catch up** step connects three relevant rules to two observations.

```text
catch_up
├─ reading_position  ←  jump_reaches_message
├─ unread_boundary   ←  divider_cleared
└─ receipts             related only
```

::: details Full journey JSON with the Catch up step highlighted

<<< ../../../poise/example/chat/.poise/journeys/read_history.json{50-78}
:::

- **`test`** selects the Playwright file and exact test title for the journey.
- **`rules`** on a step controls where the step appears in rule and screen views. Use `[]` for a navigation step. Existing steps can use one `check` ID instead of `rules`.
- **`outcomes`** gives each observation a stable ID and a readable name. If one observation supports several rules, list those rule IDs on the same outcome. Count it once.
- **`fingerprint`** identifies the expression in the selected test. The CLI generates it from the parsed code. No annotation or saved line number is required.
- **`occurrences`** is the number of expected executions. Here the test loops over two widths in one Chromium run. Two matching observations do not identify individual devices.

## Trace one assertion

The last line inside the loop checks that no divider remains. There are no Poise IDs in this file.

<<< ../../../poise/example/chat/e2e/chat.spec.mjs{21-22}

1. **Find the expression.** In a configured project, `poise outcomes read_history --json` lists candidates without running the test. Find `expect(divider).toHaveCount(0)` and confirm `unique` is true. Copy its fingerprint to `divider_cleared` when authoring the link. An agent can prepare that edit for review.
2. **Choose the rule.** Read the assertion and assign `unread_boundary`. The author decides what the expression demonstrates. The fingerprint only locates it.
3. **Run the test.** Poise resolves the fingerprint to the current source location. The Playwright reporter records completed expectations. Poise matches the project, file, test, attempt, start time and location before counting results.
4. **Read the evidence.** `poise check --save` writes a local report. Inside the row for `<repo>/read_history` (find `repo` in `.poise/config.json`), the result for this outcome looks like this.

```json
{ "id": "divider_cleared", "status": "passed", "observed": 2 }
```

The outcome ID connects the saved result back to its name and rules. `poise show --rule unread_boundary --last` displays **The unread divider disappears.** The receipt rule shows the journey as related, with no linked outcome for that rule.

## Where the other links live

All paths below are relative to the generated example directory.

::: details docs/chat.md and .poise/links/chat.json · Rule text, code and independent tests
The Markdown marker identifies a rule. The paragraph fingerprint tracks its wording. Each check selects a separate Node test. For example, `divider_state` checks the function that decides when to show the divider. The journey checks whether the browser actually removed it.

<<< ../../../poise/example/chat/docs/chat.md

<<< ../../../poise/example/chat/.poise/links/chat.json
:::

::: details .poise/screens/thread.json · Screen and design
A visit connects each step to the Conversation screen on web. Add a `design` URL on that screen to [link a Paper or Figma frame](/guide/designs). The example leaves the URL unset. Visual comparison is a separate review.

<<< ../../../poise/example/chat/.poise/screens/thread.json
:::

::: details .poise/config.json · Runner and recording
This example uses [Playwright directly](/integrations/playwright). A wrapper must support the companion reporter to collect named outcomes. The recording belongs to the whole journey.

<<< ../../../poise/example/chat/.poise/config.json

<<< ../../../poise/example/chat/playwright.config.mjs
:::

## Try it locally

Use Node 24 and npm on macOS or Linux. This example uses direct Playwright and synthetic messages. For a local preview before publication, substitute the absolute path to `withpoise-cli-1.0.0-next.1.tgz` for `@withpoise/cli@1.0.0-next.1`.

```sh
demo=$(mktemp -d)
cd "$demo"
npm init -y >/dev/null
npm install --save-dev --save-exact --ignore-scripts @withpoise/cli@1.0.0-next.1 @playwright/test@1.63.0
npx poise init --example chat
npx playwright install chromium
npx poise outcomes read_history --json
npx poise check --save
npx poise show --rule unread_boundary --last
npx poise show --rule receipts --last
```

Expect **3/3 rule checks**, **1/1 journey** and **5/5 outcomes**. The report in `.poise/.local/last-check.json` and the video under `artifacts/web/` stay local. Editing declared inputs hides the old results until you run the check again.

## Let one journey cover two rules

In this temporary example, keep only the independent receipt check. Leave the implementation links, test files and browser outcomes intact. Save the original link file so you can restore it.

```sh
backup=$(mktemp -d)
cp .poise/links/chat.json "$backup/chat.json"
node --input-type=module -e '
  import fs from "node:fs"
  const file = ".poise/links/chat.json"
  const links = JSON.parse(fs.readFileSync(file, "utf8"))
  links.checks = links.checks.filter(check => check.rule === "receipts")
  fs.writeFileSync(file, JSON.stringify(links, null, 2) + "\n")
'
npx poise check --save
npx poise show --rule reading_position --last
npx poise show --rule receipts --last
```

Expect **1/1 rule check**, **1/1 journey** and **5/5 outcomes**. The browser supplies evidence for both reading position and the unread divider. The receipt rule still needs a separate check because none of these five observations demonstrates it. A failed receipt check still blocks the project even if the whole journey passes.

This exercise changes which cases are covered. For example, the independent shortcut test also tried zero waiting messages. Keep that test if you require that case. Restore the original links before continuing.

```sh
cp "$backup/chat.json" .poise/links/chat.json
npx poise check --save
```

To review the intended layout alongside the recording, [attach a Figma frame or Paper artboard](/guide/designs#attach-a-frame-or-mockup) to the `thread` screen and run the check again.

## Refactor without editing a fingerprint

From the temporary chat example above, create a baseline and rename the local `divider` variable in both assertions. Use a fresh baseline directory outside the example.

```sh
baseline=$(mktemp -d)
cp -R .poise e2e playwright.config.mjs "$baseline/"
node --input-type=module -e '
  import fs from "node:fs"
  const file = "e2e/chat.spec.mjs"
  fs.writeFileSync(file, fs.readFileSync(file, "utf8").replaceAll("divider", "boundary"))
'
npx poise reconcile --outcomes --base-dir "$baseline"
```

The preview exits 1 with **two repairable links** and **three stable links**. Compare the expressions. Both outcomes still describe the same divider. To update the two fingerprints and collect fresh results, run these commands.

```sh
npx poise reconcile --outcomes --base-dir "$baseline" --apply
npx poise check --save
```

Now try changing `page.getByRole('separator')` to `page.getByRole('button')`. The assertions still refer to `boundary`. Their text alone cannot reveal which element they check. Run reconciliation against the same baseline again. It flags the test for review and leaves the journey file alone. Restore the original selector before continuing.

In Git, `poise reconcile` previews against `HEAD`. See [repairing links](/reference/cli#repair-links-after-a-test-refactor) for the comparison limits and how this differs from a full binding review.

## Make the divider fail

In the temporary copy of `src/chat.mjs`, remove the line containing `thread.querySelector('hr').remove()`. Leave the test alone. Rerun the following commands in that directory, including the second command after the expected failure.

```sh
npx poise check --save
npx poise show --rule unread_boundary --last
```

The independent checks still pass. The page leaves the divider in place, so `divider_cleared` fails. Playwright stops on the first width. The earlier outcomes ran only once and show **incomplete** because each needs two observations. To see the earlier four outcomes pass, put this line back in the same spot and run both commands again.

```js
if (innerWidth > 400) thread.querySelector('hr').remove();
```

The divider now sticks only on the second width. Before trying the helper, restore the original unconditional removal and reset the test and its journey to the baseline you saved above.

```sh
cp "$baseline/e2e/chat.spec.mjs" e2e/
cp "$baseline/.poise/journeys/read_history.json" .poise/journeys/
```

A missing or extra observation blocks the overall check. Editing or duplicating a mapped expression can also block it for review. Moving an unchanged expression within the same test normally preserves its fingerprint. Use `poise check --base` with a trusted Git revision to review changes to surrounding logic and mappings.

## Move the divider check into a helper

Replace the final expectation in the original example with this local helper inside the same loop.

```js
async function checkRead() {
  await expect(divider).toHaveCount(0)
}
await checkRead()
```

The existing `divider_cleared` link still works. Poise compares the expectation inside the helper to the original. Run `poise outcomes read_history --json` to inspect the call and `poise check --save` to record fresh evidence. See [local assertion helpers](/integrations/playwright#local-assertion-helpers) for parameterised calls and ambiguous matches.

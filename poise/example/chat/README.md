# Chat journey links

Anna is reading older messages. A new one arrives. She should keep her place until she chooses to jump.

## Follow the divider

1. [The Markdown rule](docs/chat.md) has the ID `unread_boundary`. [The link file](.poise/links/chat.json) connects it to `needsDivider` and an independent Node check, `divider_state`.
2. [The journey](.poise/journeys/read_history.json) selects [one Playwright test](e2e/chat.spec.mjs). Its `catch_up` step is relevant to three rules. Only two have mapped outcomes at this step.
3. [The Conversation screen](.poise/screens/thread.json) lists the steps that visit it. A design URL can be attached to the screen once and reused across journeys.

| Step | Outcome | Browser expression | Rule |
| --- | --- | --- | --- |
| `find_unread` | `divider_visible` | `expect(divider).toBeVisible()` | `unread_boundary` |
| `stay_put` | `shortcut_visible` | `expect(jump).toBeVisible()` | `reading_position` |
| `stay_put` | `scroll_stable` | `expect(Math.abs(after - before)).toBeLessThan(2)` | `reading_position` |
| `catch_up` | `jump_reaches_message` | `expect(page.getByText('Dinner at seven')).toBeInViewport()` | `reading_position` |
| `catch_up` | `divider_cleared` | `expect(divider).toHaveCount(0)` | `unread_boundary` |

For example, the last outcome inside `catch_up.outcomes` is stored like this.

```json
{
  "id": "divider_cleared",
  "name": "The unread divider disappears.",
  "rules": ["unread_boundary"],
  "fingerprint": "sha256:b468c4516d0f44b4812b0507a5151755d2bf760535cd5c02a78d419a519e5965",
  "occurrences": 2
}
```

Poise finds the unique expression with that fingerprint in the selected test. The browser reporter observes its current source location twice because the test loops over two widths. The local report stores the result under the journey key `<repo>/read_history` (find `repo` in `.poise/config.json`) and outcome ID `divider_cleared`. The absence of a divider cannot establish whether a receipt was delivered. The [separate receipts check](tests/rules.test.mjs) exercises duplicate handling.

In `next.1` these five observations can supply all the evidence for `reading_position` and `unread_boundary`. The example also keeps independent checks for additional cases. The separate `receipts` check remains necessary. The [walkthrough](https://docs.withpoise.dev/guide/chat-outcomes#let-one-journey-cover-two-rules) shows how to try this with just one independent check.

## Run the example

Use Node 24 and npm on macOS or Linux. This example uses direct Playwright and synthetic messages. Set `POISE_ARCHIVE` to the absolute path of the CLI archive you are testing. The script below uses the downloaded file even after it changes directories.

```sh
export POISE_ARCHIVE="$PWD/withpoise-cli-1.0.0-next.2.tgz"
demo=$(mktemp -d)
cd "$demo"
npm init -y >/dev/null
npm install --save-dev --save-exact --ignore-scripts "$POISE_ARCHIVE" @playwright/test@1.63.0
npx poise init --example chat
npx playwright install chromium
npx poise outcomes read_history --json
npx poise check --save
npx poise show --rule unread_boundary --last
npx poise show --rule receipts --last
```

Expect three checks, one journey and five outcomes to pass. In the temporary directory, inspect `.poise/.local/last-check.json` or watch the recording under `artifacts/web/`. The [walkthrough](https://docs.withpoise.dev/guide/chat-outcomes#make-the-divider-fail) explains how to reproduce a late failure.

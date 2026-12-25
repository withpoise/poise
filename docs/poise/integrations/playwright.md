# Playwright and recordings

If your project already runs Playwright, Poise can call it directly. Keep the interaction code in the browser test and the goal and steps in the journey.

## Set up the browser

Use a trusted project with `@playwright/test` installed. Install Chromium with `npx playwright install chromium` if needed. The example uses a single project named `chromium`. Merge the relevant settings into your Playwright config.

```js
// playwright.config.mjs
export default {
  testDir: './e2e',
  outputDir: './artifacts/web',
  projects: [
    { name: 'chromium', use: { browserName: 'chromium', video: 'on' } }
  ]
}
```

The output directory must be inside the Poise project for local video links. Ignore generated artifacts in Git.

## Connect the command

Add the following `adapters` property to `.poise/config.json`. Preserve your existing `format` and `repo` fields. Update `inputs` if your config has another filename.

```json
{
  "adapters": {
    "playwright": {
      "command": ["node_modules/.bin/playwright", "test"],
      "project": "chromium",
      "inputs": ["playwright.config.mjs"]
    }
  }
}
```

## Select a journey test

In the [Trips example](/concepts/journeys), replace the `test` property in `.poise/journeys/share.json` once you have a matching browser test in your app.

```json
{
  "test": {
    "runner": "playwright",
    "path": "e2e/bill.spec.mjs",
    "name": "Leo opens the bill Maya shared"
  }
}
```

Use a top-level test with that exact title. Poise expects one successful execution in the selected project. Skips, retries and duplicate matches fail the journey.

## See what the browser verified

[Trace the chat journey](/guide/chat-outcomes) with `next.1`. It links five existing Playwright expressions to plain-language outcomes without editing the test. The example shows how individual observations can pass even if the journey fails later.

## Review a recording

```sh
npx poise check --save
npx poise show --rule own_share --last
```

Look for **Recording** and a WebM path. Poise links a single video attachment for the whole journey. It doesn’t infer timestamps from step descriptions. Multiple videos can leave the recording link empty even if the assertions pass.

To compare the video with the intended layout, [link the design to the screen](/guide/designs). Poise can show both links together.

Playwright can replace previous outputs. For projects that need separate evidence folders, seeded services and teardown, the [Stele runner setup](https://github.com/withpoise/poise/blob/next/poise/CLI.md#browser-journeys-through-the-stele-adapter) is an alternative. Runner 0.1.3 supports whole journeys only. For individual outcomes, use direct Playwright or a runner that can forward a companion reporter alongside JSON. Rule checks continue to use Node or Vitest.

## Local assertion helpers

Poise follows a local async function or `const` async arrow in the same test block. It must perform one direct Playwright expectation. Await each call directly in that block. Arguments can be string, number or boolean literals used directly as call arguments in the expectation.

```ts
async function expectLinks(count: number) {
  await expect(page.locator('[data-itinerary] a')).toHaveCount(count)
}

await expectLinks(2)
// Switch to a trip with an empty itinerary.
await expectLinks(0)
```

Poise expands the calls for comparison. Their fingerprints match the original inline `toHaveCount(2)` and `toHaveCount(0)` expressions when the rest of each expression is unchanged. No helper IDs or line numbers need to be stored in the journey file. The two outcomes can still point to different rules. Use `poise outcomes JOURNEY --json` to see the invocation, helper expression and current locations.

The two expectations execute on one source line. For shared helpers, Poise uses Playwright’s source transform hook to wrap the selected calls in temporary `test.step` markers during the run. The companion reporter pairs the marker with the matcher location and test attempt. The marker carries only line and column. The project files remain unchanged. This integration was tested with Playwright 1.62.0 and 1.63.0. If another transform is configured, Poise leaves it in place. Missing call-site evidence is incomplete and blocks the check.

Identical expanded expectations at several call sites remain ambiguous. Dynamic arguments, imported helpers, multiple statements, nested call chains and polling are outside this first version. Use `poise reconcile` against a trusted baseline to review changed context, including reordered calls. A repair never counts as a successful execution.

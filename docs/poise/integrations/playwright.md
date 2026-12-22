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

## Review a recording

```sh
npx poise check --save
npx poise show --rule own_share --last
```

Look for **Recording** and a WebM path. Poise links a single video attachment for the whole journey. It doesn’t infer timestamps from step descriptions. Multiple videos can leave the recording link empty even if the assertions pass.

To compare the video with the intended layout, [link the design to the screen](/guide/designs). Poise can show both links together.

Playwright can replace previous outputs. For projects that need separate evidence folders, seeded services and teardown, the [Stele runner setup](https://github.com/withpoise/poise/blob/next/poise/CLI.md#browser-journeys-through-the-stele-adapter) is an alternative. Rule checks continue to use Node or Vitest.

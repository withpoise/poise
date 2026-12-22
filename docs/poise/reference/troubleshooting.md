# Troubleshooting

Start with `npx poise doctor`, then `npx poise inspect`. The first checks the installation. The second isolates link problems before any tests run.

## Missing verifier

Use Node.js 24 on macOS or Linux, ARM64 or x64. Install the complete npm package. In a project with an up-to-date lockfile, run `npm ci --include=dev --ignore-scripts` and repeat `npx poise doctor`.

## No Poise project here

Run commands in the directory containing `.poise/config.json`. To add Poise to an existing project, follow [Link an existing project](/guide/link). To try an example, choose a new directory that has no `docs`, `src`, `tests` or `.poise` folders.

## The link is ambiguous

Check the paragraph line, exported symbol and literal test title. Add `#name` to disambiguate a file with several targets. If you copied Markdown, check for duplicated `<!--p:…-->` comments. Restore missing IDs from Git before creating new identities.

## The test passes but review is required

Compare the rule against the last agreed wording. Would a different result now be correct? A test written for the previous wording may pass unchanged. Review [rules and evidence](/concepts/rules) before editing a link file.

## Results and recordings are hidden

Poise detected a change to a declared input. Run `npx poise check --save` again. A plain `check` does not refresh the saved report. If the video is still missing, check that Playwright produced one WebM attachment in the project and kept it after the run.

## A browser journey failed

Check the test file and title, the Playwright project name and the JSON report. Use a top-level test with no retries and confirm the project has its browser installed. A setup failure or an unexpected second match can block a journey before its assertion runs. See [Playwright and recordings](/integrations/playwright).

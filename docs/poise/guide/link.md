# Link an existing project

Pick a paragraph that describes one observable outcome. Choose an exported function that helps deliver it and a test that would fail if it stopped working.

## Initialise the project

Run these commands in the trusted npm project that owns the test. Use Node.js 24.

```sh
npm install -D --save-exact --ignore-scripts @withpoise/cli@next
npx poise doctor
npx poise init
```

Poise creates `.poise/config.json` and a links directory. Keep the generated repository ID when you share the project.

## Choose a paragraph

Suppose `docs/policy.md` contains the following text. Leave a blank line between the heading and the rule.

```md
# Splitting the bill

When an equal split leaves one cent, the trip organiser covers it.
```

The rule starts on line 3. In this example `src/bill.mts` exports `splitBill` and `tests/bill.test.mts` has a test named `splits a bill`. Substitute your own paths and names.

## Preview the link

```sh
npx poise link docs/policy.md:3 --id rounding \
  --code 'src/bill.mts#splitBill' \
  --test 'tests/bill.test.mts#splits a bill' --dry-run
```

Check the selected paragraph, function and test. Repeat `--code` or `--test` to link more targets. For a file with a single eligible target you can omit the `#name`.

## Save and verify

```sh
npx poise link docs/policy.md:3 --id rounding \
  --code 'src/bill.mts#splitBill' \
  --test 'tests/bill.test.mts#splits a bill'
npx poise inspect
npx poise check --save
npx poise show --rule rounding --last
```

Look at the diff. The paragraph now ends in `<!--p:rounding-->`. Its relationships live in `.poise/links/rounding.json`. Code and tests stay unchanged.

Commit the Markdown, project configuration, links, tests, implementation and npm lockfile together. Ignore `.poise/.local/`. If the check failed, [diagnose the result](/reference/troubleshooting) before relying on it.

# Node and Vitest

Link an existing test by its file and exact title. Use a literal test title so Poise can identify the assertion before it runs.

## Node’s test runner

In the [hotel project](/guide/quickstart), open `tests/hotel.test.mts`. The test deliberately separates who paid from who organised.

<<< ../../../poise/example/anchors/tests/hotel.test.mts{ts}

The code link identifies `splitHotelBill`. The check identifies the test. Poise runs the check when you call `npx poise check`. The packaged example needs only Node and the installed CLI.

## Vitest

Use your project’s own Vitest installation and configuration. Run Poise from the workspace root that contains `node_modules/vitest`. Import `test` or `it` from `vitest` and give each test a distinct title.

For a new link, choose a paragraph, export and test. Adjust the paths to match your project.

```sh
npx poise link docs/policy.md:3 --code 'src/bill.ts#splitBill' \
  --test 'tests/bill.test.ts#organiser covers the cent' --dry-run
```

Remove `--dry-run` once the selection is correct. Poise matches the file, suite and title in the Vitest results. Project setup hooks run too. Use trusted code and provide any fixtures the suite requires.

## What makes a useful test?

Pick an example that distinguishes the intended behaviour from a plausible mistake. If a reader should keep their place when a message arrives, checking the unread count only covers the count. Measure the reader’s position in a browser journey too.

Dynamic titles and parameterised cases are outside this preview. Give important cases their own named tests.

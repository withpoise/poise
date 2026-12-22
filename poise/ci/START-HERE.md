# Who pays the last cent?

Maya paid €10 for a room shared by Ari, Maya and Leo. Leo organised the trip.
The [rule](docs/adr-001.md) says the organiser pays the cent left over after an equal split.

| Guest | Correct | With the regression |
| --- | ---: | ---: |
| Ari | €3.33 | €3.33 |
| Maya | €3.33 | €3.34 |
| Leo | €3.34 | €3.33 |

## Check the rule

Open a terminal in the extracted `poise-hotel` folder. Use Node.js 24 and npm on macOS or Linux (ARM64 or x64). The CLI, verifier and dependencies are included. No account, registry access or other checkout is required.

```sh
npm ci --offline --include=dev --ignore-scripts
npm test
npm run rule
```

Look for one passed check. The rule view shows the paragraph, [implementation](src/hotel.mts), [test](tests/hotel.test.mts) and the result of your last saved run.

## Break it

In [src/hotel.mts](src/hotel.mts) change `guest === organiser` to `guest === payer`. Save the file. Leave the rule and test alone.

```sh
npm test
npm run rule
```

The first command should fail. Run the second anyway. Both totals are still €10. The assertion shows Maya’s and Leo’s actual shares so you can see who was charged too much.

## Repair it

Change the expression back to `guest === organiser` and save. Run `npm run rule` before testing. The failed result should now be hidden because the code changed. Run `npm test` and then `npm run rule` to see the new pass.

## Try a wording change

In `docs/adr-001.md`, replace “trip organiser” with “payer” and preserve the short ID. Run `npm test`. The old test passes, but the project check still blocks for review. Restore the original text to finish the exercise. This preview does not grant approvals.

## CI and other projects

The [GitHub Actions workflow](.github/workflows/poise.yml) checks the same rule with the same locked package. For a hosted trial use a private repository you control and include the hidden folders, lockfile and vendor archive. Keep `node_modules/` and local check results out of Git. No files are sent anywhere by the local exercise.

Run `npm run poise -- --help` for more commands. To try the journeys example, run `npm run poise -- init --example journeys trips` and then `npm run poise -- check trips`. The [CLI guide](node_modules/@withpoise/cli/README.md) is available after installation.

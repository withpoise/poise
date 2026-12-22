# CLI commands

Run `npx poise` in the npm project where you installed `@withpoise/cli`. Commands below omit the `npx` prefix. Use `poise --help` for the installed version’s syntax.

## Start a project

| Command | Effect |
| --- | --- |
| `poise --version` | Print the CLI version |
| `poise doctor` | Check Node and the bundled verifier |
| `poise init [PATH]` | Create project configuration and a links directory |
| `poise init --ci` | Add the [GitHub Actions workflow](/guide/ci) |
| `poise init --example anchors` | Create the hotel example with a movable Markdown ID |
| `poise init --example hotel` | Create the hotel example with external paragraph links |
| `poise init --example journeys` | Create Trips with two rules and two journeys |

Give an example a destination by appending a directory name. Use a fresh directory to avoid conflicts.

## Link and inspect

```sh
poise link docs/policy.md:3 --id rounding --code 'src/bill.mts#splitBill' \
  --test 'tests/bill.test.mts#splits a bill' --dry-run
poise inspect --json
```

[`link`](/guide/link) selects a paragraph by line. Remove `--dry-run` to write the ID and relationships. `inspect` resolves the graph without running tests.

## Check and read

| Command | Effect |
| --- | --- |
| `poise check` | Execute linked checks and journeys |
| `poise check --json` | Print structured results including `passed` |
| `poise check --save` | Save local evidence for one root |
| `poise show` | List documents |
| `poise show FILE.md --expand` | Read linked passages in context |
| `poise show --rule ID --last` | Include the last saved check |
| `poise show --rule ID --run FILE` | Include a trusted JSON result |
| `poise show --rule ID --markdown` | Render links for a review |

Use `--json` with `show` for structured output. `check` executes project code. The bundled rule verifier runs by default for a single root. Multi-root checks use the experimental Node runner by default.

## Compare revisions

```sh
poise reconcile . --base HEAD
poise reconcile . --base-dir ../previous
poise check --base HEAD
```

The first two commands compare the working directory with a Git commit or a directory. The last also runs checks. Use a trusted base commit available in your checkout. Comparing with `HEAD` checks local edits since the current commit.

## Connect screens

```sh
poise screens --journey share --platform web --json
poise screen receipt --name Receipt --parent bill
poise screen receipt --platform web --step open_message --cue opened
```

[`screen`](/concepts/journeys#link-another-screen) writes one declaration. Use [`--design URL`](/guide/designs) to attach a design to the screen. `screens` reads the tree. Combine `--screen`, `--journey`, `--rule`, `--feature` and `--platform` to narrow the visits.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Command completed successfully |
| `1` | Check failed or review required |
| `2` | Command error, such as invalid input or missing configuration |

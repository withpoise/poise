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
| `poise init --example chat` | Create the [Playwright chat example](/guide/chat-outcomes) with five linked outcomes |
| `poise init --example journeys` | Create Trips with two rules and two journeys |

Give an example a destination by appending a directory name. Use a fresh directory to avoid conflicts.

## Link and inspect

```sh
poise link docs/policy.md:3 --id rounding --code 'src/bill.mts#splitBill' \
  --test 'tests/bill.test.mts#splits a bill' --dry-run
poise inspect --json
```

[`link`](/guide/link) selects a paragraph by line. Remove `--dry-run` to write the ID and relationships. `inspect` resolves the graph without running tests.

In `next.1`, `poise outcomes JOURNEY --json` lists [candidate Playwright expressions](/guide/chat-outcomes#trace-one-assertion) without executing them. Each candidate includes the source, current line and column, fingerprint and whether it is unique within the test.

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

## Repair links after a test refactor

In a checkout with the original journeys and tests committed, run Poise from the project root.

```sh
poise reconcile
poise reconcile --apply
poise check --save
```

The first command previews assertion repairs against `HEAD`. Use `poise reconcile --outcomes --base REF` to select another commit or `poise reconcile --outcomes --base-dir PATH` for a trusted directory. Append `--json` for agent output. Existing `poise reconcile ROOT --base REF` and `poise reconcile ROOT --base-dir PATH` still compare all bindings read-only.

Poise compares the whole selected test and requires unique old and new expressions. An unchanged expression can move down the file. Some consistent local `const` renames and single-use locators extracted immediately above their assertion can also be matched. A shared `page.locator("literal")` can replace repeated uses in direct expectations within one block, including `.first()`, when the declaration immediately precedes the first use. Other test edits, including changed selectors, thresholds, timeouts, unsupported helpers and duplicate expressions, need review. The report can suggest a replacement for inspection. It never writes a suggestion.

`--apply` updates only the fingerprint strings in qualifying journey files. A journey with a review issue is skipped as a unit. Independent journeys can still be repaired. The command exits 1 for outstanding repairs or reviews, 2 for invalid input, and 0 when none remain. An already applied repair against the same base shows as `updated`.

Reconciliation does not execute tests, approve reviews or restore previous evidence. Its comparison covers the selected test body and journey definition. Changes to module-level constants, external fixtures, imported code or Playwright configuration can change behaviour without changing the selected test. Declare extra runner inputs to invalidate saved evidence when those files change. Rerun checks after repair and keep `poise check --base REF` for the wider review of changed bindings.

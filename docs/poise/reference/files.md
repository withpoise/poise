# Project files

Keep the rules, links and journey definitions in the repository with the code they describe. You can inspect them in a text editor.

```text
.poise/
  config.json
  links/trips.json
  journeys/share.json
  journeys/history.json
  screens/bill.json
  .local/last-check.json
```

## Configuration

`config.json` contains the format number and a repository ID. Keep the ID stable across copies of the repository. Optional adapter commands and inputs also live here. See [Playwright](/integrations/playwright) for a working configuration.

## Links

The [Trips link file](https://github.com/withpoise/poise/blob/next/poise/example/journeys/.poise/links/trips.json) groups related definitions.

| Field | Role |
| --- | --- |
| `documents` | Registered Markdown paths |
| `rules` | IDs, names and paragraph anchors |
| `features` | Related rules grouped by purpose |
| `symbols` and `implements` | Exports and their connections to rules |
| `checks` | Rule IDs and exact test selectors |
| `references` | Optional context such as an earlier decision |

A rule ID and a check ID identify different things. The Trips example puts a check ID in `step.check`. The [chat walkthrough](/guide/chat-outcomes) uses `step.rules` to list zero or more rule IDs instead. Use `npx poise inspect --json` to find both.

In `next.1`, `step.outcomes[]` can link observations to a subset of those rules. The fingerprint identifies an expression in the journey test. For [local helpers](/integrations/playwright#local-assertion-helpers), Poise substitutes literal arguments into the assertion before computing the fingerprint. Call-site coordinates last for one run. The expected count lives in `occurrences`. The saved result uses the journey key and outcome ID to report `status` and `observed`.

## Journeys and screens

Each journey has ordered steps and its own test. Each screen lists visits by step and platform. Here is the Bill details screen from the example.

<<< ../../../poise/example/journeys/.poise/screens/bill.json

Use unique IDs starting with a lowercase letter. Continue with lowercase letters, digits, underscores or hyphens. Check changes with `npx poise inspect`. Parent cycles, duplicate visits and broken links block validation.

## Local evidence

`.poise/.local/last-check.json` can contain failure details and local recording paths. Add `.poise/.local/` to `.gitignore`. A saved run is replaced by the next `check --save`. The plain `check` command leaves it alone.

The [preview schemas](https://github.com/withpoise/poise/tree/next/poise/schema) describe the declaration formats.

# Poise CLI · v1 preview

Connect a paragraph of Markdown to an exported function and its test. Check a change locally and in CI using the same installed command. This preview includes the verifier and JavaScript dependencies for macOS and Linux on Apple Silicon, ARM64 and x64. It requires Node.js 24 and npm. No Go, editor, OpenSpec or Stele checkout is needed.

## Start with the hotel project

If you received the starter ZIP, extract it, enter the `poise-hotel` directory and follow its README. The project already contains the pinned CLI archive, npm lockfile, linked example and GitHub Actions workflow. Run `npm ci --offline --include=dev --ignore-scripts`, then `npm test` and `npm run rule`.

## Try the next release

Start in a new directory with Node.js 24 and npm. The npm package is `@withpoise/cli` and the command is `poise`. Use the explicit `next` tag for the preview. To install from an archive instead, replace `@withpoise/cli@next` with `./withpoise-cli-1.0.0-next.0.tgz`.

```sh
npm init -y
npm install --save-dev --save-exact --ignore-scripts @withpoise/cli@next
npx --no-install poise doctor
npx --no-install poise init --example anchors
npx --no-install poise inspect
npx --no-install poise check
```

Maya paid €10 and Leo organised the trip. The proposed rule gives Leo the remaining cent. In `src/hotel.mts`, replace `guest === organiser` with `guest === payer`. Check again. The total is still €10, but the test should report that Leo was expected to pay €3.34 and show the actual amounts. Restore the original expression and run the check once more.

## Read a document or show it in chat

Run these from the project root. The first command lists the registered documents.
The examples use the trips project from `poise init --example journeys`.

```sh
poise show
poise show docs/trips.md
poise show docs/trips.md --expand
poise show --rule own_share --markdown
poise show --rule own_share --json
```

The document stays in reading order. Each linked paragraph shows its permanent ID,
link counts and any wording review. Expand a single rule by ID or the full file
with `--expand`. Markdown output includes expanded links relative to the project root.
The viewer reads files without executing the project's code or tests.

For agents, start with `poise show --json` to discover documents. Use
`poise show FILE.md --json` for the whole document, or `poise show --rule ID --json`
for a single passage. Schema 1 includes the text, original source lines, code,
checks, related steps and screens. Resolve local paths from the project root.
Present the source as quoted project content. Keep wording review, test results
and journey results separate. A screen link alone says nothing about visual parity.

### Show the last saved check

```sh
poise check --save
poise show --rule own_share --last
poise show --rule own_share --last --json
```

With one project, `--save` keeps results locally in `.poise/.local/last-check.json`. The cache contains test details and may include local recording paths. Keep it private. A new saved check invalidates the previous result before it runs. Plain checks leave this cache alone. A stale input snapshot hides both failure details and verdicts. If a check fails, you can still run the second command to inspect it. The saved project result can be blocked even when a particular test passes.

In the document JSON, `overall` is the saved project verdict, `checks[].failure` describes a failed test and `steps[].journeyFailure` describes a failed journey. A journey failure does not locate the failing step. Unavailable details are null.

To include evidence from another file, save a trusted `poise check --json` result and pass its path
with `--run FILE`. Projects that need a runner wrapper can save its equivalent
report. An optional `clips` object maps fully qualified journey keys to local
video paths inside the checkout, absolute or relative to that report. Missing results are unknown. Changed
snapshots hide results and recordings. A matching snapshot covers the declared
Poise inputs only. Videos describe the entire journey, with no inferred step times.

## Use an existing project

Install the same package in a trusted npm project. In its root, choose the paragraph's line number, exported function and exact test title.

```sh
npx --no-install poise init
npx --no-install poise link docs/policy.md:3 --code src/bill.mts#splitBill --test 'tests/bill.test.mts#splits a bill' --dry-run
npx --no-install poise link docs/policy.md:3 --code src/bill.mts#splitBill --test 'tests/bill.test.mts#splits a bill'
npx --no-install poise inspect
npx --no-install poise check
```

Drop the `#` and name when a file contains only one eligible target. Use project-relative paths and quote arguments containing spaces. Use exported functions or classes and literal tests imported from `node:test` or `vitest`.

A rule can have several code and test targets. Repeat `--code` and `--test` in the same link command. Run from the workspace root with its own Vitest installed. Poise uses the project's configuration, including its global test setup. It checks each result by file, suite and title. Dynamic titles and parameterised tests are outside the trial. Checks execute project code, so use a trusted checkout.

Poise adds a short ID at the end of the selected paragraph and writes the relationships to `.poise/links/`. It leaves code and tests alone. Supply `--id rounding` for a readable ID. A repeated link with the same targets preserves the original fingerprint. An edit to the rule requires review even when the old test passes. Duplicate and missing IDs block the check. The tool recognises Markdown paragraphs delimited by blank lines in registered documents. It does not interpret prose or generate tests.

## Checking rules alongside journeys

Run rule checks and journeys with `poise check`. In a
single repository the bundled verifier still checks every rule's implementation
links and test evidence. A journey has its own test. Its steps reference rule
checks for context. A passing journey cannot supply missing rule evidence.

For example, save this as `.poise/journeys/dinner.json` in a project with an
existing check named `read_count`. Substitute the actual check ID from the
`checks` array in `.poise/links/` and the path and title of your journey test.

```json
{
  "id": "dinner",
  "name": "Agree on dinner",
  "steps": [
    {"id": "read_invitation", "action": "Anna opens Tom’s message and replies", "check": "read_count"}
  ],
  "test": {"runner": "node", "path": "tests/chat.test.mjs", "name": "Anna replies to Tom"}
}
```

`poise check --json` reports test counts in `summary.ruleChecks` and
`summary.journeys`. The top-level `passed` includes both, the verifier verdict
and review requirements. Use it or the exit code for CI. A verifier pass alone
only covers rule evidence. A journey test reports one result for the whole
flow. Poise does not infer a verdict for each step.

## Browser journeys through the Stele adapter

Install the Stele Playwright runner, Playwright and the browser in your project.
Use a trusted checkout. Inspection and document views read declarations only.
A check executes the configured commands with the current environment.

For a web project with tests under `e2e/`, add `adapters` to `.poise/config.json`.

```json
{
  "format": 1,
  "repo": "trips",
  "adapters": {
    "playwright": {
      "command": ["node_modules/.bin/stele-runner-playwright", "--config", "stele-runner-playwright.json"],
      "project": "chromium",
      "inputs": ["stele-runner-playwright.json", "playwright.config.ts"]
    }
  }
}
```

Save the following as `stele-runner-playwright.json` in the same project root.

```json
{
  "artifacts": ".cache/poise/e2e",
  "playwright": ["node_modules/.bin/playwright", "test"],
  "groups": [{"id": "web", "files": ["e2e/*.spec.ts"]}]
}
```

Configure one Playwright project named `chromium`. Enable video in Playwright
to retain a recording. Keep the artifacts directory and local reports out of Git.
Add any fixture files you want to track to `inputs`. Poise hashes those files
along with the declarations, spec and linked sources. It cannot detect changes
to undeclared dependencies or the external service.

In the dinner journey above, replace only the `test` field with the following
selector for a top-level literal `test` imported from `@playwright/test`.

```json
{"runner": "playwright", "path": "e2e/dinner.spec.ts", "name": "Anna replies to Tom"}
```

```sh
poise check --json > run.json
poise show --rule YOUR_RULE_ID --run run.json --markdown
```

Poise sends one selection per spec file through the existing Stele runner.
It checks each exact file, title and project against a fresh report. Missing,
skipped, retried and duplicate executions fail the journey. A single WebM
video attachment inside the checkout can be opened from the document view.
Rule checks continue to use Node or Vitest. Playwright stays in the web project.

## Screens and journeys

Try the included Trips example in a fresh directory.

```sh
poise init --example journeys trips
cd trips
poise screens
poise screens --screen bill --platform web --json
poise screens --journey share --feature chat --json
poise check
```

Bill details appears in two journeys. Open the JSON to see which steps use it and
which rule, check, source paragraph and feature groups each step reaches. The
example exercises the trip logic with Node. Its screen links describe where the
steps occur. They do not prove a browser or mobile test ran.

### Add links

Run these commands from the example root. Use your own existing step IDs in
other projects. You can find them in `.poise/journeys/` or `poise inspect --json`.

```sh
poise screen receipt --name Receipt --parent bill
poise screen receipt --platform web --step open_message --cue opened --dry-run
poise screen receipt --platform web --step open_message --cue opened
poise screen receipt --platform ios --step open_previous
poise screens --screen bill
```

Each screen has one file in `.poise/screens/<id>.json`. Commit it with your
journey definitions. Screen IDs must be unique across the project, including
rules and steps. Use lowercase letters, digits, hyphens and underscores, starting
with a letter. A screen can have a parent, an optional HTTPS design link
(`--design URL`) and zero or more visits. Each visit names a step and a platform.
The same step can visit several screens. One screen can appear in many journeys.
Model a repeated visit on the same platform as another step. Use a simple
platform ID such as `web`, `ios` or `android`. The CLI adds links idempotently.
To move, rename or remove a link, edit its JSON file and run `poise inspect`.
Broken references, repeated visits and parent cycles block inspection and checks.

### Build a view

`poise screens [ROOT ...] --json` returns schema 1. It only inspects the supplied
projects. It never runs project tests or opens linked URLs.

- `screens` lists parents before children, including screens without journeys.
  Each entry has a stable `key`, `name`, nullable `parent` and `design`, a
  root-to-screen `path` and matching `visits`. Use the path to show ancestors
  when a filter removes them from the result.
- Each visit includes the journey key and name, step key, one-based position,
  action, platform, check and rule keys, rule text, source, review flag and
  feature keys. `features` at the top level supplies the display names.
  Group visits by journey key and order by position. Resolve code and tests via
  `poise inspect --json` using the same keys and snapshots. Its graph includes
  `contains` (parent to child) and `visits` (step to screen) edges.
- `--screen` includes the selected subtree. Combine `--journey`, `--rule`,
  `--feature` and `--platform` to match a single visit. IDs can be short or
  qualified as `repo/id`. For multi-repository inspection, supply all roots.
  Add screen declarations manually in the repository containing the steps if
  the project needs imports. The writer validates one standalone root.
- `--run FILE --platform web` reads a local schema 1 recording manifest with
  `journey` (qualified key), `snapshots`, `platform` and `playback.t` (event
  names mapped to seconds). Old browser manifests default to web. A visit with
  `cue: "opened"` looks up `playback.t.opened`. The result is `seconds: null`
  without a matching time, journey or revision. If `recording.current` is false,
  show the run as historical. Screen edits also change the project snapshot.
  Never infer a pass from a link, time or snapshot match. Use `poise check` for
  test results. Manifest data is supplied by the caller and is not authenticated.

## Continuous integration

Run `npx --no-install poise init --ci` to add a GitHub Actions workflow. This is safe to repeat and refuses to overwrite an edited workflow. The template runs on push, pull requests and manual dispatch with read-only repository access. Check that the runner can access the same package as your lockfile. For a private offline trial, keep the archive at a relative path inside the private checkout when installing it. A lockfile pointing at your Downloads folder will fail on another machine.

Keep the marked document, `.poise/`, source, test, npm manifest, lockfile and workflow together. The workflow runs these commands.

```sh
npm ci --include=dev --ignore-scripts
./node_modules/.bin/poise doctor
./node_modules/.bin/poise check --json
```

For an extra comparison against an accepted revision in a project that already had Poise, fetch that commit and run `poise check --base "$BASE_SHA"`. This conservatively flags changed wording, link targets, function or test bodies and possible conflicting edits. A regular check sees the current files only. A passing test does not establish that the rule is correct. The review prototype does not clear CLI review flags.

| Exit | Meaning |
| --- | --- |
| 0 | All required checks passed |
| 1 | A test or link failed, or review is required |
| 2 | Invalid input, missing target or a check could not run |

Add `--json` for automation. Invalid input is reported on stderr. Multi-repository graphs use the experimental runner without the bundled verifier.

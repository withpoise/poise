# Poise CLI · v1 preview

Connect a paragraph of Markdown to an exported function and its test. Check a change locally and in CI using the same installed command. This preview includes the verifier and JavaScript dependencies for macOS and Linux on Apple Silicon, ARM64 and x64. It requires Node.js 24 and npm. No Go, editor, OpenSpec or Stele checkout is needed.

## First rule in an existing project

Use Node 24 and npm. Put the candidate archive in your project root. This example assumes a Markdown rule on line 3, an exported TypeScript function and a named Node test. Substitute your own paths and names. Start without a `.poise` directory.

```sh
npm install --save-dev --save-exact --ignore-scripts ./withpoise-cli-1.0.0-next.2.tgz
bin=./node_modules/.bin/poise
"$bin" doctor
"$bin" init --ci
"$bin" link docs/policy.md:3 --id rounding --code lib/bill.mts#splitBill --test 'test/bill.test.mts#the organiser pays the cent' --dry-run
"$bin" link docs/policy.md:3 --id rounding --code lib/bill.mts#splitBill --test 'test/bill.test.mts#the organiser pays the cent'
"$bin" check --full --save
"$bin" show docs/policy.md --expand --last
```

Use the same unique ID in both commands to keep the preview and saved link identical. Verify that only the paragraph marker and the external link file were added by `link`. In a disposable checkout, change the function so the payer gets the extra cent. Leave the rule and test alone. Repeat the last two commands. Expect exit 1 from the check and a failure beside the rule. Restore the function and repeat until the check passes.

The generated workflow runs a full check. Commit the lockfile, definitions and workflow with the project. If the lockfile uses a local archive, CI also needs that archive at the same relative path. Keep `.poise/.local` private.

## Upgrade from the previous previews

For projects created with npm `next.0` or the GitHub `next.1` archive, replace the dependency using the install command above. Keep your Markdown and `.poise` definitions. Skip initialization and linking.

```sh
./node_modules/.bin/poise doctor
./node_modules/.bin/poise check --affected --dry-run
./node_modules/.bin/poise check --full --save
./node_modules/.bin/poise check --affected --dry-run
```

An older saved result can still be displayed by `show --last` when its inputs match. The Go engine needs a fresh baseline before it can skip work. Expect the first preview to select every check and journey. After a successful full run, unchanged results should appear under reuse. Selective execution and Swift and Kotlin assertion discovery are experimental. Keep full verification in CI.

## Everyday workflow in the local next.2 package

Use the development tarball. The public npm tags may still refer to an older preview. In an empty directory with the CLI installed, try a change to an existing rule.

```sh
poise init --example journeys
poise show trips
poise change "Hotel rounding" --rule rounding --text "The trip organiser pays the extra cent."
poise check
poise review
poise approve
```

In an existing project, run `poise init` and use `poise link` to register the first rule. The shorthand edits existing inline rules. In a terminal, `poise change "Hotel rounding"` prompts for the rule and its wording. For an edit already made in Markdown, add `--base HEAD` to capture changed paragraphs. In noninteractive mode a title alone uses HEAD. A title generates a lowercase ID such as `hotel-rounding`. Overlaps stay open for resolution.

A check from the project root saves evidence automatically when the changes directory exists. A changed rule with passing tests may still return exit 1 for review. Read the actual assertions and recordings before accepting new intent. Use `--affected` explicitly to reuse local passes during development. Use `--full` before approval and in CI.

The npm launcher starts the [native Go CLI](NATIVE.md). Go handles command parsing, output, graph resolution, reconciliation, evidence selection, checks, changes and signed review. The npm package adds JavaScript and TypeScript syntax discovery, JSON Schema validation, framework runners and an independent Go verifier. To use a Go test project without Node, follow the standalone build instructions.

With one open change, `poise review` picks it and reads the last saved run if available. Use `poise review ID` to disambiguate. Agents can render `poise review --watch --json` without signing privileges.

Approval needs the external reviewer policy described below and an eligible reviewer in a terminal. Supply `--key /absolute/path` or configure `POISE_REVIEW_KEY` outside the project. The shorthand shows the exact wording and revision before confirmation. It then verifies the decision with a fresh full check and prepares the local baseline. If verification fails, the decision remains recorded and the baseline stays unchanged. After repair, repeat approval. A current decision can be retried without signing it twice. The explicit `approve ID --revision DIGEST --key PATH` command still records only the decision for low-level clients.

By default the result is **pending merge**. Commit the reviewed implementation, proposal, receipt and updated links together through your normal protected workflow. Run `poise check --archive-base "$TRUSTED_BASE" --full` on the combined checkout in protected CI. Use `poise review hotel-rounding --merged-in origin/main` after refreshing that ref. It reports whether the proposal and receipts are present in that tree. It cannot certify branch protection or CI status.

For an optional handoff, set `POISE_INTEGRATION` to an absolute, trusted executable outside the repository. It receives JSON on stdin with schema 1, change ID, revision, signed decision digest, baseline file paths and project snapshots. Exit 0 acknowledges submission. The receiver must independently validate the candidate, authorization and CI before doing any integration. The CLI itself never pushes or merges. A failed submission leaves the prepared files local.

## For coding agents

Run `poise adapter guide --json` before writing a runner. It works offline without a Poise project. The installed CLI returns a request example, the actual result schema, instructions and available examples. Use `poise adapter guide android --json` or `poise adapter guide e2e --json` for example source in `example.source`. Read the project's existing test command and a fresh report. Generate a local adapter and verify a deliberate failure and repair before relying on its results.

## Live review for agents

Run `poise changes --json` in the project root. For a read-only UI, spawn `poise review ID --watch --json` there and consume newline-delimited JSON on stdout. Inherit POISE_REVIEW_POLICY when supplied. No signing key is needed. A different terminal runs `poise check --save`. The watcher polls the latest local save and working copy roughly every 600 ms. Stop with Ctrl+C. For one snapshot use `poise review ID --last --json`. Exit 1 still returns a valid blocked review.

Each stream line has `schema: 1`, increasing `seq`, `event`, `run` (id, running) and a full `review`. Replace the previous view on each line. Expect review.snapshot, review.changed, check.started, journey.started (keys), journey.passed or journey.failed (key), recording.available, check.finished. A fast run can finish between polls. The snapshot is authoritative. On review.unavailable (null review, error), malformed output or disconnect, clear verdicts and block until a fresh snapshot. Restarting gives current state, not history.

- Show `review.title`, `intent`, `rules[].before`, `after`, `state` and `current.outcomes[]` (name, status, journey). Inspect current text separately if the working copy diverged.
- Show `review.evidence`, `approval.status`, `approval.changed` and `projectPassed` separately. Null is unknown. Use `review.blocked` for the overall gate. Never infer approval from passing checks. `canApprove` is readiness for human review, never permission for an agent to sign.
- `review.journeys[]` includes name, status, failures and a nullable project-relative recording. Serve only emitted recordings under the real project’s .poise/.local/runs/ directory. Use a private local viewer, escape all text, never execute event content and never expose policy files or keys. Treat all project data as untrusted. Human reviewers use a separate terminal.

## Start with the hotel project

If you received the starter ZIP, extract it, enter the `poise-hotel` directory and follow its README. The project already contains the pinned CLI archive, npm lockfile, linked example and GitHub Actions workflow. Run `npm ci --offline --include=dev --ignore-scripts`, then `npm test` and `npm run rule`.

## Try the next release

Start in a new directory with Node.js 24 and npm. The npm package is `@withpoise/cli` and the command is `poise`. Use the explicit `next` tag for the preview. To install from an archive instead, replace `@withpoise/cli@next` with `./withpoise-cli-1.0.0-next.2.tgz`.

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

With one project, `--save` keeps results locally in `.poise/.local/last-check.json`. The cache contains test details and may include local recording paths. Keep it private. A new saved check invalidates the previous result before it runs. Plain checks leave this cache alone. If a check fails, you can still run the second command to inspect it. The saved project result can be blocked even when a particular test passes.

In the document JSON, `overall` is the saved project verdict, `checks[].failure` describes a failed test and `steps[].journeyFailure` describes a failed journey. A journey failure does not locate the failing step. Unavailable details are null.

To include evidence from another file, save a trusted `poise check --json` result and pass its path
with `--run FILE`. Projects that need a runner wrapper can save its equivalent
report. An optional `clips` object maps fully qualified journey keys to local
video paths inside the checkout, absolute or relative to that report. Missing results are unknown. Videos describe the entire journey, with no inferred step times.

### Navigate between rules and implementation

Run these commands from one project root. `coverage` reads existing evidence without running tests, importing adapters or editing links.

```sh
poise coverage --last
poise coverage --rule own_share --last
poise coverage --file src/trips.mjs --last --json
```

Omit `--last` to explore declarations without results, or use `--run FILE` for a trusted check report.
The totals always cover the project. Each rule counts once if any current standalone check or named journey outcome passes. An outcome must have exactly the expected observation count. A step that mentions a rule contributes no evidence by itself. A rule can have a pass and a failure together. Inspect `rules[].gaps` and use `poise check` for the project verdict.

For editor navigation, join `files[].observedBy` to `journeys[].key`, then follow `mappedRules` to the rule's Markdown path and line. In reverse, follow `rules[].outcomes[].journey` to the journey's test and files. `declaredRules` and `rules[].declared` are explicit links. Runtime paths are candidates observed during the entire journey, including shared setup and failed attempts. A candidate does not prove which function implemented a rule.

Only runners with runtime coverage enabled supply file hits. The denominator counts regular files inside the configured roots, including any uninstrumented files there. `not observed` means no hit in the available complete reports for that path. Missing or stale measurements leave it `unknown`. `outside scope` means the path is absent from the inventory. Keep roots narrow. This report does not measure line coverage or grant review approval.

### Moving rules and links

`show --last` and `show --run` report `evidenceMatch: "exact"` for matching file snapshots. If those differ, Poise compares the run's versioned `evidenceKey` against the current project. A match (`"equivalent"`) keeps saved passes, failures and clips visible after moving a paragraph with its ID between registered files, regrouping features or splitting, merging and renaming linkage files. Keep the original key with the run. Older reports require an exact snapshot match.

The key covers Markdown prose including markers, rule IDs and anchors, implementation and test bindings, journey steps in order, outcome mappings, screens, adapter configuration and the contents and paths of declared executable inputs. Headings and paragraph positions are organisational. Put conditions inside the rule. A document also declared as a runner input still counts as a literal file.

### Changing one rule

In a single project without imports, a run also saves `evidenceKeys`. When the project key changes, `show` compares the dependencies of each check, journey and observation for each rule. For example, changing who pays the extra cent leaves a reader's separate check intact. A journey covering both rules needs another run. Its saved recording and verdict are hidden, while the observation about the reader can still be shown.

With `evidenceMatch: "scoped"`, `overall` is null. The requested view reports `evidence` as `matching`, `partial` or `stale`. Check `checks[].stale`, `steps[].journeyStale` and `steps[].outcomes[].stale` independently. Stale items lose their result, counts and failure details. A retained failure is still a failure. A saved result never grants approval.

Poise tracks whole linked source and test files. All consumers of a changed file or runner input may need another run. Changes to unlinked prose or references conservatively invalidate the project. Undeclared dependencies and remote state are outside this comparison. Reports without scoped keys and projects with imports require a matching project snapshot or evidence key.

Plain `poise check` runs the full suite. Import pins and checks for edits during execution still use exact snapshots. A saved verdict describes the original run. Repeat `check --base REF` for current review status.

### Run only affected tests (experimental)

Start in one trusted local project without imports. Save a full run, edit a rule and preview the selection before executing it.

```sh
poise check --save
# Edit one rule, keeping its ID.
poise check --affected --dry-run --json
poise check --affected --save --json
```

The preview only inspects files. It leaves the saved run alone. The affected check runs new or changed tests, missing results, failed attempts and journeys with incomplete observations. A changed rule selects every linked journey as a whole. Multiple links to the same test are refreshed together. Individual adapters may run a wider suite internally.

Only complete passes with matching dependency keys are reusable. The first run after upgrading from the old planner, changing the adapter or losing the local baseline runs everything. Use `--save` to keep the combined results. A check from the project root also saves automatically when `.poise/changes` exists. The CLI repeats verification and wording review even when no test needs to run. Add `--base REF` on execution to repeat the Git comparison.

In JSON, `selection.run` and `selection.reuse` list qualified IDs. The preview has no verdict. In an executed report, `summary` covers the combined evidence and `runs[].reusedFrom` identifies the original saved attempt for each reused result. Use `show --last` to see which check and journey results came from prior runs.

The local cache is trusted input. Use a full check for untrusted checkouts, release validation, changes to undeclared dependencies or changes in external services. Do not restore an untrusted cache in CI.

### Runtime coverage

The next.2 development build accepts optional file coverage from journey adapters. Configure `coverage: {"roots":["src"]}` on the adapter and implement collection before saving a full baseline. See `poise adapter guide --json` for the request, result and Playwright helpers. No source annotations are required.

Poise hashes regular files under those roots and records which ones ran in each journey. A changed observed file adds its journeys to `selection.run`. See `selection.coverage.affected` for the paths. A new or changed file with no observed owner triggers a full run, as does a missing or incompatible coverage baseline. See `selection.coverage.fallback` for the reason. Declared inputs still apply. Use narrow source folders and keep generated output elsewhere.

Coverage from a journey describes that attempt only. It cannot prove a rule, establish that a file is unused, or detect changes outside configured roots and declared inputs. Keep the full suite as your CI gate.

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
links and test evidence. A journey has its own test. Each step can reference
several relevant rules, one rule, or none. Use an array of rule IDs in
`rules`, including `[]` for navigation. Existing steps with one `check`
keep working. Choose one of these two forms per step.

In a single repository, one Playwright journey can supply the only test
evidence for several rules. Name each observation in `step.outcomes` and
list the rules it demonstrates in `outcome.rules`. A step reference or
the overall journey result alone cannot satisfy a rule. Any separate
checks you keep must still pass. Poise counts one observation once, even
when it supports several rules.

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

### Link an outcome to rules

Run `poise init --example chat` in a fresh project. Install `@playwright/test@1.63.0` and run `npx playwright install chromium` before `poise check --save`. This example runs directly with Playwright.

See the [runnable chat journey walkthrough](example/chat/README.md). The example includes the [journey file](example/chat/.poise/journeys/read_history.json), [rule links](example/chat/.poise/links/chat.json) and [browser test](example/chat/e2e/chat.spec.mjs).

In `next.1` a reviewer can see “The reply appears in the thread”
and the result beside it. Keep browser expectations in the original Playwright
test. Use direct Playwright or a runner supporting the companion reporter.
The 0.1.3 runner release only accepts the standard JSON reporter.

For an agent, run `poise outcomes dinner --json` in the project root. This
reads the selected test without running it. Choose a unique expression after
reviewing what it checks. Copy its fingerprint into the step's outcome.
Replace the placeholder below with the returned value and use actual rule IDs.

```json
{
  "id": "read_invitation",
  "action": "Anna opens the invitation and replies",
  "rules": ["unread", "reply"],
  "outcomes": [{
    "id": "reply_visible",
    "name": "The reply appears in the thread.",
    "rules": ["reply"],
    "fingerprint": "<fingerprint from discovery>",
    "occurrences": 1
  }]
}
```

The unread rule is relevant to the action. Only the reply rule receives this
observation. If one observation supports multiple rules, list them together
on that outcome. Use a single mapping per expression within a journey.
Run `poise check --save` and `poise show --rule reply --last`.

- A declared outcome requires exactly the expected number of observations.
  Two executions in a loop do not establish which devices ran. For platform
  evidence use separate projects and tests.
- A failed outcome, a missing or extra execution, or a link needing review
  blocks the check. Earlier completed outcomes keep their own results if
  the test later fails. Existing standalone checks remain independent.
- Read `summary.outcomes` for the count, `runs[].outcomes` for individual results
  and `steps[].outcomes` in the rule view for the relevant subset. Inspect
  the graph JSON for current source locations and reasons for review.
- Discovery supports direct `expect(value).matcher(...)` calls and simple local
  helpers in the selected top-level test. See Local assertion helpers below.
- A fingerprint tracks the expression across whitespace and line movement.
  A changed or duplicate expression requires review. Its meaning can still
  change when setup or surrounding code changes. Use `--base` to review
  edits to the test body and any removed or reassigned outcome.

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

### Link a Figma frame or Paper artboard

Copy the HTTPS link to the intended frame. In the Trips project, replace the
example below with the copied URL. Quote the full link to keep its query and fragment.

```sh
poise screen bill --design 'https://www.figma.com/design/EXAMPLE/Trip?node-id=12-34' --dry-run
poise screen bill --design 'https://www.figma.com/design/EXAMPLE/Trip?node-id=12-34'
poise screens --rule own_share
poise show --rule own_share --last --markdown
```

A Paper link such as `https://app.paper.design/file/EXAMPLE/p-1` works in
the same field. Store one link per screen and reuse it across steps. Check
who can see the URL before committing. Poise displays the design next to the
step and any current recording. It does not fetch private files or judge
visual parity. After editing a link, rerun `poise check --save` to refresh
saved evidence.

### Build a view

`poise screens [ROOT ...] --json` returns schema 1. It only inspects the supplied
projects. It never runs project tests or opens linked URLs.

- `screens` lists parents before children, including screens without journeys.
  Each entry has a stable `key`, `name`, nullable `parent` and `design`, a
  root-to-screen `path` and matching `visits`. Use the path to show ancestors
  when a filter removes them from the result.
- Each visit includes the journey key and name, step key, one-based position,
  action, platform, rule keys in `rules`, review flag and feature keys. A
  single rule also has `rule`, `text` and `source`. Legacy steps retain `check`. `features` at the top level supplies the display names.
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
  names mapped to seconds). Copy both `evidenceKey` and `evidenceKeys` from the original run to preserve cues across file moves and unrelated rule edits. Old browser manifests default to web. A visit with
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

## Polling and repeated checks

Direct `expect.poll` calls are discoverable in next.2. If the same direct assertion checks the same rule at three distinct locations, opt in with `"sourceCount": 3, "occurrences": 3` on one outcome. Each location must run exactly once. A missing call stays incomplete even if a different location runs twice. For loops over one expression, set only `occurrences`. Use `poise adapter guide --json` for the full procedure.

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

Identical expanded expectations at several call sites remain ambiguous. Dynamic arguments, imported helpers, multiple statements, nested call chains and polling inside helpers are unsupported. Use `poise reconcile` against a trusted baseline to review changed context, including reordered calls. A repair never counts as a successful execution.

## Open changes

The local `next.2` build tracks proposed edits to existing rules with inline IDs in a single project. Start in the `journeys` example. The two proposals below leave the document and its saved results alone.

```sh
poise change open payer --title "Payer covers rounding" \
  --rule rounding --text "The payer covers any extra cent."
poise change open host --title "Host covers rounding" \
  --rule rounding --text "The host covers any extra cent."
poise changes
poise change payer
poise changes --check
```

The last command exits 1 because both changes propose different wording for the same stable rule. This is a potential conflict. Poise cannot infer whether the intentions are compatible. Identical edits appear together without blocking. Separate rules with contradictory meanings require human review.

Give both proposals to a reviewer. Once the intended behaviour is clear, write the chosen text explicitly.

```sh
poise change resolve payer host --as combined --title "Agree on rounding" \
  --rule rounding --text "The host covers any extra cent when the payer splits the bill."
poise changes --all --check
poise change apply combined --dry-run
poise change apply combined
poise check --save
poise review combined --last
```

The last two commands can still exit 1 when existing tests pass. Applying a change edits the Markdown, preserves each ID and leaves the accepted wording hash untouched. Reread the affected assertions and verify the combined checkout in CI. `review` is read-only. See [Signed change reviews](#signed-change-reviews) for the opt-in gate.

- Use `--intent "reason"` on open or resolve. Repeat `--rule ID --text "paragraph"` for multiple rules. Keep proposed text free of markers.
- If the document is already edited, `poise change open my-edit --title "My edit" --base HEAD` compares existing rules with a trusted Git revision and captures changed wording. The baseline must already contain the Poise project. Added or removed rules, external paragraph anchors and code-only changes are outside this preview.
- Resolve two changes with the same starting text. Supply one decision for every divergent shared rule. Other edits carry forward. If one parent's edits are already in your document, preview `poise change apply combined --from payer --dry-run`. Only the exact named parent's wording or the original can be replaced. Unrelated edits block application.
- Use `poise change close ID --reason "Withdrawn"` to close an open proposal. This leaves any applied Markdown in place. Closing a resolution keeps its parents superseded.
- Store one declaration per change under `.poise/changes/` in Git. Keep the original declarations with their resolution. Parent digests protect against accidentally reusing an outdated resolution. Only changes present together in this checkout can overlap. Compare branches on a combined checkout.
- `poise changes --check` is an optional additional CI check for divergent proposals, missing rules and baseline drift. It does not execute tests. Keep the full `poise check` gate. Invalid declarations or unsafe operations exit 2.
- Add `--json` to any command. `change ID`, `changes` and `review ID` accept `--last` or `--run FILE` for trusted evidence. Each rule's `current` describes the working copy. A proposal remains untested until its wording is applied. `review ID` exits 1 for an unresolved, closed, superseded or unverified change. Its revision identifies the proposal and inspected project inputs, not an approval.

## Add a journey runner (next.2 preview)

Start in your project root with `poise init`. The two templates below use the same local module interface as custom runners. Choose the runner you need. Use `--rule ID` to relate a journey to an existing rule. A related rule still needs a check or an explicit observation.

```sh
poise adapter add cypress
poise journey add bill_web --runner cypress --test "cypress/e2e/bill.cy.js#splits the bill" --suite Billing
poise check --save
```

Cypress must already be installed in the project. It executes the **entire spec**. Use a dedicated spec to isolate a journey. Repeat `--suite` for nested titles. A failed spec, missing match, retry or skipped selection cannot pass.

```sh
poise adapter add xcuitest --scheme Demo --destination "platform=iOS Simulator,name=iPhone 17e"
poise journey add bill_ios --runner xcuitest --test "DemoUITests/BillTests.swift#DemoUITests/BillTests/testSplit"
poise check --save
```

Use a simulator installed on your Mac. Xcode runs the selected method with `-only-testing`. The runner reads the actual test case in the result bundle. A video link appears when Xcode retains one recording.

`poise adapter create myrunner` registers an editable `.poise/adapters/myrunner.mjs`. Export one default function taking `{version,test,options,artifacts}`. Return `{status:'passed'}` or `{status:'failed',detail:'...'}` for the exact selection. Throw on infrastructure errors or ambiguous matches. Optional fields are a local `recording` path and an `observations` array of `{name,status}` entries. Use `poise adapter add myrunner --from ./runner.mjs` to copy a shared module. Declare additional input files with repeated `--input FILE`. Pass settings with `--option KEY=VALUE`. Only run checks in trusted projects. Extensions execute as the current user.

## Signed change reviews

Experimental, single project. A reviewer can approve an applied change or request edits. Review the rule diff and the assertions behind the results. Only use a trusted installation with a trusted checkout. Keep private keys off machines that run untrusted code.

1. An administrator supplies a trusted, external JSON policy. Set `POISE_REVIEW_POLICY` to its absolute path on both the reviewer machine and the verifier. Use your project’s repo ID and a unique Ed25519 SPKI public PEM per reviewer. The private key is a separate, reviewer-only PKCS#8 PEM file outside the repository. Never give it to the agent, adapter or CI.
2. Use `mode: "peer"` with a trusted author per change. The author cannot sign their own change. In `mode: "self"` any listed reviewer may sign, including the author. A missing author blocks signing in peer mode.
3. Run a full saved check. It can exit 1 for wording review. Inspect the results and copy the complete revision shown. In a separate interactive terminal the reviewer reads the diff and types the requested confirmation. Never automate the confirmation.
4. Commit the numbered decision records under `.poise/decisions/<id>/` alongside the proposal. Recheck the combined checkout with the same trusted policy and required change ID.

```json
{
  "version": 1,
  "repo": "trips",
  "mode": "peer",
  "authors": { "rounding-update": "alex" },
  "reviewers": { "sam": "<public PEM with escaped newlines>" }
}
```

```sh
export POISE_REVIEW_POLICY=/absolute/trusted/policy.json
poise check --save
poise review rounding-update --last
# Choose one action after inspecting the revision.
poise approve rounding-update --revision "$REVISION" --key /absolute/private/reviewer.pem
poise request-changes rounding-update --revision "$REVISION" --key /absolute/private/reviewer.pem --reason "Cover a zero remainder"
# After approval
poise check --require-review rounding-update --save
```

The revision covers the proposal, wording, linked tests, observations, journey definitions, declared implementation, observed files and reviewer policy. Moving a marked paragraph unchanged can preserve the decision. A new retry limit, edited test or changed observed code reopens it. Shared journey inputs can reopen multiple reviews. Undeclared, unobserved dependencies are outside this guarantee. Restoring identical inputs can restore the decision. A failed rerun blocks verification independently. An overlap, missing evidence or stale input blocks approval. A second decision supersedes the first and links to it by digest.

Plain `check` keeps its existing wording review. A full `check --require-review ID` validates that decision against fresh evidence and clears only those rule reviews. Repeat the flag for multiple IDs. Keep the required IDs, trusted policy and verifier outside contributor control. A separate `--base` comparison can still block. Selective runs cannot satisfy this option. Approval does not merge, rewrite accepted hashes or release anything.

This local prototype checks signatures and continuity. It cannot detect removal of a signed suffix that restores an earlier valid record. Protect the latest decision digest or use a trusted append-only service before enforcing reviews on untrusted branches. A terminal confirmation demonstrates access to a key, not who operates it. Keep independent branch protection enabled.

## Git-backed approval history

Optional in the local next.2 preview. Use an independent protected Git branch when multiple people share decisions. This requires Git and a trusted remote. No Poise Cloud account is involved.

### Set up once

An administrator chooses a dedicated private remote or a branch in a repository with the same intended audience. Anyone with read access can see the review metadata, reviewer names, reasons and observed paths. Use a fresh project or a new change ID with no existing receipts. The preview does not migrate or trust old local approvals automatically.

```sh
poise reviews init --remote "$REVIEW_REMOTE" --json
```

This command writes a unique root commit to `refs/heads/poise-reviews`. Use an HTTPS or SSH URL without embedded credentials or an absolute path to a separate bare Git repository. The CLI uses the supplied remote directly. It ignores the project's remotes. Keep network credentials outside the checkout. The preview uses Git's SHA-1 object format.

Copy the returned `ledger` object into the external reviewer policy next to `repo`, `mode`, `reviewers` and `authors`. Pin its `remote` and `genesis` values independently of changes under review. Treat this policy and the CLI binary as trusted inputs.

Protect the branch before accepting decisions. Restrict updates to trusted writers, disallow deletion, force pushes and bypasses, and require a linear history. A reviewer running the signing command must have append access in this preview. CI only needs read access. Never expose a reviewer key or a write credential to a project test, an agent or an untrusted workflow. Run signing and CI in separate trusted contexts.

### What changes in review

With the policy enabled, confirming `approve` or `request-changes` publishes a signed decision first. Each Git commit holds one signed JSON record in its message and has an empty tree. Its parent orders events globally. The signature binds the project, change, review revision, previous decision for that change and pinned ledger identity. The CLI then writes a numbered copy under `.poise/decisions/<id>/`. Commit that receipt with your feature branch. If another writer publishes first, refresh and re-review. A failed publication never creates an approved local receipt. If publication succeeded but the local write failed, sync to recover.

```sh
poise review rounding-update --last --json
poise reviews sync rounding-update
poise check --require-review rounding-update --save --json
```

| History status | Meaning and recovery |
| --- | --- |
| current | Both histories agree. Check the decision, revision, evidence and overall exit status too. |
| behind | A signed suffix is missing locally. Sync appends only the missing receipts. A restored request for changes still blocks. |
| diverged or unpublished | Local history differs or extends past the remote. Stop and investigate. Sync never overwrites a decision. |
| unavailable | Missing, malformed, untrusted or unreachable history. Keep verification blocked until the trusted ledger is available. |

Inspect `approval.ledger` on a review or `decisions[].approval.ledger` on a required check. A current history is necessary but insufficient for approval. A valid older signature alone cannot override a newer published decision. A failed local signature or sequence error exits 2. A completed check with stale or unavailable history exits 1.

### Trust boundary

The CLI fetches the branch independently on each review and at the end of a full required check. The development implementation reads the full history, including on watch refreshes. Prefer one-shot checks on network remotes until polling is optimised. There is no automatic offline fallback. Local-only policies still have no protection against a deleted suffix.

A privileged administrator who can rewrite the trusted remote, replace the verifier or change the policy is outside this guarantee. Pinning the first commit alone cannot detect a rollback of the trusted remote itself. For that threat, keep an independent latest checkpoint. A green check is a point-in-time result. Ensure your merge system revalidates the latest decision for the exact combined checkout and serialises merges with decision updates if atomic enforcement is required. This CLI does not invalidate already-completed hosted jobs or install a merge hook.

## Archive an accepted change

Local next.2, single project, inline rules. The reviewer signs a revision. A fresh full check then verifies that decision and the current behaviour. Archive uses that saved check to advance just the accepted wording in the link files. It keeps the Markdown, rule IDs, test mappings and signed decisions intact.

```sh
poise check --require-review rounding-update --save
poise change archive rounding-update --dry-run
poise change archive rounding-update
poise changes --all
poise check --affected --dry-run
```

A blocked archive exits 1 with reasons. Stale input or an invalid declaration can exit 2. A plain or selective run cannot replace the successful saved check for this exact decision. Resolve other open proposals for the same rule first. Preview writes nothing. The actual command checks the decision again before writing and refuses a different starting baseline.

The proposal stays in `.poise/changes/<id>.json` with its original paragraphs and resolution links. The new `archive` field identifies the approved revision, signed decision and reviewed run. These references preserve what the reviewer saw. Keep the approved run's artifacts separately if you need long-term video retention. Archive does not copy cached videos to Git. `poise changes` lists open work. Use `poise changes --all` for history and `poise change ID --last` to distinguish the archived revision from current evidence. `change close` is for withdrawal.

### Verify the transition in CI

Commit the proposal, link edits and decision receipts with the implementation. On the combined checkout, use a trusted base commit supplied by protected CI. Fetch that Git revision first. Keep the reviewer policy external. For each newly archived change, this full check derives the required decision ID, checks the transition from the trusted wording to the approved wording and checks the current signature and behaviour.

```sh
poise changes --check
poise check --archive-base "$TRUSTED_BASE" --json
```

This gate rejects edits to earlier archives, missing receipts, direct changes to an existing inline baseline and two promotions of the same rule in one comparison. Use separate merges for successive versions of the same rule. A new rule still needs the project's normal onboarding review. Broader `--base` reconciliation remains independent. The preview does not install a workflow, push, merge or publish. The new baseline becomes shared when the protected merge lands.

### Start the next change

```sh
poise change open payer-next --title "Charge the payer" \
  --rule rounding --text "The payer covers any extra cent."
poise change payer-next --last
```

Opening a proposal preserves evidence for the accepted behaviour. The new proposal is untested. Applying it changes the paragraph and expires the affected results. Inspect `poise check --affected --dry-run` before rerunning. The saved evidence key uses the current wording independently of the accepted hash. A declaration file explicitly included as executable runner input cannot be silently promoted if that changes the execution key.

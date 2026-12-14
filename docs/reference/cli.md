# CLI reference

The npm package exposes the compiled Go executable directly as the `stele` command. Node remains part of the consumer toolchain because npm installs the package, OpenSpec runs on Node, and Stele executes exact named `.ts` and `.mts` tests through Node, or through Vitest, Jest, or Playwright, including `.tsx` tests, when `stele.config.json` configures [test runners](#test-runners), which also run Swift tests with `swift test` or `xcodebuild test` and Kotlin tests through a Gradle wrapper. Stele reads anchors through [language adapters](/reference/language-adapters): every executable embeds the TypeScript and JavaScript adapter, which runs on Node.js 24 or newer, and a Go adapter, and `stele.config.json` can add or replace adapters with [`languages`](/reference/language-adapters#configuring-adapters). Go consumers also need the Go toolchain to run exact Go tests through `go test`; reading Go anchors needs no toolchain.

## Global commands

```text
stele init [--change ID] [--tools TOOLS] [--refresh-schema] [--strict-versions] [--root PATH]
stele ids [--change ID] [--check] [--root PATH] [--json]
stele annotate [--change ID | --specs | --all] [--check] [--root PATH] [--json]
stele check [--change ID | --specs | --all] [--root PATH] [--report-file PATH] [--evidence-file PATH] [--json] [--strict-versions] [SUMMARY] [OUTPUT]
stele verify [--stage proposal|implementation] [--change ID | --specs | --all] [--root PATH] [--report-file PATH] [--json] [--strict-versions] [SUMMARY] [OUTPUT]
stele test [targets...] [--change ID | --specs | --all] [--root PATH] [--evidence-file PATH] [--json] [OUTPUT]
stele validate [--change ID | --specs [--path PATH]... | --all] [--root PATH] [--report-file PATH] [--evidence-file PATH] [--json] [--strict-versions] [SUMMARY] [OUTPUT]
stele index [--change ID | --specs | --all] [--root PATH] [--output-file PATH] [--json]
stele review [--change ID | --specs] [--phase plan|implementation] [--path SPEC] [--requirement ID | --scenario ID] [--root PATH] [--output-file PATH] [--json]
stele project [--outline | --capability ID...] [--root PATH] [--output-file PATH] [--json]
stele plans [--root PATH] [--json]
stele plans remove PATH [--root PATH]
stele advise --change ID [--phase plan|implementation] [--print-input] [--root PATH] [--json]
stele advise --record FILE [--change ID] [--phase plan|implementation] [--root PATH] [--json]
stele classify --change ID [--print-input] [--root PATH] [--json]
stele classify --change ID --override high|routine --reason TEXT [--by NAME] [--root PATH] [--json]
stele approve [--change ID | --specs] [--evidence ID]... [--scenario ID]... [--requirement ID]... [--level LEVEL]... [--capability NAME]... [--target NAME]... [--show [--group KEY] | --group KEY | --all [--yes | --expect-digest DIGEST] [--skip ID]... | --confirmed-in-chat --expect-digest DIGEST [--skip ID]...] [--start | --no-start] [--by NAME] [--root PATH]
stele approve --change ID --policy [--expect-digest DIGEST] [--start | --no-start] [--root PATH]
stele approve --change ID --requirement ID... --together [--show | --expect-digest DIGEST | --confirmed-in-chat --expect-digest DIGEST] [--start | --no-start] [--by NAME] [--root PATH]
stele approvals [--change ID | --specs] [--root PATH] [--json]
stele plan migrate [--change ID | --specs] [--root PATH]
stele ui ids [--change ID] [--check] [--root PATH] [--json]
stele ui discover [selections...] [--change ID | --specs] [--expect-digest DIGEST] [--root PATH] [--json]
stele ui capture [selections...] [--change ID | --specs] [--preview] [--expect-digest DIGEST] [--root PATH] [--json]
stele ui approve [scopes...] [--change ID | --specs] [--show | --all [--yes | --expect-digest DIGEST] | --confirmed-in-chat --expect-digest DIGEST] [--by NAME] [--root PATH]
stele ui show [selections...] [--change ID | --specs] [--phase plan|implementation] [--color auto|always|never] [--root PATH] [--json]
stele ui map [--root PATH] [--json] [--output-file PATH]
stele ui map check [--target NAME] [--root PATH] [--json]
stele ui map replay [--flow ID] [--target NAME] [--root PATH] [--json]
stele ui map routes [--target NAME] [--root PATH] [--json]
stele ui map normalize [--change ID] [--target NAME] [--root PATH]
stele ui map approve [--show | --all --yes | --confirmed-in-chat --expect-digest DIGEST] [--by NAME] [--root PATH]
stele ui catalog [--root PATH] [--json]
stele open [--change ID | --specs] [--phase plan|implementation] [--path SPEC] [--requirement ID | --scenario ID] [--no-browser] [--idle-timeout DURATION] [--port N] [--renderer DIR] [--root PATH]
stele open --workspace [--port N] [--origin URL] [--renderer DIR] [--no-browser] [--idle-timeout DURATION] [--root PATH]
stele events [--since ID] [--change ID] [--kind KIND]... [--wait [--timeout DURATION]] [--root PATH] [--json]
stele annotations [--change ID] [--root PATH] [--json]
stele annotations clear [--change ID | --id ID...] [--root PATH] [--json]
stele github publish --from DIR [--base REF] [--dry-run] [--output-file PATH] [--root PATH] [--json]
stele mcp --root PATH
stele artifacts push [DIGEST...] [--dry-run] [--evidence-file PATH] [--root PATH] [--json]
stele artifacts url DIGEST [--expires DURATION] [--evidence-file PATH] [--root PATH] [--json]
stele language conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] [--json] -- <command> [arguments...]
stele sources resolve|refresh [--source NAME] [--root PATH] [--json]
stele sources accept|record SOURCE LOCATOR [--root PATH] [--json]
stele sources conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] [--json] -- <command> [arguments...]
stele lsp
stele help
stele version
```

`OUTPUT` is `[--details] [--quiet] [--color auto|always|never] [--annotations auto|github|never]`; see [Terminal output](#terminal-output). `SUMMARY` is `[--summary-file PATH] [--step-summary auto|never] [--summary-base REF]`; see [Pull request summary](#pull-request-summary). `stele --version` prints the version of the npm package that contains the binary, such as `0.1.0-rc.4`; a binary built outside the package build prints `0.0.0-dev`.

## `stele init`

Prepares a project for Stele. Existing files are preserved.

1. When the project has no `openspec/` directory, runs the bundled `openspec init` for the tools in `--tools` and, for the default `agents` target, links `.claude/skills` to `.agents/skills` unless `.claude/skills` exists.
2. Forks OpenSpec's `spec-driven` schema into `openspec/schemas/stele`, unless that schema exists. The fork adds a `verification` artifact that generates `linkage-plan.json`, requires it before `tasks` and apply, and extends the apply instruction.
3. Selects `stele` as the default schema when `openspec/config.yaml` selects `spec-driven`, and merges Stele guidance into `operations.apply.guidance`, `operations.archive.guidance`, and `rules.verification`. Existing values and comments are kept; the file is not rewritten when nothing is missing. Existing changes keep their schema.
4. Writes `stele.config.json`, with a `change` field only when `--change` is given, installs the `stele-propose`, `stele-apply`, `stele-archive`, `stele-plan`, and `stele-verify` skills in `.agents/skills/`, and ensures `artifacts/` exists. When `.claude/skills` is a real directory, as in a project with its own Claude Code skills, it links every skill folder of `.agents/skills` that the directory lacks into it as `.claude/skills/<skill>`; the project's own skills are untouched. A `.claude/skills` link is left alone.
5. Adds the [Stele annotation](/concepts/spec-format) to every current specification and every delta spec of an active change that lacks one, following the rules of [`stele annotate`](#stele-annotate), and lists each annotated file. Archived changes are not touched. A file with a misplaced, malformed, or unsupported annotation is left unchanged with a warning; it does not fail `init`.
6. Prints the default workflow and the Stele commands to run around OpenSpec's own skills.

When `init` forks or refreshes the `stele` schema, the schema's specification template starts with the annotation, so new delta specs start annotated.

| Option | Meaning |
|---|---|
| `--change ID` | Default OpenSpec change written to new configuration; optional |
| `--tools TOOLS` | Tools passed to `openspec init` when OpenSpec is missing; defaults to `agents` |
| `--refresh-schema` | Fork and patch the `stele` schema again, for example after an OpenSpec upgrade |
| `--strict-versions` | Fail with exit code `1` on [OpenSpec version drift](/reference/versions#drift-warnings) instead of warning |
| `--root PATH` | Consumer project root; defaults to the current directory |

## `stele ids`

Inserts a Verification-ID below every requirement and scenario heading of the change's delta specs that has none, in the form of the file's [format version](/concepts/spec-format#version-2-hidden-identities-and-links): an `<!-- id: … -->` comment in version 2, and a `Verification-ID:` line in version 1. Existing IDs and every other byte, including line endings and a missing final newline, are preserved. Headings in `REMOVED` and `RENAMED` sections are skipped, and `MODIFIED` headings reuse their ID from `openspec/specs/<capability>/spec.md`.

| Option | Meaning |
|---|---|
| `--change ID` | Override the configured change |
| `--check` | Write nothing; exit with code `1` while an ID is missing, or with `--migrate`, while a file would change |
| `--migrate` | Convert the current specifications and every active change to format version 2 instead; cannot be combined with `--change` |
| `--json` | Print the inserted or missing IDs with their kind, title, file, and line, and each delta spec's annotation in `annotations` |

`stele ids` also adds the annotation to every delta spec that lacks one, in the same write, with the version `stele annotate` would choose, and reports ID line numbers as they are in the written file. A delta spec with a malformed or unsupported annotation is left unchanged, is reported, and makes the command exit with code `1`, because a newer format may have other ID rules. With `--check`, a missing annotation is listed next to missing IDs and fails the check only when `unannotatedSpecs` is `error`. Each `annotations` entry has `path`, `state`, `version`, and `changed`, as in [`stele annotate`](#stele-annotate).

### Migrate to hidden identities

`stele ids --migrate` converts the current specifications and the delta specs of every active change to [format version 2](/concepts/spec-format#version-2-hidden-identities-and-links), and never touches archived changes. In each file it replaces every `Verification-ID:` and `Relies on:` line that verification reads as metadata with its comment on the same line, keeping the line ending, sets the annotation's version to `v2`, or adds `<!-- stele: spec v2 -->` to a file without an annotation, and changes no other byte. Requirement and scenario text, IDs, and source lines stay the same, so no plan approval, UI mapping approval, or test result becomes stale; a recorded human review decision does, because the review snapshot carries the Markdown.

A file with a malformed, unsupported, or misplaced annotation, or with a value containing `--`, is left unchanged and reported with its reason and line, and the command exits with code `1` after converting the other files. A second run changes nothing. With `--json`, each file has `scope`, `path`, `state` (`migrated`, `unchanged`, or `left`), and for a left file `reason` and `line`. With `--change`, the command writes nothing and exits with code `2`.

## `stele annotate`

Adds `<!-- stele: spec v2 -->` or `<!-- stele: spec v1 -->` as the first line of every specification file in the scope that lacks a valid [annotation](/concepts/spec-format): `v1` for a file whose first Verification-ID or link is a visible line, `v2` for one whose first is a comment, and for a file without either, the version of its capability's current specification, or `v2` when there is none. Without a scope option it uses the configured change, and exits with code `2` when there is none. `--all` covers the current specifications and the delta specs of every active change, never archived changes.

- The annotation goes at byte 0, or after a byte order mark. It ends with the file's first line ending, or with a line feed when the file has none. Every other byte is preserved.
- A file that already starts with a valid annotation is not changed, except that a Verification-ID or link line in the other version's form is rewritten into the file's form (`normalized` in JSON). A value containing `--` cannot become a comment: the file is left unchanged, its lines are listed in `unconvertedLines`, and the command exits with code `1`. A second run changes nothing.
- A file with a misplaced, malformed, or unsupported annotation is never edited. It is named in the output and the command exits with code `1`, but the other files are still annotated.
- Every file of the scope is read before any file is written.
- A delta spec of a capability whose current specification declares [targets](/guide/targets) gets the same `targets` field, such as `<!-- stele: spec v2; targets: ios, android -->`.

| Option | Meaning |
|---|---|
| `--change ID`, `--specs`, `--all` | The scope to annotate |
| `--check` | Write nothing; exit with code `1` while any file lacks a valid annotation or holds a line of the other form |
| `--targets-from DIR` | With `--specs` only: set each current specification's `targets` field to that of the same capability's delta spec in the archived change directory `DIR`, adding the annotation when it is missing and removing the field when the delta spec has none |
| `--json` | Print the files of the scope with their state |

```json
{
  "schemaVersion": 1,
  "mode": "check",
  "verdict": "fail",
  "files": [
    { "scope": "specs", "path": "openspec/specs/todo/spec.md", "state": "missing", "version": null, "changed": false }
  ]
}
```

`state` is the state Stele found: `annotated`, `missing`, `misplaced`, `malformed`, or `unsupported`. `version` is the declared version of an annotated or unsupported file, and `changed` is `true` for a file the command annotated. Files follow scope order, then path.

## `stele verify`

Parses the selected OpenSpec change and validates identities, the linkage plan, and anchors. It reads the stored evidence in `artifacts/test-results.json` to report execution.

| Option | Meaning |
|---|---|
| `--stage proposal` | Allow planned files and declarations that do not exist yet |
| `--stage implementation` | Require real anchors that match planned declarations; default |
| `--change ID` | Override the configured OpenSpec change |
| `--specs` | Verify the current specifications in `openspec/specs/` instead of a change |
| `--all` | Verify every scope; see [Every scope](#every-scope) |
| `--report-file PATH` | Write the deterministic verification report to this path |
| `--json` | Print canonical machine-readable JSON to standard output |

The exit code follows the linkage verdict, so a proposal gate or a verify-only CI step keeps its meaning. The [human report](#terminal-output) shows the specification, plan approval, and linkage check lines; in the implementation stage it adds a test execution line from the stored evidence, lists failed and stale tests, and names the overall verdict on the final line:

```text
  ✓ Linkage (anchors)           3/3 requirements and 7/7 scenarios linked
  ✗ Test execution              6/7 passed · 1 failed · unit 6 · e2e 1

Failed tests
  ✗ tests/todo.test.mts:14  rejects an empty title
      scn.todo.20d9cd2785a4.unit · Non-empty title · test-process-failed

✓ PASSED  change todo-basics · overall fail (test execution failed)
```

### Report verdicts

Reports have schema version `2.1` and keep three verdicts apart in `verdicts`:

| Field | Values | Meaning |
|---|---|---|
| `linkage` | `pass`, `fail` | Diagnostics: identities, plan, and anchors |
| `execution` | `passed`, `failed`, `stale`, `not-run` | The current evidence of the scope's scenarios |
| `overall` | `pass`, `fail`, `incomplete` | In the proposal stage, `linkage`. Otherwise `fail` when linkage failed or execution `failed`, `incomplete` when execution is `not-run` or `stale`, and `pass` only when both pass |

The top-level `verdict` equals `verdicts.overall`. In reports before schema version 2.1 it meant linkage only; read `verdicts.linkage` for that meaning.

When the scope has a [UI plan](/guide/ui-verification), `verdicts` adds `ui`: `failed`, `stale`, `unavailable`, `not-run`, or `passed`, the most severe state of the required captures of approved scopes. In the implementation stage a `failed` UI verdict makes `overall` `fail`, and any other value but `passed` keeps a passing `overall` `incomplete`; `execution` never changes. The report then also has a `ui` object with each scope's approval, verdict, captures, and `designCoverage` (the [design coverage matrix](/guide/ui-verification#design-coverage) without thumbnails; implementation-stage cells carry their captures), and the human report adds a `UI captures` check line and lists the captures that did not pass. Without a UI plan none of these fields appear. `stele validate` requires `ui: passed` when a UI plan exists.

## `stele test`

Finds scenario test anchors, runs every selected named test exactly, and records execution evidence.

```bash
npx stele test --change todo-basics                          # every test of the change
npx stele test scn.todo.20d9cd2785a4                          # one scenario
npx stele test scn.todo.20d9cd2785a4.e2e                      # one evidence entry
npx stele test req.todo.22b616c90f42                          # every scenario of a requirement
npx stele test openspec/changes/todo-basics/specs/todo/spec.md  # every scenario in a file
```

Positional selections choose what runs, Jest-style:

- An argument that starts with `req.` or `scn.` is an ID: a requirement selects the tests of all its scenarios, a scenario its tests, and an evidence ID (`<scenario>.<level>[.<n>]`, or `<scenario>.<target>.<level>[.<n>]` for a [targeted](/guide/targets) scenario) the tests of that entry.
- Any other argument is a `spec.md` file under `openspec/`, resolved against the repository root, and selects every scenario the scope parsed from it.
- Selections combine as a union, and each test runs once, even when several selections or scenarios share it. `--target` narrows the union to the selected targets' entries.
- An ID the scope does not declare, or a file that does not exist or is not part of the scope, exits with code `2` before any test runs, naming the selection.

With selections or `--target`, Stele merges the outcomes into the stored evidence, `artifacts/test-results.json` unless `--evidence-file` names another file. Only executions of the tests that ran are replaced; other outcomes are kept. Each scenario's outcome is recomputed over all its tests, so a scenario whose other tests never ran is `not-run`, and one whose tests ran with older inputs is `stale`. The exit code follows the tests that ran: `0` when all passed, otherwise `1`. Without selections the whole scope runs. Without `--evidence-file`, every run merges into `artifacts/test-results.json` the same way, so `stele verify` afterwards reports the outcomes instead of `not run`; with `--evidence-file`, a run without selections writes that file with the scope's evidence only.

### Keeping current results

A run of a whole scope keeps the result of a test that is still current instead of running it again. Such runs are `stele test` without positional selections, `stele validate`, and `stele check`, including `--all` and `--target`. A stored execution is current when it passed and its recorded input set is the one the test would run with now: the same test file, implementing files, and reachable files, with the same content (see [Inputs of an execution](#inputs-of-an-execution)). Adding or removing an anchor edits the test file, so that test runs again.

- A kept execution stays in the evidence with its outcome, input set, revision, and attachments. It names the scenarios and evidence entries the test proves in the run's scope.
- The report says how many results were kept: `✓ Test execution  12/12 passed · 3 kept · unit 12 · 4.1s`.
- A test that failed, or whose inputs changed, runs again.
- In `--all`, a test that an earlier scope ran with the same inputs is kept by the later scopes, so it runs once.
- An interrupted check picks up where it stopped.

`--force` runs every selected test. A test that a positional selection names always runs.

Only exact test names are selectable. A test whose name is a template literal with an interpolation, a `test.each` table, or a `describe` block leaves its anchor without a selector; the test is reported as not selectable (`target-not-resolved`), never run by a partial name.

A named test can carry several `@verifies` anchors, also for different scenarios: it runs once and its outcome counts for every evidence entry it names. Several named tests can carry the same evidence ID; each runs, and the entry passes only when all of them pass. Descriptions after an evidence ID never change which tests run or how their outcomes count.

### Batches

Stele starts one test process per batch, not one per test. Batches start in the order of their path and build tags, at most N at a time (see [Parallel batches](#parallel-batches)). N is 1 unless configured, so by default batches run one at a time:

- **Go:** the selected tests of one package that need the same build tags run as `go test -json -count=1 -run '^(TestA|TestB)$' [-tags=…] ./pkg`, from the nearest `go.mod`. Tests of a file guarded by `//go:build integration` run in their own batch with `-tags=integration`.
- **Node:** the selected tests of one `.ts` or `.mts` file run as `node --test --test-reporter=tap --test-name-pattern='^(a|b)$' file`.
- **Vitest, Jest, and Playwright:** the selected tests of one test file that a [configured runner](#test-runners) matches run in one process of that runner, which writes a JSON report that Stele reads when the process ends. An entry can set `"batch": "cwd"` to run all its selected files with the same working directory in one invocation, so Playwright global setup runs once for those files. Different entries and working directories remain separate.

Names are escaped. A `batch` `cwd` invocation uses a union of selected title filters across its selected files; this can execute extra matching tests within those files, including their side effects. Only selected file and selector pairs contribute evidence, and identical titles in different files retain independent results and attachments. A test shared by several scenarios still runs once. Each test's outcome comes from its own result in the batch output, never from the process as a whole:

| Result in the batch output | Outcome and reason |
|---|---|
| Passed (`pass` event, `ok` line) | `passed`, even when another test of the batch failed |
| Failed (`fail` event, `not ok` line, including `# TODO`; Vitest and Jest `failed`; Playwright `unexpected`) | `failed`, `test-process-failed` |
| Skipped (`t.Skip`, Node `# SKIP`; Vitest `skipped`, `pending`, or `todo`; Jest `pending`, `skipped`, `todo`, or `disabled`; Playwright `skipped`) | `failed`, `test-skipped` |
| No result, in a batch that completed | `failed`, `test-not-executed` |
| No result, in a batch that did not complete | `failed`, `test-process-failed` |

A batch **completes** when its process reports the end of its run: for Go, the test binary's final `PASS` or `FAIL` line; for Node, the TAP `# tests` summary without a failure of the test file itself; for Vitest, a report that lists the test file without a file error; for Jest, a report that lists the test file without a `testExecError` and without a failure message that comes with no test results; for Playwright, a report without an error other than "No tests found". A batch that crashes, calls `os.Exit` or `process.exit`, fails to build, or is killed does not complete. Its tests that already had a result keep it, the others fail with `test-process-failed`, and they are not re-run on their own. Stele sets no time limit on a batch, so a Node test that wraps an external end-to-end tool, such as a Maestro flow, may run for minutes. While a batch runs, progress prints `RUNNING <batch> (<elapsed>)` every 30 seconds, or keeps the terminal's progress line moving, so a batch that first provisions an application stack is visibly alive. Progress prints `INCOMPLETE <batch> did not complete (exit status N)`, and the report lists the batch under **Incomplete test processes** with its exit status, the number of tests without a result, and the last 20 lines of its output. Evidence never contains process output.

For a `batch` `cwd` invocation, Vitest and Jest track completion per selected file: a missing selector in a completed file is `test-not-executed` even when a sibling file cannot load. The batch completes when every selected file completes. Playwright keeps its run-level completion rule. Reported final results survive nonzero exits and incomplete runs; unresolved tests fail only within their own batch. A shared setup failure can affect every unresolved test in that invocation. Opted-in progress labels identify the runner entry and cwd, such as `playwright runners[0] cwd=e2e`.

Tests of one batch share their process, as they do under `go test ./pkg` and `node --test file`: package-level state, `TestMain`, `init`, and Node module state are shared. A test that only passes alone in its process may change outcome. For tests that neither crash nor depend on running alone, the evidence, report files, `--json` output, and final report are identical to those of one process per test.

#### Parallel batches

`--jobs N`, or else `execution.jobs` in `stele.config.json`, lets up to N batches run at once:

```json
{ "execution": { "jobs": 4 } }
```

- **Exclusive batches.** A batch is exclusive when one of its tests proves an `e2e` evidence entry or a scenario without a planned level, or when the [runner entry](#test-runners) for its file sets `"exclusive": true`. Exclusive batches never run at the same time as each other, and they keep their order. Other batches run beside them, so unit and integration tests no longer wait behind journeys that start a simulator or a Docker stack.
- **Worker variables.** Every test process gets `STELE_WORKER_ID`, its worker's slot from `0` to N−1, and `STELE_JOBS`, N. Integration tests can use them to pick separate databases, ports, or compose project names.
- **Results.** Evidence, report files, `--json` output, and the final report are the same whatever N is and whichever batch finishes first.
- **Validation.** N must be a positive integer. Any other value of `--jobs` or `execution.jobs` exits with code `2` before any test runs. `execution` is decoded strictly.

Opt in only when your tests can share the machine. Tests that share a database, a port, or a built file need a runner entry with `exclusive` or their own resources per `STELE_WORKER_ID`.

| Option | Meaning |
|---|---|
| `--change ID` | Override the configured change |
| `--specs` | Run the tests linked to the current specifications |
| `--all` | Run the tests of every scope |
| `--evidence-file PATH` | Write test evidence to this path |
| `--json` | Print the scope's evidence document to standard output |
| `--force` | Run every selected test, even one whose result is current |
| `--jobs N` | Run up to N batches at once; overrides `execution.jobs` |

### Test runners

`stele.config.json` may declare `runners`, an ordered array that says which runner executes which TypeScript test files. Without it, and for every `.ts` or `.mts` test file that no entry matches, Stele uses the built-in Node runner exactly as described above. `_test.go` files always run with Go. This example fits a pnpm monorepo that tests its packages with Vitest, its end-to-end tooling with `node --test`, and its browser journeys with Playwright:

```json
{
  "schemaVersion": 1,
  "adapter": "openspec",
  "runners": [
    {
      "runner": "node",
      "match": ["e2e/tooling/**/*.spec.ts", "e2e/config/**/*.spec.ts"],
      "command": ["node", "--import", "tsx", "--test"],
      "cwd": "e2e"
    },
    {
      "runner": "vitest",
      "match": ["apps/**/*.test.{ts,tsx}", "packages/**/*.test.{ts,tsx}"],
      "command": ["pnpm", "exec", "vitest", "run"]
    },
    {
      "runner": "playwright",
      "match": ["e2e/apps/**/*.spec.ts"],
      "command": ["pnpm", "exec", "playwright", "test"]
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `runner` | `node`, `vitest`, `jest`, `playwright`, `swift`, `xcodebuild`, or `gradle`; required |
| `match` | Required, non-empty list of repository-relative globs: `*` matches within a path segment, `**` any number of segments, `{a,b}` either alternative |
| `command` | The program and leading arguments, run without a shell. Defaults: `["node", "--test"]`, `["npx", "vitest", "run"]`, `["npx", "jest"]`, `["npx", "playwright", "test"]`, `["swift", "test"]`, `["xcodebuild", "test"]`, `["./gradlew"]` |
| `cwd` | `root`, `package`, or a folder relative to the root. Defaults: `root` for Node, `package` for Vitest, Jest, Playwright, Swift, and Gradle, and for `xcodebuild` the folder of its `project` or `workspace`, or the root without one |
| `batch` | Optional `"cwd"` for Playwright, Vitest, and Jest: one invocation per entry and resolved working directory, containing every selected file. Omit for existing per-file behavior. Empty, null, non-string, other modes, and use on other runners are invalid |
| `markers` | With `cwd` `package` only: the file names that mark a package folder |
| `env` | Environment variables for the runner's processes, as a map of names to strings. A name is a letter or underscore followed by letters, digits, or underscores, and cannot start with `STELE_` |
| `exclusive` | `true` keeps the entry's batches from running at the same time as any other exclusive batch under [`--jobs`](#parallel-batches); default `false` |
| `target` | `swift` and `xcodebuild` only: the test target of every file the entry matches, instead of the target the [layout gives](#test-names-in-swift-files) |
| `scheme` | `xcodebuild` only, required: the scheme whose test action runs the tests |
| `destination` | `xcodebuild` only: the destination specifier, by default `platform=macOS` |
| `project`, `workspace` | `xcodebuild` only, at most one: the repository-relative `.xcodeproj` or `.xcworkspace` to build |
| `task` | `gradle` only: the Gradle task that runs every file the entry matches, a task name without `:` or whitespace, instead of the task the [source set gives](#test-names-in-kotlin-files) |

- **Precedence:** the first entry, in array order, with a glob that matches the test file's repository path runs the file.
- **Working directory:** `package` is the nearest folder, from the test file's folder up to the root, that contains a marker, or the root when none does. The default markers are `package.json` for Node; `vitest.config.*`, `vite.config.*`, and `package.json` for Vitest; `jest.config.*` and `package.json` for Jest; `playwright.config.*` for Playwright; and `settings.gradle.kts` and `settings.gradle` for Gradle, so a journey folder with its own `package.json` still runs from its Playwright configuration's folder.
- **Extensions:** Node runs `.ts` and `.mts`; Vitest, Jest, and Playwright also run `.tsx`; `swift` and `xcodebuild` run `.swift`; `gradle` runs `.kt`. Another extension fails with `unsupported-test-extension`.
- **Strict decoding:** an invalid `batch` value or runner combination, an unknown field, an invalid `env` name or a value that is not a string, an unsupported runner, an empty `match`, an invalid glob, an empty `command`, an absolute or escaping `cwd`, `project`, or `workspace`, `markers` without `cwd` `package`, a Swift field or `task` on a runner that does not use it, an empty `target`, `scheme`, `destination`, or `task`, a `task` with `:` or whitespace, an `xcodebuild` entry without `scheme` or with both `project` and `workspace` makes every command exit with code `2`, naming the entry, such as `invalid runners in stele.config.json: runners[1]: unsupported runner "mocha"`.
- **Folders:** the literal folder of every glob, such as `apps` for `apps/**/*.test.tsx`, is scanned for anchors and fingerprinted as an input, like the folders of [targets](/guide/targets). Folders named `test-results`, `playwright-report`, `blob-report`, and `coverage` below it are skipped, so test output never makes evidence stale.

The TypeScript runners start one process per test file unless a Playwright, Vitest, or Jest entry sets `"batch":"cwd"`, `swift` one per package, `xcodebuild` one per entry, scheme, and destination, and `gradle` one per Gradle root and entry, and Stele appends its own arguments to `command`:

| Runner | Arguments Stele appends |
|---|---|
| `node` | `--test-reporter=tap --test-name-pattern='^(a|b)$' <file>` |
| `vitest` | `<file> -t '<pattern>' --reporter=json --outputFile=<temporary report>` |
| `jest` | `--runTestsByPath <file> --testNamePattern '<pattern>' --json --outputFile <temporary report> --ci --watchAll=false` |
| `playwright` | `'<file pattern>' --grep '<pattern>' --reporter=json`, with `PLAYWRIGHT_JSON_OUTPUT_FILE=<temporary report>` in the environment |
| `swift` | `--filter '<pattern>' --xunit-output <temporary report>` |
| `xcodebuild` | `-project <project>` or `-workspace <workspace>` when set, `-scheme <scheme> -destination <destination>`, one `-only-testing:<selector>` per test, `-resultBundlePath <temporary bundle>` |
| `gradle` | `--console=plain --continue --init-script <temporary script>`, then per project `<project>:<task>` and one `--tests <class>.<method>` per JVM test; instrumentation instead adds `--rerun-tasks --no-build-cache --no-configuration-cache` and no `--tests` |

With `"batch":"cwd"`, every selected file is appended in sorted repository-path order without duplicates: all Vitest file arguments precede `-t`, all Jest file arguments follow `--runTestsByPath`, and all Playwright exact file patterns precede `--grep`. The remaining flags and one temporary report are shared. Files and selectors must fit one command line; a launch failure is reported through the usual process-failure path rather than silently splitting the batch.

The file is relative to the working directory, except for Playwright, whose file argument is a regular expression that matches exactly the file's absolute path. Stele writes each report to a temporary folder that it removes after the batch. A `command` may be a wrapper, such as a script that ensures the application stack is running before it starts `playwright test`: it must pass the appended arguments and the environment on unchanged. Without `batch`, every process of a configured runner also receives the entry's `env`, `STELE_TEST_FILE`, the repository-relative test file, and `STELE_TEST_NAMES`, a JSON array of the batch's exact selectors, so a wrapper can find the file and tests without parsing the runner's arguments. A relative program path resolves from the batch's working directory, so with the example above, where Playwright runs from `e2e/apps/<app>`, a wrapper in `e2e/tooling` is `["node", "--import", "tsx", "../../tooling/stele-playwright.mts"]`. Include `run` in a Vitest command, as `vitest` alone may start watch mode.

With `"batch":"cwd"`, a wrapper receives `STELE_TEST_FILES`, a sorted JSON array of repository-relative file paths, and `STELE_TEST_SELECTIONS`, a sorted JSON array of objects with `path` and sorted unique `selectors`. `STELE_TEST_NAMES` remains the sorted union of selected selectors. `STELE_TEST_FILE` is absent, including inherited values, even when only one file is selected. For example:

```json
[{"path":"e2e/a.spec.ts","selectors":["Checkout pays"]},{"path":"e2e/b.spec.ts","selectors":["Checkout pays","Wallet"]}]
```

Opt in on the entry that owns setup, for example:

```json
{"runner":"playwright","match":["e2e/**/*.spec.ts"],"batch":"cwd","cwd":"package"}
```

The cwd still resolves separately for each selected file using the entry's existing marker rules. A merged batch is exclusive if the entry sets `exclusive` or any selected evidence requires exclusivity.

The package ships the Playwright runner contract in `fixtures/test-runner/v1/`, recorded by `stele test` itself: a fixture project, the invocation Stele makes, the Playwright report it reads, and the outcomes and attachments it stores. A wrapper or runner package can test itself against them.

#### Test names in Vitest, Jest, and Playwright files

Vitest, Jest, and Playwright name a nested test by its title path: the titles of its enclosing `describe` blocks followed by its own title. In files that a Vitest, Jest, or Playwright entry runs, a test anchor's selector is that title path joined by single spaces:

```ts
describe("Checkout", () => {
  describe("Cart", () => {
    // @verifies scn.shop.0a1b2c3d4e5f.unit
    it("adds an item", () => {}); // selector: Checkout Cart adds an item
  });
});
```

- A selector matches a reported test when it equals the test's title path, or a leading part of it, joined by spaces. So a `@verifies` anchor on a `describe(...)` or `test.describe(...)` block selects every test in the block. Vitest 1 reports an unnamed file suite; Stele drops empty titles.
- A selector **passes** when at least one matching test passed and none failed, **fails** with `test-process-failed` when a matching test failed, and fails with `test-skipped` when every matching test was skipped. For Playwright this covers every project of the configuration, and `flaky` counts as passed.
- The Vitest `-t` pattern also accepts the ` > ` separator that Vitest 4 and later use for its filter, and the Playwright `--grep` pattern accepts tags between titles, which Playwright inserts after a `describe` block with a `tag` option. These patterns can run a few more tests than the selectors name; Stele reads only the tests whose title path matches.
- Node files, including files of a configured `node` entry, keep the anchored call's own title as the selector.

See [IDs and anchors](/concepts/ids-and-anchors#vitest-jest-and-playwright-tests) for the declarations an anchor can bind to.

#### Test names in Swift files

A test that a `swift` or `xcodebuild` entry runs is selected by its test target followed by every title of its title path, joined with `/`, as both tools identify tests:

```swift
// Tests/CartTests/TotalsTests.swift          selector
@Suite struct TotalsTests {
    @Test func sumsPrices() {}             // CartTests/TotalsTests/sumsPrices()
}
@Test func emptyCart() {}                  // CartTests/emptyCart()

// Tests/CartTests/CartTests.swift
final class CartTests: XCTestCase {
    func testAddsItem() {}                 // CartTests/CartTests/testAddsItem
}
```

- **Target:** the entry's `target`, or for `swift` the folder below `Tests/` in the file's path from its package folder, and for `xcodebuild` the first folder of its path from the project's folder, where Xcode keeps a target's files. A test file whose path gives no target has no selector.
- **`swift`:** the filter matches exactly the selected tests' SwiftPM identifiers, the target and the first title joined with `.` (`CartTests.TotalsTests/sumsPrices()`), and the cases of a parameterized test below them. Stele reads XCTest results from XCTest's result lines (`Test Case '-[CartTests.CartTests testAddsItem]' passed`) and Swift Testing results from the xUnit report `--xunit-output` writes beside the given path for Swift Testing. A batch completes when that report can be read; a build failure leaves it unwritten.
- **`xcodebuild`:** Stele reads the result bundle with `xcrun xcresulttool get test-results tests` and names each test case by its identifier after the scheme. `Passed` and `Expected Failure` pass, `Failed` fails, and any other result is a skip. A batch completes when the bundle can be read.
- XCTest skips (`XCTSkip`) and Swift Testing skips fail with `test-skipped`, as other skips do. Reports and bundles go to a temporary folder that Stele removes, so a run never writes into the repository.

#### Test names in Kotlin files

A test that a `gradle` entry runs is selected by its Gradle project path, its fully qualified class, and its method, joined with `/`. The Kotlin adapter reports a JUnit test's title path as the class and the method:

```kotlin
// apps/android/core/session/src/test/kotlin/com/example/session/SessionStoreTest.kt
package com.example.session

class SessionStoreTest {
    @Test fun restoresSession() {}     // :core:session/com.example.session.SessionStoreTest/restoresSession
}
```

- **Gradle root:** the batch's working directory, by default the nearest folder with `settings.gradle.kts` or `settings.gradle`. Stele runs the root's own wrapper, `./gradlew`, never a Gradle on the path; set `command` to add arguments, such as `["./gradlew", "--offline"]`.
- **Project:** the nearest folder with `build.gradle.kts` or `build.gradle` from the test file up to the Gradle root, relative to the root, with `:` for each folder (`:core:session`), and `:` for the root's project. This is Gradle's project path unless the settings file moves a project's `projectDir`; such a project needs its folder to match.
- **Task:** the entry's `task`, or for a file below the project's `src/test/` folder `testDebugUnitTest` when the project's build file names an Android Gradle plugin (it contains `com.android.`, or a version-catalog alias with an `android` segment such as `libs.plugins.android.library`) and `test` otherwise. A build that applies Android through a convention plugin named otherwise sets `task`. A file below `src/androidTest/` defaults to `connectedDebugAndroidTest`; set `task` to `connectedAndroidTest`, a variant task, or a Gradle managed-device task such as `pixelApi35DebugAndroidTest`. Other source sets require `task`. Instrumentation mode is determined by `src/androidTest/`, including when a named task is set.
- **Title path:** exactly a class and a method. A test with another title path, such as a method of a nested class, has no selector.
- **Run:** selected JVM tests and instrumentation tests use separate processes per Gradle root and runner entry, with `--continue` so one project that does not compile leaves the others running. For JVM tests, Stele's init script sends every test task's JUnit XML reports to a temporary folder that Stele removes, turns off the HTML report, always runs the test tasks instead of taking them from the up-to-date check or a build cache, and keeps a failing test or a filter without tests from failing the task. Gradle's own `build` folders still receive what the build compiles.
- **Results:** a test case with `failure` or `error` fails, one with `skipped` fails with `test-skipped`, and any other passes; the cases of a parameterized test (`method[0]`, `method(int)[1]`) count for their method, a failure over a pass over a skip. A selected test that a finished task does not report fails with `test-not-executed`; one whose task never finished, because its sources did not compile or the build failed first, fails with `test-process-failed` and the end of Gradle's output.

This configuration runs the unit tests of an Android app whose Gradle root is `apps/android`:

```json
{
  "runner": "gradle",
  "match": ["apps/android/**/src/test/**/*.kt"]
}
```

For instrumented tests, add a separate entry (enable the `stele-kotlin` language adapter as for unit tests):

```json
{
  "runner": "gradle",
  "match": ["apps/android/**/src/androidTest/**/*.kt"],
  "task": "connectedDebugAndroidTest"
}
```

On a host with the Android SDK and the project's dependencies installed, start an emulator or connect a device, check `adb devices`, then run `stele test --change <change>`. To use Gradle managed devices, configure one in the Android module and replace `task` with its test task, for example `pixelApi35DebugAndroidTest`; Gradle provisions and starts it. Run `./gradlew :app:tasks --all` from the Android Gradle root to find the task name.

Instrumentation runs the whole configured task; only selected anchored tests are recorded. Stele clears old XML under each selected module's `build/outputs/androidTest-results` before the task graph runs, disables task reuse, the build cache and configuration cache for that invocation, and copies fresh XML (including nested connected/managed-device folders) into its temporary reports at build completion. Failed tasks may still provide per-test results; tests absent from an unfinished task fail with the process output. Named tasks must write standard AGP JUnit XML there. Android build output remains in the module's `build` folder. Avoid simultaneous instrumentation runs against the same module. A runner `match` such as the one above also makes deeply nested native test folders discoverable; a passing native run alone does not resolve an anchor.

For iOS XCTest and XCUITest, `destination` already supports iOS Simulator specifiers. Add entries for the relevant test targets to `runners`, for example:

```json
{
  "runner": "xcodebuild",
  "match": ["apps/ios/AppUITests/**/*.swift"],
  "project": "apps/ios/App.xcodeproj",
  "scheme": "App",
  "target": "AppUITests",
  "destination": "platform=iOS Simulator,id=YOUR-SIMULATOR-UDID"
}
```

For XCTest use the corresponding `AppTests` match and target; for a workspace replace `project` with `workspace`. On a Mac with Xcode and an installed iOS Simulator runtime, find a destination with `xcrun simctl list devices available` or `xcodebuild -showdestinations -project apps/ios/App.xcodeproj -scheme App`. Replace the UDID above, ensure the shared scheme includes the test target, and run `stele test --change <change>`. A name/OS destination such as `platform=iOS Simulator,name=iPhone 17,OS=latest` also works when that device exists. The default remains `platform=macOS` when `destination` is omitted. Stele passes `-only-testing` selectors and reads per-test XCTest/XCUITest outcomes from the `.xcresult` bundle with `xcresulttool` (Xcode 16 or newer).

The runner tests in `internal/stele/gradlerunner_test.go` and `internal/stele/swiftrunner_test.go` use fake commands and XML/result-bundle trees; they require no emulator or Simulator. These execution results do not produce native UI screenshots or replace `@captures`/`@presents` producers.

#### Attachments

Executions of Playwright tests record the attachment files their reports list, such as videos, traces, and screenshots, as `attachments`: `{ "name", "contentType", "path" }` with the path relative to the repository root, in report order without duplicates. Attachments with an inline body or outside the repository are left out, and evidence never contains attachment content. Executions without attachments omit the field.

### Inputs of an execution

Every execution is bound to its own **input set**: the files and language adapters that can change its result. An execution is stale exactly when the digest of its input set, computed from the current repository, differs from the recorded one, so editing a guide, a specification, or a module no test reaches leaves every outcome current.

An execution's input set is computed when its test runs, from its **seed files**: the test file and the files of every `@implements` anchor of the requirements whose scenarios it proves. With scope `scoped`, it contains:

- the seed files and every file they reach through the dependencies the [language adapters](/reference/language-adapters#dependencies) resolve, of every kind (`static`, `dynamic`, and `type`), following import cycles once;
- for a Go file, every file of its package's folder, with the subfolders that are not packages themselves, such as `testdata` and embedded assets; a resolved folder that is not a Go package brings its whole tree, without `.git`, `dist`, and `node_modules`; neither brings the files of a [nested Stele project](/reference/language-adapters#nested-stele-projects) below it;
- the configuration that affects the run: `stele.config.json`; every `package.json`, `package-lock.json`, `npm-shrinkwrap.json`, `pnpm-lock.yaml`, `pnpm-workspace.yaml`, `yarn.lock`, `bun.lock`, and `bun.lockb` from each member's folder up to the root; the `tsconfig*.json` and `jsconfig*.json` files there when the set has a TypeScript or JavaScript file, and `go.mod`, `go.sum`, `go.work`, `go.work.sum`, and `vendor/modules.txt` when it has a Go file; `Package.swift`, `Package.resolved`, and each `*.xcodeproj/project.pbxproj` with its `project.xcworkspace/xcshareddata/swiftpm/Package.resolved` when it has a Swift file; the configuration files of the test's runner in the root and the runner's working directory (`vitest.config.*`, `vitest.workspace.*`, and `vite.config.*` for Vitest, `jest.config.*`, `babel.config.*`, and `.babelrc` for Jest, `playwright.config.*` for Playwright), and the `.env` and `.env.*` files there; files that a configured runner's `command` names; and the files the adapters report reading;
- the files that a matching [`inputs`](#declared-inputs) entry declares;
- the name, version, and artifact digest of every adapter that analyzed a member.

A file reached this way that anchor discovery does not scan is analyzed only for its dependencies and never contributes anchors. Each file is analyzed and read at most once per command, however many executions share it.

When the import graph cannot bound what a test reaches, the execution uses the **repository input set**, with scope `repository`, and records each reason as `widened`:

| Code | When |
|---|---|
| `unresolved-dependency` | A member has a dependency that resolves to no repository path and is not external. External means a Node.js built-in module (`node:fs`, `fs/promises`), a package that a `package.json` of the file's folder or above declares in `dependencies`, `devDependencies`, `peerDependencies`, or `optionalDependencies`, the Go standard library, a module the root `go.mod` requires that no local `replace` and no `go.work` redirects, or a [Swift module from outside the repository](/reference/language-adapters#external-swift-modules). A dependency of another language is never external. The reason names the file, line, and specifier, such as a bundler alias `@/lib/format` that no `tsconfig.json` `paths` entry resolves |
| `unanalyzed-file` | A member could not be analyzed |
| `undeclared-e2e` | The evidence is `e2e`, or has no level, and no `inputs` entry matches the test file: such a test reaches the product through its entry point, not its imports |

The repository input set holds the files below `bin`, `cmd`, `internal`, `pkg`, `src`, `public`, `tools`, `tests`, `scripts`, `Sources`, and `Tests`, the Swift files of [Xcode project folders](/reference/language-adapters#swift-folders), the target folders, and the test runners' folders, without test output and without `.build`, `.swiftpm`, `DerivedData`, `.gradle`, `.kotlin`, a `build` folder beside a Gradle build or settings file, `node_modules`, `dist`, and the contents of `.xcodeproj` and `.xcworkspace` bundles, and without [nested Stele projects](/reference/language-adapters#nested-stele-projects), whose extension an enabled language adapter handles (so `.ts`, `.tsx`, `.mts`, `.cts`, `.js`, `.jsx`, `.mjs`, `.cjs`, and `.go` with the built-in adapters) or that are `.json`, `.yaml`, `.yml`, or `.md` files; the Go files and `server.mjs`, `package.json`, `package-lock.json`, `go.mod`, `go.sum`, `docs/.stele/config.toml`, and `stele.config.json` in the root; and every adapter that handles one of them. It never contains `openspec/`: a specification or plan edit changes no test result, and [plan approvals](#stele-approve) go stale on their own digest. Nor does it contain an untracked file Git ignores (through a `.gitignore` file, `.git/info/exclude`, or the global excludes file), such as the state or output a test run writes: a tracked file stays even when an ignore pattern matches it, and a project outside a Git worktree is not filtered. Scoped input sets keep every file they reach or declare, ignored or not. The report's `repository.inputDigest` is its digest.

What Stele cannot see: protocol version 1 does not report a dependency whose specifier is not a literal (`import(name)`), files a test reads at runtime, processes it starts, or services it calls. Declare them.

#### Declared inputs

`stele.config.json` may list `inputs`, each entry an object with `tests`, globs that select test files, and `files`, globs that select repository files, in the glob syntax of `runners` `match`:

```json
{
  "inputs": [
    { "tests": ["e2e/**/*.spec.ts"], "files": ["apps/web/**", "packages/ui/**", "docker-compose.yml"] },
    { "tests": ["internal/**/*_test.go"], "files": ["fixtures/**"] }
  ]
}
```

For every execution whose test file a `tests` glob matches, the existing files the entry's `files` globs match are members of its input set, and end-to-end evidence stays scoped instead of using the repository input set. `"files": ["**"]` makes the matching tests depend on every repository file. The `files` globs also reach into [nested Stele projects](/reference/language-adapters#nested-stele-projects), which every scan skips: declare a fixture project that tests read, such as `{ "tests": ["apps/editor/test/**"], "files": ["apps/editor/test/fixtures/**"] }`, so the tests go stale when it changes. An unknown field, a missing or empty list, an absolute glob or one that leaves the root, or a value of the wrong type makes every command exit with code `2`, such as `invalid inputs in stele.config.json: inputs[0]: files must list at least one glob pattern`.

#### Why evidence is stale

Wherever Stele shows a stale execution, it also says why, from the recorded input set and the current one: the JSON report (`execution.reason` of a scenario), the human report's stale tests, the [link index](/reference/link-index), the language server's diagnostic and hover, the [review snapshot](/guide/mcp-review) (`execution.staleReason` of an evidence entry and the `execution-stale` attention item), and the project snapshot. A reason lists its `codes` in this order, with their details:

| Code | Details |
|---|---|
| `inputs-changed` | `changed`, `added`, and `removed`: the member files whose content changed, that entered, and that left the set, each `{ "files", "total" }` with at most fifty files in path order |
| `adapters-changed` | `adapters`: each adapter whose name, version, or artifact digest differs, with its `recorded` and `current` identity |
| `scope-changed` | `scope`: the `recorded` and `current` scope and the current `widened` reasons |
| `evidence-format` | `schemaVersion`: the version of evidence recorded before scoped inputs |

People read it in one line that names at most three files: `stale: src/money.ts changed`, `stale: src/a.ts, src/b.ts, src/c.ts and 4 more inputs changed`, `stale: stele-go changed from 0.1.0 to 0.2.0`, or `stale: recorded before scoped inputs (evidence schema 4)`. A reason never changes a verdict.

### Evidence schema 5

Evidence files have schema version `5`. Each execution records, next to its `path`, `selector`, `scenarioIds`, `evidenceIds`, `outcome`, and `reason`: `inputDigest`, the digest of its input set; `seeds`, its seed files other than the test file; `endToEnd` when its evidence is end-to-end or has no level; `widened` when it uses the repository input set; and `testedRevision`, the revision it ran at. `inputSets` lists every input set an execution uses, once, ordered by digest: its `digest`, `scope`, `files` as a map from path to the SHA-256 of the file's content (or `absent`), and `adapters`. The file-level `inputDigest` is the digest of the repository input set. A digest is `sha256:` and the SHA-256 of the canonical JSON of the recipe `stele-inputs/1`, the scope, every file with its content digest, and every adapter identity, in byte order.

`languageAdapters` lists every [language adapter](/reference/language-adapters#how-stele-uses-an-analysis) that analyzed a file of the run, ordered by name, with its `name`, `version`, `source` (`built-in` or `configured`), `artifactSha256`, and `outputDigest`.

Files of schema versions 1 to 4 are still read, and every one of their executions is stale with reason `evidence-format` until the next `stele test`. A `stele test` that merges into such a file writes version 5. An older Stele that reads version 5 evidence reports it stale, never current.

With [`artifactStorage`](#artifact-storage) configured, each attachment of an execution also records the `digest` and `bytes` of its file as the run left it, and gains `remote` once `stele artifacts push` stored it; an attachment whose file cannot be read has no digest. Without it, attachments carry only `name`, `contentType`, and `path`.

## `stele validate`

Runs OpenSpec strict validation, scenario tests, and implementation verification as one gate. Default outputs are `artifacts/test-results.json` and `artifacts/verification-report.json`; `--evidence-file` and `--report-file` choose others. The implementation verification uses the evidence of this run. Its JSON output has the same `verdicts` as the report.

Use repeatable `--path` with explicit `--specs` to validate selected capabilities:

```sh
stele validate --specs --path domain/deals --path catalog
```

A capability folder is relative to `openspec/specs/` and includes every specification at or below it. Nested folders match on path segments, so `domain/deals` excludes `domain/deals-archive`. As in review, you can also pass an exact project-relative specification file or a contained absolute specification file. Trailing slashes are normalized. Repeated and overlapping paths select a union, running each linked test once; `--target` further narrows applicable evidence.

Strict OpenSpec validation, execution, and verification cover only that selection. Human reports and Markdown/step summaries name the selected paths. Unrelated stored evidence is retained, current passing results can be reused, and `--force` reruns selected tests. Findings solely attributable to unselected capabilities are excluded; fatal shared-input failures remain fatal.

Every path must match. Empty, unknown, or outside-project paths exit with `2` before gate stages or output writes, even when another supplied path is valid. `--path` cannot be combined with `--change` or `--all`, or used without explicit `--specs`. Without `--path`, output and behavior are unchanged.

The fast stages run first: OpenSpec strict validation, then a check of the specifications, plan approval, and linkage without evidence, whose result appears in the progress output, so an unapproved plan shows before the tests start. The tests run next, and the final verification uses their evidence. The files written and the exit code do not depend on this order. The report lists warnings as well as errors.

## `stele check`

One CI gate for a scope. It runs three steps and always runs all of them, even when an earlier one fails:

1. **Verification-IDs**, as `stele ids --check` does, for every selected scope, including the current specifications.
2. **Annotations**, as `stele annotate --check` does.
3. **Validation**, as `stele validate` does, with `--all`, `--report-file`, `--evidence-file`, `--strict-versions`, and the output options passed through.

With `--summary-file` or in GitHub Actions, `check` writes one [pull request summary](#pull-request-summary) for the whole run, and names a failed ID or annotation step in its verdict.

```bash
npx stele check --change todo-basics   # while a change is in progress
npx stele check --specs                # after archiving
npx stele check --all                  # CI: current specifications and every active change
```

The output starts with one line per step, lists missing IDs and annotations below their step, prints the validation report, and ends with one verdict line:

```text
stele 0.1.0-rc.4 · check · change todo-basics

  ✗ Verification-IDs    1 heading without a Verification-ID; run `stele ids`
      openspec/changes/todo-basics/specs/todo/spec.md:18 scenario "Trim whitespace"
  ✓ Annotations         1 file annotated
  ✓ Validation          passed
  …
✗ FAILED  check · change todo-basics — verification-ids
```

The exit code is the worst of the steps: `2` when a step could not run, else `1` when a step failed, else `0`. With `--json`, standard output is `{schemaVersion, verdict, exitCode, steps}`, where each step has `step` (`ids`, `annotate`, `validate`), `exitCode`, `result` (the step's own JSON: one `stele ids --json` document per scope, the `stele annotate --json` document, and the `stele validate --json` document or `--all` array), and `error` when it could not run.

With `--specs`, OpenSpec validates all specifications with `openspec validate --specs --strict`.

In GitHub Actions, `check` also annotates each missing Verification-ID at its heading and each specification file without a valid annotation; see [GitHub Actions annotations](#github-actions-annotations). [Continuous integration](/guide/continuous-integration) has a workflow that runs `stele check --all`.

## `stele index`

Prints a deterministic JSON link index for editors and review tools: every requirement and scenario with its text, structured steps, and source location; every code and test anchor with its status; the planned evidence with its approval state; and the last execution outcome of each piece of evidence, marked `stale` when inputs changed since. It writes to standard output, or with `--output-file PATH` to that file. `--json` is accepted for symmetry; the output is always JSON. Identical inputs give identical bytes, without timestamps.

With `--change`, the index also includes the current specifications, and every item is labelled with its scope. With `--specs`, only the current specifications are included, and with `--all`, the current specifications and every active change. See [Link index](/reference/link-index) for the document format.

### Implementation flows

An `@implements` anchor can append a step and a description to its requirement ID, and a `@verifies` anchor a description to its evidence ID:

```ts
// @implements req.checkout.123456789abc.1 Validate basket
export function validateBasket(cart: Cart): void {}

// @implements req.checkout.123456789abc.2 Reserve inventory
// @implements req.payment.abcdef012345.1 Authorize the card
export async function reserveAndAuthorize(order: Order): Promise<void> {}

// @verifies scn.checkout.abcdef012345.unit.2 Covers the declined-card case
void test("declines an expired card", () => {});
```

- The first token after the annotation is the identity. For `@implements` it is the requirement ID, optionally followed by `.<step>`, a positive number without a leading zero. For `@verifies` it is the full evidence ID; a suffix such as `.unit.2` is part of the evidence ID, never a step.
- The rest of the comment line, trimmed, is the optional description. A second anchor on the same line ends it.
- A step suffix that is zero, has a leading zero, is signed, or is followed by another segment, such as `.0`, `.01`, `.-1`, or `.2.extra`, fails with `ANCHOR_FLOW_INVALID` at the anchor. That anchor links nothing, so it cannot satisfy its requirement.
- Numbering is advisory. Gaps, repeated steps, and different descriptions in one step are allowed, and one declaration can carry anchors for several requirements.
- Steps and descriptions never create requirements, scenarios, evidence entries, approvals, or test selections, and never change linkage or an execution outcome. Unnumbered anchors without a description are read exactly as before.

The index lists the flow of a requirement as [`implementationFlow`](/reference/link-index#implementation-flows), and the language server shows it on the requirement's hover card. Numbered anchors need a Stele release that reads them: update the pinned `@jensvansteen/stele-spec` before adding steps, because an older release reads only the requirement ID. Removing the steps and descriptions again needs no migration.
## `stele review`

Prints one canonical `ReviewSnapshotV1` from saved repository state, for the phase that `--phase plan` or `--phase implementation` selects (default `implementation`). A plan snapshot contains the change's proposal, delta specifications, design, tasks, and every proposed verification entry. An implementation snapshot contains readable specification prose, requirement-owned implementation sources with their ordered flow, scenario-owned evidence with bounded excerpts, exact run state with the attachments each stored execution recorded, and source comparison. Both carry independent plan approval, linkage, execution, and human review states, the ordered attention list with its total, the actions the server offers, and a digest for concurrency checks. It writes JSON to standard output or the same bytes to `--output-file PATH`; `--json` is accepted for consistency.

Choose exactly one owning scope with `--change ID` or `--specs`. Without either flag, Stele uses the configured change. A plan review needs a change. Narrow the snapshot with:

| Option | Meaning |
|---|---|
| `--phase PHASE` | `plan` or `implementation` (default). |
| `--path SPEC` | Include one specification file in the selected scope, or, with a capability folder relative to `openspec/specs/` such as `domain/deals`, every specification of the scope whose capability is that folder or lies below it. Absolute paths must remain inside the project, and a folder that selects nothing is rejected. |
| `--requirement ID` | Include one unambiguous requirement and its scenarios. |
| `--scenario ID` | Include one unambiguous scenario and its owning requirement. |

`--requirement` and `--scenario` are mutually exclusive. A path can disambiguate an ID when the same stable ID occurs in more than one specification. An unknown phase, a plan phase without a change, and invalid, ambiguous, or outside-root selections exit with code `2`, name the invalid selection, and write no snapshot.

The digest covers the phase, scope, and selection and the reviewed saved inputs: for a plan, every planning artifact and the verification plan; for an implementation, specification prose, plan entries and approvals, anchors, excerpts and the digest of every linked source file, execution evidence, and the repository input digest. It excludes the digest field itself, the revision, the worktree state, attention, and human review records. Identical inputs produce byte-identical output and the same digest. See [MCP review](/guide/mcp-review) for the contract.

## `stele open`

Opens the full review of a change or the current specifications in your browser, from local repository state. It takes the same scope, `--phase`, `--path`, `--requirement`, and `--scenario` options as [`stele review`](#stele-review), composes that review first, and exits with code `2`, before listening, when the selection is invalid.

It then starts a local review host on `127.0.0.1` at a port the operating system chooses, prints one URL on standard output, and opens that URL in the system browser (`open` on macOS, `xdg-open` on Linux). The URL contains a random 256-bit session token and is valid only while the command runs. Status lines go to standard error.

| Option | Meaning |
|---|---|
| `--no-browser` | Print the URL without starting a browser. When the browser cannot be started, Stele says so and keeps serving. |
| `--idle-timeout DURATION` | Stop after this long without a request, such as `10m` (default `30m`). `0` never stops. A request in progress, such as an evidence run, keeps the host running. |
| `--port N` | Listen on `127.0.0.1:N` (1 to 65535) instead of a port the operating system chooses. A port in use exits with code `2`. |
| `--renderer DIR` | Serve the renderer from `DIR`, the `dist` directory of a local `@stele/review-ui` build, instead of the embedded renderer: `full/` for a review, `workspace/` for `--workspace`. Every file is checked before listening. Release builds embed both entries; a build without an embedded renderer needs this option and otherwise exits with code `2`. |
| `--workspace` | Serve the whole project to the browser workspace instead of one review. It cannot be combined with `--change`, `--specs`, `--phase`, `--path`, `--requirement`, or `--scenario`. See [The browser workspace](/guide/mcp-review#the-browser-workspace). |
| `--origin URL` | With `--workspace` only: accept exactly this `https` origin, such as `https://machine.tailnet.ts.net:7443`, from Tailscale Serve instead of `127.0.0.1:<port>`, for the tailnet logins `review.remote.people` in `stele.config.json` maps to people, each a name and optionally an email. See [Remote review through Tailscale Serve](/guide/mcp-review#remote-review-through-tailscale-serve). |
| `--media local\|storage` | Where the host serves media from. `local` (default) serves the workspace file first and fetches from artifact storage only when it is missing. `storage` fetches every medium from the configured bucket first and serves the workspace file only when the bucket does not have the object. Overrides `review.media` in `stele.config.json`. See [Media from artifact storage](/guide/mcp-review#media-from-artifact-storage). |

The browser review can switch between the plan and implementation phases, refresh, run an offered run action, approve explicitly chosen plan entries, and record an `approved` or `changes-requested` decision. Every action names the digest the reviewer saw and goes through the same services as `stele approve` and MCP: a stale digest writes nothing. Decisions made there record `via: ui` and the reviewer: Git's `user.name` and `user.email` for the local host, and the person `review.remote.people` maps the tailnet login to for a remote request, never the login itself. See [Who decided and how](#who-decided-and-how).

The host serves every medium the review references from the workspace first: screenshots, diffs, recordings, design coverage thumbnails, committed baselines, design images, and Playwright attachments. When a file is missing and [`artifactStorage`](#artifact-storage) is configured, it fetches the object from that bucket with `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` from its own environment, checks its size and digest, and serves it from its own address; the browser never sees a storage link. Fetched files stay in a temporary directory that the host removes when it stops.

To review exactly what the bucket holds, choose `--media storage`, or set it for the project:

```json
{ "review": { "media": "storage" } }
```

The command-line option overrides the setting, for example `--media local` to work offline in a project that sets `storage`. With `storage`, the host fetches every medium from the bucket first, even when the workspace has it, and serves the workspace file only when the bucket answers that the object does not exist. Any other storage failure, such as a denied key, an unreachable service, or bytes that do not match the digest, shows the medium as unavailable rather than falling back to the workspace. `stele open` with `storage` exits with code `2` before listening when `artifactStorage` is not configured, or when `AWS_ACCESS_KEY_ID` or `AWS_SECRET_ACCESS_KEY` is unset. Any value other than `local` or `storage`, for the option or the setting, also exits with code `2`.

Ctrl-C or the idle timeout stops the host and exits with code `0`; an evidence run in progress is cancelled and writes no evidence. A build without the embedded review renderer, such as a contributor build, refuses with exit code `2` and points to `stele review --json` and `stele mcp`. See [Review in the browser](/guide/mcp-review#review-in-the-browser) for the host's security model and routes.

## `stele project`

Prints the canonical [`ProjectSnapshotV1`](/reference/project-snapshot) of the whole project: every current capability with its requirements, scenarios, implementation and test locations, and evidence state, every active change with its lifecycle stage and what blocks the next one, the ordered project attention, and a UI verification summary when UI plans exist. It writes JSON to standard output or the same bytes to `--output-file PATH`; `--json` is accepted for consistency. Composing it never runs a test or writes anything else.

| Option | Meaning |
|---|---|
| `--outline` | List every capability with its purpose, changes, and counts, without requirements. |
| `--capability ID` | Present this capability, a directory under `openspec/specs`, in full and the others as in the outline. Repeatable. |

Every page carries the same digest for the same repository state. An unknown capability, `--outline` with `--capability`, and `--change`, `--specs`, or `--all` exit with code `2` and print no snapshot.

## `stele plans`

Lists every plan of the repository, not only the checkout you are in, as a version 1 plan catalog. `--json` prints the catalog; without it, one line per plan and the state of each optional source. Listing reads Git objects and refs only: it checks nothing out, fetches nothing, changes no checkout, index, or ref, and never runs a hook, a test, a language or source adapter, OpenSpec, or an advisor.

| Source | What it lists |
|---|---|
| `checkout` | The active changes of the checkout's last commit. |
| `working-tree` | The checkout's uncommitted work, one item per change whose files it touches, with `head: "working-tree"` and the commit it is on as `revision`. Uncommitted work is never shown as a commit. |
| `worktree` | The changes at the head of every other linked worktree, with its `path` and whether it has `uncommitted` work. |
| `branch` | The changes at the head of every local branch no worktree has checked out, including work that was never pushed. |
| `remote-branch` | Every branch the remote advertises, with or without a pull request, asked with a bounded `git ls-remote` that fetches nothing. A head that is not in the local object store is one item with `inspection: "not-fetched"` and the note “not fetched — plans not inspected”: no change ID, stage, or approval counts are guessed. When the remote cannot be asked, the cached remote-tracking refs are listed with `cached: true` and `freshness: "unknown"`. |
| `pull-request` | Every open pull request of the remote's base repository, listed through your own installed and authenticated `gh` (`gh pr list`, read-only). Each item carries the `pullRequest` number, title, URL, draft flag, base and head branch, head revision, fork flag, and the change IDs its files under `openspec/changes/` touch; its stage is shown only when the head is already present locally, and otherwise it says “not fetched”. |

Each item names its `repository` (the common Git directory), `changeId`, `head`, and `source`. The same change on two heads is two items, and heads at the same revision share one reading of the plan files, which the workspace host keeps per revision. `stage` comes from the plan files alone: `planned` until every evidence entry is approved (with `planApproval` counts), `approved` until a task is checked (with `tasks` counts), then `implementing`. Verification and human review need the project's evidence, so they show once the plan is opened.

`sources.remote` and `sources.pullRequests` each report `available`, `offline`, `unauthenticated`, `denied`, or `unavailable` with a `reason`; a failed source never looks like an empty list, and local plans are listed without a network, `gh`, or Stele Cloud. Stele stores no credential and prints none. Pull request data stays in the catalog: project and review snapshots and their digests do not change.

`worktrees` lists the worktrees Stele created to open plans, with their `kind` (`review` or `work`), `path`, `revision`, `branch`, `created` time, and `uncommitted` status. Stele records them in `stele-worktrees.json` in the common Git directory, never in the repository tree, and creates them in a visible sibling folder `<repository>.stele-worktrees/{review,work}`, or below `repositoryPlans.worktreeRoot` in `stele.config.json` (relative to the project):

```json
{ "repositoryPlans": { "worktreeRoot": "../plan-worktrees" } }
```

`stele plans remove PATH` removes such a worktree only when Stele created it and it has no uncommitted work, without forcing anything; its branch and commits stay. A worktree you created yourself, or one with uncommitted work, is refused with its reason and exit code `2`. Stele never cleans up while listing, opening, or serving plans.

Plans are opened from the [workspace host](/guide/mcp-review#review-in-the-browser) with `POST api/plans/open`.

## `stele advise`

```bash
stele advise --change ID [--phase plan|implementation] [--json]
stele advise --change ID [--phase plan|implementation] --print-input
stele advise --record FILE [--change ID] [--phase plan|implementation] [--json]
```

Produces or records an [advisory](/guide/advisory-review): a model-authored overview of what deserves a reviewer's attention, which never changes a verdict. Without `--record`, it runs the command in `advisory.command` of `stele.config.json` from the project root with the [advisor input](/reference/advisory#advisor-input) on standard input, sets `inputDigest`, `generatedAt`, and `generator.requestedBy` (`cli`), validates the [AdvisoryV1](/reference/advisory) document the command prints, and stores it in `openspec/changes/ID/advisory/PHASE.json`, replacing the previous advisory of that phase. `--phase` defaults to `implementation`. `--print-input` prints the input and runs nothing. `--record FILE` validates and stores an advisory produced elsewhere, only when its `inputDigest` is the current digest of its change and phase; `--change` and `--phase` then only restrict what the file may name.

| Option | Meaning |
|---|---|
| `"advisory": { "command": [...], "timeoutSeconds": N }` | The advisor, an argument list run without a shell; `timeoutSeconds` is 1 to 3600, default 300. |
| `--json` | Print the stored advisory as the review snapshot carries it, with its `state`. |

A failing advisor, a timeout, more than 1 MiB of output, invalid output, a stale record, another advisor running in the project, or an interrupt exits `1`, names the reason, and writes nothing. A missing command, an unknown change, and invalid options exit `2`.

## `stele events`

```bash
stele events [--since ID] [--change ID] [--kind KIND]... [--json]
stele events --wait [--since ID] [--timeout DURATION] [--change ID] [--kind KIND]... [--json]
```

Lists the [agent events](/reference/events) of the project in feed order: plan approvals and rejections, review decisions, UI mapping approvals, and archives, from every active and archived change. `--since ID` lists only the events after that event ID, `--change` one change's events, and `--kind` (repeatable) only those kinds. `--json` prints `{ schemaVersion, events, cursor, timedOut, problems }`; pass `cursor` as the next `--since`. Each `plan.approved` event carries a derived `approvalCurrent`. A file that is not a valid event is left out and named in `problems` (and as a warning in text output); it never changes the exit code.

`--wait` blocks until an event matching the filters is ordered after `--since` (or after the newest stored event), then prints the new events and exits `0`. After `--timeout` (default `10m`, at most `1h`) it prints none, sets `timedOut`, and also exits `0`, so a loop can be `stele events --wait --since "$cursor" --json`. A malformed `--since`, an unknown kind, or a timeout out of range exits `2`. Events never change a verdict.

## `stele annotations`

```bash
stele annotations [--change ID] [--json]
stele annotations clear [--change ID | --id ID...]
```

Lists and clears the [annotations](/reference/events#annotations) of the project: the notes a reviewer left for a coding agent in the browser workspace. They are held outside the project, in the user's state directory, so nothing in the repository changes and no digest, verdict, or exit code reads them; an annotation is context for an agent, never a decision.

The list shows each note oldest first with its anchor, where its text is now (`path:line`), its author, and its note, and marks one whose text moved, changed (the agent then sees the requirement or scenario it falls back to), or is missing. `--change` lists one change's notes. `--json` prints `{ schemaVersion, notice, annotations }`, each annotation with its `current` location and text, the document the workspace host and the MCP tool serve.

`clear` removes a change's notes (`--change`) or the named ones (`--id`, repeatable), exactly one of the two, and says how many it removed; `--json` prints `{ schemaVersion, cleared }`. An unknown ID exits `1`, names it, and removes nothing; an invalid invocation, such as both options or neither, exits `2`. There is no command that creates a note: a person leaves it in the review.

## `stele github publish`

```bash
stele github publish --from DIR [--base REF] [--dry-run] [--output-file PATH] [--json]
```

Publishes, from GitHub Actions with the job token in `GITHUB_TOKEN`, one check run per report and summary pair in `DIR`, the mapping of the pull request's review comments to Verification-IDs, the managed `stele:` labels, and, with `github.dispatch`, a `repository_dispatch` per pushed event. `--base` is the pull request's base reference (default `origin/$GITHUB_BASE_REF`). `--dry-run` plans everything offline, needs no token, and prints the publication document; `--json` prints it after publishing and `--output-file` writes it: `{ schemaVersion, repository, pullRequest, headSha, skipped, changes, checkRuns, comments, labels, dispatched, failures }`. Without a token, outside Actions, or for a forked pull request it sends nothing and exits `0`; failed requests exit `2` after the others. See [Check runs, review comments, and labels](/guide/continuous-integration#check-runs-review-comments-and-labels).

| Setting | Meaning |
|---|---|
| `"github": { "checkRuns": true, "comments": true, "labels": true, "dispatch": false }` | Which parts publish; the values shown are the defaults. Any other key exits `2`. |

## `stele mcp`

Runs a local MCP server over standard input and output for one required `--root PATH`. Standard output contains only MCP protocol messages and logs use standard error. The canonical root is fixed for the session; tool arguments cannot choose another project.

The server exposes `stele_list_reviews`, `stele_get_review`, `stele_open_review`, `stele_get_project`, `stele_get_app_map`, `stele_run_evidence`, `stele_approve_plan`, `stele_record_review`, `stele_record_advisory`, `stele_list_events`, `stele_list_annotations`, and `stele_clear_annotations`. It returns structured review data without requiring a renderer. Renderer-enabled builds additionally expose the `ui://stele/review/v1` MCP Apps resource and `stele_open_full_review` for a digest-checked loopback full review. Mutations require the phase, explicit IDs or targets, reviewer identity where applicable, and the current review digest. See [MCP review](/guide/mcp-review) for host setup, persistence, and the distinction between plan approval and human sign-off.

## `stele artifacts`

Stores the artifacts Stele's records and plans reference in a private S3-compatible bucket, and hands out short-lived links to them. It needs [`artifactStorage`](#artifact-storage) in `stele.config.json`; without it both commands exit with code `2`.

It stores every visual and evidence asset:

- the attachments of the evidence file, such as Playwright videos, screenshots, and traces;
- the capture and preview media of `artifacts/ui/results.json` and `artifacts/ui/preview/results.json`: expected images, including committed baselines, actual images, diffs, recordings, and accessibility and interaction outputs;
- the design coverage thumbnails of the stored inventories under `artifacts/ui/inventories/`;
- the design files of provider `file` that the UI plans under `openspec/` and the inventories of their scopes name.

Generated records (the evidence, the UI results, and the stored inventories) gain a `remote` reference; committed files, such as UI plans, baselines, and design files, are never changed, so a design file named only in a plan is checked with a `HEAD` on every push.

**Automatic upload.** With `upload` at its default `auto`, every command that writes evidence (`stele test`, `stele validate`, `stele check`, and the review host's run action) or UI records (`stele ui discover` and `stele ui capture`, with or without `--preview`) uploads, after writing its records, exactly the artifacts those records reference, by the push rules below. Discovery uploads the thumbnails of the inventories it stored and the design files of its `file` scopes. An upload never changes a test outcome, capture status, verdict, or review snapshot. Each artifact that is not stored, for whatever reason, is reported on standard error with its outcome, digest, and path, followed by one line with the count that names `stele artifacts push` to retry; missing credentials are named once and send no request. When `GITHUB_ACTIONS` is `true`, the count is also a `::warning` annotation.

| `upload` | Behavior |
|---|---|
| `auto` | Upload after every run that records artifacts; a failed upload is a warning and the exit code stays the command's own. |
| `required` | As `auto`, and a command that would exit with code `0` exits with code `1` when any artifact of its run is not stored, after writing all its records. Use it when every runner has credentials. |
| `manual` | Upload only with `stele artifacts push`. |

| Command | Meaning |
|---|---|
| `stele artifacts push` | Upload every artifact listed above, with the evidence of `artifacts/test-results.json` or `--evidence-file`, once, by content. Positional digests narrow the push; a digest nothing references exits with code `2` before any request. Use it to backfill what an automatic upload missed. |
| `stele artifacts url DIGEST` | Print a presigned `GET` link to the digest's object, computed offline. `--expires` takes a duration such as `10m` or a number of seconds, from `1s` to `maxUrlExpirySeconds`, default 15 minutes. With `--json` it prints `digest`, `key`, `expires`, and `url`. |

**Push.** Artifacts are handled one at a time in digest order, each digest once:

1. Local checks come first, without a request: `not-digested` when the record has no digest, `missing` when the file does not exist in the project, `too-large` above `maxObjectBytes`, and `changed` when the file's SHA-256 no longer matches the record, such as a video a later run overwrote.
2. The object key is `<prefix>/sha256/<hex>`. A signed `HEAD` finds an existing object, which is `present`.
3. Otherwise one signed `PUT` sends the file with its recorded content type (a design file's image type from its leading bytes) and its SHA-256 as the signed payload hash, so the service rejects any other bytes. In the conditional form it also sends the SHA-256 base64-encoded as `x-amz-checksum-sha256` and `If-None-Match: *`, and the answer `412`, from a concurrent job, is `present`.
4. Every generated record of a stored digest gains `remote: {endpoint, bucket, key}`, and each changed record file is written atomically. `remote` holds no time, link, or credential.

`compatibility` chooses the form of the `PUT` for services that differ from AWS S3:

| `compatibility` | Behavior |
|---|---|
| `auto` | Send the conditional form. When the service answers it with `501`, or `400` with `NotImplemented`, `InvalidArgument`, or `InvalidRequest`, send one more `HEAD` and, when the key is still absent, one `PUT` in the plain form, each without retry; the rest of the run uses the plain form, and the output says the run fell back. |
| `strict` | Always send the conditional form; such an answer makes the artifact `failed`. |
| `plain` | Send `HEAD`, then a `PUT` without `If-None-Match` and `x-amz-checksum-sha256`, for a service that ignores or mishandles them. |

A service that silently ignores `If-None-Match` cannot be detected without overwriting an object, so choose `plain` for it. The plain form keeps the integrity check of the signed payload hash, and Stele still never sends a `PUT` for a key its `HEAD` found; the only race left is two jobs storing the same content at once, which writes identical bytes.

Stele never overwrites, deletes, copies, tags, or changes the access, lifecycle, versioning, retention, or Object Lock settings of an object or bucket. Network errors, timeouts, `429`, and `5xx` answers are retried twice, with at most 2 seconds of delay per request, then the artifact is `failed`; other client errors are not retried. After a `401` or `403` Stele sends nothing more and reports the remaining artifacts `not-attempted`. A failed upload leaves its records unchanged, so the next push retries it. Messages name the artifact, the HTTP status, and the service's error code, never a credential, signature, header, or link.

The output lists one line per artifact with its outcome, digest, and path, and the totals; `--json` prints the same facts, with `compatibility` (`conditional` or `plain`) and `fellBack`. `--dry-run` runs the local checks and lists each key, without credentials, requests, or writes; checked artifacts are `ready`. The command exits with code `0` when every artifact is `uploaded` or `present` (`ready` in a dry run), `1` otherwise, and `2` when credentials are missing.

**Links.** A link requests the recorded content type as the response content type. When no local record marks the digest as stored, `url` says so on standard error and still prints the link. Links are printed only on standard output and never written to a record, evidence, report, review snapshot, or annotation; when `GITHUB_ACTIONS` is `true`, `url` first prints `::add-mask::<url>` so the runner masks the link in later log lines. A link made with `AWS_SESSION_TOKEN` also stops working when the session expires.

**Credentials** come only from `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and optional `AWS_SESSION_TOKEN`, never from configuration, credential files, profiles, or instance metadata. Requests are signed with AWS Signature Version 4, implemented with the Go standard library; Stele adds no SDK.

## `stele language conformance`

Proves that a language adapter implements the [language-adapter protocol](/reference/language-adapters). It describes the adapter, then runs every protocol case and every case of a language the adapter describes from the package's `fixtures/language-adapter/v1`, or from `--fixtures DIR`, and the cases in `--cases DIR`. Each case runs in a fresh copy of its project; an analyze case must answer with the expected response and, run again with its files in reverse order, with the same bytes. The adapter command runs without a shell from the current directory, and is stopped after `--timeout` (default `60s`). It exits with `0` when every case passes, `1` when any fails, and `2` for invalid arguments or an adapter that cannot be described. `--json` writes the results, with each passed analyze case's output digest. The command reads no project and ignores `stele.config.json`.

## `stele sources`

Resolves, refreshes, and records the [sources](/guide/sources) that specifications and proposals reference. Every subcommand accepts `--root PATH` and `--json`, reads `stele.config.json`, and writes only `openspec/sources.lock.json` (and, for Git sources given by URL, the cache in `.stele/cache/sources/`). Verification never runs these commands or any adapter: it reads the lock and Git.

| Command | What it does | Exit code |
|---|---|---|
| `stele sources resolve` | Adds a lock entry for every reference in use without one: every reference whose resolve part is a locator (`<source>:<locator>`) of a source with an adapter, in current specifications, active changes' delta specs and proposals, and archived proposals. References without a resolve part, links, and `none` are never locked. Git sources are read at their pinned revision, `command` and `mcp` sources through their adapter in one request per source. References of `recorded` sources are listed as needing `stele sources record`. Removes entries no reference uses, fetches Git sources given by URL, and leaves every other entry byte for byte unchanged. | `0` when every reference in use has an entry, `1` otherwise |
| `stele sources refresh [--source NAME]` | Resolves every entry in use again. Unchanged text leaves the entry unchanged, except that a Git entry moves to the configured revision. Changed text is recorded as `drift` beside the recorded content, and a source that is not found as `missing` drift. Never edits a specification or proposal. | `0` when nothing in use has drift and every entry could be resolved, `1` otherwise |
| `stele sources accept SOURCE LOCATOR` | Makes the observed content of an entry's `changed` drift its content. | `2` for an entry without drift or with `missing` drift |
| `stele sources record SOURCE LOCATOR` | Reads `{"title", "text", "url"?, "version"?}` from standard input and records it for a `recorded`, `command`, or `mcp` source, as an entry with adapter `recorded`, or as drift of an existing entry with other content. `LOCATOR` is the text after `<source>:` in the reference. | `2` for invalid input, a `git` source, or a source without an adapter; `1` when it recorded drift |
| `stele sources conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] -- <command>` | Proves that a source adapter implements the [source adapter protocol](/reference/source-adapters), against the package's `fixtures/source-adapter/v1` and the cases in `--cases`. Every resolve case runs twice and must write the same bytes. | `0` when every case passes, `1` when any fails, `2` when the adapter cannot be described |

`stele.config.json` declares the sources:

| Field | Meaning |
|---|---|
| `sources` | Optional. An object from source name (a lowercase letter followed by lowercase letters, digits, or hyphens; never `none`) to its configuration: an optional `title` (a display name), and, to resolve locators, `adapter` (`git`, `command`, `mcp`, or `recorded`), `excerpt` (default `true`; `false` keeps excerpt text out of the committed lock), and the adapter's options. A source without `adapter` has only a `title`. Without `sources`, every source name is accepted as attribution. See the [source adapter reference](/reference/source-adapters#configuration). |
| `requireSources` | `off` (default), `warn`, or `error`: report `SOURCE_MISSING` for behavior a change adds, modifies, or renames without a source. |

## `stele lsp`

Runs the Stele language server: a Language Server Protocol server that reads JSON-RPC messages from standard input and writes them to standard output, for editors. Standard output carries only protocol messages; logs go to standard error. It takes no options; `stele lsp --help` prints its usage and exits with code `0`. It serves every workspace folder that contains `openspec/` or `stele.config.json`, with every scope, like `--all`. The session exits with code `0` on `exit` after `shutdown`, and with code `1` on `exit` or the end of input without `shutdown`.

Editors start it through a client, and can run tests through it with the same runner as `stele test`; see [Editor integration](/guide/editors) for the features, the capabilities they depend on, the commands, and the `stele/index` request.

## Every scope

`--all` on `verify`, `test`, `validate`, and `index` covers the current specifications and then every active change in `openspec/changes/` (archived changes excluded), in directory order. When there are no current specifications, that scope is skipped. `--all` cannot be combined with `--change`, `--specs`, or test selections; such a command exits with code `2` and checks nothing. It can be combined with `--target`.

`verify`, `test`, and `validate` check each scope separately and print its report under a heading, then a summary with every scope's verdict and one final line that names the failing scopes. Progress lines name the scope being checked.

```text
== current specifications ==
stele 0.1.0-rc.4 · validate · current specifications
…
✓ PASSED  current specifications

== change todo-basics ==
stele 0.1.0-rc.4 · validate · change todo-basics
…
✗ FAILED  change todo-basics — linkage (anchors) (1 unimplemented requirement)

Scopes
  ✓ PASSED  current specifications
  ✗ FAILED  change todo-basics — linkage (anchors) (1 unimplemented requirement)
✗ FAILED  1 of 2 scopes failed: change todo-basics
```

The exit code is the worst of the scopes: `2` when a scope could not be checked, else `1` when a scope failed, else `0`. With `--json`, standard output is an array with one `{scope, kind, exitCode, result}` entry per scope. An output file receives every scope in one file: `--report-file` an array of reports, and `--evidence-file` one evidence document that merges the scopes. `stele index --all` prints one index with every scope.

## Targets

`test`, `verify`, `validate`, `check`, and `index` accept `--target NAME`, repeatable, to cover only some of the [targets](/guide/targets) that `stele.config.json` configures, for example one CI job per target:

```bash
npx stele check --all --target android
```

- Only the scenarios and requirements that apply to a selected target are covered, with only the selected targets' plan entries, anchors, and tests.
- Specification, identity, and annotation findings are always reported for the whole scope, because a broken specification is everyone's problem.
- Specifications without a `targets` field describe the project as a whole, so they stay in scope with all their findings, entries, and tests.
- The human report's header and the JSON report's `selectedTargets` name the selection, and the target matrix shows only its columns.
- A name that the configuration does not know, or any `--target` in a project without targets, exits with code `2` before anything runs.

Without `--target`, commands cover every target. When a scope has targeted specifications, the human report adds a target matrix after the check lines: one row per capability with the passed and applicable scenarios per target, then up to ten scenario rows with a gap, and every targeted scenario with `--details`:

```text
  Target matrix          android    ios
  share                  1/2        3/3
    Share an empty list  ✗ missing  ✓ passed
```

Cells are `✓ passed`, `✗ failed`, `✗ missing`, `! unapproved`, `~ stale`, `○ not run`, or `n/a` when the scenario does not apply. The verification report adds a `targets` object with the `linkage`, `execution`, and `overall` verdicts of every covered target, and `evidenceTarget` on its test links. Neither appears without targets.

## Output file flags

`--evidence-file PATH` (`test`, `validate`) and `--report-file PATH` (`verify`, `validate`) name the output files. The earlier `--evidence PATH` and `--report PATH` keep working until 0.2.0 and print `stele: warning: --report is deprecated and will be removed in 0.2.0; use --report-file` to standard error without changing the exit code.

## `stele approve`

Records approvals for the pending and stale evidence entries of a version 2 plan. Each approval stores the approver, the date, a digest of the entry and the scenario's whitespace-normalized wording, `via`, the current revision when there is one, and the ID of the decision that approved it.

| Option | Meaning |
|---|---|
| (none) | In an interactive terminal, show each entry (scenario text, level, rationale, advisory placement, and for a stale entry what changed) and ask approve, reject, or skip. The answers are recorded as one decision with `via: cli`. |
| `--show` | Print the selected pending and stale entries and the review digest, and write nothing. Works without a terminal. |
| `--all` | In an interactive terminal, print the same summary and ask once whether to approve every entry shown. |
| `--all --expect-digest DIGEST` | Approve every entry that the summary with this digest showed, without prompts, with `via: cli`. |
| `--all --yes` | Approve every selected entry without prompts, with `via: cli`, bound to the plan as it is when the command starts. |
| `--confirmed-in-chat --expect-digest DIGEST` | Record a confirmation that a human gave in an agent conversation about the summary with that digest, with `via: agent-confirmed`. An agent may pass it only after an explicit yes. Without `--expect-digest` it approves nothing and exits with code `2`. The output names each approved entry. |
| `--skip ID` | With `--all` or `--confirmed-in-chat`: leave the entry out; the decision records it as skipped. |
| `--start`, `--no-start` | Record in the `plan.approved` [event](/reference/events) whether an agent may start implementing after this approval. Without either, `agents.onPlanApproved` in `stele.config.json` decides: `"ask"` (the default) or `"start"`. The intent is never part of the approval itself, and it opens nothing. |
| `--group KEY` | Group by `capability`, `requirement`, `scenario`, `level`, or `target`. With `--show`, print one line per group with its counts and every stale entry in full. Without `--show`, in an interactive terminal, ask once per group (see [Grouped review](#grouped-review)). Not combined with `--all`, `--yes`, `--confirmed-in-chat`, `--expect-digest`, or `--skip`. |
| `--evidence ID`, `--scenario ID`, `--requirement ID`, `--level LEVEL`, `--capability NAME`, `--target NAME` | Limit the selection; repeat the option or separate values with commas. An entry is selected when it matches one value of every option given. `--capability` also selects the capabilities below it, such as `catalog/search` for `catalog`; `--target` selects the entries planned for that target. A capability or target the scope does not have exits with code `2`. |
| `--by NAME` | Approver name; defaults to `git config user.name` |
| `--specs` | Approve entries in the version 2 plans of archived changes |
| `--requirement ID --together` | Approve each named requirement together with its complete test plan, as one [joint decision](#approve-a-requirement-together-with-its-test-plan). |

Without a terminal, `--all --yes`, `--all --expect-digest`, or `--confirmed-in-chat`, the command approves nothing and exits with code `2`. It also exits with code `2` when no approver name is known, the plan is still version 1, or the plan changed since the summary with the expected digest was shown; the message names the current digest. Rejected and skipped entries stay unapproved and are offered again next time.

`stele approve --show` prints the summary grouped by capability, requirement, and scenario:

```text
Plan approval, change todo-basics
3 entries to decide: 2 unapproved, 1 stale · 2 unit, 1 e2e

todo · openspec/changes/todo-basics/specs/todo/spec.md
  Requirement: Add a todo (req.todo.0123456789ab)
    Scenario: Save entered text (scn.todo.abcdef012345)
      - **WHEN** a user enters a todo
      - **THEN** the todo is saved
      ~ scn.todo.abcdef012345.unit · unit · stale
          Rationale: Pure logic and the store adapter.
          Changed since approval (decision sha256:…):
            Rationale was: Pure logic.
            Rationale now: Pure logic and the store adapter.
      ○ scn.todo.abcdef012345.e2e · e2e · unapproved
          Rationale: The user journey.

Review digest: sha256:…
Approve exactly these entries: stele approve --change todo-basics --all --expect-digest sha256:…
```

The digest is the digest of the plan review, the same one `stele review --phase plan` prints and the browser review sends; for `--specs` it is the implementation review digest. Filters narrow which entries are decided, never what the digest covers. The plan review digest covers the approval states, so every decision changes it: after a decision the command prints `Review digest now:`, and a second command with the earlier digest is refused. Decide several groups in one command by repeating a filter, such as `--requirement A --requirement B`. A stale entry shows what its recorded decision approved: each changed field, and a changed scenario wording as `[-removed-]` and `{+added+}` words. An entry approved before decisions were recorded shows that its earlier content was not recorded.

### Grouped review

For a large plan, `stele approve --change ID --group requirement` in a terminal shows one group at a time: its counts, and each entry on a line with its scenario, level, target, state, and rationale, and for a stale entry what changed. It asks `Approve all N, reject all, skip, review each, or stop? [a/r/s/e/q]`; `e` asks about the group's entries one by one, and `q` stops, leaving the remaining groups out of the decision. Then it prints how many entries the decision approves, rejects, and skips, and asks `Record this decision? [y/N]`. Only a yes records one decision with `via: cli`, bound to the digest composed when the command started; a plan changed in the meantime is refused. Any other answer, or the end of input, writes nothing. When the per-entry review starts with more than 20 entries, it names the grouped review first.

`stele approve --show --group requirement` prints the overview an agent shows in the conversation:

```text
Plan approval by requirement, change shop
106 entries to decide: 104 unapproved, 2 stale · 71 unit, 24 integration, 11 e2e

Requirement: Search products (req.catalog.0123456789ab)
  12 entries to decide: 11 unapproved, 1 stale · 8 unit, 3 integration, 1 e2e
  ~ scn.catalog.abcdef012345.unit · Matches are found · unit · stale
      Rationale: Ranking logic and the index adapter.
      Changed since approval (decision sha256:…):
        Rationale was: Ranking logic.
        Rationale now: Ranking logic and the index adapter.
…
Review digest: sha256:…
Approve exactly these entries: stele approve --change shop --all --expect-digest sha256:…
```

Under the entries, `stele approve --show` lists every statement of the change with its state and statement digest (see [joint decisions](#approve-a-requirement-together-with-its-test-plan)), for every requirement or for the `--requirement` ones.

### Approve a requirement together with its test plan

```bash
stele approve --change ID --requirement ID... --together [--show | --expect-digest DIGEST | --confirmed-in-chat --expect-digest DIGEST]
```

A **statement** is one requirement of the change: its title and wording, every scenario under it, and every planned evidence entry of those scenarios, each with its ID, target, level, and rationale. A joint decision decides a statement whole. Approving it approves every entry under it, including entries that are already approved or stale. The decision is bound to the requirement's **statement digest**: `sha256:` over the requirement ID, title, and wording, the scenario IDs and wording, and the entries, each sorted by ID with runs of whitespace collapsed. Advisory placement is not part of the digest.

| Option | Meaning |
|---|---|
| `--show` | Print each named requirement with its statement state and digest, its wording, every scenario with all of its entries, and the review digest. Writes nothing. |
| `--expect-digest DIGEST` | Approve the named requirements together with their evidence, exactly as the summary with this digest showed them, with `via: cli`. |
| `--confirmed-in-chat --expect-digest DIGEST` | Record a human's confirmation given in an agent conversation, with `via: agent-confirmed`. The [approval policy](#approval-policy) and [human-only approval](#human-only-approval) gate it as they gate every other confirmation. |
| (none) | In an interactive terminal, print the summary and ask once. |

`--together` needs `--change` and at least one `--requirement`. It cannot be narrowed: `--level`, `--target`, `--evidence`, `--scenario`, `--capability`, `--skip`, `--group`, `--all`, `--yes`, `--specs`, and `--policy` exit with code `2`. A requirement the change does not have, a scenario with no planned entry, an invalid entry, and a plan changed since the summary are all refused with nothing written. For partial decisions, use the evidence-level options; they never write a statement digest.

Each approval of a joint decision records the evidence digest, the statement digest, and the decision ID. The approval stays current only while both digests match. Rewording the requirement's title or text, rewording a scenario, or adding, removing, or changing an entry makes every joint approval of the requirement stale, and verification reports `PLAN_APPROVAL_STALE` for each. Whitespace-only edits and placement changes keep the approvals current. Earlier evidence-only approvals keep their own rules: rewording a requirement does not make them stale and does not turn them into joint approvals.

Disapproving a requirement needs written feedback, so it is made in the browser review (see [below](#joint-decisions-through-a-review-host)). There is no command-line disapproval. A disapproval records the reason and every entry as `rejected`, and withdraws every current approval of those entries in the same write. The entries are pending again and verification reports `PLAN_UNAPPROVED`. A rejection reason is never added as a reviewer note.

A plan review shows each requirement's `statement`:

| `state` | Meaning |
|---|---|
| `pending` | Not every entry is approved, and no current rejection exists. A rejection followed by a revision of the statement is listed in `history` with its reason. |
| `approved` | Every entry is approved together with the current statement. |
| `test-plan-approved` | Every entry is approved, but at least one only by an evidence-level decision. |
| `stale` | A joint approval no longer matches the statement. `approvedAs` holds the approved title and wording. |
| `rejected` | The latest joint decision about the statement rejected it, with its `reason`, and the statement has not changed since. |

`decision` names the joint decision behind the state: its ID, outcome, reviewer, date, `via`, and a rejection's reason. `history` lists the requirement's other joint decisions, newest first. The statement is part of the review digest. Approving or disapproving a statement changes only the plan's approvals and the approval log. It runs no test, changes no execution result, and records no implementation review.

#### Joint decisions through a review host

The review host and the workspace host take joint decisions on `POST api/approve`, with `statements` in place of `evidenceIds`:

```json
{
  "phase": "plan", "scope": { "kind": "change", "id": "todo-basics" }, "selection": {},
  "expectedDigest": "sha256:…",
  "statements": [
    { "requirementId": "req.todo.0123456789ab", "outcome": "approved", "statementDigest": "sha256:…" },
    { "requirementId": "req.todo.1234567890ab", "outcome": "rejected", "statementDigest": "sha256:…",
      "reason": "Say what happens to an empty todo." }
  ]
}
```

The host records the decision through the same service, with the same provenance and person as any other browser decision. The response is the refreshed snapshot. A request that mixes `statements` with `evidenceIds`, `reject`, or `skip` is refused with `400`, as are a repeated requirement, a rejection without a reason, and an unknown requirement. A moved review digest or statement digest is refused with `409` and the current digest. The MCP `stele_approve_plan` tool, `stele decide`, and services that queue decisions stay evidence-level and never record a statement.

### Decisions and the approval log

Every approval surface records through one decision service: `stele approve`, the MCP `stele_approve_plan` tool, the browser review of [`stele open`](#stele-open) or `stele_open_full_review`, a remote workspace reviewer through Tailscale Serve, and [`stele decide`](#stele-decide) for a service. The service composes the review again under the project mutation lock and writes nothing when its digest differs from the one the reviewer was shown, when a named entry is not pending or stale in that review, or when an entry is named twice. Otherwise it appends one decision to `approval-log.json` beside the plan, then writes the approvals, each naming the decision:

```json
{
  "schemaVersion": 1,
  "decisions": [
    {
      "id": "sha256:…",
      "reviewer": "Jens",
      "date": "2026-09-30",
      "via": "cli",
      "scope": { "kind": "change", "id": "todo-basics" },
      "reviewDigest": "sha256:…",
      "entries": [
        { "id": "scn.todo.abcdef012345.e2e", "outcome": "approved", "digest": "sha256:…",
          "scenario": "scn.todo.abcdef012345", "level": "e2e", "rationale": "The user journey." },
        { "id": "scn.todo.abcdef012345.unit", "outcome": "skipped", "digest": "sha256:…",
          "scenario": "scn.todo.abcdef012345", "level": "unit", "rationale": "Pure logic." }
      ],
      "scenarios": { "scn.todo.abcdef012345": "Save entered text - **WHEN** a user enters a todo - **THEN** the todo is saved" }
    }
  ]
}
```

A decision's `id` is the digest of the rest of its content. A decision also carries `email` when the surface knows the person's email, and the `requestRef` and `proof` of a [`stele decide`](#stele-decide) decision; none is written when absent. Outcomes are `approved`, `rejected`, and `skipped`; a decision without an approval or a rejection is not recorded. Only Stele writes the log: a malformed log or an unknown schema version makes a decision fail and is never replaced.

[UI mapping decisions](#ui-mapping-decisions) are recorded in the same log, with `"kind": "ui-mapping"`, the `phase` of the UI review, and per UI scope its outcome, mapping `digest`, and `inventoryDigest`. A log that holds one has `schemaVersion` `2`; Stele 0.1.0-rc.23 and older read only version `1` and refuse such a log instead of rewriting it without the UI fields. A log that holds a decision with an `email`, a `requestRef`, or a `proof` has `schemaVersion` `3`, which a Stele that does not know these fields refuses instead of rewriting the log without them; a log with only plan decisions without them stays version `1`, and a log never goes back to an earlier version. A [joint decision](#approve-a-requirement-together-with-its-test-plan) adds `statements` to its decision, each with the `requirementId`, `outcome`, `digest`, `title`, normalized `text`, and a rejection's `reason`. A log that holds one has `schemaVersion` `5`. A Stele release from before joint decisions refuses such a log rather than rewriting a plan without its statement digests, so do not downgrade a project that recorded joint decisions below the release that introduced them. That older release also does not compare statement digests, so it verifies joint approvals less strictly, never more strictly. Logs with only evidence-level decisions keep their version. With `--specs`, a decision spanning several archived plans is recorded once per plan. Verification does not read the log; an approval is current while its digest matches, as before. Approvals recorded with `via` `ui`, `cli`, or `agent-confirmed`, or with the earlier values that read as `ui`, all verify; any other value is `PLAN_EVIDENCE_INVALID`.

#### Who decided and how

Every decision, whether a plan decision, a UI mapping decision, a review decision, or an archive, names the person as Git does: `reviewer`, the name, and `email` where the surface knows it. There is no other identity field, and a Tailscale identity is never recorded in a decision, an event, or the audit.

| Surface | `reviewer` and `email` |
|---|---|
| A terminal (`stele approve`, `stele ui approve`, `stele archive`) and the local browser review | Git's `user.name` and `user.email`. `--by NAME` replaces the name and then no email is read. In the browser, a name the reviewer gives that is not Git's `user.name` records no email. |
| The browser review through the remote origin | The person `review.remote.people` maps the tailnet login to, a name and optionally an email. The tailnet login is only the key of that lookup. |
| A service such as Stele Cloud, through `stele decide` | The name (for Stele Cloud, the account's username) and email its statement gives. |

`review.remote.people` takes either a name or an object for each login: `{ "review": { "remote": { "people": { "maya@example.com": { "name": "Maya Lee", "email": "maya@example.com" }, "jens@example.com": "jensvansteen" } } } }`. The string form is unchanged.

`via` is exactly one of three values:

| `via` | Meaning |
|---|---|
| `ui` | A person decided in a review UI: the browser review of `stele open`, locally or through Tailscale, the in-chat MCP review UI, or a service that passes the person's decision to Stele with `stele decide`. |
| `cli` | A person decided at a terminal or with its flags. |
| `agent-confirmed` | An agent recorded a confirmation a human gave in conversation. |

`ui` means that a person decided in a review UI. It does not mean the call was made by a person: the MCP approval tool records `ui` for the in-chat review UI, and a project that sets `"approval": { "agents": false }` still refuses that tool, because a tool call does not show that a person made it. A decision that names no other value is refused.

**Earlier records.** The values `local-review`, `remote-review`, and `mcp-ui` that earlier releases recorded read as `ui` wherever Stele shows, compares, or decides on a `via`: verification, `stele approvals`, events, review and archive records, the workspace host's answers, and review snapshots. No stored file is rewritten, a decision's ID still covers what was stored, so no earlier decision is reported as altered, and the Tailscale `login` an earlier remote decision stored stays in the file and is never presented.

**Migration.** A review snapshot presents `ui` for earlier approvals, and its digest covers what it presents, so the review digest of a plan that holds earlier `local-review` or `mcp-ui` approvals changes once, at the upgrade; no approval goes stale, and a digest a person was shown before the upgrade is refused as stale and shown again. Move a project's pinned Stele, Stele Cloud, and the review UI to a release that contains this change together: an older Stele refuses a log of version `3` and reports `via: ui` as invalid evidence.

### Human-only approval

```json
{ "approval": { "agents": false } }
```

With this setting in `stele.config.json`, only a human in an interactive terminal or in the browser review approves. Decisions with `via: ui` and `via: cli` are accepted; `agent-confirmed` is refused:

- `stele approve --confirmed-in-chat` and `stele ui approve --confirmed-in-chat` approve nothing and exit with code `2`;
- `stele approve` and `stele ui approve` approve only in an interactive terminal, whatever other options are given; `--show` still works. A terminal is a real one: standard input redirected from `/dev/null`, a pipe, or a file is not an interactive terminal, and `stele archive` and `stele approve --group` apply the same test;
- the MCP `stele_approve_plan` tool returns an error, although the decisions it would record are `ui`: the refusal is by the path, not by the recorded value;
- `stele decide` approves nothing without a valid [proof](#proof-and-pinned-keys);
- verification of a change reports `PLAN_APPROVAL_NOT_ALLOWED` for each current approval recorded with `via: agent-confirmed`, and counts the entry as unapproved. Archived approvals, verified with `--specs`, are history and are not reported.

The refusals address the human and name no command for an agent. `approval.agents` must be `true` or `false`; any other value or key is a configuration error. The setting removes every approval path Stele offers an agent and flags agent records; it does not authenticate a person. A pseudo-terminal or a hand-edited plan can still bypass it, so pair it with required review of plan files.

### Approval policy

```json
{
  "approvalPolicy": {
    "version": 1,
    "classifier": { "command": ["node", "scripts/classify-change.mjs"], "timeoutSeconds": 300 },
    "ratings": { "routine": ["ui", "cli", "agent-confirmed", "policy"] },
    "rules": [{ "id": "small-additions", "maxScenarios": 8, "levels": ["unit", "integration"] }],
    "never": { "capabilities": ["accounts", "payments"] }
  }
}
```

A project can let a plan skip the person's plan approval by a rule it committed. `approval.agents` stays the first check: with `false`, `agent-confirmed` and `policy` approve nothing, whatever the policy says, and `policy` counts as an approval by an agent. `approvalPolicy` can only narrow what `true` allows. A project without the key behaves as before; `stele approve --policy` and `stele classify` then exit with code `2` and say so. An unknown field, a missing `version` or `maxScenarios`, a duplicate rule `id`, or a `ratings` list that omits `ui` or `cli` is a configuration error that names the field.

| Field | Meaning |
|---|---|
| `version` | Required positive integer. Raise it when the policy means something else. |
| `classifier` | Optional `{ command, timeoutSeconds }`, decoded as the `advisory` command is: an argument vector run without a shell, 1 to 3600 seconds. |
| `ratings` | Optional lists of the provenances (`ui`, `cli`, `agent-confirmed`, `policy`) that may approve a plan with each effective rating. Defaults: `high` and `unrated` `["ui", "cli"]`, `routine` `["ui", "cli", "agent-confirmed"]`. `ui` and `cli` must stay listed. `policy` is never allowed unless a list names it. |
| `rules` | Optional, at most 20. Each has an `id`, a required `maxScenarios`, and optionally `maxRequirements`, `requirementChanges` (`added`, `modified`, `removed`, `renamed`; `["added"]` by default), `levels`, `targets` (the only ones the plan may use), `ui` (`"none"` by default, or `"allow"`), and `capabilities` `{ "allow", "deny" }`. A rule is a conjunction; the list is a disjunction in file order, and the first rule met is recorded. |
| `never` | Optional `{ "capabilities": [...] }`: a change that touches one of these, or one below it, needs a person. |

The effective rating of a change is the latest current override of a person, else the stored classification while it is current, else `unrated`. A rating is bound to the **plan content digest**: the proposal, the design, the delta specifications, and the plan's entries by identity, target, level, rationale, and whitespace-normalized scenario wording. Approvals, placements, the task list, and the advisory, event, and classification files are not part of it, so ticking a task keeps a rating and rewording a scenario makes it missing. A missing rating is `unrated`, which needs a person.

For `agent-confirmed` and `policy`, all of these must hold: `approval.agents` is not `false`; the change touches no `never` capability; the provenance is in the `ratings` list of the effective rating; and, when `rules` exist, one rule is met over the facts of the change (requirements added, modified, removed, and renamed, scenarios under added and modified requirements, capabilities, levels, targets, and UI scopes, each computed from the change's own files). `ui` and `cli` are always allowed. `stele approve --show` prints, when a policy is set, the rating with its source and whether it is current, the facts, and for each provenance whether it is allowed, with each condition's limit and actual value.

The policy gates every approval an agent records: `stele approve --confirmed-in-chat`, a `stele approve` without an interactive terminal, and the MCP `stele_approve_plan` tool are refused with exit code `2` when it does not allow `agent-confirmed`, with the rating and what to change. A person's `ui` and `cli` decisions are never gated. An allowed decision records a `policy` object in the approval log: the policy `version` and digest, the effective rating and its source, the plan content digest, the rule met, and the facts.

```bash
stele approve --change ID --policy [--expect-digest DIGEST] [--start | --no-start] [--root PATH]
```

Records one decision with `via: policy`, the reviewer `Stele policy`, and no email, approving every pending or stale entry, when the policy allows `policy`. It needs no terminal and no network, composes the digest itself without `--expect-digest`, and refuses with exit code `2` and writes nothing when the policy does not allow it (printing the evaluation), when the digest is stale, when the plan has a diagnostic other than an unapproved or stale entry (or a UI mapping a person still approves), or when it is combined with an option that narrows the decision. It reads the policy from the committed `stele.config.json`: when the `approvalPolicy` of the working tree differs from the one at `HEAD`, or the project is not a Git repository, it refuses and says a person must commit the policy after review. `--start` and `--no-start` resolve `startImplementation` as for every approval; nothing is opened.

Verification re-checks each current approval with `via: agent-confirmed` or `via: policy` against the policy, the rating, and the facts as they are now, and reports `PLAN_POLICY_NOT_MET` for an entry the plan has outgrown, naming the rating or the first condition that no longer holds. The entry counts as unapproved, so a person can approve it. A `policy` approval also needs its decision in the approval log, intact, holding a `policy` object, so a hand-edited `via: policy` fails. A person's approvals are never re-checked, and archived approvals are history.

The implementation review, UI mapping approval, a rating override, and the archive confirmation stay a person's: no review record, UI mapping, override, or archive is recorded with `via: policy`. The implementation review snapshot carries `planApprovedBy`, the provenance and policy version of the entries an agent or the policy approved, and the plan review snapshot a `policy` assessment; both stay out of the digest. See [Approve small changes by policy](/guide/approval-policy).

## `stele approvals`

Lists every recorded decision of the scope's approval logs, plan and UI mapping decisions alike, newest first by date and then by log order: its date, reviewer, `email` when recorded, `via` (`ui`, `cli`, or `agent-confirmed`; earlier values read as `ui`), the `requestRef` and, when it has a `proof`, the key ID and whether it verifies against the project's current `decisionKeys` (`valid`, or `invalid` with the reason `unknown key`, `retired key`, or `signature does not verify`), ID, kind, counts by outcome, review digest, plan, and each entry or UI scope with its outcome and current state. It writes nothing. UI approvals name no decision, so a UI scope is `current` while its approval records the decision's mapping and inventory digests, reviewer, and date, and is current.

| State | Meaning |
|---|---|
| `current` | An approved entry's approval still names this decision and matches; a rejected or skipped entry is unchanged since the decision. |
| `stale` | The entry or its scenario changed since the decision. |
| `superseded` | A later decision decided the entry, or its approval names another decision. |
| `removed` | The plan no longer lists the entry. |
| `not-applied` | The decision approved the entry, but no approval names it. |
| `not-met` | The entry's approval by an agent or the policy is no longer allowed by the [approval policy](#approval-policy). |

A [joint decision](#approve-a-requirement-together-with-its-test-plan) also lists its statements, each with the requirement, the outcome, the title, a rejection's reason, and its state now: `current` while the requirement's statement digest matches, `stale` after it changed, or `removed`. In `--json`, each decision carries them as `statements`. A decision made under the approval policy lists its `policy` object (rating and source, the classifier's identity, the policy version, the rule), and each [rating override](#stele-classify) is listed with the person's name and email, how, the rating and reason, and whether it is still current. A decision whose ID no longer matches its content is marked `altered`. Approvals that name no recorded decision, such as those made before decisions existed, follow, grouped by approver, date, and `via`. `--json` prints the same as `ApprovalAuditV1`; identical files give identical output. An unknown scope or an unreadable log exits with code `2`.

## `stele decide`

```bash
stele decide --change ID --statement FILE [--json] [--root PATH]
```

Records one plan decision with `via: ui` for a person a service names, through the same decision service as `stele approve` and the browser review. A service such as Stele Cloud, which has no terminal and may serve a person with no Git account, passes the decision as a statement in a file. The command needs no network, no terminal, and no environment value, and the same file over the same repository writes the same bytes: the date is given, not read from a clock.

The file is an envelope `{ "statement", "proof"? }`. The statement has exactly these fields:

| Field | Meaning |
|---|---|
| `schemaVersion` | `1`. |
| `kind` | `plan`. Other decision kinds are not supported by `stele decide` yet. |
| `change` | The change, the same as `--change`. |
| `reviewDigest` | The review digest the person saw, as `stele approve --show` prints it. |
| `reviewer` | `{ "name", "email"? }`: the person's name or username, one line of at most 200 characters, without leading or trailing space, and an email when known. |
| `date` | `YYYY-MM-DD`. |
| `requestRef` | The service's reference for its own request, 1 to 200 characters. |
| `approve`, `reject`, `skip` | The evidence IDs decided, each a list in ascending order with every ID named once; at least one entry is approved or rejected. |
| `note` | Optional text without leading or trailing space. |

The decision records the name and email as given, the `requestRef`, and the outcomes, bound to `reviewDigest` under the project mutation lock: a plan that changed since the person saw it, or an entry that is not a pending or stale entry of that review, is refused with exit code `2` and nothing is written. A stale digest names the current one. When a decision of the change's log already holds the `requestRef`, the command writes nothing, says which decision holds it, and exits `0`, so a service that crashed between the commit and its own bookkeeping can repeat the request. It prints what `stele approve` prints for a decision, or with `--json` a `DecideResultV1` document: `recorded`, `repeated` (the earlier decision), the entries by outcome, the decisions, and the `reviewDigest` the next review composes. It exits `2` for a malformed statement, another `kind`, a `change` that differs from `--change`, and any refusal above.

The decision is the person's `ui` decision. Nothing about a proof appears to the reviewer.

### Proof and pinned keys

A statement may carry a proof: an ed25519 signature over the statement's [RFC 8785](https://www.rfc-editor.org/rfc/rfc8785) canonical form, made with a key the project pins in a top-level `decisionKeys` list of `stele.config.json`:

```json
{
  "approval": { "agents": false },
  "decisionKeys": [
    { "id": "cloud-2026", "publicKey": "A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=" }
  ]
}
```

`id` is 1 to 63 letters, digits, hyphens, and dots, and unique; `publicKey` is the standard base64 encoding of a 32-byte ed25519 public key; `retired`, a boolean that defaults to `false`, makes a key refuse new proofs. Any other shape or field is a configuration error that names the key, and every command that reads the configuration exits with code `2`. `decisionKeys` is top-level because any other key under `approval` is a configuration error. A project without it behaves as before for every command except `stele decide`.

An envelope's `proof` is `{ "keyId", "signature" }`, the signature in standard base64. Core recomputes the canonical form from the parsed statement, so spacing and key order in the file never matter. A proof is valid when `keyId` names a pinned key that is not retired and the signature verifies:

- a proof that is present and not valid is refused with exit code `2` in every project;
- in a project that sets `"approval": { "agents": false }`, `stele decide` refuses an envelope without a valid proof, because any process in the checkout can run the command and would otherwise record `via: ui` as a person;
- elsewhere a proof is optional: agents are allowed there, so `via: ui` from `stele decide` without a proof is a claim in the same sense that `cli` is.

A valid proof is recorded on the decision as `proof: { keyId, signature }`. Together with the decision's own fields (the change, the digest, the person, the date, the request reference, and the outcomes by entry) it is everything needed to verify it again, and [`stele approvals`](#stele-approvals) states whether it verifies against the keys the project pins now.

A signed example, from the committed test vector `fixtures/decide/vector.json`:

```json
{
  "statement": {
    "schemaVersion": 1,
    "kind": "plan",
    "change": "add-lending-rules",
    "reviewDigest": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
    "reviewer": { "name": "maya", "email": "maya@example.com" },
    "date": "2026-10-04",
    "requestRef": "cloud-req-7f3a",
    "approve": ["scn.lending.aaaaaaaaaaaa.unit", "scn.lending.bbbbbbbbbbbb.e2e"],
    "reject": ["scn.lending.cccccccccccc.unit"],
    "skip": [],
    "note": "Looks right to me"
  },
  "proof": {
    "keyId": "cloud-2026",
    "signature": "Gl/Qp6WoWCj7mZ85AjdUmgr5bowHLOG8leROg/ILkqoY+x2ggbCW8c0AwrRBymo056Us8ZJSaAtagOk4CtdOBQ=="
  }
}
```

The canonical form that this signature covers is the statement with its members sorted and no space: `{"approve":["scn.lending.aaaaaaaaaaaa.unit","scn.lending.bbbbbbbbbbbb.e2e"],"change":"add-lending-rules","date":"2026-10-04","kind":"plan","note":"Looks right to me","reject":["scn.lending.cccccccccccc.unit"],"requestRef":"cloud-req-7f3a","reviewDigest":"sha256:0123…cdef","reviewer":{"email":"maya@example.com","name":"maya"},"schemaVersion":1,"skip":[]}` (the digest shortened here). The vector file holds the seed of the ed25519 key (a public seed, for tests only), its public key, the full canonical text, and the signature. A signer in any language reproduces the signature from the seed and the canonical text, because ed25519 signatures are deterministic.

**What the proof protects against.** A service whose key is pinned is trusted to speak for the people who sign in to it. In a human-only project the proof is bound to this change, this digest, this person, and these outcomes, so it cannot be reused on another state of the plan or for another person, and an agent with core in its checkout cannot record a decision as a person without the service's private key.

**What it does not protect against.** A leaked private key lets its holder record decisions as anyone until the key is removed or marked `retired` in a reviewed commit; stored decisions stay, and the audit shows their proof as `invalid` against the keys pinned then. A person or an agent with write access to the repository can still write `via: ui` into a plan or log by hand, exactly as they can write `via: cli`; git review and the approval digests are what hold there, and verification does not re-check proofs. The local and Tailscale browser reviews have no proof: core is itself the review UI there. Core does not verify the name or email in a statement beyond the service's own authentication.

## `stele classify`

```bash
stele classify --change ID [--print-input] [--root PATH] [--json]
stele classify --change ID --override high|routine --reason TEXT [--by NAME] [--root PATH] [--json]
```

Rates a change for the [approval policy](#approval-policy). It runs the command in `approvalPolicy.classifier` of `stele.config.json` from the project root through the mechanism of `stele advise`: no shell, its own process group, the same bounds, timeout, and one run at a time per project. The command reads the plan-phase input of `stele advise` on standard input and prints a document on standard output:

```json
{
  "schemaVersion": 1,
  "rating": "routine",
  "reason": "Adds one small rule that no other behavior relies on.",
  "generator": { "name": "my-classifier", "model": "my-model", "version": "1" },
  "requirements": [{ "id": "req.demo.0a1b2c3d4e5f", "rating": "routine", "reason": "…" }]
}
```

`rating` is `high` or `routine`, `reason` one plain line of at most 500 characters, and `requirements` is optional, each `id` a requirement of the change. The rating of the change is `high` when the document or any requirement is `high`. Stele replaces any `change`, `planDigest`, `generatedAt`, `requestedBy`, `commandDigest`, or `digest` the command wrote and stores the result in `openspec/changes/<change>/classification.json` by writing a new file and renaming it into place: the plan content digest it saw, the time, who ran it, the digest of the classifier command (its arguments and the content of each argument that names a file of the project, so editing the script changes it), and a digest of the document itself. The classification is not part of any digest and moves with the change when it is archived. A failing, timed-out, or invalid run, or one that prints more than 1 MiB, writes nothing and keeps the earlier classification, with exit code `1`; a usage error, a project without a policy or classifier, or a policy that is not committed exits with `2`.

Only `stele classify` runs the classifier: verification, review, `stele approve`, and the event feed read the stored file and never run a model. A classification is a separate record from an advisory: no rating is read from `stele advise`, and an advisory never changes what the policy decides. `--print-input` prints the input and runs nothing.

`--override` records a person's rating as a decision in `approval-log.json` (`kind: rating`) with the person's name and email, `via: cli`, the rating, the one-line reason, and the plan content digest it applies to. It works in either direction and expires with the plan content like a rating. It needs an interactive terminal: `--confirmed-in-chat` and a command line without a terminal are refused with exit code `2`, as is an override in a project without a policy. A review UI records the same decision with `via: ui`.

## `stele archive`

```bash
stele archive --change ID --dry-run [--json]
stele archive --change ID [--yes --expect-digest DIGEST | --confirmed-in-chat --expect-digest DIGEST] [--by NAME] [--json]
```

Archives a finished change, only when core says it may be archived. `--dry-run` prints the eligibility and writes nothing: `eligible`, the `digest` of the change's current implementation review (the digest `stele review --change ID --json` reports), and every `blocker` with its `code`, `target`, and `message`. It exits `0` when the change is eligible and `1` when it is blocked. The text output groups the blockers by code, shows at most five of each, and says under each code what clears it; the implementation review is approved in the browser (`stele open --change ID --phase implementation`), after the tests ran on the same machine, since their results stay in the gitignored `artifacts/`. An eligible change lists `"blockers": []`.

| Code | Blocks when |
|---|---|
| `PLAN_UNAPPROVED`, `PLAN_APPROVAL_STALE` | A plan entry has no approval the project accepts, or its approval no longer matches. |
| `EVIDENCE_FAILED`, `EVIDENCE_NOT_RUN`, `EVIDENCE_STALE` | An evidence entry's stored run failed, is missing, or ran on inputs or test sources that changed since; also a UI scope whose captures did not pass. |
| `CHECK_FAILED` | Any other error of `stele check --change ID` on the saved state: Verification-IDs, annotations, OpenSpec strict validation, or implementation verification with the stored evidence. Tests are not run. |
| `REVIEW_MISSING` | No human approved the implementation review of the whole change. |
| `REVIEW_STALE` | The newest whole-change approval was recorded against another digest. |
| `REVIEW_CHANGES_REQUESTED` | A `changes-requested` decision on the change, at any selection, came after that approval. |
| `WORKTREE_DIRTY` | A path of the change's directory, of the current specification of a capability it touches, or among its changed files is not committed. |
| `UPSTREAM_UNARCHIVED` | The change depends on another active change, through a link, its proposal's `## Depends on` section, or because it modifies, removes, or renames a requirement that only that change adds (OpenSpec archives such an edit only once the requirement is current); the target names that change. Archive it first. See [Links between active changes](/guide/spec-links#links-between-active-changes). |
| `DEPENDENCY_CYCLE` | The change is part of a dependency cycle; the message names its members. |

Without `--dry-run`, the command archives at the digest the human saw, with the confirmation rules of [`stele approve`](#stele-approve): in a terminal it shows the eligibility and asks; `--yes` or, for an agent after the human confirmed in the conversation, `--confirmed-in-chat` need `--expect-digest` with the digest the dry run printed. With `"approval": { "agents": false }` only a human in a terminal, or in the [browser review](/guide/mcp-review#review-in-the-browser), archives. Holding the project lock, Stele computes the eligibility again: another digest refuses with the current one, and blockers refuse with the list; both exit `1` and write nothing. Otherwise it runs the bundled OpenSpec `archive ID --yes`, then the `stele annotate --specs --targets-from <archive-dir>` repair, checks that every earlier archived file and every file of the change arrived unchanged, and writes `archived-by.json` into the archive directory with the digest, date, revision, reviewer, `email` where known, and `via` (`cli`, `agent-confirmed`, or `ui` for the browser review). It never commits, and never deletes the plan, the approval log, or recorded review decisions. `--json` prints the result: `archiveDir`, the updated `specs`, the `digest`, the `actor`, and the `date`.

## `stele ui`

The UI verification commands read `ui-verification-plan.json` beside a change's `linkage-plan.json`; with `--specs` they read the plans of archived changes in archive order. A scope without a UI plan prints that it has none and exits with code `0`. Only `discover` and `capture` run the adapter in `ui.adapter.command`; see [UI verification](/guide/ui-verification).

| Command | Meaning |
|---|---|
| `stele ui ids` | Assign a `ui.<capability>.<hash>` identity to every scope without one and write the plan in canonical form. `--check` writes nothing and exits with code `1` while a scope lacks an identity. An invalid plan is reported and not rewritten. |
| `stele ui discover` | Ask the adapter for each selected scope's inventory, store valid ones under `artifacts/ui/inventories/`, and report the member changes against the approved snapshot. Exits with code `1` when a scope is unavailable or its inventory is invalid; previous inventories are kept. |
| `stele ui approve` | Approve pending and stale UI mappings as `stele approve` does: interactive review; `--show` prints them with the UI review digest and writes nothing; `--all` asks once after that summary in a terminal; `--all --expect-digest DIGEST` approves what the summary showed; `--all --yes`; or `--confirmed-in-chat --expect-digest DIGEST`, with `--by NAME`. Writes each approved inventory to `ui-inventories/<ui-id>.json`, the plan, and one [decision](#ui-mapping-decisions) in `approval-log.json` together, or nothing. A scope without an inventory cannot be approved. |
| `stele ui capture` | Ask the adapter to capture the selected captures of approved scopes, validate its result manifest, and merge it into `artifacts/ui/results.json`. Exits with code `0` when every selected capture passed and `1` otherwise, including when the provider is unavailable. |
| `stele ui capture --preview` | Capture the current inventory of approved, pending, or stale scopes for a human to look at before approving. The request carries `"preview": true` and the current inventory's digest; the manifest is validated like a capture's and merged into `artifacts/ui/preview/results.json`. It never writes `artifacts/ui/results.json`, inventories, snapshots, the plan, or approvals, and never changes a UI verdict. Without selections, scopes without a current inventory or with an unsafe design locator are listed as skipped. `--json` prints the outcomes with `"preview": true` and `skipped`. Exit codes as for `ui capture`. |
| `stele ui show` | Print the UI review of the scope: `--phase plan` shows links, design, variants, inventory, member changes, and approval; `--phase implementation`, the default, adds surfaces, producers, captures with their references and currentness, and the linked behavioral evidence, and a separate "Preview captures (mapping not approved)" section when previews exist. `--json` prints `UiReviewV1`, with previews in the optional scope field `previewCaptures`, whose entries name their `member`. Both phases show each scope's [design coverage](/guide/ui-verification#design-coverage) after its inventory: one line per member with a mark and state per variant, a flow's recording row, removed members, and one line per `missing-required` cell; `--json` adds it as the optional scope field `designCoverage`, and member selections narrow it. |
| `stele ui map` | Print the [app map](/reference/app-map) of the whole project: a summary with the counts of apps, screens (specified, planned, unspecified), flows, components, and elements, one line per app with its screens, flows, and the changes that touch it, the numbers of shared capabilities and change overlays, the gap counts by kind, and the states of the recorded map and the design catalog. `--json` prints the canonical `ProjectAppMapV1`, and `--output-file PATH` writes the same bytes to a file. A project without a UI verification plan or a stored catalog gets an empty map and exit code `0`. It reads saved state only and never runs an adapter or an explorer. `--change`, `--specs`, `--all`, `--phase`, and a selection are refused with exit code `2`, since the map covers the whole project. |
| `stele ui map check` | Verify the recorded map (`openspec/app-map/record.jsonl`, the record of each target of an app that has [targets](/reference/app-map#targets), and the records of each active change) against the specifications and the code, from the repository alone: `APP_MAP_RECORD_INVALID`, `APP_MAP_SOURCE_STALE`, `APP_MAP_SCREEN_UNRECORDED`, `APP_MAP_ENTRY_UNKNOWN`, `APP_MAP_FLOW_BROKEN`, `APP_MAP_FLOW_FILE_STALE`, `APP_MAP_ROUTE_UNKNOWN`, `APP_MAP_PLAN_INVALID`, `APP_MAP_SOURCE_OUTSIDE_TARGET`, and `APP_MAP_RECORD_TARGET_MISSING`. `--target NAME`, repeatable, selects the target records to check. Exits with code `0` when it reports nothing, `1` when it reports findings, and `2` for invalid options, an unknown target, or `--target` in a project without targets. A project without a record prints that there is nothing to check. It is separate from `stele verify` and never changes its output. |
| `stele ui map replay` | Replay the recorded flows that have a replay file through the program in `ui.replay.command` (or `ui.replay.targets.<target>.command`), once per flow, and store each answered result under `artifacts/ui/map/replay/` (`replay.<target>/` for a target) with the repository revision: `matched`, `drift` naming the first differing step, or `unavailable` (the runner exited with `3` or wrote no result; the earlier result is kept). `--flow ID` replays one flow, and `--target NAME`, repeatable, the records of those targets. A flow whose file changed is refused as `APP_MAP_FLOW_FILE_STALE`. Exits with code `0` when every selected flow matched, `1` otherwise, and `2` for invalid options or a missing `ui.replay.command`. It never changes the record. |
| `stele ui map routes` | Ask the adapter for the routes the code declares (the `routes` operation), validate the list, and store it under `artifacts/ui/map/` (`routes.<target>.json` for each target of an app that has targets; `--target NAME`, repeatable, selects them, and `ui.adapter.targets.<target>.command` names a program per target). Exits with code `0` when a list was stored and `1` when the adapter answered with an invalid or failed list, exited with `3`, or wrote nothing; the previous list is kept. |
| `stele ui map normalize` | Rewrite the current record, or with `--change ID` the record of that change, or with `--target NAME` (repeatable) the record of each target, in canonical form and order, and print how many lines changed. A canonical record stays byte-identical, and a record with a problem normalizing cannot repair is left alone (exit code `1`). |
| `stele ui map approve` | Approve what an agent proposed in `openspec/app-map/plan.json`, as `stele approve` approves plan entries: `--show` lists every unapproved or stale entry with a review digest and writes nothing; `--confirmed-in-chat --expect-digest DIGEST` records the approvals of exactly the entries that digest covers and refuses a digest that is not current; in a terminal it asks once; `--all --yes` approves without asking. It never approves by itself. |
| `stele ui catalog` | Ask the adapter to list the designed screens of every design source the plans name (the `catalog` operation), validate the answer, and store it under `artifacts/ui/catalog/`. Exits with code `0` when a catalog was stored and `1` when the adapter answered with an invalid or failed catalog, exited with `3`, or wrote nothing; the previous catalog is kept. It never changes `verify`, `validate`, `check`, `index`, `review`, `project`, or `ui show`. |

Selections are UI scope, member (`<ui-id>.<member>`), or capture identities; `ui show` also accepts linked requirement and scenario IDs. An unknown selection, capturing an unapproved scope without `--preview`, previewing a scope without a current inventory, or a scope with an unsafe design locator exits with code `2` before anything runs. `--expect-digest` refuses to act when the review digest changed since it was shown. Requests are written under `artifacts/ui/requests/`, and preview requests, media, and manifests under `artifacts/ui/preview/`.

### UI mapping decisions

`stele ui approve --change checkout --show` prints each pending or stale UI mapping as the interactive review shows it, then the digest of the plan-phase `UiReviewV1` and the command that approves exactly what it showed:

```text
UI mapping approval, change checkout
3 UI mappings to decide
…
UI review digest: sha256:…
Approve exactly these UI mappings: stele ui approve --change checkout --all --expect-digest sha256:…
```

Every UI approval, from the command line or the review host's `api/ui-approve`, is recorded as one decision in `approval-log.json` beside the UI plan, bound to the UI review digest it was given or, without one, to the review as composed when the command started:

```json
{ "id": "sha256:…", "kind": "ui-mapping", "phase": "plan", "reviewer": "Jens", "date": "2026-10-03", "via": "cli",
  "scope": { "kind": "change", "id": "checkout" }, "reviewDigest": "sha256:…",
  "entries": [ { "id": "ui.checkout.0a1b2c3d4e5f", "outcome": "approved", "digest": "sha256:…", "inventoryDigest": "sha256:…" } ] }
```

## `stele plan migrate`

Converts a version 1 plan to version 2 in place. Each scenario gets one unapproved entry per level its test anchors already name, such as `.unit` or `.e2e.2`, and otherwise one unapproved `unit` entry whose rationale asks you to choose the level. Targets and requirement entries are dropped. With `--specs`, every version 1 plan of an archived change is converted.

## Linkage plan versions

A **version 2** plan records decisions a person approves, not locations:

```json
{
  "schemaVersion": 2,
  "changeId": "todo-basics",
  "scenarios": {
    "scn.todo.20d9cd2785a4": {
      "evidence": [
        {
          "id": "scn.todo.20d9cd2785a4.unit",
          "level": "unit",
          "rationale": "Pure logic; no I/O is needed.",
          "placement": "tests/todo.test.ts",
          "approval": {
            "approver": "Jens",
            "date": "2026-09-17",
            "digest": "sha256:…",
            "via": "agent-confirmed",
            "revision": "16f57cf…",
            "decision": "sha256:…"
          }
        }
      ]
    }
  }
}
```

| Stage | Version 2 rules |
|---|---|
| Both | Every scenario lists at least one entry (`PLAN_EVIDENCE_MISSING`). Entries have a known level, an ID that matches their scenario and level, a rationale, and a unique ID (`PLAN_EVIDENCE_INVALID`). The plan lists only declared scenarios (`PLAN_UNKNOWN_ID`). Every entry is approved (`PLAN_UNAPPROVED`) and unchanged since approval (`PLAN_APPROVAL_STALE`). In a change of a project that sets `"approval": {"agents": false}`, an approval recorded with `via: agent-confirmed` counts as unapproved (`PLAN_APPROVAL_NOT_ALLOWED`). |
| Implementation | Every approved entry has a `@verifies <evidence-id>` anchor on a named test (`LINK_EVIDENCE_MISSING`); no test claims an unplanned evidence ID or a bare scenario ID (`ANCHOR_EVIDENCE_UNPLANNED`); every requirement has an `@implements` anchor (`LINK_CODE_MISSING`). Locations are never compared. |

`decision` names the recorded decision in `approval-log.json` beside the plan (see [decisions](#decisions-and-the-approval-log)); approvals made before Stele recorded decisions have none.

A **version 1** plan maps each requirement and scenario to one `path#selector` target. It keeps its earlier rules until Stele 0.2.0 and adds a `PLAN_V1_DEPRECATED` warning, which does not change the verdict.

Reports list each version 2 scenario's planned `evidence` with its approval state, and links carry `evidenceId` and `level`. Test evidence lists the `evidenceIds` and `inputDigest` of each execution and the `failedEvidence` of a failed scenario.

## Scopes and linkage plans

Each run checks one scope: a change, selected with `--change` or the configured default, or the current specifications, selected with `--specs`. The two options cannot be combined. `--all` checks [every scope](#every-scope) separately.

| Scope | Specifications | Linkage plan |
|---|---|---|
| Change | `openspec/changes/<change>/specs/` | `openspec/changes/<change>/linkage-plan.json`, or `artifacts/linkage-plan.json` when the change has none |
| Current specifications | `openspec/specs/` | Every `linkage-plan.json` under `openspec/changes/archive/`, combined per ID; see below |

For the current specifications, each ID takes its entries from the archived change whose archived delta spec declares the ID with the same text as the current specification: in practice, the change that last modified it. When several archived changes qualify, or none does, the one archived last wins, ordered by the archive folder's date prefix and then by change name, whatever the plan's version. OpenSpec records only the date of an archive, so when two changes archived on the same date still compete with different entries, the one whose name sorts last wins and `PLAN_ARCHIVE_ORDER_AMBIGUOUS` warns, naming both plans.

A plan whose `changeId` names a different change fails with `PLAN_CHANGE_MISMATCH`. Anchors for IDs declared elsewhere under `openspec/`, in another change or in the current specifications, do not affect the selected scope. An anchor fails with `ANCHOR_DANGLING` only when no specification declares its ID.

### Removed requirements

A delta spec can remove a requirement under `## REMOVED Requirements`, as a `### Requirement:` header or as a bullet such as ``- `### Requirement: Export todos` ``. Neither form is an active requirement of the change, so it needs no Verification-ID and no scenarios. Stele checks that the removed behavior is actually gone:

- Each removed name is resolved against the current specification of the same capability, matching the name exactly after trimming, as OpenSpec does. A name that matches nothing fails with `SPEC_REMOVED_UNMATCHED`, because nothing would be checked.
- The removed IDs are the matched requirement's ID and its scenarios' IDs, except IDs the change declares again in another requirement: that behavior moved, as when a requirement is removed and added under a new name to rename a scenario.
- In the implementation stage, every `@implements` or `@verifies` anchor that still names a removed ID, including evidence IDs such as `<scenario>.unit.2`, fails with `LINK_REMOVED_BEHAVIOR_ANCHORED` at the anchor's location.
- In both stages, a plan entry that still names a removed ID fails with `PLAN_REMOVED_BEHAVIOR_PLANNED`, instead of `PLAN_UNKNOWN_ID`.

After the change is archived, `--specs` continues the check: an anchor whose ID only archived changes declare names behavior an archived change removed, and fails with `LINK_REMOVED_BEHAVIOR_ANCHORED`. `ANCHOR_DANGLING` would not catch it, because the archived change that once added the requirement still declares its ID. Requirements under `## RENAMED Requirements` keep their Verification-IDs and are not checked as removed.

A scope must contain specifications. When the selected change has no delta specs, or `--specs` finds none in `openspec/specs/`, `verify`, `test`, and `validate` stop with exit code `2` before running tests or OpenSpec. A repository without archived changes therefore verifies with `--change` until its first `openspec archive`.

## Terminal output

Without `--json`, `validate`, `verify`, `test`, and `check` print a report for people to standard output. Its layout, top to bottom:

- **Header**: the Stele version, the command, and the scope.
- **Overview**: one row per capability in specification order, with its scenario count, its test outcomes, its plan approval, and a status mark (`✓` passed, `✗` failed, `!` warnings, stale, or not run).
- **Check lines**: one per stage, each named for what it checks: OpenSpec strict validation (`validate`), Specifications (IDs and annotations), Plan approval, Linkage (anchors), and Test execution with passed and total tests, counts by level, and the duration. A problem fails only the line of its own stage, so an unapproved plan never reads as a linkage failure. `test` shows only the test execution line.
- **Errors, then Warnings**: grouped by diagnostic code, with the number of findings, the code's meaning, a `→ Fix:` line with the next step for this scope, and the first five findings with their ID, title, and `file:line`; `… N more (--details)` counts the rest.
- **Failed tests and Stale tests**: by name and location, with their evidence IDs and reason; a stale test says [why it is stale](#why-evidence-is-stale), such as `stale: src/money.ts changed`, and names the `stele test` command that runs it again.
- **Incomplete test processes**: each test batch whose process did not complete, with its exit status, its tests without a result, and its last output lines (see [Batches](#batches)).
- **Verdict**: `✓ PASSED` or `✗ FAILED`, the scope, the failing stages, and the number of warnings.

```text
stele 0.1.0-rc.4 · validate · current specifications

  Capability  Scenarios  Tests     Plan          Status
  todo                3  3 passed  1/3 approved  ✗

  ✓ OpenSpec strict validation  passed
  ✓ Specifications              1 requirement, 3 scenarios
  ✗ Plan approval               1/3 evidence entries approved; 2 unapproved
  ✓ Linkage (anchors)           1/1 requirements and 3/3 scenarios linked
  ✓ Test execution              3/3 passed · unit 2 · e2e 1 · 1.8s

Errors
  PLAN_UNAPPROVED ×2  Planned evidence has no human approval yet.
    → Fix: ask a human to review the planned levels in linkage-plan.json and approve them with `stele approve --specs`; an agent never approves without the human's explicit yes
    scn.todo.591a3b429cf0.e2e   Save entered text  openspec/specs/todo/spec.md:12
    scn.todo.7c2d91e0b4a5.unit  Reject empty text  openspec/specs/todo/spec.md:18

✗ FAILED  current specifications — plan approval (2 unapproved)
```

| Option | Meaning |
|---|---|
| `--details` | List every finding and every failed and stale test, without truncation |
| `--quiet` | Print only the verdict line, and no progress; errors that stop the command still go to standard error |
| `--color auto` | Default. Color a stream only when it is a terminal, `NO_COLOR` is unset or empty, and `TERM` is not `dumb` |
| `--color always`, `--color never` | Force color on or off, whatever `NO_COLOR` and the terminal say |
| `--annotations auto` | Default. Write GitHub Actions annotations to standard error only when `GITHUB_ACTIONS` is `true` |
| `--annotations github`, `--annotations never` | Force annotations on or off, whatever `GITHUB_ACTIONS` says |

Any other `--color` or `--annotations` value exits with code `2`. `--json` output is the same whatever these options say.

### Progress

While a command runs, progress goes to standard error, never to standard output:

- **On a terminal**, one line is updated in place: the stage, or during tests the scope's position in an `--all` run, the test counter, the results kept as current, the running batch (or the current scenario and evidence level when one batch runs), the number of running batches when several run, the passed and failed counts, the elapsed time, and, once a tenth of the tests have finished, an estimate of the time left. For example: `⠹ [change cart 2/3] tests 12/40 · 8 kept · 2 running · 11 ✓ 1 ✗ · 3:05 · ~6 min left`. A failed test is printed on its own line as soon as the batch output shows its result, before the batch ends, and the progress line is cleared before the report.
- **Otherwise**, as in CI, progress is plain append-only lines without escape sequences: one per stage, one per test file when its last test has a result, one per failed test, one per batch that did not complete, and one per scope that kept results, such as `[change cart 2/3] kept 8 current results`.

```text
OpenSpec strict validation: passed (0.2s)
specifications: passed; plan approval: 2 unapproved; linkage (anchors): passed (0.0s)
test execution: 3 tests in 2 files
  ✓ tests/todo.test.mts  2/2 (0.8s) [2/3]
  ✓ tests/cli.test.mts  1/1 (0.9s) [3/3]
test execution: 3/3 passed (1.8s)
```

`TERM=dumb` gets plain lines. `--quiet` turns progress off.

### GitHub Actions annotations

When annotations are on, `validate`, `verify`, `test`, and `check` write one [workflow command](https://docs.github.com/actions/reference/workflows-and-actions/workflow-commands) per finding the report shows and per failed test to standard error, after the run:

```text
::error file=openspec/specs/todo/spec.md,line=12,title=PLAN_UNAPPROVED::Planned evidence has no human approval yet. scn.todo.591a3b429cf0.e2e · Save entered text
::error file=tests/todo.test.mts,line=20,title=Test failed::saves entered text · scn.todo.591a3b429cf0.e2e · Save entered text
::error title=PLAN_UNAPPROVED::118 more findings not shown; run with --details to list every one
```

- Errors and failed tests are `::error`, and warnings `::warning`. `title` is the diagnostic code, or `Test failed`. The message is the code's meaning, then the ID and title.
- A group the report truncates adds one annotation without a location that counts the rest; `--details` annotates every finding.
- `check` also annotates missing Verification-IDs (`ID_REQUIREMENT_MISSING`, `ID_SCENARIO_MISSING`) at their heading, and files without a valid annotation (`SPEC_ANNOTATION_*`).
- Paths are relative to `GITHUB_WORKSPACE` when the project root lies inside it, so `--root app` gives `file=app/src/todo.ts`, and relative to the root otherwise. Values are escaped as GitHub requires, and identical lines are written once.
- Standard output, JSON output, report and evidence files, and exit codes do not change. `--quiet` and `--json` do not turn annotations off.

### Pull request summary

`check`, `validate`, and `verify` can also render the run as one GitHub-flavoured Markdown summary for pull request review, whatever the verdict:

| Option | Meaning |
|---|---|
| `--summary-file PATH` | Write the summary to `PATH`, resolved from the project root; missing directories are created. A file that cannot be written exits with code `2` |
| `--step-summary auto` | Default. In GitHub Actions (`GITHUB_ACTIONS=true` and `GITHUB_STEP_SUMMARY` set), append the summary to the step summary after the run |
| `--step-summary never` | Never write the step summary |
| `--summary-base REF` | Lead the summary with the changes the branch changes since its merge base with the Git revision `REF`, such as `origin/main`; see [Against a base](#against-a-base). An empty `REF` is no base |

Any other `--step-summary` value exits with code `2` before running anything. Standard output, JSON output, report and evidence files, annotations, and exit codes are the same with and without these options, and `--quiet` and `--json` keep the summary.

For one scope, the summary starts with a heading naming the scope and its verdict. With `--all` it starts with a table of every scope and its verdict, then a section per active change, then the current specifications in a collapsed section; [against a base](#against-a-base), only the changes a pull request changes get a section. A section has:

- **the verdict line**, with the same reasons and notes as the terminal verdict line, and for `check` a failed ID or annotation step;
- **a status line**: the linkage, test execution, and UI verdicts, approved plan entries out of all, and the human review state of the change's implementation review (`not reviewed`, `approved`, `changes requested`, or `stale`, with the reviewed revision), which never changes a verdict;
- **Needs attention**: breaking changes, then findings grouped by diagnostic code with their count, meaning, and first five identities, then failed tests by name, `path:line`, and evidence ID, then the number of stale tests, failed UI captures, and a human review that requested changes or went stale;
- **Behavior delta** for a change: one collapsed section per capability whose heading counts the added, modified, and removed requirements and scenarios, with a row per requirement and scenario. The current specifications instead list each capability's requirement, scenario, and passed scenario counts;
- **UI scopes**, when the scope has a UI plan: each scope's ID, kind, mapping approval, verdict, and the number of required captures per state.

The marks compare the change with the current specification of the same capability by Verification-ID:

| Mark | Requirement | Scenario |
|---|---|---|
| `+` | Its ID is new | Its requirement is new, or its ID is new |
| `~` | Its ID exists | Its ID exists with other text or targets |
| `=` | | Unchanged in a modified requirement |
| `−` | Listed under `## REMOVED Requirements` | Of a removed requirement, or left out of a modified requirement and declared nowhere else in the change |

Removed requirements and scenarios are also listed as breaking changes. A scenario row shows its plan approval (`approved`, `N of M approved`, or `stale`) and each evidence entry's target, level, and status: `passed`, `failed`, `stale` when it ran with other repository inputs, `not run`, or `missing` when no test anchor names it.

#### Against a base

With `--summary-base REF`, Stele asks Git once, before the run, which files changed: the files that differ between the working tree and the merge base of `REF` and `HEAD`, and the untracked files Git does not ignore, relative to the project root. Files the run writes, and ignored files, never count.

- A change is **changed by the pull request** when one of those files lies in its `openspec/changes/<name>/` directory.
- A change has **touched anchors** when one of those files holds one of its resolved `@implements` or `@verifies` anchors. It is not led with: shared files carry the anchors of many changes.

With `--all`, the summary starts with the verdict of the whole run and the base it compared with, such as ``**PASSED** all 5 scopes passed · compared with `origin/main` at `2aa8470c1d3e` ``. The sections of the changed changes follow, or "This pull request changes no active change.", then **Other active changes**, one line each with its verdict and the failed stages, those with touched anchors first with the number of changed files holding their anchors, and last the current specifications in their collapsed section. With `--change`, a changed change's summary is the same as without a base, and any other change's summary is one line: ``- change `todo` · **PASSED** · not changed by this pull request``. With `--specs`, the base changes nothing.

Git must know the merge base: in GitHub Actions, check out with `fetch-depth: 0`. When the project is not in a Git work tree, `REF` names no commit, `HEAD` has no commit, or `REF` and `HEAD` have no merge base, as in a shallow clone, the summary is the one without a base, preceded by a line saying that the pull request's changes could not be determined from `REF`, and a warning goes to standard error. The exit code never depends on the base. The same commits, working tree, and `REF` give a byte-identical summary.

**Size.** A summary is at most 64,000 bytes, so it fits a GitHub comment (65,536 characters) with a marker line. When it would be larger, rows are left out from the end, then attention entries, then capability lines, then scope sections, each time the most that fit; every section that lost something says how many and names the command that shows them in full. Verdict lines stay. In GitHub Actions, a summary that would make the step summary larger than 1 MiB is replaced by its verdict lines, or left out with a warning when even they do not fit; a step summary that cannot be written is a warning and never changes the exit code.

**What it never contains.** Only Stele's own verdicts, states, counts, diagnostic codes and meanings, IDs, requirement and scenario titles, test names, repository paths with line numbers, the revision, the Stele version, and with a base its `REF` and the abbreviated merge base commit. Test output and failure reasons, UI findings, references, and media, test attachment paths, human review notes, environment values, Git's own messages, and URLs are left out, so the summary can be posted publicly. Text from specifications, tests, and `REF` is escaped: it cannot open HTML, form links or images, break a table, or mention a user or team.

[Continuous integration](/guide/continuous-integration#summary-on-the-pull-request) has a workflow step that posts the summary as one pull request comment and updates it on every push.

### Determinism in CI

For identical inputs, the report is byte-identical apart from its durations, and annotations and pull request summaries are byte-identical. JSON output, report files, and evidence files never contain durations or progress. Gate on the exit code and read JSON for automation; the human report may change between releases. See [Continuous integration](/guide/continuous-integration) for a GitHub Actions workflow.

### Diagnostics

Every code belongs to one stage, and the report prints its meaning and fix:

| Code | Stage | Meaning |
|---|---|---|
| `ID_REQUIREMENT_MISSING`, `ID_SCENARIO_MISSING` | Specifications | A requirement or scenario has no Verification-ID; run `stele ids` |
| `ID_FORMAT`, `ID_MULTIPLE`, `ID_DUPLICATE` | Specifications | A malformed, repeated, or duplicated Verification-ID |
| `SCENARIO_MISSING` | Specifications | A requirement has no scenarios |
| `SPEC_ANNOTATION_MISSING`, `SPEC_ANNOTATION_MISPLACED`, `SPEC_ANNOTATION_MALFORMED`, `SPEC_ANNOTATION_UNSUPPORTED`, `SPEC_ANNOTATION_FIELD_IGNORED` | Specifications | See [Specification format](/concepts/spec-format) |
| `SPEC_METADATA_FORM` | Specifications | A Verification-ID or link is written in the other format version's form, such as a `Verification-ID:` line in a version 2 specification; run `stele ids --migrate` or `stele annotate`. See [Version 2](/concepts/spec-format#version-2-hidden-identities-and-links) |
| `SPEC_REMOVED_UNMATCHED` | Specifications | A removed requirement name matches no current requirement; when another active change adds a requirement of that name, the message names that change, to archive first |
| `SPEC_TARGETS_MALFORMED`, `SPEC_TARGET_UNKNOWN` | Specifications | A target list is empty, repeats a name, holds an invalid name, or names a target `stele.config.json` does not configure |
| `SPEC_TARGETS_WIDENED`, `SPEC_TARGETS_MISPLACED`, `SPEC_TARGETS_UNDECLARED` | Specifications | A `Targets:` line widens its parent, is outside a heading's metadata block, or appears in a specification without a `targets` field |
| `SPEC_TARGETS_MISMATCH`, `SPEC_TARGETS_CHANGE_UNCOVERED` | Specifications | A delta spec declares targets differently from its current specification, or changes them without listing every affected requirement; see [Targets](/guide/targets) |
| `SPEC_LINK_MALFORMED`, `SPEC_LINK_MISPLACED` | Specifications | A link (`<!-- relies-on: … -->`, or `Relies on:` in version 1) does not name one distinct other requirement ID with an optional title in parentheses or one distinct other capability path, or lies outside a requirement heading's metadata block; see [Specification links](/guide/spec-links) |
| `SPEC_LINK_UNKNOWN` | Specifications | A `Relies on:` line names a requirement the scope does not declare, or a path that is neither a capability nor a planned folder; the message names the active change that alone declares it |
| `SPEC_LINK_AMBIGUOUS` | Specifications | A link of a change names an ID that several other active changes declare, and neither the change nor the current specifications do |
| `SPEC_LINK_REMOVED_ELSEWHERE` | Specifications | A change removes a current requirement that another active change relies on (warning) |
| `CHANGE_DEPENDENCY_UNKNOWN` | Specifications | A `## Depends on` entry of the proposal names the change itself or no active or archived change (warning) |
| `CHANGE_DEPENDENCY_CYCLE` | Specifications | Active changes depend on each other; the message lists them (warning) |
| `SPEC_LINK_PROSE` | Specifications | A `Depends-On:` or `Depends on:` line in a requirement stays text; the message shows the `Relies on:` lines to write (warning) |
| `SPEC_LINK_REMOVED` | Specifications | A change removes a requirement that current requirements rely on without changing them |
| `SPEC_LINK_TITLE_STALE` | Specifications | A link's title differs from the relied-on requirement's title (warning) |
| `SPEC_LINK_UPSTREAM_CHANGED` | Specifications | A change modifies a requirement that current requirements it keeps, or requirements of other active changes, rely on; the report groups them under the modified requirement (warning) |
| `SOURCE_REF_MALFORMED` | Specifications | A source line (`<!-- source: … -->`, or `Source:` in version 1) has no reference, does not start with a source name or `none`, has a link without a host or an empty locator, has a note separator with nothing after it, or repeats a reference; see [Specification sources](/guide/sources) |
| `SOURCE_REF_MISPLACED` | Specifications | A source line lies outside a heading's metadata block, so it stays text; the message shows it rewritten to move below the heading (warning) |
| `SOURCE_REF_DEPRECATED` | Specifications | A source line ends with a 0.1.0-rc.18 relation (`derived-from`, `contradicts`, `dropped`, `assumption`) or reads `none assumption`; it is read without it until Stele 0.1.0, and the message shows the rewritten line (warning) |
| `SOURCE_UNKNOWN` | Specifications | A project that declares `sources` has a reference to a name it does not declare; the reference is attribution only (warning) |
| `SOURCE_NO_ADAPTER` | Specifications | A reference has a locator (`<source>:<locator>`), but its source has no adapter to resolve it (warning) |
| `SOURCE_UNRESOLVED` | Specifications | A reference with a locator of a source with an adapter has no entry in `openspec/sources.lock.json`; run `stele sources resolve` or `stele sources record` |
| `SOURCE_LOCK_MALFORMED`, `SOURCE_LOCK_MISMATCH` | Specifications | The lock is not valid, or an entry's excerpt or Git text does not match its digest |
| `SOURCE_LOCATOR_UNRESOLVED` | Specifications | A Git entry's path or lines do not exist at its revision |
| `SOURCE_REPOSITORY_UNAVAILABLE` | Specifications | A Git source's repository or revision is not available locally, so its entries were checked against the lock alone (warning) |
| `SOURCE_DRIFT` | Specifications | A referenced source changed or disappeared since it was recorded; check the behavior and run `stele sources accept` (warning) |
| `SOURCE_MISSING` | Specifications | Under `requireSources`, a requirement or scenario of a change has no reference of its own, of its requirement, or of its proposal (warning or error) |
| `PLAN_UNAPPROVED`, `PLAN_APPROVAL_STALE` | Plan approval | An entry is not approved, or changed since approval; run `stele approve` |
| `PLAN_APPROVAL_NOT_ALLOWED` | Plan approval | A human-only project refuses an approval an agent recorded; a human approves again with `stele approve` in a terminal or `stele open` |
| `PLAN_POLICY_NOT_MET` | Plan approval | An approval recorded by an agent or by the [approval policy](#approval-policy) no longer satisfies it: the plan outgrew the rating or a rule; a human approves again with `stele approve` in a terminal or `stele open` |
| `PLAN_EVIDENCE_MISSING`, `PLAN_EVIDENCE_INVALID`, `PLAN_UNKNOWN_ID`, `PLAN_CHANGE_MISMATCH` | Plan approval | The plan misses, misstates, or does not belong to its scenarios |
| `PLAN_CODE_MISSING`, `PLAN_TEST_MISSING`, `PLAN_V1_DEPRECATED` | Plan approval | Version 1 plans; run `stele plan migrate` |
| `PLAN_ARCHIVE_ORDER_AMBIGUOUS` | Plan approval | Two same-day archives plan an ID differently (warning) |
| `PLAN_REMOVED_BEHAVIOR_PLANNED` | Plan approval | The plan still lists removed behavior |
| `PLAN_TARGET_NOT_APPLICABLE` | Plan approval | A plan entry names a target its scenario does not apply to |
| `LINK_CODE_MISSING`, `LINK_TEST_MISSING`, `LINK_EVIDENCE_MISSING`, `LINK_TARGET_MISMATCH` | Linkage | A requirement, scenario, or evidence entry has no matching anchor |
| `LINK_REMOVED_BEHAVIOR_ANCHORED` | Linkage | Code or a test is still anchored to removed behavior |
| `LINK_TARGET_IMPLEMENTATION_MISSING` | Linkage | A requirement has no `@implements` anchor within the paths of a target it applies to |
| `ANCHOR_TARGET_OUTSIDE_PATHS` | Linkage | A `@verifies` anchor for a target lives outside that target's paths |
| `CONFIG_PATH_NESTED_PROJECT` | Linkage | A target `paths` or runner `match` pattern lies inside a [nested Stele project](/reference/language-adapters#nested-stele-projects), which is never scanned; reported on `stele.config.json` at the pattern's line (warning) |
| `ANCHOR_DANGLING`, `ANCHOR_KIND`, `ANCHOR_TARGET_MISSING`, `ANCHOR_EVIDENCE_UNPLANNED` | Linkage | An anchor names an undeclared ID, has the wrong kind, is not above a declaration, or claims unplanned evidence |
| `LANGUAGE_FILE_ERROR` | Linkage | In the language server, a language adapter could not analyze an open or saved file, which then has no anchors; the command line exits with code `2` instead |
| `ANCHOR_FLOW_INVALID` | Linkage | An `@implements` anchor has a malformed step suffix; see [Implementation flows](#implementation-flows) |
| `UI_PLAN_INVALID`, `UI_PLAN_UNSUPPORTED`, `UI_PLAN_UNKNOWN_ID` | Plan approval | A UI plan, scope, variant, or inventory is malformed, uses an unsupported version, or links behavior, evidence, or a target the scope does not declare; see [UI verification](/guide/ui-verification) |
| `UI_INVENTORY_MISSING`, `UI_MAPPING_UNAPPROVED`, `UI_MAPPING_APPROVAL_STALE` | Plan approval | A UI scope has no inventory, its mapping is not approved, or it changed since approval; run `stele ui discover` and `stele ui approve` |
| `APP_MAP_RECORD_INVALID` | App map check | The recorded app map breaks the [record format](/reference/app-map#the-record), is not canonical, or names a screen or state no entry defines; `stele ui map normalize` repairs form and order |
| `APP_MAP_SOURCE_STALE`, `APP_MAP_FLOW_FILE_STALE` | App map check | A recorded screen's source file, or a recorded flow's replay file, is missing or changed since it was recorded; run the explorer again |
| `APP_MAP_SCREEN_UNRECORDED`, `APP_MAP_FLOW_BROKEN`, `APP_MAP_ROUTE_UNKNOWN` | App map check | The specifications present a screen the current record lacks, a recorded flow has two consecutive steps without an edge, or a recorded route is in no stored route list |
| `APP_MAP_SOURCE_OUTSIDE_TARGET`, `APP_MAP_RECORD_TARGET_MISSING` | App map check | A recorded source file lies outside the `paths` of its target, a screen of an app that has targets is in `record.jsonl`, or a target record belongs to a target no app has |
| `APP_MAP_ENTRY_UNKNOWN`, `APP_MAP_PLAN_INVALID` | App map check | An entry names an app that is no app of the project, or the app map plan breaks its format or links behavior that does not exist |
| `UI_DESIGN_MISSING` | Plan approval | A UI member has no design for a variant whose [design coverage policy](/guide/ui-verification#design-coverage) is `required`; reported in both stages |
| `UI_REFERENCE_UNSAFE`, `UI_DESIGN_DIGEST_MISMATCH` | Linkage | A UI reference leaves the project or carries a secret, or a `file` design no longer matches its digest |
| `UI_SURFACE_MISSING`, `UI_CAPTURE_PRODUCER_MISSING`, `ANCHOR_UI_UNPLANNED` | Linkage | An approved UI scope has no `@presents` or `@captures` anchor, or an anchor names an unplanned UI scope |
| `UI_GENERATED_MEDIA_TRACKED` | Linkage | Git tracks generated UI media under `artifacts/ui/` (warning) |
| `UI_RESULT_MISMATCHED`, `UI_RESULT_ERROR`, `UI_RESULT_DESIGN_MISMATCH`, `UI_RESULT_INVENTORY_MISMATCH`, `UI_RESULT_ENVIRONMENT_MISMATCH` | UI captures | The provider reports a difference or an error, or captured another design, inventory, or environment; shown per capture, never as a linkage finding |
| `UI_MEDIA_INVALID`, `UI_MEDIA_DIGEST_MISMATCH` | UI captures | A capture reference is missing, disallowed, beyond the limits, or does not match its digest |
| `EXECUTION_FAILED` | Test execution | The last run of an evidence entry's tests failed (warning); only the [language server](/guide/editors#diagnostics) reports it |
| `EXECUTION_STALE` | Test execution | The stored outcome was recorded before the verified inputs changed (information); only the [language server](/guide/editors#diagnostics) reports it |

The command line reports test execution in the report's `verdicts` and its test list, never as these two codes; the editor shows the same outcomes as diagnostics on the scenario heading and the test.

## Common options

`--root PATH` sets the consumer repository root for all filesystem resolution. CLI options override `stele.config.json`; omitted values fall back to configuration.

`stele.config.json` selects the specification backend with `adapter`. `openspec` is the only supported adapter and the default when the field or file is missing; any other value makes every command exit with code `2`.

`ui` configures [UI verification](/guide/ui-verification) and is decoded strictly: `providers` declares each remote design provider with its `allowedPrefixes` (`file` is built in and cannot be declared), `adapter.command` is the adapter's argument list, run without a shell, `limits` bounds media metadata with `imageBytes`, `recordingBytes`, `recordingMs`, `imagePixels`, and `captures`, within hard caps, and `designCoverage.missing`, `required` or `optional`, is the project's [design coverage policy](/guide/ui-verification#design-coverage). An unknown field or invalid value makes every command exit with code `2`.

<a id="artifact-storage"></a>`artifactStorage` configures [artifact storage](#stele-artifacts) and is decoded strictly:

| Field | Meaning |
|---|---|
| `type` | Required, `s3`. |
| `endpoint` | Optional `https` URL with a host and nothing else, such as `https://<account>.r2.cloudflarestorage.com`; `http` only for a loopback host. Without it, `https://s3.<region>.amazonaws.com`. |
| `region` | Required signing region, such as `eu-west-1`, or `auto` for R2. |
| `bucket` | Required bucket name. |
| `prefix` | Optional key prefix of lowercase slash-separated segments, such as `ci/stele`. |
| `pathStyle` | `true` addresses `<endpoint>/<bucket>/<key>`, as MinIO needs; the default is `<bucket>.<host>/<key>`. |
| `maxObjectBytes` | The largest artifact uploaded, up to 5368709120; default 2000000000. |
| `maxUrlExpirySeconds` | The longest link, up to 43200; default 3600. |
| `upload` | When Stele uploads: `auto` (default), `required`, or `manual`. See [automatic upload](#stele-artifacts). |
| `compatibility` | How uploads use conditional headers: `auto` (default), `strict`, or `plain`. See [push](#stele-artifacts). |

A credential-like field, such as `secretAccessKey`, is rejected with a message that credentials come from the environment, and no message repeats a value. With `artifactStorage`, `stele test` records each evidence attachment's `digest` and `bytes` and, unless `upload` is `manual`, uploads what it recorded; without it every output stays as it was.

`execution` sets `jobs`, how many batches may run at once (see [Parallel batches](#parallel-batches)), and is decoded strictly.

`runners` configures [test runners](#test-runners) for Vitest, Jest, Playwright, SwiftPM, Xcode, Gradle, and custom Node commands and is decoded strictly: an unknown field or invalid value makes every command exit with code `2`.

`unannotatedSpecs` sets the severity of `SPEC_ANNOTATION_MISSING` and `SPEC_ANNOTATION_MISPLACED`: `warn` or `error`. Without it, Stele 0.1.x warns; **from 0.2.0 the default is `error`**. Any other value makes every command exit with code `2`. See [Specification format](/concepts/spec-format#the-unannotatedspecs-policy).

`init`, `verify`, and `validate` warn on standard error when the project's OpenSpec skills or `stele` schema were generated by another OpenSpec version, and `init` also when the `openspec` on `PATH` reports another version. `--strict-versions` turns these warnings into errors with exit code `1`. See [Versions](/reference/versions).

## Exit codes

| Code | Meaning |
|---:|---|
| `0` | All selected checks passed |
| `1` | A deterministic policy, linkage, OpenSpec, or selected-test check failed |
| `2` | The invocation was invalid or a required tool could not run |

Use the exit code for gates and JSON for explanation. Do not parse the human-readable summary.

# Native Go preview

Build the standalone CLI and its Go test adapter from the repository root with Go 1.24. The CLI manages format 1 projects, runs selected tests through an executable and evaluates the results. The Go example below needs no Node installation.

```sh
bin="$(mktemp -d)/poise"
go build -o "$bin" ./cmd/poise
go build -o "$bin-go-test" ./cmd/poise-go-test
"$bin" inspect --root poise/example/journeys --json
go test -timeout=3m ./cmd/poise... ./internal/poise
```

[Inspect](../internal/poise/checkout.go) follows Markdown anchors and declarations in `.poise` to build a graph. For example, `trips/extra_cent → verifies → trips/rounding` connects a check to a rule. A journey step may refer to a check or list rules. One mapped observation can provide evidence for several rules. A screen visit or a design link describes context.

## Start a project

```sh
empty="$(mktemp -d)"
"$bin" init "$empty"
"$bin" inspect --root "$empty"
```

The native command creates a repository ID and an empty links directory. Repeating it preserves the ID. Pass `--ci` only for an npm project. It installs the bundled GitHub Actions workflow and refuses to replace a different one. That workflow needs a lockfile and the CLI installed as a dependency. The binary also embeds the examples. Try `"$bin" init --example journeys` in a separate empty directory. Those example tests use Node.

## Link a paragraph and inspect the evidence

Continue in the empty project above. This example uses the standalone binary, the Go toolchain and a top-level test. The native commands emit JSON. You can run `link` and `show` without Node or a compiler.

```sh
printf 'module example\n\ngo 1.24\n' > "$empty/go.mod"
printf '# Splitting a bill\n\nThe organiser covers one extra cent.\n' > "$empty/policy.md"
printf 'package example\nfunc Extra() int { return 1 }\n' > "$empty/bill.go"
printf 'package example\nimport "testing"\nfunc TestExtra(t *testing.T) { if Extra()!=1 { t.Fail() } }\n' > "$empty/bill_test.go"
"$bin" link --root "$empty" policy.md:3 --id cent --code 'bill.go#Extra' --test 'bill_test.go#TestExtra' --dry-run
"$bin" link --root "$empty" policy.md:3 --id cent --code 'bill.go#Extra' --test 'bill_test.go#TestExtra'
"$bin" show --root "$empty" policy
"$bin" check --root "$empty" --adapter "$bin-go-test" --save
"$bin" show --root "$empty" --rule cent --last
```

The preview validates the projected graph without writing. Applying it adds `<!--p:cent-->` to the paragraph and creates `.poise/links/cent.json`. Repeat the command to get `unchanged: true`. Editing the wording and relinking the same targets preserves the original review baseline. A conflicting binding fails without replacing it. Repeat `--code` or `--test` for several targets.

Use `show` alone to list registered documents. The view separates rule checks, journey results and individual observations. `--last` reads the saved local check. `--run FILE` reads a trusted report relative to the project root and resolves recording paths from the report directory. Only existing recordings inside the project appear. A view can succeed with `overall: false`. Use `check` for gating.

### Follow a change through review

Continue in the same project. The proposed wording replaces the linked paragraph. The test still passes, while the check and review each return exit 1 until the wording is accepted.

```sh
"$bin" change "Updated amount" --root "$empty" --rule cent --text "The organiser pays an extra cent."
"$bin" check --root "$empty" --adapter "$bin-go-test" --save || test "$?" = 1
"$bin" review updated-amount --root "$empty" || test "$?" = 1
"$bin" coverage --root "$empty" --last
"$bin" show --root "$empty" --rule cent --markdown
```

For approval, configure the [review policy and trusted Git history](CLI.md) outside the checkout. Run `"$bin" approve updated-amount --root "$empty" --adapter "$bin-go-test"` in a terminal. The CLI asks for confirmation, signs the exact revision and runs a full check. A successful handoff prepares the new baseline locally. The default state is pending merge.

### Source discovery

The standalone binary understands Go functions and top-level tests. Its Go test declarations are specific to the native preview. For JavaScript and TypeScript use the npm CLI. It passes a trusted [discovery script](discovery.mjs) to the same engine. To inspect its structured output directly after building the CLI, run

```sh
"$bin" show --discovery "$(command -v node)" "$PWD/poise/discovery.mjs" -- \
  --root poise/example/journeys --rule own_share --json
```

The optional discovery prefix supplies a trusted syntax adapter. The [schema 1 exchange](../internal/poise/discovery.go) sends declarations and candidate source text. The adapter returns syntax facts including locations and assertion fingerprints. Go resolves selectors, compares revisions and decides whether a link needs review. Without this adapter the binary can read declarations but cannot resolve JavaScript lines or detect changed Playwright assertions on its own.

## One rule across several platforms

This section describes the local development build after the `next.2` tarball. Source discovery finds a declaration or test method. An executable check or a mapped journey observation supplies evidence. Finding a method alone never makes a rule pass.

The CLI understands Go directly. The npm build also provides JavaScript and TypeScript discovery. For Swift and Kotlin, build the [language adapters](https://github.com/withpoise/languages) and configure the trusted commands in your own shell. Use absolute paths to the installed executables and scripts.

```sh
export POISE_LANGUAGES='{".swift":["/opt/poise/stele-language-swift"],".kt":["/opt/node/bin/node","/opt/poise/stele-language-kotlin.cjs"]}'
poise discover ios/Bill.swift ios/BillTests.swift android/Bill.kt android/BillTest.kt --json
```

Each adapter receives a version 1 `analyze` request with project-relative paths, source text and an empty `tags` array. Poise reads declarations and test titles. The repository cannot specify which parser to launch. Choose exact names from the candidates. These paths and names illustrate a project that already has the `rounding` rule and web checks from the journeys example.

```sh
poise link --rule rounding --platform web --symbol split --check extra_cent --journey share
poise link --rule rounding --platform ios \
  --code 'ios/Bill.swift#Bill.round' --test 'ios/BillTests.swift#BillTests.testRounding'
poise link --rule rounding --platform android \
  --code 'android/Bill.kt#Bill.round' --test 'android/BillTest.kt#example.BillTest.rounding'
poise show --rule rounding --last --json
```

Each link accepts `--dry-run` and repeated selectors. Poise groups the entries in `.poise/links/platforms.json`. An identical link is a no-op. To revise one, edit the existing platform entry. The CLI refuses to overwrite a conflicting entry.

In `rules[].platforms[]`, `code` and `tests` locate sources. Missing adapters, missing declarations and ambiguous matches have distinct statuses. `checks` and `steps` contain only the existing evidence selected by ID for that platform. A passing web journey leaves mobile results unknown. To include a device run, connect its own runner and journey to the rule and reference that journey in the platform entry. Navigation hints do not participate in selective execution or make a source file an execution dependency.

## Execute and replay a check

This fixture uses Node 24 for its tests. Install the preview dependencies, then run in a temporary copy so the saved evidence stays outside the example.

```sh
npm ci --prefix poise --ignore-scripts
project="$(mktemp -d)"
cp -R poise/example/journeys/. "$project/"
export POISE_ADAPTER="$(command -v node)"
script="$PWD/poise/native-adapter.mjs"
"$bin" check --root "$project" --adapter-script "$script" --save > "$project/report.json"
"$bin" replay --root "$project" --last
"$bin" replay --root "$project" --run "$project/report.json"
"$bin" check --root "$project" --adapter-script "$script" --affected --dry-run
unset POISE_ADAPTER
```

Expect two passing checks and two passing journeys. The dry run should list all four in `selection.reuse`. Remove `--dry-run` to execute the selected targets. Include `--save` to replace `.poise/.local/last-check.json`. A saved run starts as incomplete. The engine rechecks the project snapshot before accepting results.

The default is a full run. Both CLIs use the same [Go planner](../internal/poise/selection.go) for experimental `--affected` runs. It checks each result independently, including assertion counts. A failed journey runs again while unrelated complete passes can be reused. A pending wording review still blocks acceptance after all targets pass. A document move or a different grouping of declarations keeps the same evidence keys if the content and dependencies remain equivalent.

File coverage can select additional targets. Inspect `selection.coverage.affected` for the paths. An unobserved change under a watched directory forces a full run. A missing, interrupted, damaged or pre-migration cache and a different adapter identity also force full execution. A local checksum can identify accidental damage. It cannot authenticate evidence. Undeclared dependencies, different runtime paths and environment changes can escape detection. Use `--full` for CI and after toolchain changes.

## Executable adapter contract

Supply `--adapter /path/to/runner` or set `POISE_ADAPTER`. Optionally pass one `--adapter-script FILE`. The process runs in the project directory and receives one JSON request on stdin. The default timeout is ten minutes. Use `--timeout 2m` to override it.

- Schema 1 requests contain `schema`, `snapshots`, `checks` and `journeys`. Only selected targets are included. See [the wire types](../internal/poise/check.go).
- Return one JSON object on stdout with `schema: 1` and `runs`. Include exactly one row with a unique requested `key` and boolean `passed` for every target. Mapped outcomes have `id`, `status` and `observed`. When configured, report runtime paths in `coverage.files`. Optional `clips` maps journey keys to recording files inside the project.
- A failed test belongs in a valid response with process exit 0. For an adapter failure, write diagnostics to stderr and exit nonzero. The engine computes its own verdict. Only run trusted adapters and projects.

For a Go project with existing `runner: "go"` targets, use `"$bin" check --root "$project" --adapter "$bin-go-test" --save`. The [example Go adapter](../cmd/poise-go-test/main.go) requires Go on PATH and runs top-level tests by name in their package. It handles whole tests only. It has no assertion mapping or coverage collector.

## Read the result

[Replay](../internal/poise/engine.go) accepts trusted execution data only. An explicit `--run` path resolves from the caller's working directory. The check report includes the graph, runs, diagnostics and verdict. Replay returns the narrower `execution-and-wording` verdict.

| Exit | Meaning |
| --- | --- |
| 0 | Inspection or preview succeeded, or execution, linkage and wording passed within this scope. |
| 1 | Verification blocked. Read `diagnostics` for the keys and reasons. |
| 2 | Invalid input, adapter failure, unsupported gate or I/O error. Read JSON on stderr. |

A stale or incomplete snapshot stops replay. A fresh report is evaluated from individual runs, ignoring saved totals and verdicts. A missing run, failed journey, incomplete assertion or unexpected observation count blocks the result. A changed inline rule still requires review even when every execution passes.

## Runtime boundaries

Both entry points run the [Go command layer](../cmd/poise/cli.go) and [engine](../internal/poise/commands.go). Go owns authoring, graph queries, screen and design references, reconciliation, cross-project checks, coverage, saved evidence, review events, approval and Git history. Standalone commands default to JSON. The [npm package](CLI.md) defaults to terminal output and accepts `--json`. Go renders both formats.

The npm launcher checks the installed binaries and starts Go. Its package supplies JSON Schema checks, the TypeScript parser, framework adapters and the separate Go linkage verifier. A bare binary uses native validation and the executable you supply. Use the full packaged check in protected CI for JavaScript projects. Replay alone cannot enforce approval or comparison gates. The previous JavaScript implementation remains in the source tree for comparison tests and is excluded from the installed command path.

Run `npm run build --prefix poise` and `go test -timeout=3m -count=1 -tags parity ./internal/poise` to compare graphs, evidence keys and replay verdicts with the npm CLI.

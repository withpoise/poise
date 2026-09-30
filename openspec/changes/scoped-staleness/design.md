## Context

See proposal.md for the motivation (#55, #78).

Today `computeInputDigest` (`internal/stele/files.go`) hashes every file below the conventional scan roots, target folders, and runner folders whose extension is in `digestSource`, plus a fixed list of root files and the identities of the used language adapters. `assembleEvidence` (`runner.go`) writes that one digest into the evidence (schema 4) and into every `TestExecution.InputDigest`. Staleness is equality with the current repository digest, checked in five places: `scenarioOutcomes` and `mergeEvidence` (`runner.go`), `staleExecutions` and `storedExecutions` (`cli.go`), `evidenceExecution` (`index.go`, used by the matrix, the report, the language server's diagnostics, hover, and CodeLens), and `reviewRuns.sourceRun` (`review_implementation.go`, which the project snapshot of #76 inherits). `digestSource` lacks `.mts`, `.cts`, and `.cjs` (#78), and `openspec/` is in the digest, so a spec rename stales every outcome.

The language adapters (protocol version 1, frozen; `docs/reference/language-adapters.md`) already answer, per analyzed file, its `dependencies` with `specifier`, `kind` (`static`, `dynamic`, `type`), `line`, and `resolved` (a repository path of a file or directory, or `null`), and per response the `inputs` they read. `analyzeLanguages` (`language_anchors.go`) runs one request per adapter over the discovered files and memoizes it per process (`languageMemo`); the language server caches each file's result by its content. So the import graph is already computed on every command and discarded.

Constraints: verdicts stay deterministic; the verifier stays standard-library only; protocol version 1 cannot change; soundness beats precision (a stale outcome that should have been fresh costs a rerun, a fresh outcome that should have been stale is a false verdict).

## Goals / Non-Goals

**Goals:**

- Bind each execution to the inputs it can reach, computed from the adapters' dependency answers, so unrelated edits, documentation, and specifications stale nothing.
- Never be narrower than safe: widen to the repository wherever the graph cannot bound what a test reaches, and record why.
- Explain every stale state with the files, adapters, or format that caused it, in every surface that shows execution state.
- Fix #78 in the same stroke.

**Non-Goals:**

- UI captures (`artifacts/ui/results.json`) keep comparing the repository digest; scoping them needs the UI adapter's own inputs and belongs with `design-coverage` or a later change. The repository digest recipe changes, so stored captures are stale once.
- Detecting non-literal dynamic imports, runtime file reads, and subprocesses: protocol version 1 does not report them (see Decision 4 and the open questions).
- Specification links and "upstream changed" (the `spec-links` change); see Decision 10.
- Selecting which tests to run from the graph (`stele test --changed`): the input sets make it possible later, but this change only judges staleness.

## Decisions

### 1. The input set of an execution: seeds, closure, configuration, declarations, adapters

An execution's **seeds** are its test file and the files of every `@implements` anchor of the requirements whose scenarios it proves (`ScenarioIDs` → parent requirement → code anchors). The seeds are recorded with the input set when the test runs. The **scoped input set** is:

1. the seeds and their transitive closure over every dependency with a `resolved` path, of every kind: a `type` import affects type checking and some runners compile with it, and a literal `dynamic` import is as real as a static one;
2. a resolved directory expands by language: a Go package directory contributes its files and the files of subdirectories that are not Go packages (`testdata`, `//go:embed` assets, `_`-prefixed folders); any other directory (a workspace package the TypeScript adapter resolved to its folder) contributes its whole tree without `.git`, `dist`, and `node_modules`;
3. Go files pull in their whole directory: files of one package see each other without imports, and a file added to the package must stale its tests;
4. configuration found by walking from each member's directory up to the root: package manifests, lockfiles, `pnpm-workspace.yaml`, `tsconfig*.json`/`jsconfig*.json` (all of them, because `extends` and `references` chains are not followed by the adapter), `go.mod`, `go.sum`, `go.work`, `go.work.sum`, `vendor/modules.txt`; `stele.config.json`; the runner's configuration files (below); regular files named by a configured runner's command (a wrapper script), as the adapter artifact rule already does for configured adapters; and the adapter-reported `inputs` of the analyses that produced member files;
5. files declared by matching `inputs` entries (Decision 5);
6. the name, version, and artifact digest of every adapter that analyzed a member.

Runner configuration files, searched in the runner's working directory and the root: Node — none beyond manifests; Go — none beyond the Go files; Vitest — `vitest.config.*`, `vitest.workspace.*`, `vite.config.*`; Jest — `jest.config.*`, `babel.config.*`, `.babelrc*`; Playwright — `playwright.config.*`; each also `.env`, `.env.*`, which the runners or the code they load commonly read.

Why seeds include anchored implementation files: an integration or end-to-end test often reaches the code it proves through HTTP or a process, not an import. The anchors are the only deterministic link Stele has between the test and that code, and they are exactly the "spec ↔ code" links Stele already verifies.

Why the closure is recomputed from the recorded seeds instead of from today's anchors: soundness only needs every file that can affect the test's result. A change to any file in the recorded closure changes the digest; a new file can only enter the closure through a changed importer or through a changed resolution, and both show up when the closure is recomputed over today's graph. Recomputing from the recorded seeds also makes staleness judgeable for executions outside the verified scope (`mergeEvidence`, targeted runs) without parsing other scopes' specifications. A requirement that gains an `@implements` in a file the test never reaches does not change the test's result, so it does not need to stale it.

Alternatives considered:

- **Package-folder rule** (the `adoption-feedback` note: the test file and its anchors' `package.json` folders). Simpler, but it misses cross-package imports and over-approximates inside large packages. Rejected: the adapters already give the exact graph.
- **Only the test file's closure.** Misses every test that reaches its code through a process or HTTP. Rejected as unsound.
- **Directory granularity for TypeScript.** Needless: TypeScript modules are files, and the adapter resolves to files.

### 2. Cycles and cost

The graph is built once per command from the analyses Stele already runs. Files reached by the closure but outside anchor discovery (for example a workspace package in `packages/` that is neither a scan root nor a target folder) are sent to their adapter in one extra request per adapter per round until no new file appears; they contribute dependencies only, never anchors, so linkage does not change. The analysis goes through `languageMemo`, and in the language server through the per-file content cache, so an unchanged file is analyzed once.

Before any closure is computed, one breadth-first pass over the seeds of all executions analyzes every reached file, round by round, so no later closure starts an adapter. Each distinct definition (test file, seeds, end-to-end flag) then gets its closure, set, and digest computed once and memoized, and a closure stops where a file was already reached, which ends every cycle. Each file's content is read and hashed once per command through a per-command digest cache keyed by path, and each directory is listed once. For twenty executions sharing modules this is one analysis per adapter per round, one read per file, and one closure per distinct definition.

Implementation note: the plan proposed condensing strongly connected components (Tarjan) to share closures between seeds. Tests of one file mostly share one definition, so memoizing per definition already computes each closure once in practice; condensation is left for when measurements on a large suite show it is needed.

Alternative: a DFS per execution without memoization. Quadratic on large suites (the pilot's 1,988 tests). Rejected.

### 3. Canonical digests

An input set's digest is `sha256:` over the canonical JSON `{"recipe":"stele-inputs/1","scope":…,"files":[[path,sha256],…],"adapters":[[name,version,artifact],…]}` with files and adapters sorted by byte order. The recipe tag guarantees that no digest of schema 4 or earlier can ever match, and lets a later recipe change stale everything explicitly. The repository input set uses the same encoding, so the file-level `inputDigest` and a widened execution's digest are the same value.

### 4. Widening, and what "external" means

The graph cannot bound three things, and each widens the execution to the repository input set with a recorded reason:

- **`unresolved-dependency`.** A `resolved: null` dependency is external only by a rule Stele can check deterministically: Node built-ins (`node:` or the built-in module list of Node.js 24, the npm package's required runtime, kept as a constant), packages named in the dependency maps of a `package.json` in the file's directory or above (the manifests and lockfiles are then members, so an upgrade stales), the Go standard library (first path element without a dot), and Go modules the root `go.mod` requires without a local `replace` or a `go.work`. Anything else, such as a bundler alias (`@/lib`) that no `tsconfig` `paths` resolves, a relative import of a missing file, or an unresolved import of a language Stele has no external rule for (a configured adapter), widens. A local `replace` and `go.work` widen because the replaced module's sources are not in the graph.
- **`unanalyzed-file`.** A member the adapter answered with a file error has unknown dependencies. `stele test` and `stele verify` already stop on file errors; the language server tolerates them, so this case appears there.
- **`undeclared-e2e`.** End-to-end evidence reaches the product through its user-facing entry point (the definition of the level), so its imports say little: a Playwright test imports page objects, not the router. Without a matching `inputs` entry it uses the repository set; with one, the project has declared what the suite reaches (Decision 5). Evidence without a level (version 1 plans, or tests outside any plan) is treated the same way, because nothing says what it reaches. Unit and integration evidence stays scoped: an integration test calls the code in process with one real outside tool, and the anchor seeds cover code reached through that tool.

What cannot be detected: protocol version 1 does not report non-literal specifiers (`import(name)`, `require(variable)`), runtime reads (`readFileSync('fixtures/x.json')`), or spawned processes. Mitigations: anchored implementation files are seeds, Go packages bring their `testdata` and embedded folders, `.env` files and runner configuration are members, and `inputs` declares the rest. The documentation lists these cases next to the `inputs` reference, and Stele's own configuration declares the fixtures and documentation its Go tests read (`fixtures/**`, `docs/reference/cli.md`). The open questions propose a protocol version 2 signal.

Alternatives considered:

- **Treat every unresolved non-relative specifier as external.** Unsound for bundler aliases, which are common (Vite templates keep `paths` in `tsconfig.app.json`, which the adapter does not read through `references`). Rejected.
- **Widen end-to-end evidence to its target's folders.** Targets are optional and do not bound what a journey reaches (shared packages, the API). Rejected in favor of explicit declaration.
- **Make scoping opt-in.** Safe, but most projects would never benefit, and unit evidence is precisely bounded by the graph. Rejected; `inputs` with `files: ["**"]` restores whole-repository behavior for a set of tests.

### 5. `inputs` in `stele.config.json`

```json
"inputs": [
  { "tests": ["e2e/**/*.spec.ts"], "files": ["apps/web/**", "packages/ui/**", "docker-compose.yml"] },
  { "tests": ["internal/**/*_test.go"], "files": ["fixtures/**", "docs/reference/cli.md"] }
]
```

A list, decoded strictly beside `runners`, `languages`, and `ui`, with the `runners` glob syntax (`**`, `*`, braces) and the same root containment rules. It is keyed by test file, not by runner entry, because the built-in Node and Go runners have no entry and because the `test-runners` capability belongs to `configurable-test-runners`, which is not yet archived; keeping it in `execution` avoids a conflicting delta. Declared files are added to the input set; they do not replace the closure. One semantic, "these files are inputs of these tests", also explains why a match lets end-to-end evidence stay scoped.

Alternative: the `adoption-feedback` note's per-runner `inputs` defaulting to the whole repository. It needs a runner entry for every scoped test and makes the default whole-repository. Rejected for the reasons above.

### 6. The repository input set (#78)

`digestSource` becomes "an extension an enabled adapter handles (from the resolved language set), or `.json`, `.yaml`, `.yml`, `.md`". This fixes `.mts`, `.cts`, and `.cjs` and follows a configured adapter's languages. `openspec/` leaves the scan roots of this set: a specification or plan edit changes no test's result, plan approvals go stale on their own digest (`PLAN_APPROVAL_STALE`), human review decisions on the snapshot digest, and `spec-links` will judge "upstream changed". `artifacts/linkage-plan.json` (a version 1 location) leaves the root list for the same reason. Anchor discovery is unchanged.

### 7. Evidence schema version 5

```json
{
  "schemaVersion": 5,
  "inputDigest": "sha256:…",
  "inputSets": [
    {
      "digest": "sha256:…",
      "scope": "scoped",
      "files": { "package.json": "…", "src/cart.ts": "…", "src/money.ts": "…", "tests/cart.test.ts": "…" },
      "adapters": [{ "name": "stele-typescript", "version": "0.1.0", "artifactSha256": "…" }]
    }
  ],
  "executions": [{
    "path": "tests/cart.test.ts", "selector": "adds", "inputDigest": "sha256:…",
    "seeds": ["src/cart.ts"], "testedRevision": "…", "…": "…"
  }]
}
```

Each set is stored once and executions reference it by `inputDigest`, which is the set's digest. The definition a set is recomputed from (the test file, `seeds`, `endToEnd`) and the `widened` reasons live on the execution, because two widened executions with different seeds share one repository set. Most tests of one file prove scenarios of the same requirements, so sets deduplicate well. Each set carries its own map from file to content digest: the plan's evidence-wide `inputFiles` map cannot hold two versions of one file, which a merged file does when a kept execution ran before a file changed. The repository set lists its files too, so a widened execution can also be explained by name. Each execution also records `testedRevision`, the revision it ran at, because the review snapshot can no longer tell an execution of the latest run by comparing its digest with the file-level one.

Why a new version rather than additive fields in version 4: the meaning of an execution's `inputDigest` changes from "the repository digest of the run" to "the digest of this execution's set", and every reader that compared it with the file-level digest must change. A version bump makes that explicit. Backward and forward reading:

- Stele reads versions 1 to 4 and reports each execution stale with `evidence-format` (the recipe tag guarantees no match). This is one full rerun after upgrading, the same cost `language-adapter-linkage` accepted for version 4.
- An older Stele reading version 5 compares each execution's digest with its own repository digest, which never matches: it reports stale, never a false fresh.
- `mergeEvidence` of a version 4 file keeps its executions (stale) and writes version 5; sets are written for the executions that ran.

### 8. One staleness function for every surface

A new in-process component computes, for a stored evidence file and the current repository, each execution's current set and, when the digest differs, its reason (Decision 9). `evidenceExecution` takes it instead of one digest string; `ExecutionState` gains an optional `reason`. The JSON report, the link index, the matrix, the human report (`Stale tests` names the reason next to the rerun command), the language server's `EXECUTION_STALE` message and hover, `ReviewExecution` (a `staleReason` beside `freshness`) and the review's `execution-stale` attention item, and the project snapshot, which inherits `ReviewExecution` and the review attention, all read the same result. `scenarioOutcomes`, `mergeEvidence`, and `staleExecutions` compare per execution. The review snapshot digest covers the reason, since it is state the reviewer sees.

Implementation notes: the review composer reuses the freshness the link index judged for the same scope instead of judging again. The language server judges against the files on disk, which are the saved files tests run against, because an input set reaches files its snapshot does not track. The review snapshot's `repository.inputDigest` is a "reviewed" digest: the repository input set plus every file below `openspec/`, so a plan or specification edit still makes a human review decision stale ("any reviewed input change"), although it no longer makes test evidence stale. A file that cannot be read is recorded with the digest `absent` rather than stopping the command, so it stays deterministic and becomes an input change when it is readable again.

`ReviewExecution.freshness` for a run of the evidence file's latest run keeps its current meaning; `runRevision` and the source comparison stay as they are.

### 9. Reason vocabulary

`inputs-changed` (changed, added, removed files), `adapters-changed` (recorded and current identity), `scope-changed` (recorded and current scope, with the current widening reasons), `evidence-format` (the old schema version). Several codes are listed in that order. Machine outputs cap each file list at fifty with a total; human outputs name three files and "N more". The reason is derived only from the recorded set and the current one, so it is deterministic, and it never changes a verdict. Stable codes let the review renderer and the MCP host render reasons without parsing prose.

### 10. Future use for specification links (not implemented)

`spec-links` (#83) merged while this change was implemented. It reports a change to a relied-on requirement as `SPEC_LINK_UPSTREAM_CHANGED` and an `upstream-changed` review attention item of class `pending-decision`, and deliberately makes nothing stale: a relying requirement's evidence proves its own behavior. That matches this change: specifications are not execution inputs, so a link or upstream edit never makes test evidence stale.

If a later change wants an "upstream changed" state that persists until someone acknowledges it, it can reuse this change's shape without making specifications execution inputs: record the content digest of each relied-on requirement when a relying requirement's evidence or review is approved, compare it with today's, and explain the difference with the same reason structure (a code such as `upstream-changed` and the changed requirement IDs instead of files), shown beside `staleReason` in the same surfaces. Keeping the two apart is deliberate: an execution answers "does the code still do this", a link answers "is the specification still consistent", and mixing them is what forced the pilot's rerun after a spec rename.

### 11. Placement and anchors

The input-set component lives in `internal/stele/inputs.go` (graph, closure, widening, digests) and `internal/stele/inputs_config.go` (`inputs` decoding), with tests beside them, following the one-package layout in `AGENTS.md`. `@implements req.execution.7e4755bd8f60` moves from `ComputeInputDigest` to the set digest and staleness functions; the widening, configuration, and reason functions carry their own requirement anchors.

### 12. Archive order and in-flight work

| Requirement | Owner | This change | Needs archived first |
|---|---|---|---|
| execution "Bind evidence to verified inputs" | archived | MODIFIED | none |
| execution (four new requirements) | this change | ADDED | `adoption-feedback` and `ordered-implementation-anchors` also add `execution` requirements; no conflict, but archiving them first keeps the spec order readable |
| language-adapters "Record the language adapters with evidence" | `language-adapter-linkage` (ADDED; the capability is created by `language-adapter-protocol`) | MODIFIED | `language-adapter-protocol`, `language-adapter-linkage` |

`openspec validate` reports, as information, that archive would refuse the `language-adapters` delta until those two are archived; that is the dependency above.

Implementation status of the project snapshot: `project-snapshot` (#76) merged while this change was implemented; the branch merged `main` after it. The project snapshot inherits `ReviewExecution.staleReason` and the review's `execution-stale` attention text, as #76's design planned, and its fixture generator records its scripted runs with `RecordCurrentInputs`. A run a fixture scripts as stale carries a digest no recorded input set has; such an execution is stale with `inputs-changed` and no file list, since its evidence cannot say which input changed.

## Risks / Trade-offs

- [Undetectable inputs: non-literal imports, runtime reads, subprocesses, network] → Anchored implementation seeds, Go `testdata`, `.env` and runner configuration are members; `undeclared-e2e` widens journeys; `inputs` declares the rest; the reference lists the cases. Stele's own configuration declares what its tests read.
- [Every stored outcome goes stale once after the upgrade] → Stated in the changelog and versions reference; `evidence-format` names the cause.
- [Widening is common in alias-heavy projects, so they see little benefit] → The reason names the file and specifier; adding `paths` to the nearest `tsconfig.json`, or declaring the package, scopes them. Correctness first.
- [Evidence files grow] → Sets are deduplicated by digest and the repository set is stored once however many executions widen; each scoped set repeats the content digests of its files. Not yet measured on a pilot-sized suite; if it matters, a shared file table keyed by path and digest can be added in a later schema version.
- [Extra analysis rounds for files outside discovery] → Only reached files are analyzed, once per command, through the existing memo and cache.
- [A test that proves many requirements has a large seed set] → Still bounded by the repository set; no worse than today.
- [Conflicts with `review-host`, `spec-links`, `project-snapshot` in the review composer] → Additive fields only; merge `main` first; the project snapshot inherits the field.

## Migration Plan

No user action is required. After upgrading, `stele verify` reports every stored outcome `stale` with reason `evidence-format`; one `stele test` of each scope writes version 5 evidence. Projects whose tests read fixtures or spawn the product add `inputs` entries. Rollback: an older Stele reads version 5 evidence as stale and rewrites it as version 4 on its next `stele test`.

## Open Questions

- Should protocol version 2 let an adapter report that a file has non-literal dependencies, so Stele can widen those executions automatically? Proposed to `stele-languages`; it does not change this change's rules, only adds a widening reason later.
- Should `stele test` gain `--changed` to run only stale executions? Possible with the recorded sets; left for a follow-up.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Mark changed-input evidence as stale | unit | `scn.execution.a70f24b45cfe.unit` | `internal/stele/verify_test.go`, the existing test | Comparing a recorded set's digest with the current one after a file edit is in-process logic over a temporary project with a stub adapter. |
| Make an edit to a TypeScript module file stale | unit | `scn.execution.bfd33f77fb58.unit` | `internal/stele/files_test.go` | The repository set's extensions and the scoped closure through `.mts`/`.cts` are pure over recorded adapter answers; the risk is a missing extension, which a file list shows. |
| Keep evidence current when only specifications change | unit | `scn.execution.a09ae061d5db.unit` | `internal/stele/inputs_test.go` | Editing files below `openspec/` in a temporary project and recomputing both scopes' digests proves the exclusion in process. |
| Read evidence recorded before scoped inputs | unit | `scn.execution.14299b803987.unit` | `internal/stele/verify_test.go`, beside the schema 3 test | Decoding a version 4 file and its reason is pure. |
| Keep untouched stored outcomes current after a targeted run | unit | `scn.execution.c70fddeb1cbc.unit` | `internal/stele/runner_test.go`, beside the merge tests | The merge and per-execution comparison run in process with the recording runner; no test process is needed. |
| Keep evidence current when an unrelated file changes | unit | `scn.execution.08e266827f32.unit` | `internal/stele/inputs_test.go` | Closure over a stub adapter's dependency answers and a digest comparison are pure. |
| Keep evidence current when an unrelated file changes | e2e | `scn.execution.08e266827f32.e2e` | `tests/cli.test.mts` | A distinct risk: the installed executable with the real TypeScript adapter, the real Node runner, and the evidence file round trip must agree; only running `stele test`, editing, and `stele verify` through the package shows it. |
| Make evidence stale through a transitive import | unit | `scn.execution.de4d375cb67a.unit` | `internal/stele/inputs_test.go` | Transitive closure is graph logic over stub answers. |
| Make evidence stale through a transitive import | integration | `scn.execution.de4d375cb67a.integration` | `tests/languages_builtin_test.go` | A distinct risk: the pinned adapters' real `resolved` answers (JavaScript-to-TypeScript extension mapping, `tsconfig` `paths`, Go package directories) must be what the closure expects; stubs cannot show it. |
| Follow an import cycle | unit | `scn.execution.c2bc906ee03f.unit` | `internal/stele/inputs_test.go` | Component condensation is pure graph logic. |
| Include the files that implement the proven requirement | unit | `scn.execution.2f84d0feaf72.unit` | `internal/stele/inputs_test.go` | Seeds from anchors and their closure are pure over an index and stub answers. |
| Include every file of a Go package | unit | `scn.execution.4c41682d746e.unit` | `internal/stele/inputs_test.go` | Directory expansion runs over a temporary directory with recorded Go answers. |
| Make evidence stale when the run's configuration changes | unit | `scn.execution.6170a6c21543.unit` | `internal/stele/inputs_test.go` | Configuration discovery walks a temporary tree; no runner has to run. |
| Analyze each file once for every input set | unit | `scn.execution.9a00f2ddefa2.unit` | `internal/stele/inputs_test.go` | A recording stub adapter counts requests and files, and a counting file view counts reads, in process. |
| Widen for an import that does not resolve | unit | `scn.execution.0e3a21c69771.unit` | `internal/stele/inputs_test.go` | The external rule and the recorded reason are pure over stub answers and a temporary `package.json`. |
| Treat declared packages and built-in modules as external | unit | `scn.execution.902c9f75194c.unit` | `internal/stele/inputs_test.go` | Manifest and `go.mod` reading and the built-in list are pure. |
| Widen an import of a locally replaced Go module | unit | `scn.execution.9236faff432d.unit` | `internal/stele/inputs_test.go` | Reading `replace` directives from a temporary `go.mod` is pure. |
| Widen end-to-end evidence without declared inputs | unit | `scn.execution.56e12e212987.unit` | `internal/stele/inputs_test.go` | The level comes from the evidence ID; the decision is pure. |
| Make a declared fixture an input | unit | `scn.execution.d72cff03cfa1.unit` | `internal/stele/inputs_config_test.go` | Glob matching of `tests` and `files` over a temporary tree is pure. |
| Scope end-to-end evidence with declared inputs | unit | `scn.execution.0ff37a37b8f5.unit` | `internal/stele/inputs_config_test.go` | Same matching, plus the scope decision; no browser is needed to prove which files are inputs. |
| Reject an invalid inputs entry | unit | `scn.execution.e47c6fd4b1e6.unit` | `internal/stele/inputs_config_test.go`, like the `runners` decoding tests | Strict decoding and the exit code run in process. |
| Name the changed input in the reports | unit | `scn.execution.65d0fc9f2865.unit` | `internal/stele/report_test.go` | Rendering the human and JSON reports and the index from a fixture with a recorded set is pure. |
| Name a changed adapter | unit | `scn.execution.7973cc8fff5b.unit` | `internal/stele/verify_test.go`, beside the adapter staleness test | A stub whose described version changes proves the per-language effect and the reason in process. |
| Carry the reason in the review snapshot | unit | `scn.execution.c6e57ee2839d.unit` | `internal/stele/review_test.go` | Composing the snapshot over a temporary project is in process; the fixture regeneration covers the contract shape. |
| Carry the reason in the project snapshot | unit | `scn.execution.4b89406cc9f8.unit` | `internal/stele/project_test.go` | The project snapshot composes in process from saved state, as its own tests do. |
| Record the adapters that analyzed a run | unit | `scn.languageadapters.1d62c0fc9823.unit` | `internal/stele/runner_test.go`, the existing test | Evidence assembly with injected stubs is pure; only the version number and adapter placement change. |
| Mark evidence stale when an adapter changes | unit | `scn.languageadapters.205f5315b4a0.unit` | `internal/stele/verify_test.go`, the existing test | Same stub; now only the Go executions go stale. |
| Read evidence recorded before language adapters | unit | `scn.languageadapters.68816f943f6e.unit` | `internal/stele/verify_test.go`, the existing test | Decoding a version 3 file is pure. |

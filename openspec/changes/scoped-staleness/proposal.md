## Why

Every stored test outcome is bound to one digest of the whole repository, so any edit anywhere, such as a comment, a guide, or a renamed specification, makes every outcome stale (#55). In the Coloc Housing pilot (1,988 tests, 96 recorded journeys, about 4 hours per full run) this forced two full reruns, once for a JSDoc fix and once for a spec rename. The digest also misses real inputs: `.mts`, `.cts`, and `.cjs` files are not in it, so editing Stele's own tests leaves their evidence "fresh" (#78). The language adapters (protocol version 1, frozen) already report every file's dependencies and the files they read, so Stele can now bind each outcome to the files it can actually reach, and say which file made it stale.

## What Changes

- **An input set per execution.** Each recorded test execution is bound to its own input set instead of the whole repository. The set holds the test file, the files of the `@implements` anchors of the requirements whose scenarios it proves, everything those files reach through the dependencies the language adapters resolve (cycles included), the files of a Go package, the configuration that affects the run (`stele.config.json`, package manifests and lockfiles, `tsconfig`/`jsconfig` files, `go.mod`/`go.sum`/`go.work`, the test runner's configuration files and wrapper scripts, the files the adapters report reading), the files a project declares, and the identity of each adapter that analyzed a member. An execution is stale exactly when the digest of that set, computed from the current repository, differs from the recorded one.
- **Conservative widening.** When the import graph cannot bound what a test reaches, the execution uses the whole-repository input set and records why: an import that resolves to nothing and is not a declared package or part of the language's standard library, a file in a language whose external imports Stele cannot recognize, or end-to-end evidence (which reaches the product through its entry point, not its imports) for which the project declared no inputs.
- **Declared inputs.** A new optional `inputs` list in `stele.config.json` adds files to the executions of matching test files, such as fixtures read at runtime, a Docker stack definition, or the product folders an end-to-end suite drives. Declaring inputs for end-to-end tests is what lets them be scoped.
- **The repository input set, corrected.** It now includes every extension an enabled language adapter handles (fixing `.mts`, `.cts`, and `.cjs`, #78) and no longer includes `openspec/`: a specification or plan edit never changes a test's outcome, and approvals already go stale on their own digest.
- **Explained staleness.** Every place that shows an execution state gives the reason: the JSON and human reports, the link index, the language server, the review snapshot, and the project snapshot. For example "stale: src/cart.ts changed", "stale: stele-go changed", or "stale: recorded before scoped inputs (evidence schema 4)".
- **Evidence schema version 5.** It records every input set once (scope, seed files, member files with content digests, adapters, widening reasons) and each execution's input digest. Evidence of versions 1 to 4 is still read and is stale once. An older Stele that reads version 5 evidence reports it stale, never fresh.
- **BREAKING** (evidence format): readers that compared an execution's `inputDigest` with the file-level `inputDigest` must use the recorded input set instead; all stored evidence becomes stale once after upgrading.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `execution`: "Bind evidence to verified inputs" moves from one repository digest to per-execution input sets and evidence schema version 5. Adds requirements for computing an execution's input set, widening it conservatively, declaring inputs in the configuration, and explaining why evidence is stale.
- `language-adapters`: "Record the language adapters with evidence" (added by the active `language-adapter-linkage` change) names evidence schema version 5 and puts each adapter's identity into the input sets of the executions whose files it analyzed.

## Impact

- **Code:** `internal/stele`: a new input-set component (dependency graph from the adapters' analyses, closure with cycle condensation, widening, configuration inputs, per-command file digest cache), `files.go` (repository input set), `runner.go` (evidence version 5), `index.go`, `matrix.go`, `cli.go` (merge and targeted runs), `report.go` and `runner_reports.go` (reasons), `review_implementation.go`, the project snapshot, and the language server's diagnostics and hover. `stele.config.json` decoding gains `inputs`.
- **Contracts:** additive fields in the JSON report, the link index, `ReviewSnapshotV1` (its fixtures), and `ProjectSnapshotV1`; evidence schema version 5.
- **Docs:** `docs/reference/cli.md` (evidence format, configuration, report), `docs/concepts/verification-evidence.md`, `docs/reference/language-adapters.md` (how Stele uses dependencies), `docs/reference/versions.md`, and the changelog.
- **Dependencies on in-flight work:** implementation builds on `main` after `project-snapshot` (jensvansteen/stele#76) merges. Archive after `language-adapter-protocol` and `language-adapter-linkage`, whose `language-adapters` requirement this change modifies, and after `adoption-feedback` and `ordered-implementation-anchors`, which add requirements to `execution`. The `spec-links` change can later reuse the stale-reason vocabulary for "upstream changed"; this change does not implement it.

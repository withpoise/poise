<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Bind evidence to verified inputs
Verification-ID: req.execution.7e4755bd8f60

Every recorded test execution SHALL carry the digest of its own input set, and verification SHALL treat an execution as stale exactly when the digest of that input set, computed from the current repository, differs from the recorded one. The current input set SHALL be computed from the seed files recorded with the execution, so that a test outside the verified scope is judged the same way. An input set's digest SHALL cover its scope, the path and content of every member file, and the identity of every language adapter it includes, in a canonical order, so that the same repository state always gives the same digest.

Evidence SHALL have schema version `5`. It SHALL record every input set that an execution uses once: its digest, its scope (`scoped` or `repository`), its seed files, its member files with the SHA-256 of each file's content, its adapters, and, for a `repository` scope, why the execution was widened. The file-level `inputDigest` SHALL be the digest of the repository input set.

The repository input set SHALL contain the files below the conventional source folders, the target folders, and the test runners' folders, without test output, whose extension an enabled language adapter handles or is `.json`, `.yaml`, `.yml`, or `.md`, together with the root configuration files, and the identity of every adapter that handles one of them. It SHALL NOT contain files below `openspec/`: a specification or plan edit changes no test outcome, and plan approvals go stale on their own digest.

Stele SHALL read evidence of schema versions `1` to `4` without error and treat each of its executions as stale, naming the schema version as the reason.

#### Scenario: Mark changed-input evidence as stale
Verification-ID: scn.execution.a70f24b45cfe

- **WHEN** a file in the input set of a recorded execution changes after the execution was recorded
- **THEN** the report marks the affected scenarios and the execution stage as `stale`

#### Scenario: Make an edit to a TypeScript module file stale
Verification-ID: scn.execution.bfd33f77fb58

- **WHEN** a passing test in `tests/cart.test.mts` imports `src/cart.mts`, which imports `src/money.cts`, and after `stele test` only `src/money.cts` changes
- **THEN** `stele verify` reports the test's scenario as `stale`, and a widened execution in the same project is `stale` too, because the repository input set now contains `.mts`, `.cts`, and `.cjs` files

#### Scenario: Keep evidence current when only specifications change
Verification-ID: scn.execution.a09ae061d5db

- **WHEN** after `stele test` a delta specification and a linkage plan below `openspec/` change, and nothing else does
- **THEN** `stele verify` reports no execution as `stale`, including executions that use the repository input set

#### Scenario: Read evidence recorded before scoped inputs
Verification-ID: scn.execution.14299b803987

- **WHEN** the evidence file has schema version `4` and every file is unchanged since it was written
- **THEN** `stele verify` reads it without error and reports each of its executions as `stale`, with the reason that it was recorded before scoped inputs in evidence schema version `4`

#### Scenario: Keep untouched stored outcomes current after a targeted run
Verification-ID: scn.execution.c70fddeb1cbc

- **WHEN** evidence holds passing executions of test A, which imports `src/a.ts`, and test B, which imports `src/b.ts`, then `src/a.ts` changes and `stele test` runs only test A
- **THEN** the merged evidence keeps test B's execution, and `stele verify` reports both scenarios as passed and none as `stale`

## ADDED Requirements

### Requirement: Scope each execution's inputs to the files it can reach
Verification-ID: req.execution.78443a75f55a

When an execution is recorded, its seed files SHALL be its test file and the files of every `@implements` anchor of the requirements whose scenarios it proves. Unless the execution is widened, its input set SHALL have scope `scoped` and SHALL contain:

1. the seed files and every file they reach, transitively, through the dependencies that the language adapters report with a resolved repository path, whatever their kind (`static`, `dynamic`, or `type`); a dependency cycle SHALL be followed until no new file is reached;
2. for a resolved directory: the files of the directory when it is a Go package, together with the files of its subdirectories that are not Go packages themselves (such as `testdata` or embedded assets); and every file below it, without `.git`, `dist`, and `node_modules`, otherwise;
3. for every Go file in the set, every file of its own directory, as for a Go package;
4. the configuration that affects the run: `stele.config.json`; every `package.json`, `package-lock.json`, `npm-shrinkwrap.json`, `pnpm-lock.yaml`, `pnpm-workspace.yaml`, `yarn.lock`, `bun.lock`, and `bun.lockb` in the directory of a member file or any directory above it up to the root; every `tsconfig*.json` and `jsconfig*.json` in those directories when the set contains a TypeScript or JavaScript file; `go.mod`, `go.sum`, `go.work`, `go.work.sum`, and `vendor/modules.txt` when the set contains a Go file; the configuration files of the test runner that runs the test, as the documentation lists them per runner, in the runner's working directory and the root; every element of a configured runner's command that names a regular file inside the root; and every file an adapter reported as an input of an analysis that produced a member file;
5. the files that a matching `inputs` entry of the configuration declares;

and the identity of every language adapter that analyzed one of its files. A dependency whose resolved path does not exist, or that no adapter handles, SHALL be a member without further dependencies. Stele SHALL analyze a reached file that the anchor discovery did not include, only to read its dependencies; such a file SHALL NOT contribute anchors. Stele SHALL analyze each file at most once per command and read each file's content at most once per command, whatever the number of executions.

#### Scenario: Keep evidence current when an unrelated file changes
Verification-ID: scn.execution.08e266827f32

- **WHEN** a unit test imports `src/cart.ts`, `stele test` records it as passed, and then `src/orders.ts`, which nothing in its input set reaches, and `docs/guide.md` change
- **THEN** `stele verify` reports the test's scenario as passed and the execution stage as `passed`

#### Scenario: Make evidence stale through a transitive import
Verification-ID: scn.execution.de4d375cb67a

- **WHEN** a unit test imports `src/cart.ts`, which imports `src/money.ts`, and after `stele test` only `src/money.ts` changes
- **THEN** `stele verify` reports the scenario as `stale`

#### Scenario: Follow an import cycle
Verification-ID: scn.execution.c2bc906ee03f

- **WHEN** a unit test imports `src/a.ts`, and `src/a.ts` and `src/b.ts` import each other
- **THEN** `stele test` records an input set that contains both files once, and a later change to `src/b.ts` makes the execution `stale`

#### Scenario: Include the files that implement the proven requirement
Verification-ID: scn.execution.2f84d0feaf72

- **WHEN** an integration test reaches `src/server/handler.ts` only over HTTP, and `src/server/handler.ts` carries the `@implements` anchor of the requirement whose scenario the test proves
- **THEN** a change to `src/server/handler.ts`, or to a file it imports, makes the execution `stale`

#### Scenario: Include every file of a Go package
Verification-ID: scn.execution.4c41682d746e

- **WHEN** a Go test in `cart/cart_test.go` passed, and afterwards a new file `cart/discount.go` is added, or `cart/testdata/prices.json` changes
- **THEN** `stele verify` reports the execution as `stale` in both cases

#### Scenario: Make evidence stale when the run's configuration changes
Verification-ID: scn.execution.6170a6c21543

- **WHEN** after `stele test` of a TypeScript unit test, only `package-lock.json`, or only the `vitest.config.ts` of the runner that ran it, or only `stele.config.json` changes
- **THEN** `stele verify` reports the execution as `stale` in each case

#### Scenario: Analyze each file once for every input set
Verification-ID: scn.execution.9a00f2ddefa2

- **WHEN** `stele verify` computes the input sets of twenty executions whose tests import the same modules, one of which lies outside the folders that anchor discovery scans
- **THEN** each file is sent to its adapter once, the file outside discovery contributes no anchor, and every input set contains the shared modules

### Requirement: Widen an execution the import graph cannot bound
Verification-ID: req.execution.d85821ab7d86

An execution SHALL use the repository input set, with scope `repository`, and SHALL record each reason it was widened, when:

- a file of its scoped input set has a dependency that resolves to no repository path and is not external. A dependency is external only when its file's language and specifier are one of: TypeScript or JavaScript with a `node:` specifier or the name of a Node.js built-in module; TypeScript or JavaScript whose package name (`name` or `@scope/name`) is listed in the `dependencies`, `devDependencies`, `peerDependencies`, or `optionalDependencies` of a `package.json` in the file's directory or a directory above it up to the root; Go with an import path whose first element has no `.` (the standard library); or Go with an import path inside a module that the root `go.mod` requires and that no `replace` directive to a local path and no `go.work` file redirects. A dependency of any other language that resolves to no repository path is never external;
- a file of its scoped input set could not be analyzed;
- its evidence is `e2e`, or has no level, and no `inputs` entry of the configuration matches its test file, because such a test reaches the product through its entry point rather than its imports.

A widening reason SHALL name its code (`unresolved-dependency`, `unanalyzed-file`, or `undeclared-e2e`) and, where it has them, the file, line, and specifier.

#### Scenario: Widen for an import that does not resolve
Verification-ID: scn.execution.0e3a21c69771

- **WHEN** a unit test imports `@/lib/format`, the adapter resolves it to nothing, and no `package.json` declares a package named `@/lib`
- **THEN** `stele test` records the execution with scope `repository` and a reason `unresolved-dependency` naming the test file, the line, and `@/lib/format`, and a later change to any file of the repository input set makes it `stale`

#### Scenario: Treat declared packages and built-in modules as external
Verification-ID: scn.execution.902c9f75194c

- **WHEN** a unit test imports `zod`, which the root `package.json` lists in `dependencies`, `node:fs`, and a Go test imports `strings` and a module the root `go.mod` requires
- **THEN** both executions keep scope `scoped`, and their input sets contain `package.json` and `package-lock.json`, and `go.mod` and `go.sum` respectively

#### Scenario: Widen an import of a locally replaced Go module
Verification-ID: scn.execution.9236faff432d

- **WHEN** a Go test imports `example.com/shared`, and the root `go.mod` requires it and replaces it with `../shared`
- **THEN** the execution is recorded with scope `repository` and a reason `unresolved-dependency` naming the import path

#### Scenario: Widen end-to-end evidence without declared inputs
Verification-ID: scn.execution.56e12e212987

- **WHEN** a Playwright test anchored with `e2e` evidence runs, and no `inputs` entry matches its file
- **THEN** its execution is recorded with scope `repository` and a reason `undeclared-e2e`, and a change to any file of the repository input set makes it `stale`

### Requirement: Declare inputs Stele cannot infer
Verification-ID: req.execution.02b27ce8df3a

`stele.config.json` MAY contain `inputs`, a list of entries, each an object with `tests`, a non-empty list of globs that select test files, and `files`, a non-empty list of globs that select repository files. Globs SHALL be relative to the root and use the glob syntax of `runners` `match`. For every execution whose test file a `tests` glob matches, the existing files that the entry's `files` globs match SHALL be members of its input set, and a matching entry SHALL let `e2e` evidence and evidence without a level keep scope `scoped`. Stele SHALL decode `inputs` strictly: an unknown field, a missing or empty list, a glob that is absolute or leaves the root, or a value of the wrong type SHALL stop the command with exit code `2` and a message that names the entry.

#### Scenario: Make a declared fixture an input
Verification-ID: scn.execution.d72cff03cfa1

- **WHEN** an `inputs` entry matches `tests/**/*.test.ts` and declares `fixtures/**`, and after `stele test` only `fixtures/cart.json`, which no test imports, changes
- **THEN** `stele verify` reports the executions of the matching tests as `stale` and those of other tests as current

#### Scenario: Scope end-to-end evidence with declared inputs
Verification-ID: scn.execution.0ff37a37b8f5

- **WHEN** an `inputs` entry matches `e2e/**` and declares `apps/web/**` and `docker-compose.yml`, and after `stele test` of an `e2e` test in `e2e/` only `apps/api/server.ts` changes
- **THEN** the execution has scope `scoped` and stays current, and a later change to `apps/web/src/App.tsx` makes it `stale`

#### Scenario: Reject an invalid inputs entry
Verification-ID: scn.execution.e47c6fd4b1e6

- **WHEN** `stele.config.json` has an `inputs` entry with an empty `files` list, or a `files` glob `../shared/**`
- **THEN** `stele verify` exits with code `2`, and the message names the entry and the problem

### Requirement: Explain why evidence is stale
Verification-ID: req.execution.1940e05730f9

Wherever Stele shows a stale execution state, it SHALL also give the reason, derived only from the recorded input set and the current one: the JSON report and the human report, the link index, the language server's diagnostic and hover, the review snapshot, and the project snapshot. A reason SHALL have a code and its details:

- `inputs-changed`: the member files whose content changed, the files that entered the set, and the files that left it, each list sorted by path;
- `adapters-changed`: each adapter whose name, version, or artifact digest differs, with the recorded and the current identity;
- `scope-changed`: the recorded and the current scope, with the current widening reasons;
- `evidence-format`: the schema version of evidence recorded before scoped inputs.

When several codes apply, all of them SHALL be given in the order above. Machine-readable outputs SHALL list at most fifty files per list and report each list's total. The human report and the language server SHALL name at most three files, then the number of others, such as `stale: src/money.ts changed` or `stale: src/a.ts, src/b.ts, src/c.ts and 4 more inputs changed`. The reason SHALL never change an execution, linkage, or overall verdict.

#### Scenario: Name the changed input in the reports
Verification-ID: scn.execution.65d0fc9f2865

- **WHEN** after `stele test` only `src/money.ts`, which the input set of a passing test reaches, changes
- **THEN** the human report lists the test under the stale tests with `stale: src/money.ts changed`, and the JSON report and the link index give the evidence's execution state `stale` with reason `inputs-changed` and `src/money.ts` among the changed files

#### Scenario: Name a changed adapter
Verification-ID: scn.execution.7973cc8fff5b

- **WHEN** evidence was recorded while `languages` replaced `stele-go` with a command that describes version `0.1.0`, and the command now describes version `0.2.0` while every file is unchanged
- **THEN** the Go executions are `stale` with reason `adapters-changed` naming `stele-go` `0.1.0` and `0.2.0`, and the TypeScript executions stay current

#### Scenario: Carry the reason in the review snapshot
Verification-ID: scn.execution.c6e57ee2839d

- **WHEN** an implementation-phase review snapshot is composed for a scenario whose unit evidence is stale because `src/money.ts` changed
- **THEN** the evidence's execution has freshness `stale` and the reason `inputs-changed` with `src/money.ts`, and the snapshot digest changes when the reason changes

#### Scenario: Carry the reason in the project snapshot
Verification-ID: scn.execution.4b89406cc9f8

- **WHEN** a project snapshot is composed for a current specification whose end-to-end evidence was widened and is stale because `src/config.json` changed
- **THEN** the evidence entry's freshness is `stale` with reason `inputs-changed` naming `src/config.json`, and the attention item for the stale evidence gives the same reason

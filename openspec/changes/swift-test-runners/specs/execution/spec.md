<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Widen an execution the import graph cannot bound
Verification-ID: req.execution.d85821ab7d86

An execution SHALL use the repository input set, with scope `repository`, and SHALL record each reason it was widened, when:

- a file of its scoped input set has a dependency that resolves to no repository path and is not external. A dependency is external only when its file's language and specifier are one of: TypeScript or JavaScript with a `node:` specifier or the name of a Node.js built-in module; TypeScript or JavaScript whose package name (`name` or `@scope/name`) is listed in the `dependencies`, `devDependencies`, `peerDependencies`, or `optionalDependencies` of a `package.json` in the file's directory or a directory above it up to the root; Go with an import path whose first element has no `.` (the standard library); or Go with an import path inside a module that the root `go.mod` requires and that no `replace` directive to a local path and no `go.work` file redirects; Swift with a module name whose first `.`-separated element is one of the Apple SDK and Swift toolchain modules that Stele's documentation lists, such as `Foundation`, `SwiftUI`, `AppKit`, `UIKit`, `Combine`, `Observation`, `XCTest`, and `Testing`, or starts with `_`; or Swift with a module name that a product dependency names, as `.product(name: "<module>"` in the nearest `Package.swift` from the file's directory up to the root, or as `productName = <module>;` in the `project.pbxproj` of an Xcode project whose folder holds the file. The manifest or project file that makes a dependency external, and the `Package.resolved` beside it, SHALL be inputs of the execution. A dependency of any other language that resolves to no repository path is never external;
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

#### Scenario: Treat Apple modules and package products as external
Verification-ID: scn.execution.3d5efd37741c

- **WHEN** a Swift unit test of a package imports `Foundation`, `Testing`, `_Concurrency`, and `Algorithms`, which the package's `Package.swift` names as `.product(name: "Algorithms", package: "swift-algorithms")`, a test of an Xcode app imports `SwiftUI` and `Charts` and a product its `project.pbxproj` names, and another Swift test imports `Telemetry`, which nothing names
- **THEN** the package's and the app's executions keep scope `scoped`, the first input set contains `Package.swift` and `Package.resolved` and the second the app's `project.pbxproj`, and the third execution has scope `repository` with an `unresolved-dependency` reason naming `Telemetry`

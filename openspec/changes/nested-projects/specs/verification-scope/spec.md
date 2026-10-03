<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Keep nested Stele projects out of a project
Verification-ID: req.verificationscope.aea4dec07fe8

A folder below the project root that directly holds a file named `stele.config.json` SHALL be a nested Stele project, whatever that file contains. Stele SHALL skip a nested project, with every file and folder below it, wherever it walks the project's folders: anchor discovery in the conventional folders, the target folders, the test runner folders, and the Xcode project folders; the repository input set; the folders, including the subfolders of a Go package, that a scoped input set expands; and the language server's snapshot of the project. A nested project's anchors SHALL therefore never be recorded, reported, indexed, or selected for a test run by the project around it. Stele SHALL NOT skip a file that is named explicitly: a file that the `files` globs of a matching `inputs` entry select, and a file that a language adapter resolves as a dependency, SHALL stay in the scoped input set. Discovery of specifications and plans under `openspec/` SHALL be unchanged.

A target `paths` pattern or a test runner `match` pattern whose folder before its first wildcard segment is a nested project, or lies inside one, SHALL still be skipped, and every verification SHALL report it as a `CONFIG_PATH_NESTED_PROJECT` warning with `stele.config.json` and the line of the pattern, naming the pattern, its target or runner entry, and the nested project's folder. A pattern whose folder only contains a nested project further down SHALL report nothing. The language server SHALL update its snapshot when a `stele.config.json` below the root is created or deleted. A project without a nested `stele.config.json` SHALL produce the same anchors, input sets, digests, reports, and index as before.

#### Scenario: Leave a nested project's anchors and files out
Verification-ID: scn.verificationscope.afa6f3353529

- **WHEN** a project has `src/cart.ts` with `@implements` and `tests/cart.test.mts` with `@verifies` for identities its own specifications declare, a target `web` with `paths: ["web/**"]` and `web/app.ts` with an `@implements` anchor, and two nested projects, `tests/fixtures/inner/` and `web/demo/`, each with its own `stele.config.json` and source and test files whose anchors name identities that only the nested projects declare
- **THEN** the scanner records the anchors of `src/cart.ts`, `tests/cart.test.mts`, and `web/app.ts` and none from the nested projects, verification reports no `ANCHOR_DANGLING` and no diagnostic for the nested identities, the repository input set contains no file of the nested projects, and editing a file of a nested project changes neither the anchors nor the repository input digest

#### Scenario: Keep a nested project's files that an inputs entry names
Verification-ID: scn.verificationscope.4a51e562223a

- **WHEN** an `inputs` entry selects `tests/cart.test.mts` with its `tests` globs and declares `files: ["tests/fixtures/**"]`, and `tests/fixtures/inner/` is a nested project
- **THEN** the scoped input set of the execution of `tests/cart.test.mts` contains the files of `tests/fixtures/inner/`, and editing one of them changes that input set's digest

#### Scenario: Warn about a configured path inside a nested project
Verification-ID: scn.verificationscope.bed0e439ba96

- **WHEN** target `web` has `paths: ["web/**"]`, target `demo` has `paths: ["web/demo/src/**"]`, a runner entry has `match: ["tests/fixtures/inner/**/*.test.mts"]`, and `web/demo/` and `tests/fixtures/inner/` are nested projects
- **THEN** verification reports one `CONFIG_PATH_NESTED_PROJECT` warning for `web/demo/src/**` naming target `demo` and `web/demo`, and one for the runner pattern naming `tests/fixtures/inner`, each with `stele.config.json` and the pattern's line, reports nothing for `web/**`, scans no file below either nested project, and does not fail for these warnings

#### Scenario: Follow a nested project that appears and disappears in the editor
Verification-ID: scn.verificationscope.bbe4fc72b474

- **WHEN** the language server indexes a project whose `src/legacy/` folder holds anchors and whose `tests/fixtures/inner/` is a nested project, and then a `stele.config.json` is created in `src/legacy/` and later deleted, each followed by a file change notification
- **THEN** the index never lists the anchors of `tests/fixtures/inner/`, no longer lists the anchors of `src/legacy/` after the file is created, and lists them again after it is deleted

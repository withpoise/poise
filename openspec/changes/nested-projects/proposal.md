## Why

A repository can hold a whole Stele project as test data: an editor extension's tests start Stele in a tiny fixture project with its own `stele.config.json`, `openspec/`, and anchors such as `@implements req.fixture.111111111111`. Today the outer project scans that fixture like its own code. Its anchors name identities that no outer specification declares, so the outer project reports them as dangling, and the only workaround, copying the fixture's specification into the outer `openspec/specs/`, adds a phantom `fixture` capability without a plan that fails `stele verify --specs` with `PLAN_CODE_MISSING` and `PLAN_TEST_MISSING`. A monorepo of several Stele projects under one root has the same problem.

A folder with its own `stele.config.json` is another project. Stele should treat it like `node_modules` or `.build`: not part of the project around it.

## What Changes

- **A nested project is skipped.** A folder below the project root that directly holds a `stele.config.json` is a nested Stele project. Anchor discovery (the conventional folders, target paths, test runner folders, and Xcode project folders), the repository input set, the folder expansion of a scoped input set, Swift package discovery for runners, and the language server's file snapshot skip it with everything below it, as they skip `.git`, `node_modules`, and `.build`.
- **Explicit references still reach it.** A file that an `inputs` entry's `files` globs select, and a dependency that a language adapter resolves to a file in it, stay inputs, so a test that reads a fixture project still goes stale when the fixture changes.
- **A configured path inside a nested project is reported.** A target `paths` pattern or a runner `match` pattern whose folder before its first wildcard lies in a nested project can never contribute a file. Stele still skips it and reports a `CONFIG_PATH_NESTED_PROJECT` warning naming the pattern, where it is configured, and the nested project.
- The language server keeps its snapshot current when a `stele.config.json` appears in or disappears from a folder.
- A project without nested `stele.config.json` files produces the same anchors, input digests, reports, and index as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `verification-scope`: a new requirement keeps nested Stele projects out of a project's scans and reports configured paths that lie inside one.

## Impact

- **Go core (`internal/stele`):** `files.go` (the walk and folder listings skip nested projects), `inputs.go` (folder expansion and the repository tree, while declared `files` globs keep matching the whole tree), `anchors.go`, `targets.go`, `testrunners.go`, and `swiftrunner_config.go` (configured roots inside a nested project), `lsp_workspace.go` (snapshot and change events), `diagnostics.go` and the verification pipeline (the new warning). No new dependency.
- **Documentation:** the anchor discovery and repository input set sections of `docs/reference/language-adapters.md` and `docs/reference/cli.md`, the diagnostic table in `docs/reference/cli.md`, the targets guide, and `CHANGELOG.md`.
- **Projects:** a repository that worked around the problem by declaring a nested project's identities in its own specifications can delete that copy. A project that deliberately scanned anchors inside a folder with its own `stele.config.json` loses them; that folder is verified as its own project.

## Sources

- Source: request 2026-10-03 nested-projects — Jens's request: skip any folder below the root with its own `stele.config.json` for anchors, inputs, digests, the language server, and test discovery; decide whether a target path into a nested project still counts.
- Source: stele-ui apps/vscode/test/fixtures/project — the extension's fixture project with its own `stele.config.json` and `req.fixture.111111111111` / `scn.fixture.222222222222.unit` anchors, and the outer `openspec/specs/fixture/spec.md` workaround.

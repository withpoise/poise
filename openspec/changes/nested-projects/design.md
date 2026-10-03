## Context

See proposal.md for the problem. The current state that shapes the approach:

- **Every project walk goes through two primitives.** `walkFiles` (`files.go`) walks a folder and skips the folders `ignoredScanDirectory` names (`.git`, `dist`, `node_modules`, `.build`, `.swiftpm`, `DerivedData`, and Xcode bundles). `repoFiles` is the read path: `diskFiles` and `rootedDiskFiles` (the MCP review) walk the disk with `walkFiles`, and `lspView` lists the language server's snapshot, which `scanLSPFiles` fills with `walkFiles` and `lspFiles.update` keeps current per change notification, filtered by `trackedPath`.
- **Anchor discovery** (`discoverAnchorFiles`, `anchors.go`) walks the conventional folders, the Xcode project folders (`xcodeProjectFolders`, which lists the root's direct subfolders with `children`), the target scan roots (`projectTargets.scanRoots`, the literal folder of each `paths` pattern), and the runner scan roots (`testRunners.scanRoots`, the literal folder of each `match` pattern, walked by `runnerFolderFiles`).
- **Inputs** (`inputs.go`) expand a resolved folder with `tree` or a Go package with `packageFiles`, both over `listing`, which skip `ignoredScanDirectory` by name. `allFiles` is `tree(".")`, and `scopedSet` matches the declared `inputs` `files` globs against it. `inputFiles` (`files.go`) builds the repository input set from the same roots as anchor discovery.
- **Other walks are not project scans.** Specification and plan discovery walk `openspec/`; the conformance runners walk `fixtures/*/` case folders; artifact storage walks `.stele/`. Several of this repository's own fixtures (`fixtures/project-snapshot/v1/projects/*`, `fixtures/review-snapshot/v1/projects/*`, `fixtures/test-runner/v1/project`) are Stele projects with their own `stele.config.json`, and this repository's `inputs` entries name them with `fixtures/**`.
- The skip by name is a property of a folder name alone; a nested project is a property of a folder's contents, so the check needs a file lookup, which every `repoFiles` implementation already offers (`isFile`).

## Goals / Non-Goals

**Goals:**

- A folder with its own `stele.config.json` contributes nothing to the anchors, the repository input set, the expanded folders of a scoped input set, or the language server's snapshot of the project around it.
- Tests that read a nested project as data keep going stale when it changes, through `inputs`.
- A configuration that points only into a nested project is visible, not silently empty.

**Non-Goals:**

- Verifying the nested project from the outer one, or aggregating several projects in one report. A nested project is verified by running Stele with its folder as the root, as today.
- Changing `openspec/` discovery. A `stele.config.json` below `openspec/` is not expected, and specification discovery has its own rules (only `spec.md` files are specifications).
- Detecting nested projects by any other marker, such as an `openspec/` folder without a configuration. `stele.config.json` is what makes a folder a Stele project root for every command, so it is the one marker.

## Decisions

### D1. A nested project is a folder that directly holds `stele.config.json`

The check is the presence of the file, not its validity, so a broken nested configuration never leaks the nested project's anchors into the outer one, and the outer project never reads or reports the nested file. The project root itself is never nested: the rule applies to folders strictly below the root, so every command run at the root behaves as before, and the same folder is the root when Stele runs inside it.

- *Alternative: a configuration flag (`"exclude": [...]`).* Every repository with a fixture project would need it, and forgetting it reproduces the bug; the marker already says what the folder is.
- *Alternative: skip only folders named `fixtures`.* Arbitrary, and wrong for a monorepo of projects.

### D2. The project walks skip it; the other walks do not

The skip joins the project walks only: `walkFiles` used through `repoFiles.walk` for anchors, inputs, runner folders, and the MCP review read path; `scanLSPFiles` and `lspFiles.update`; `xcodeProjectFolders`; and `tree` and `packageFiles` in `inputs.go`. A walk takes the project root it scans within, so a folder below the root that holds `stele.config.json` is skipped with everything below it, and a walk that starts at a nested project (a target or runner root inside one) yields nothing. The walks of `openspec/`, of conformance case folders, and of artifact storage keep today's behavior, because their fixtures are case data and not part of a project scan.

The lookup is one `isFile` per visited folder, on the same `repoFiles` the scan reads, so the language server sees its own snapshot and the MCP review stays inside its rooted path. Folders already skipped by name are never looked into.

### D3. Explicitly named files are not skipped

`allFiles`, against which `scopedSet` matches the declared `inputs` `files` globs, keeps walking into nested projects (still without the folders skipped by name), and a dependency that a language adapter resolves to a file in a nested project stays a member, because both name the file deliberately. This keeps this repository's `inputs` entry for `fixtures/**`, whose fixture projects tests read, and lets a repository like stele-ui declare its editor fixture as an input of the extension tests. The repository input set and the folder expansion of a resolved directory are implicit, so they skip nested projects: a nested project's own runs, reports, and `.stele/` files never make the outer evidence stale.

- *Alternative: keep nested projects in every digest and skip them only for anchors.* Safe for staleness, but a nested project's generated `.json` and `.md` output would churn the outer repository digest on every nested run, and the request was to skip them everywhere a scan walks.
- *Alternative: skip them in declared inputs too.* Breaks this repository's own `fixtures/**` declaration silently; an explicit glob is the user's way to say the files matter.

### D4. A configured path inside a nested project: skipped, with a warning

A target `paths` pattern or runner `match` pattern whose literal folder (the part before its first wildcard segment, as `scanRoots` already computes it) is a nested project or lies inside one is still skipped, so the rule has no exception that would let the outer project read a nested project's anchors. Because such a pattern can never contribute a file, every verification reports `CONFIG_PATH_NESTED_PROJECT`, severity `warning`, in the linkage stage: on `stele.config.json` at the line of the pattern's string (its first occurrence in the file, so the position is deterministic), naming the pattern, the target name or the runner entry (`runners[<index>]`), and the nested project's folder, with the fix "run Stele in that folder, or remove the pattern". It is a warning, not a configuration error with exit code `2`, because the configuration is well formed and the nested project is a property of the file tree, which can change under a valid configuration; the consequences (such as `LINK_TARGET_IMPLEMENTATION_MISSING` for a target that now has no files) keep their own severity. A pattern like `apps/vscode/**`, whose folder contains a nested project further down, is the expected case and reports nothing.

- *Alternative: let an explicit target path override the skip.* It would make the stele-ui configuration (`apps/vscode/**`) ambiguous: the target path reaches the fixture, so the bug would remain unless the user wrote a narrower glob.
- *Alternative: an error.* Would break verification of a project whenever someone adds a `stele.config.json` below a configured path, for something that only removes files from the scan.

### D5. The language server follows `stele.config.json` changes

`scanLSPFiles` skips nested projects while it walks, like every project walk. `trackedPath` also rejects a path that lies below a folder holding `stele.config.json`, checked on disk from the snapshot's root, so a change notification for a file inside a nested project never adds it. A notification for a `stele.config.json` below the root is handled for its folder: when the file now exists, every snapshot entry below that folder is dropped; when it no longer exists, the folder is walked again. The index is recomputed from the snapshot as for any other change, so anchors disappear and reappear without a restart.

### D6. Tests over invented temporary projects

Every scenario is proven in process at the unit level: temporary projects built by the tests with the stub language adapter the existing anchor and input tests use, `diskFiles` for scans and digests, the verification pipeline for the warning, and the in-process language server harness with change notifications for the editor scenario. No external tool is involved, so a higher level would add nothing. The fixtures are invented (`cart`, `inner`, `demo`, `legacy`); nothing is copied from another repository.

## Risks / Trade-offs

- [A project scanned anchors inside a folder with its own `stele.config.json` on purpose] → It loses them, which is the intended behavior; the changelog says so and the warning names any configured path that pointed there.
- [One extra file lookup per visited folder] → A `stat` per folder on scans that already read every file; the language server answers from its snapshot.
- [A nested project's files reached only implicitly no longer make outer evidence stale] → Declare them in `inputs`, as the documentation will show; tests that read files at runtime already need that declaration.

## Migration Plan

Additive for projects without nested `stele.config.json` files. A repository that copied a nested project's specification into its own `openspec/specs/` to silence dangling anchors can delete that copy after upgrading, and should declare the nested project in `inputs` when its tests read it.

## Open Questions

None.

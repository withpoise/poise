## Context

Anchors come from `scanAnchors` (`internal/stele/anchors.go`). It discovers files in the conventional folders and the target and runner folders (`discoverAnchorFiles`), then runs one of two scanners on each file: a line-based TypeScript lexer (`anchors.go`, with `title_paths.go` for Vitest, Jest, and Playwright title paths) or `go/parser` (`goanchors.go`). Both find anchors with one grammar (`parseBehavioralAnchors` for `@implements` and `@verifies`, `uiAnchors` for `@presents` and `@captures`), bind them to a declaration line, and return `Anchor` values. `verify`, `test`, `index`, the language server (through `repoFiles` and the per-file `anchorCache`), and UI verification all read these anchors. The input digest (`computeInputDigest` in `files.go`) hashes the files under fixed roots, and evidence (`types.go` `Evidence`, schema version 3) carries the digest per execution.

The `language-adapter-protocol` change added the protocol v1 types, the strict validator, the output digest (`language_protocol.go`), the conformance runner (`language_conformance.go`), and canonical cases under `fixtures/language-adapter/v1/`. It explicitly left the scanners in place. `stele-languages` has `stele-typescript` (esbuild-bundled `.cjs`, TypeScript parser, Node.js 24 or newer) and `stele-go` (standard library only, also exposing `adapter.Answer(input []byte) ([]byte, int)`). Both pass the canonical cases. The review renderer already shows how core pins a private `stele-ui` release (`internal/stele/review-ui.pin.json`, `scripts/review-ui-release.mts`, `scripts/build-go.mts`, `review_renderer_embedded.go`), but it is optional and embedded only under a build tag.

See `proposal.md` for the motivation.

## Goals / Non-Goals

**Goals:**

- Core contains no language scanner. Every anchor comes from a protocol v1 response that core validates strictly.
- The shipped product keeps working without configuration: the TypeScript, JavaScript, and Go adapters are part of every executable, pinned and verified like the renderer.
- A project can add, replace, narrow, or disable adapters with the same strict configuration style as `runners` and `ui`.
- Linkage records its provenance: which adapter produced it is part of the evidence and of staleness.
- Core's own anchors, and those of the examples, keep resolving, and every difference is known before the switch.

**Non-Goals:**

- The `stele-languages` release workflow. That is a separate change in that repository, and this change depends on its first release.
- Running JavaScript test files. Runner extension support is unchanged, so a JavaScript test anchor fails with `unsupported-test-extension` until a follow-up adds it.
- Using dependency facts (`dependencies`, `inputs`) for scoped staleness (#55) or declaration inventories for coverage (#62). Core requests and validates them but does not use them yet.
- A long-running adapter mode, subtests, or a Windows build.
- Listing configured adapters with a new command. Evidence and `stele language conformance` show identities.

## Decisions

### 1. Deliver the adapters as one pinned private release, embedded in every build

`jensvansteen/stele-languages` publishes a GitHub release with the tag `languages-v<version>` and the asset `stele-languages-<version>.tgz`, with `stele-languages-<version>.tgz.sha256` beside it. Core commits `internal/stele/languages.pin.json`, modeled on `review-ui.pin.json`: repository, tag, asset name, asset SHA-256, and the full manifest. The pin is the authority. The `.sha256` file is only compared with it, as a check that the right asset was fetched.

**What the `stele-languages` release must contain** (this is the dependency; implementation starts only after the first such release exists):

- A private release with tag `languages-v<version>` in `jensvansteen/stele-languages`, readable with the token CI already uses (`STELE_RELEASE_TOKEN`) or with `gh` authentication.
- The asset `stele-languages-<version>.tgz`, with `stele-languages-<version>.tgz.sha256` beside it.
- A gzip tarball whose members are all regular files under `package/`, with no links, no `..`, and no duplicates:
  - `package/LICENSE`;
  - `package/manifest.json`;
  - `package/go/LICENSE.golang`;
  - `package/go/stele-language-go-darwin-amd64`, `-darwin-arm64`, `-linux-amd64`, and `-linux-arm64`: static binaries;
  - `package/typescript/stele-language-typescript.cjs`, the single bundled TypeScript adapter;
  - `package/typescript/stele-language-typescript.cjs.LEGAL.txt`.
- `manifest.json` has:
  - `schemaVersion: 1` and `package: "@stele/languages"`;
  - `version`, and `buildRevision`, the 40-hex commit;
  - `protocolVersions: [1]`;
  - `conformedTo`: the `stele-spec` version whose canonical cases the adapters passed;
  - `adapters`, an array of entries named `stele-go` and `stele-typescript`.
- Each adapter entry has:
  - `name` and `version`;
  - `languages`, exactly as its describe response reports them, each language with its extensions;
  - `runtime: {"node": ">=24"}`, for the TypeScript adapter only;
  - `files`, each with `path`, `sha256`, `platform` (`darwin-arm64`, `darwin-amd64`, `linux-arm64`, `linux-amd64`, or `any`), and `executable`.
- The release workflow must run `stele language conformance` for each adapter against the Stele named in `conformedTo`, on every platform binary it can run. It must also check that each adapter's describe output equals its manifest entry, and that its output is byte-deterministic. File names inside the tarball are free; core reads them from the manifest.

**Selection by manifest, never by file name.** For each adapter and each target platform, core selects the one file with `executable: true` whose `platform` is that target or `any`. That is `stele-go`'s binary for the target, and `stele-typescript`'s `.cjs` with platform `any`. Pin validation fails when an adapter has no such file, or more than one, for any of the four targets. The adapter's other files, the license and legal notices, are selected the same way (`executable: false`, same platform or `any`) and travel with it. Core never derives a path from a file name or a directory layout. It stages every selected file under its SHA-256, and the embedded manifest maps adapters to those digests.

**Build.** A new `scripts/languages-release.mts` reads and validates the pin. It downloads the asset once with `gh release download` into the gitignored `.cache/stele-languages/<assetSha256>/`, using `GH_TOKEN` or `STELE_RELEASE_TOKEN` when set and `gh`'s own login otherwise. It verifies the asset SHA-256 against the pin (and the `.sha256` file against the pin), member safety, manifest equality with the pin, that the tarball holds exactly the manifest's files plus `package/manifest.json` and `package/LICENSE`, and the SHA-256 of every file the manifest lists. It then stages the selected files gzip-compressed, named by their SHA-256, into `internal/stele/languages/dist/any/` and `internal/stele/languages/dist/<platform>/`, following each file's `platform`, together with the pinned manifest. `build-go.mts` always stages before `go build`, unlike the renderer's opt-in `STELE_EMBED_REVIEW_UI`. When staging fails it stops with an error naming the pin and saying how to authenticate: `gh auth login`, or a token that can read `jensvansteen/stele-languages`. Four files, `languages_embedded_<goos>_<goarch>.go`, each embed `dist/any/` and only their own platform's directory. Go's file-name build constraints select them, so a cross-build cannot embed another platform's binary. Committed placeholder files keep each embedded directory non-empty, so `go vet`, `go test`, and editors compile a fresh checkout. An executable whose embedded files lack the manifest (a plain `go build`, or an unsupported platform) exits with code `2` and says it was built without its language adapters, the first time it needs one.

After the host executable is built, `build-go.mts` runs two integration tests. One lists each target's embedded files with `go list` and `GOOS`/`GOARCH`. The other runs `stele language conformance` against the built-in adapters, with `--cases fixtures/language-adapter/recorded` for Stele's own recorded cases (Decision 7).

**Runtime.** A built-in adapter's name, version, and languages come from the pinned manifest compiled into the executable, so a run starts no describe process for it. The build already proved that each adapter describes itself that way. The adapter's selected files are decompressed into `<user cache dir>/stele/languages/<sha256 of the executable file>/`, each under its manifest `path` base name, with notices beside the executable, falling back to the system temporary directory when the user cache is not writable. Each file is written to a temporary file and renamed, so concurrent runs are safe. Before every run the extracted executable file is hashed and compared with the pin, and replaced when it differs. An adapter whose manifest entry declares `runtime.node` runs as `node <file>`, and any other adapter runs its file directly, both from the project root. A missing `node`, or an adapter that fails before answering, is reported with the Node.js 24 requirement. Adapters that no routed file needs are never started.

Alternatives considered:

- *Compile `stele-go` in through `adapter.Answer`.* This avoids a process and is faster for the language server. It was rejected: core's module would depend on a private module that every build must authenticate for, the TypeScript adapter would still need the process path, and the conformance run would prove a different artifact than the one users run. One mechanism for built-in and configured adapters keeps identity, digest, and failure handling uniform.
- *Download adapters at run time.* Rejected: the release is private, verification must work offline, and a run must not depend on the network.
- *Keep the embedding optional behind a build tag, like the renderer.* Rejected: without adapters Stele cannot read a single anchor, so every build needs them.
- *Separate npm packages per platform.* Rejected: the same private-access problem, and it would split the verified artifact from the executable.
- *Select files by name or a fixed `go/<os>-<arch>/` layout.* Rejected: the manifest's `platform` and `executable` fields are the release's contract, so a renamed file in a later release cannot silently select the wrong binary.
- *Embed uncompressed.* Rejected for size: every platform executable carries the TypeScript bundle, which is about 3.6 MB uncompressed. Only Go's standard `compress/gzip` is needed.

### 2. A strict `languages` map keyed by adapter name

```json
{
  "languages": {
    "stele-python": { "command": ["uvx", "stele-python"] },
    "stele-go": { "command": ["./tools/stele-go"] },
    "stele-typescript": { "extensions": [".ts", ".tsx", ".mts", ".cts"] }
  }
}
```

The key `adapter` already selects the specification backend, and the section describes languages, so it is `languages`. It is a map keyed by the adapter's described name, not an ordered array like `runners`. Routing by extension has no precedence to express, and overlaps are errors. A key makes replacing a built-in adapter a matter of using its name, and it rules out duplicates. The entry fields are `command`, `extensions`, and `enabled`. `command` is required for a name that is not built in, and it is resolved like a runner command: a program with a `/` is resolved against the project root, and any other program is looked up on `PATH`. `withConfig` decodes the section with the `runners` policy: an unknown field or malformed value exits with code `2` for every command, naming `languages.<name>` and the problem, and no process is started. Problems that need the adapter's description are reported only by commands that read anchors, with exit code `2`: a configured command whose described name differs from its key, an `extensions` entry the adapter does not describe, or two enabled adapters for one extension. `stele ids` and similar commands never start adapters.

Alternatives considered:

- *Key by extension.* Rejected: one adapter handles many extensions, and its description is the source of truth for them.
- *Let the last matching adapter win an overlap.* Rejected: silent precedence would make which adapter bound an anchor depend on configuration order. An error with an `extensions` fix is explicit.
- *Put adapters under `runners`.* Rejected: runners execute tests, while adapters read code, and a language can have many runners.

### 3. One analysis per adapter replaces the scanners

`discoverAnchorFiles` stays. Its extension filter becomes the set of routed extensions, so JavaScript files in the same folders are found. `scanAnchors` groups the discovered files by adapter and sends each adapter one request with the tags `captures`, `implements`, `presents`, and `verifies`, in canonical order. It validates each response with the existing `decodeLanguageAnalyze` and turns it into anchors:

- **Anchor text.** For every annotation, core rebuilds `@<tag> <text>` and runs the existing grammars (`parseBehavioralAnchors`, `uiAnchors`) on it, so identities, evidence suffixes, steps, descriptions, and UI families parse exactly as today for every language. The annotation's column orders anchors that share a line (`offset`).
- **Kind.** The file's `role`. Discovery still chooses which files are read; a code file that only the `tests/` folder or a target's `tests/` subfolder reaches is analyzed but contributes no anchors, as before, unless a runner's folder names it.
- **Code anchors.** The bound declaration's `name` and `line` become `Selector` and `DeclarationLine`.
- **Test anchors.** The runner is found as today (`testRunners.entryFor`). Vitest, Jest, and Playwright files join the title path with spaces. Every other file, including Node and Go files and other languages' test files, uses the test's own title. A `step`, a template or unknown title, an empty title, and, outside title-path runners, a `suite` leave the anchor without a selector. So `test.each`, `describe.each`, and interpolated titles stay unresolved, as the link-index requirement "Leave parameterized test names unresolved" already states.
- **Errors.** A non-zero adapter exit, an invalid response, or a file error `syntax` or `unreadable` makes the command exit with code `2`, naming the adapter, file, line, and message, with the adapter's standard error. This extends the existing Go rule to every language.

The adapter starts from the project root with the inherited environment and no timeout, like test runners. `anchors.go` keeps discovery, the grammar, and sorting. The TypeScript lexer, `title_paths.go`, `goanchors.go`, and their per-language helpers are deleted.

In the language server, `anchorCache` becomes a per-file analysis cache keyed by adapter identity, path, runner kind, and the SHA-256 of the text. An update sends each adapter only the files whose key changed, with `content` for open documents whose text differs from disk. The resulting anchors equal a full rebuild because the adapter's answer for a file depends only on that file's text and the request, and determinism is a protocol rule. A file error in an open document becomes a diagnostic at its line, and that file contributes no anchors. When a newer edit arrives, the server stops an analysis that is still running.

Alternatives considered:

- *One request per file.* Rejected: one process per file would multiply Node start-up.
- *Keep the core scanners as a fallback when an adapter is unavailable.* Rejected: two behaviors for one file make linkage depend on the environment. That is exactly what the decision on #64 removes.
- *Let the adapter compose runner selectors.* Rejected by the protocol's design: the runner is project configuration that only core knows.

### 4. Evidence schema version 4, and adapter identity in the input digest

Evidence gains `languageAdapters`, ordered by name. Each entry has `name`, `version`, `source` (`built-in` or `configured`), `artifactSha256`, and `outputDigest`, the protocol digest of this run's validated response. Only adapters that analyzed a file are listed. The input digest adds, after the files, one record per such adapter: name, version, and artifact digest.

- A built-in adapter's artifact digest is the SHA-256 of its uncompressed embedded file.
- A configured adapter's artifact digest is the SHA-256 of the command's canonical JSON followed by the content of every command element that names a regular file inside the project root, such as `./tools/stele-go` or `tools/adapter.cjs`. Programs outside the project, such as `node` or a globally installed adapter, are identified by their described name and version only. Otherwise evidence recorded on one machine would be stale on every other.
- The output digest is recorded for provenance, not for staleness: it follows from the inputs and the adapter by the determinism rule. The adapter-reported `inputs`, such as `tsconfig.json`, stay out of the digest until core consumes dependency facts (#55). `go.mod` and `package.json` are already digested.

The schema version rises from 3 to 4. The field is additive, but the meaning of `inputDigest` changes: a reader of version 4 knows the digest covers the adapters, and a reader of version 3 knows it does not. Evidence of versions 1 to 3 decodes as before. Its digest cannot match the new composition, so its outcomes are stale until the next `stele test`, with no migration step. Older Stele versions reading version 4 ignore the new field and see a digest mismatch, so they too report stale rather than wrong outcomes. The report schema (`2.1`) is unchanged.

Alternatives considered:

- *Keep version 3 with an optional field.* Rejected: nothing would say that the digest changed meaning.
- *Put the output digest in the input digest.* Rejected: it is redundant, and it would force a full analysis wherever only the digest is needed.
- *Record adapters only in the report.* Rejected: evidence is what is bound to inputs.

### 5. Freeze protocol version 1 now

Core now depends on version 1, so it can no longer be a draft. The reference page says version 1 is frozen as of the release that ships this change. `stele language conformance` reports `protocol: {version: 1, status: "frozen"}` and says so in its text output. A unit test compares the shipped v1 request and response schemas with SHA-256 digests recorded in core. Any change to requests, responses, or rules needs version 2, negotiated through `protocolVersions`. Canonical cases may still grow for rules version 1 already states, because the protocol design adds a case when adapters disagree.

Alternative considered: freeze after a third adapter (Ruby or Swift) proves the protocol. Rejected: core and the pinned adapters would then depend on a moving draft.

### 6. Behavior differences, and how core's own anchors stay checked

The differences are listed in `proposal.md`. Only the TypeScript naming ones can bind an existing anchor differently (`Class.member`, `variable.key`, `Outer.inner`). They are **BREAKING** for version 1 plans and for anything that shows `@implements` selectors, but not for version 2 linkage, which does not compare code selectors. Test selectors, which execution depends on, are unchanged for every form the old scanners resolved. The Go differences only resolve anchors that used to be unresolved. The comparison below must confirm both claims.

Core verifies itself with its own specifications, so the switch is gated on a comparison. Before the scanners are deleted, a temporary test runs both the old scanners and the pinned adapters over core, `stele-examples`, and `stele-ui`. It lists every anchor whose kind, selector, or declaration line differs, and every anchor that appears or disappears. Each difference must be one of the listed changes, and differences in core's own tree are fixed in the same pull request. The result is recorded in this design before the comparison code is removed.

**Comparison result** (`stele index --all` of a build of `main` 0a7756a against this change's build with `stele-languages` 0.1.0-rc.1): Stele's own tree, 711 anchors; `stele-ui`, 47 anchors; the `stele-examples` todo app, 13 anchors. No anchor differs in kind, selector, or declaration line, and none appears or disappears. The comparison caught two anchors of this change that only the new binding resolved, a stack of seven `@implements` lines (the old Go scanner counted comment lines) and an anchor on a `var`; both were moved so that the published Stele of `verify:self` and the local build of `check:changes` read Stele's tree alike. The recorded cases also confirmed one plan correction: a named `export default function` keeps its name; only an anonymous default export is `default` (scenario `scn.tsanchors.46ad1ddc24c1` was reworded). JavaScript files in core's scanned folders (`scripts/*.mjs`, `tests/**/*.mjs`, `internal/stele/templates/*.mjs`) hold no anchors today, and code files below `tests/` contribute no anchors.

During the transition the two CI gates use different scanners. `verify:self` runs the published Stele, which still has the old scanners. `check:changes` runs the local build with adapters. Both must pass on the same tree, and they can, because the comparison shows core's test selectors are identical. After the release that ships this change, `stele-published` is bumped and both gates use adapters.

### 7. Keep language behavior in core's specifications, and archive in order

The `ts-anchors` and `go-support` requirements stay as statements of the product's behavior. Users get that behavior from the Stele executable, which now embeds the adapters, and core's specifications describe the product, not where its code lives. Where the behavior changes, this change modifies the requirement. Kept scenarios are proven in two links:

- Unit tests feed recorded adapter responses through core's mapping. The recordings are conformance cases in core's own `fixtures/language-adapter/recorded/<language>/<case>/`, in the canonical case format, outside the scanned folders and the published package.
- The build proves that the embedded adapters answer those cases exactly (scenario "Prove the embedded adapters against the canonical cases").

A pin bump that changes binding therefore fails in core before it ships. The `@implements` anchors of these requirements move to the mapping code in core that delivers them.

Alternative considered: remove `ts-anchors` and `go-support` and leave the language rules to `stele-languages`' own specifications. Rejected for two reasons. The product guarantee would disappear from the product's specifications. And the requirements that `adoption-feedback` and `ordered-implementation-anchors` add are not in `openspec/specs/` yet, so removing them now is refused (`SPEC_REMOVED_UNMATCHED`), and leaving them behind would orphan them after archive.

**Conflicts with active changes:**

| Requirement | Owner | This change | Needs archived first |
|---|---|---|---|
| language-adapters (new capability) | `language-adapter-protocol` (ADDED) | ADDED | `language-adapter-protocol`, so the capability exists with its first six requirements |
| ts-anchors "Resolve variable, type, and default declarations" | `adoption-feedback` (ADDED) | MODIFIED | `adoption-feedback` |
| ts-anchors "Read quoted test titles exactly" | `adoption-feedback` (ADDED) | MODIFIED | `adoption-feedback` |
| test-runners "Name tests by their title path in Vitest, Jest, and Playwright files" | `configurable-test-runners` (ADDED; the capability does not exist yet) | MODIFIED | `configurable-test-runners` |
| ts-anchors, go-support "Read ordered anchor metadata …" | `ordered-implementation-anchors` (ADDED) | unchanged; anchors move to the mapping code | `ordered-implementation-anchors`, so its tests' new locations are checked once |
| verify "Resolve anchors to declarations", go-support "Resolve Go anchors to declarations" | archived only | MODIFIED | none |

MODIFIED is the only form that works for requirements another active change adds. `openspec validate --strict` accepts it now and reports that archive would refuse it until the base requirement exists. So a wrong order fails loudly at archive instead of losing text. The archive order is:

1. `language-adapter-protocol`
2. `configurable-test-runners`
3. `adoption-feedback`
4. `ordered-implementation-anchors`
5. this change

Steps 1 to 4 are complete and only need archiving, which waits until a release lets the published Stele of `verify:self` check them; implementation does not wait for it. Each MODIFIED block copies the owning change's current text. If that text changes before it is archived, this change must be synchronized (`openspec-update-change`) and its approvals renewed. `language-adapter-protocol`'s delta has no `## Purpose`, so this change's delta carries one. It takes effect only if this change creates the capability; otherwise the maintainer copies it into the TBD placeholder.

### 8. JavaScript is scanned but not yet run

The built-in TypeScript adapter describes JavaScript, so routing sends `.js`, `.jsx`, `.mjs`, and `.cjs` files to it. Code anchors in JavaScript become first-class. Test anchors resolve and are indexed, but the runners' extension lists stay as they are, so running one fails with `unsupported-test-extension`. The configurable-test-runners requirement "Select the runner of each test file" owns those lists, and extending them is a separate change. A project can narrow `stele-typescript`'s extensions to keep today's behavior.

## Risks / Trade-offs

- [Language server latency: a Node process per analysis, since protocol v1 has no long-running mode] → Only changed files are sent, results are cached per content digest, the Go adapter is a native binary, and a superseded analysis is stopped. A later protocol version can add a persistent operation without breaking v1 adapters.
- [Per-run cost: every `verify`, `test`, `index`, and `check` starts one analyze process per used adapter and parses every routed file] → Built-in adapters need no describe process, and one request batches all files. An on-disk cache keyed by content and adapter identity can follow if large repositories need it.
- [Builds need access to a private release, so a contributor or fork without access cannot build] → A clear error names the pin and the fix, and CI jobs that build get `STELE_RELEASE_TOKEN`, as the renderer jobs already do. `stele-languages` is MIT-licensed, so a later public release can remove the restriction.
- [Node.js 24 becomes a runtime requirement for TypeScript and JavaScript scanning] → The npm package already requires it. The error names the requirement, Go-only projects never start Node, and `enabled: false` turns the adapter off.
- [A TypeScript syntax error now stops verification] → This matches the Go rule, and the message names the file and line. The language server keeps serving the other files.
- [Package size grows by four gzip-compressed Go binaries and four copies of the compressed TypeScript bundle] → Compression and per-platform embedding keep it to one Go binary per executable.
- [Adapter drift across pin bumps] → A bump must pass the canonical cases and Stele's recorded cases, so a binding change fails core's tests before release.
- [Recorded cases under `fixtures/` are outside the input digest, as the canonical cases already are] → The tests that read them change in the same commits. Adding `fixtures` to the digest roots would change consumers' digests and is left out.
- [The MODIFIED deltas copy text from unarchived changes] → Archive refuses a wrong order, and the archive order above is part of the apply guidance.

## Migration Plan

1. `stele-languages` publishes a `languages-v<version>` release as Decision 1 requires; this change pins `languages-v0.1.0-rc.1`.
2. Implement behind no flag. The comparison (Decision 6) must be clean before the scanners are deleted.
3. Before this change is archived, archive the four changes in the order above.
4. Release. Consumers see stale evidence once and re-run `stele test`. Projects with version 1 plans that target renamed TypeScript members re-run `stele plan migrate` or update their targets.
5. Bump `stele-published` to that release, so `verify:self` also uses adapters.

Rollback is a revert. An older Stele reads version 4 evidence as stale and scans with its built-in scanners again.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Refuse to build without the verified pinned release | unit | `scn.languageadapters.6e1a62b717c1.unit` | `tests/languages-release.test.mts`, beside `review-ui-release.test.mts` | Download failure and digest mismatch are decisions of the script's functions, called in process with a fake `gh` on `PATH` and a tampered archive; no real release is needed. |
| Embed only the executable's own Go adapter | integration | `scn.languageadapters.01c714e75a83.integration` | `tests/languages_builtin_test.go` (`integration` tag), run by `build-go.mts` | Which files are embedded is decided by the Go toolchain's build constraints; `go list` per `GOOS`/`GOARCH` is the lowest level that sees it, and cross-built executables cannot run on the host. |
| Prove the embedded adapters against the canonical cases | integration | `scn.languageadapters.7c853725fcb6.integration` | `tests/languages_builtin_test.go`, run by `build-go.mts` | The risk is that the pinned adapters answer differently than core's cases and recordings expect; only running the real adapters with the real conformance runner shows it. |
| Analyze a project without configuration or network | e2e | `scn.languageadapters.561dae8a096b.e2e` | `tests/package_install_test.go` | Extraction from the embedded files, the user cache path, and running Node and the Go binary exist only in the installed executable. |
| Replace a changed cached adapter | unit | `scn.languageadapters.f1563d135390.unit` | `internal/stele/language_runtime_test.go` | Extraction and digest checks run in process over an injected embedded FS whose adapter is the test binary's stub; the file system is a temporary directory. |
| Name the missing Node.js runtime | unit | `scn.languageadapters.1582bdb9d6ee.unit` | `internal/stele/language_runtime_test.go` | Command construction and the error path need only an empty `PATH` and a stub Go adapter; no real Node is involved. |
| Add an adapter for another language | unit | `scn.languageadapters.9d783d783dec.unit` | `internal/stele/language_config_test.go` | The stub adapter (test binary) describes `python`; routing and mapping are in-process logic. |
| Replace a built-in adapter's command | unit | `scn.languageadapters.c4d29a45a413.unit` | `internal/stele/language_config_test.go` | A stub named `stele-go` proves the override is chosen over the embedded file. |
| Turn off a built-in adapter | unit | `scn.languageadapters.832d1cdd1d60.unit` | `internal/stele/language_config_test.go` | Routing without the TypeScript adapter is pure; an empty `PATH` proves Node is not started. |
| Reject an invalid languages entry | unit | `scn.languageadapters.cd56181c0787.unit` | `internal/stele/language_config_test.go`, like the `runners` decoding tests | Strict decoding and the exit code are pure configuration logic. |
| Reject two adapters for one extension | unit | `scn.languageadapters.f4f4187cc049.unit` | `internal/stele/language_config_test.go` | Conflict detection over described extensions is pure logic with a stub description. |
| Narrow an adapter to resolve an overlap | unit | `scn.languageadapters.8d31422c0a50.unit` | `internal/stele/language_config_test.go` | Routing with narrowed extensions is pure logic. |
| Reject an extension the adapter does not describe | unit | `scn.languageadapters.f835630cac67.unit` | `internal/stele/language_config_test.go` | Checked against the pinned description in process. |
| Send one request per adapter | unit | `scn.languageadapters.ef43545fbba3.unit` | `internal/stele/language_anchors_test.go` | Recording stub adapters prove the number of requests, their files, and their tags without a real adapter. |
| Send one request per adapter | integration | `scn.languageadapters.ef43545fbba3.integration` | `tests/languages_builtin_test.go` | A distinct risk: the real adapters must accept core's actual request and bind UI tags in TSX files the way the mapping expects, which stubs cannot show. |
| Compose test selectors per runner | unit | `scn.languageadapters.6220e425f50a.unit` | `internal/stele/language_anchors_test.go` | Selector composition from recorded responses and the runner configuration is pure. |
| Stop on an invalid adapter response | unit | `scn.languageadapters.d3f293f438c0.unit` | `internal/stele/language_anchors_test.go` | A stub that drops a file proves the validation path and the exit code. |
| Stop on a file that does not parse | unit | `scn.languageadapters.ce70589417a3.unit` | `internal/stele/language_anchors_test.go` | A recorded `syntax` file error proves the message and exit code in process. |
| Analyze an unsaved edit through its adapter | unit | `scn.languageadapters.ffeb29026d1f.unit` | `internal/stele/lsp_workspace_test.go` | The server runs in process with a recording stub adapter, so the overlay content and the hover are both visible. |
| Re-analyze only changed files | unit | `scn.languageadapters.14b2db005f4a.unit` | `internal/stele/lsp_workspace_test.go` | Cache keys and the full-rebuild comparison are in-process logic over stub responses. |
| Keep serving while a document does not parse | unit | `scn.languageadapters.de5c86886dfa.unit` | `internal/stele/lsp_workspace_test.go` | A stub file error proves the diagnostic and that other files keep their anchors. |
| Record the adapters that analyzed a run | unit | `scn.languageadapters.1d62c0fc9823.unit` | `internal/stele/runner_test.go` | Evidence assembly from an analysis with injected built-in stubs is pure; no test process is needed to list adapters. |
| Mark evidence stale when an adapter changes | unit | `scn.languageadapters.205f5315b4a0.unit` | `internal/stele/verify_test.go` | A stub whose described version changes proves the digest and the stale verdict in process. |
| Read evidence recorded before language adapters | unit | `scn.languageadapters.68816f943f6e.unit` | `internal/stele/verify_test.go` | Decoding a version 3 file and its verdict is pure. |
| Report the frozen protocol | unit | `scn.languageadapters.54e4b28dd69c.unit` | `internal/stele/language_conformance_test.go` | The conformance command already runs against the stub adapter in process. |
| Keep the version 1 schemas unchanged | unit | `scn.languageadapters.a45835c34fa3.unit` | `internal/stele/language_protocol_test.go` | A digest comparison of committed files. |
| Bind anchors to adjacent TypeScript declarations | unit | `scn.verify.36f0ef1f337f.unit` | `internal/stele/language_anchors_test.go` | Mapping a recorded TypeScript response is pure; the build proves the recording is what the pinned adapter answers. |
| Bind anchors in JavaScript sources | unit | `scn.verify.c853db214ee5.unit` | `internal/stele/language_anchors_test.go` | Routing uses the committed pin's JavaScript extensions and a recorded response; both are in process. |
| Ignore unsupported consumer languages | unit | `scn.verify.0d43596abe4a.unit` | `internal/stele/language_anchors_test.go` | Discovery without an adapter for `.py` is pure. |
| Bind a code anchor to a Go function, method, or type | unit | `scn.gosupport.7798d2c7e562.unit` | `internal/stele/language_anchors_test.go` | Mapping a recorded Go response; the recording is proven by the build. |
| Bind code anchors to Go variables, constants, and grouped specifications | unit | `scn.gosupport.b462eec88fa7.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded Go case. |
| Skip comment lines before a Go declaration | unit | `scn.gosupport.43ffb660c8c2.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded Go case. |
| Bind a test anchor to a Go test function | unit | `scn.gosupport.9bd4f6844031.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof; the test selector is composed by core. |
| Recognize a test with an aliased testing import | unit | `scn.gosupport.e5be73998aa9.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded Go case. |
| Ignore annotations outside comments | unit | `scn.gosupport.351e919a25ad.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded Go case. |
| Leave an unattached Go anchor unresolved | unit | `scn.gosupport.29a77eab096c.unit` | `internal/stele/language_anchors_test.go` | A `null` binding and the resulting `ANCHOR_TARGET_MISSING` are core logic over a recorded response. |
| Reject a Go file that cannot be parsed | unit | `scn.gosupport.8954a51cba0f.unit` | `internal/stele/language_anchors_test.go` | A recorded `syntax` error proves the exit code and the named file. |
| Anchor constant declarations | unit | `scn.tsanchors.d9c63d091a3e.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded TypeScript case. |
| Qualify members, nested functions, and default exports | unit | `scn.tsanchors.46ad1ddc24c1.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof; this case pins the breaking names. |
| Leave statements unresolved | unit | `scn.tsanchors.f389d6548fcf.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded TypeScript case. |
| Select titles with embedded quotes | unit | `scn.tsanchors.9d13fb101ff4.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof; the title path is composed by core. |
| Select escaped and constant titles | unit | `scn.tsanchors.e865b460e65c.unit` | `internal/stele/language_anchors_test.go` | Same two-link proof over a recorded TypeScript case. |
| Run a Node test whose title has quotes and a hash | integration | `scn.tsanchors.c8f952c6dcbb.integration` | `internal/stele/quoted_titles_test.go`, where it is today | The TAP escaping is only visible when the real Node test runner runs the test. |
| Run a Vitest test whose title has an apostrophe | integration | `scn.tsanchors.2b2f3b83692c.integration` | `internal/stele/quoted_titles_test.go`, where it is today | Only the real Vitest run proves the pattern matches the reported name. |
| Name a test nested in describe blocks | unit | `scn.testrunners.e73d7c7f602e.unit` | `internal/stele/language_anchors_test.go` | Composition from a recorded title path and the runner entry is pure. |
| Anchor a describe block | unit | `scn.testrunners.fdbb5ad11325.unit` | `internal/stele/language_anchors_test.go` | Same composition over a recorded Playwright suite. |
| Leave a test inside an inexact describe block unresolved | unit | `scn.testrunners.3928e42140d3.unit` | `internal/stele/language_anchors_test.go` | A recorded template title proves the anchor has no selector. |
| Keep Node test titles | unit | `scn.testrunners.891bc7efce2d.unit` | `internal/stele/language_anchors_test.go` | Composition for a Node file is pure. |

The existing evidence of the kept `ts-anchors`, `go-support`, `link-index` ("Leave parameterized test names unresolved"), `verification-targets` ("Read targeted evidence IDs in TypeScript and Go"), and `implementation-flow` scenarios keeps its IDs and levels. Their tests move from the deleted scanners to `internal/stele/language_anchors_test.go`, over recorded cases.

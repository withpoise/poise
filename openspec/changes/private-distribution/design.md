## Context

`package.json` is `stele-spec`, `private: true`, with `prepublishOnly` refusing publication. `npm pack` (via `prepack`) builds four binaries into `dist/stele-<os>-<goarch>` and ships all of them; `postinstall` (`scripts/select-binary.mjs`) copies the matching one to `dist/stele`, the `bin`. The Go binary locates its package as the directory above its own resolved path (`openspec.go` for the bundled OpenSpec CLI, `language_conformance.go` for fixtures). `scripts/pack-manifest.mts` already rewrites the manifest while packing (keeps only `postinstall`) and restores it afterwards. The release workflow (`ubuntu-latest`, `contents: write`) runs the full gate, packs with the embedded renderer, and attaches the binaries and the tarball to a private GitHub Release; it already publishes to no registry, but `CONTRIBUTING.md` and the guides still describe npm trusted, staged publishing of `stele-spec@next`.

## Goals / Non-Goals

**Goals:** registry installs from GitHub Packages with a pinned version and a token; only one binary per install; one build per release; no public publication path at all; clear failures when the platform package is missing.

**Non-Goals:** Windows or other platforms; changing how binaries are built or the embedded renderer; touching the public `stele-spec` versions on npmjs; moving `stele-published` (this repository's self-verification pin) off the public rc.6; GitHub Packages access administration beyond documenting it.

## Decisions

### 1. Scoped names, registry fixed in the packed manifest

`package.json` becomes `@jensvansteen/stele-spec` and stays `private` with the refusing `prepublishOnly`, so `npm publish` from a checkout still fails. `pack-manifest.mts strip` additionally removes `private` and `devDependencies` (which name the public `stele-published` alias) and adds `publishConfig: { "registry": "https://npm.pkg.github.com" }` and the four `optionalDependencies` at the exact version. The release publishes tarballs, and `npm publish <tarball>` reads `publishConfig` from the tarball, so even a mistaken manual publish of a release tarball lands in GitHub Packages; the workflow also passes `--registry` explicitly.

- *Alternative: drop `private` from the repository manifest and guard in `prepublishOnly`.* Lifecycle scripts do not run when publishing a tarball, and the guard would have to infer the effective registry.
- *Alternative: `optionalDependencies` in the repository manifest.* `npm ci` in this repository would resolve them from npmjs (no scope mapping) or need a token for every contributor and CI job.

### 2. Platform packages generated from the build's binaries

`scripts/platform-packages.mts <destination>` stages `@jensvansteen/stele-<os>-<cpu>` (npm `cpu` names, `x64` for Go's `amd64`) from `dist/stele-<os>-<goarch>`: `package.json` (name, version, `os`, `cpu`, `files: ["bin/stele"]`, license, `repository` linking to the private `stele-build/stele` so GitHub links the package to the repository and its access, `publishConfig.registry`, `preferUnplugged`), `LICENSE`, a short `README.md`, and `bin/stele` mode 0755, then runs `npm pack` for each. No `bin` field, so the platform package never links a second `stele`. It refuses a missing binary or a version it cannot read from `package.json`. The release runs it right after the main `npm pack`, from the same `dist/`, so the five tarballs come from one build and carry the embedded renderer exactly as today.

- *Alternative: platform directories committed in the repository (esbuild's layout).* Their versions must be bumped in lockstep by hand; generation keeps `package.json` the single version source.

### 3. The binary lands at the main package's `bin/stele`

The main package ships `bin/stele`, a committed Node launcher (`#!/usr/bin/env node`), and `files` replaces `dist/` with `bin/`. `postinstall` resolves `@jensvansteen/stele-<platform>/package.json` with `createRequire` from the main package (finding hoisted or nested installs), compares its version, and copies its binary to a temporary file beside `bin/stele` and renames it over the launcher (atomic, keeps the `.bin` link valid). The binary therefore sits one directory below the main package root, where `openSpecCLI` and `defaultLanguageFixtures` already look, so no Go change is needed. In a source checkout (`go.mod` present) `postinstall` keeps doing nothing, and the repository's own `bin` entry is unused, as today.

- *Alternative: the launcher always executes the binary inside the platform package (esbuild without its optimization).* The binary would resolve its package root to the platform package and lose the bundled OpenSpec CLI and fixtures, so Go would need a package-root override passed through the environment, which child processes inherit; and every invocation, including the MCP server and pre-commit hooks, would pay a Node start and signal forwarding.
- *Alternative: keep `dist/stele` as the path.* In a source checkout `dist/stele` is the host build that `npm run stele` uses; a committed launcher cannot live there.

### 4. The launcher installs on first run when scripts were skipped

With `--ignore-scripts` (or package managers that block install scripts), `bin/stele` is still the launcher. It runs the same selection as `postinstall` (shared code in `scripts/select-binary.mjs`), replaces itself with the binary, and runs it with `spawnSync` and inherited standard streams, exiting with its status or re-raising its signal. Later runs execute the binary directly. If the package directory is read-only, it fails naming the directory and `npm rebuild @jensvansteen/stele-spec`.

### 5. Missing and mismatched platform packages fail loudly

The error names `@jensvansteen/stele-<os>-<cpu>`, the running platform, and the causes: unsupported platform (only macOS and Linux on arm64 and x64), `--omit=optional` / `--no-optional`, or a `@jensvansteen` scope that does not point at `https://npm.pkg.github.com` with a token holding `read:packages` (npm skips an optional dependency it cannot fetch, so a missing token surfaces here). A version mismatch names both versions. `postinstall` throws, so `npm install` fails, matching today's "unsupported platforms fail with a clear error".

### 6. Release workflow

One job on the maintainer's self-hosted Mac runner (`[self-hosted, stele-mac]`; it ran on `ubuntu-latest` until every workflow moved to the Mac on 2026-10-02), `permissions: contents: write, packages: write`, no `id-token`. After the existing gate: `npm pack --pack-destination release` (builds once, with the renderer), `node scripts/platform-packages.mts release`, then a publish step with `NODE_AUTH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}` and the scoped `.npmrc` lines written to `$RUNNER_TEMP` (`NPM_CONFIG_USERCONFIG`), publishing the four platform tarballs and then the main tarball with `npm publish <tarball> --registry https://npm.pkg.github.com --tag <next|latest>`. Before each publish it asks `npm view <name>@<version> dist.integrity`: equal to the local tarball's integrity skips, different fails, absent publishes; so a run that failed after publishing some packages can be rerun. Then the visibility check (decision 9) runs, and only then is the GitHub Release created with the four binaries and five tarballs, as today plus the platform tarballs. The existing `latest` hand step for candidates disappears: until 0.1.0 is final, `next` is the documented install tag.

Source repositories now live in `stele-build`, while packages stay under `@jensvansteen`. Package-consuming release, CI, and documentation jobs set `NODE_AUTH_TOKEN` from `STELE_PACKAGES_TOKEN` at job scope, so nested npm installs inherit it. Their first step fails clearly when it is empty. Repository API calls keep `GITHUB_TOKEN`; private source and release-asset reads keep `STELE_RELEASE_TOKEN`.

- *Alternative: separate build and publish jobs with artifacts.* More moving parts for the same result.

### 7. Tests use a stand-in registry, never the network

The packed-package tests pack the main and platform packages, then serve the platform tarballs from an in-process `httptest` registry that answers packuments for the four names and requires the bearer token, configured through exactly the documented `.npmrc` lines (with the server's URL). That proves the scoped configuration, `os`/`cpu` filtering, `postinstall`, `--ignore-scripts`, and the missing-package error (a registry without this platform's package, and `--omit=optional`) without GitHub. The release-only renderer tests reuse the helper.

### 8. Workflow guards

A new `TestReleaseWorkflowPublishesOnlyToGitHubPackages` in `tests/workflow_test.go` reads `release.yml` line by line like the existing guards and mutation-tests itself. The guide guard additionally requires `packages: read` and `NODE_AUTH_TOKEN` in the guide's workflow.

### 9. Fail the release when a package is not private

`scripts/package-visibility.mts` runs after the last publish with `GH_TOKEN: ${{ secrets.STELE_PACKAGES_TOKEN }}` (a classic PAT with `read:packages` and `write:packages`). For each of the five names it runs `gh api /users/jensvansteen/packages/npm/<url-encoded package name without the scope>` and reads `.visibility`; any value other than `private`, or a failed request, fails the step with one line per package naming it and its visibility or the error. It checks all five before failing, so one run shows every problem. It runs before the GitHub Release is created, so a public package leaves no release behind; the packages themselves stay published and need a maintainer to fix their visibility, which the error says. Every manifest keeps `repository` linking to the private `stele-build/stele`, which is what makes a newly created package private and linked by default. The script takes the owner and names from `scripts/distribution.mts`, which also names the packages in the packed manifests, so no list is duplicated. Until a stable version exists, the publish script also points `latest` at the newest candidate (`npm dist-tag add`), as the maintainer decided.

- *Alternative: check before publishing.* A package's visibility exists only after its first publish, and a later change of visibility would go unnoticed.
- *Alternative: a shell loop in the workflow.* Not unit-testable and not type-checked; the script is tested with a stub `gh`.

## Risks / Trade-offs

- [Consumers need a token for every install, including CI] → Documented; use a classic PAT with `read:packages`, supplied through `STELE_PACKAGES_TOKEN` in Actions. The `stele-build` repository job token cannot access the user-owned package scope.
- [Access must be granted per package] → Five packages instead of one; the repository link (`repository` field) lets each inherit the repository's access where GitHub supports it; documented in `CONTRIBUTING.md`.
- [The launcher rewrites a file inside `node_modules` on first run] → Only when scripts were skipped; atomic rename; read-only installs get a clear error.
- [`postinstall` doubles disk use briefly] → One binary copied once; the platform package's copy stays for `npm rebuild`.
- [Vendored tarball installs break] → An offline install now needs the main and the platform tarball in one `npm install`; documented, and both are release assets.
- [A package was published publicly before the check fails] → The check cannot prevent the publish, only the release and the silence; the repository link makes private the default, and the error tells the maintainer to change it.
- [Five publishes can partially fail] → Integrity-checked skip makes reruns safe; platform packages first, so a published main package never points at missing binaries.

## Verification

Proposed, awaiting approval. The evidence entries, levels, and rationale are in `linkage-plan.json`.

## Open Questions

- GitHub's packages REST API names an npm package without its scope (`stele-spec`, not `@jensvansteen/stele-spec`), as far as its documentation shows; the local `gh` token lacks `read:packages`, so this was not confirmed. The script takes the unscoped, URL-encoded name and its test pins that; the first release confirms it. Package authentication is resolved by the 2026-11-10 owner-migration follow-up: use `STELE_PACKAGES_TOKEN` for package visibility, publishing, and installs, separate from the repository job token and private-source token.

- Should `stele-published` move to `@jensvansteen/stele-spec` from GitHub Packages now (every `npm ci` in this repository and its CI would need a token), or stay on the public rc.6 until a later bump? This plan leaves it.
- Should `latest` also point at the newest candidate until 0.1.0 is final (a publish-time `--tag latest` for prereleases), or is `@next` the only documented install tag, as planned?
- Should the launcher run the platform binary in place when it cannot replace itself (read-only `node_modules`), which needs a Go package-root override? This plan fails with a rebuild hint instead.

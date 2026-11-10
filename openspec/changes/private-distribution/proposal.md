## Why

Stele stays private. Today a release attaches one npm-compatible tarball, `stele-spec-<version>.tgz`, with all four native binaries, to a private GitHub Release, and consumers vendor that file. There is no registry to install from, every install carries three binaries it never runs, and `CONTRIBUTING.md`, the getting-started guides, and the version documentation still describe staged publishing of `stele-spec` to the public npm registry, which the workflow no longer does (`package.json` refuses registry publication). The maintainer decided that releases publish to GitHub Packages, the private npm registry of the `jensvansteen` account, so private consumers install a pinned version with `npm install` and an access token, and that each install carries only the binary for its platform.

## What Changes

- **BREAKING:** the package is renamed `@jensvansteen/stele-spec` and published only to GitHub Packages (`https://npm.pkg.github.com`). Nothing is published to the public npm registry; the already-public `stele-spec` 0.1.0-rc.1 through rc.7 stay there untouched (no unpublish, no deprecation).
- The four native binaries move into four platform packages, `@jensvansteen/stele-darwin-arm64`, `-darwin-x64`, `-linux-arm64`, and `-linux-x64`. Each is restricted by `os` and `cpu`, carries only its binary, and has the main package's version. The main package keeps the `stele` command, the bundled OpenSpec CLI, the documentation, fixtures, and advisory scripts, carries no native binary, and lists the four as exact-version `optionalDependencies`. The binaries are built exactly as today, including the embedded review renderer of a release build.
- Installing the main package selects the platform package for the machine: `postinstall` checks the platform package's version and places its binary at the main package's `bin/stele`, where the binary finds the bundled OpenSpec CLI and fixtures exactly as from today's `dist/stele`. The `bin/stele` file in the tarball is a small Node launcher that does the same on its first run when the install skipped scripts. A missing platform package (unsupported platform, optional dependencies omitted, or the `@jensvansteen` scope not pointing at GitHub Packages) fails the install and the launcher with an error that names the package and the likely causes; a version mismatch names both versions.
- Packing adds the `optionalDependencies`, `publishConfig.registry` of GitHub Packages, and leaves out `private` and the development dependencies in the packed manifest only; the repository's `package.json` stays `private` and still refuses `npm publish` from a checkout. A new `scripts/platform-packages.mts` packs the four platform packages from the binaries the same build produced.
- The release workflow builds once on the maintainer's self-hosted Mac runner (`[self-hosted, stele-mac]`), packs the five packages, publishes the four platform packages and then the main package with `npm publish <tarball> --registry https://npm.pkg.github.com` and the classic PAT in `STELE_PACKAGES_TOKEN` (`read:packages` and `write:packages`, with the workflow's `packages: write` permission retained), with dist-tag `next` for a prerelease and `latest` for a stable version, and skips a package whose exact version is already published with identical contents so a failed run can be rerun. It requests no `id-token`. After publishing, a new `scripts/package-visibility.mts` asks GitHub for each package's visibility with the same package token and fails the release, naming the package, unless all five are `private`; every manifest keeps `repository` linking to the private `stele-build/stele`. The GitHub Release keeps the four raw binaries and the main tarball, and adds the four platform tarballs, which an offline install now needs. A new guard test keeps `release.yml` in that shape.
- Consumer documentation: an `.npmrc` with `@jensvansteen:registry=https://npm.pkg.github.com` and `//npm.pkg.github.com/:_authToken=${NODE_AUTH_TOKEN}`, the token from the environment (a classic personal access token with `read:packages` locally; the classic PAT in `STELE_PACKAGES_TOKEN` in CI), and `npm install --save-dev @jensvansteen/stele-spec@next`. README, getting started, build-todo, the home page, local package, continuous integration (whose guarded workflow gains the token and permission), OpenSpec, advisory review, versions, architecture, examples, fixture READMEs, `CONTRIBUTING.md` "Releases", and the changelog.
- Package-name references in code and tests (`node_modules/stele-spec/...` in the advisory example and the packed-package tests) become `@jensvansteen/stele-spec`. No Go code names the package.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution` (created by the in-flight `adoption-feedback` change): three new requirements, publishing only to GitHub Packages and failing the release when a package is not private, splitting the binaries into platform packages, and selecting the platform binary at install. `adoption-feedback`'s requirement that the packed manifest keeps only the `postinstall` script still holds and is unchanged.

## Impact

- Code: `package.json` (name, `bin`, `files`), `package-lock.json`, `scripts/pack-manifest.mts` (packed-manifest additions), `scripts/select-binary.mjs` (platform package resolution), new `bin/stele` launcher, `scripts/platform-packages.mts`, and `scripts/package-visibility.mts`, `scripts/build-go.mts` only if the release-only installed renderer test needs the platform tarballs, `scripts/advisory/claude-advisor.mjs` (comment). No Go change: the binary keeps finding its package one directory above itself.
- Tests: `tests/package_install_test.go` and `tests/review_ui_package_test.go` install the main tarball with the platform package served by an in-process stand-in registry; `tests/package-visibility.test.mts` checks the visibility script against a stub `gh`; `tests/workflow_test.go` gains a `release.yml` guard and requires the token in the guide's workflow.
- CI: `.github/workflows/release.yml`, `ci.yml`, and `docs.yml` use the dedicated package token and reject an empty token before checkout. No macOS hosted runner; CI cost unchanged apart from five `npm publish` calls.
- Operations: people and consuming workflows need a classic token with `read:packages` and access to all five packages; release publishing uses the dedicated `STELE_PACKAGES_TOKEN` with both package scopes. Consumers that vendored `stele-spec-<version>.tgz` switch to the registry or vendor the main and platform tarballs together.
- `stele-published` (`npm:stele-spec@0.1.0-rc.6`, public) stays this repository's self-verification pin; moving it to GitHub Packages is a separate step (see design).
- Archive order: archive after `adoption-feedback`, which creates the `distribution` capability. Either order merges, since both only add requirements.

## Sources

- Source: stele-pm rc.34 refresh, 2026-11-10 10:24 Brussels — Keep packages user-owned and use STELE_PACKAGES_TOKEN after the stele-build source migration.

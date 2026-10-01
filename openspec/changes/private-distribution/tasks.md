## 1. Packages

- [x] 1.1 Rename to `@jensvansteen/stele-spec` in `package.json` and `package-lock.json`, set `bin` to `bin/stele` and `files` to `bin/` instead of `dist/`, keep `private` and the refusing `prepublishOnly`
- [x] 1.2 Extend `scripts/pack-manifest.mts strip` to remove `private` and `devDependencies` and add `publishConfig.registry` and the four exact-version `optionalDependencies`; keep only `postinstall`; restore unchanged
- [x] 1.3 Add `scripts/platform-packages.mts <destination>` staging and packing the four platform packages from `dist/stele-<os>-<goarch>` with `os`, `cpu`, version, license, readme, `repository` linking to `jensvansteen/stele`, and `publishConfig`; refuse a missing binary

## 2. Install

- [x] 2.1 Rewrite `scripts/select-binary.mjs` to resolve the platform package from the main package, check its version, and atomically place its binary at `bin/stele`; fail naming the missing package and causes, or both versions; keep the source-checkout no-op
- [x] 2.2 Add the committed `bin/stele` launcher that runs the same selection on first run, then runs the binary with inherited streams, exit status, and signal; fail with a rebuild hint on a read-only package
- [x] 2.3 Update the advisory example comment in `scripts/advisory/claude-advisor.mjs` to `node_modules/@jensvansteen/stele-spec/...`

## 3. Release

- [x] 3.1 Update `.github/workflows/release.yml`: `packages: write`, no `id-token`, pack main and platform packages once, publish platform packages then main to `https://npm.pkg.github.com` with `GITHUB_TOKEN` and `next`/`latest`, integrity-checked skip on rerun, attach binaries and five tarballs to the GitHub Release
- [x] 3.2 Add `scripts/package-visibility.mts` (names and owner from the packed manifests, `gh api /users/jensvansteen/packages/npm/<name>` `.visibility`, fail naming every non-private or unreadable package) and run it in `release.yml` after the last publish and before the GitHub Release; verify with `tests/package-visibility.test.mts` and a stub `gh`
- [x] 3.3 Add the `release.yml` guard with mutation cases, including a missing or skippable visibility step, to `tests/workflow_test.go`; require `packages: read` and `NODE_AUTH_TOKEN` in the guide workflow guard

## 4. Tests

- [x] 4.1 Add an in-process stand-in registry helper serving the platform packuments and tarballs behind a bearer token, configured with the documented `.npmrc` lines
- [x] 4.2 Verify packed manifests and inventories, install selection with `stele --version` and `stele init`, `--ignore-scripts` launcher runs, and the missing-package error (registry without this platform's package, and `--omit=optional`) in `tests/package_install_test.go`; update the installed path to `node_modules/@jensvansteen/stele-spec`
- [x] 4.3 Update `tests/review_ui_package_test.go` (and `scripts/build-go.mts` if needed) so the release-only installed renderer tests install the platform package too; run them with `STELE_EMBED_REVIEW_UI=1`

## 5. Documentation

- [x] 5.1 Consumer install with the scoped `.npmrc`, tokens, and `npm install --save-dev @jensvansteen/stele-spec@next`: `README.md`, `docs/index.md`, `docs/guide/getting-started.md`, `docs/guide/build-todo.md`, `docs/guide/local-package.md` (main plus platform tarball), `docs/guide/continuous-integration.md` (token, `packages: read`, package access), `docs/guide/openspec.md`, `docs/guide/advisory-review.md`, `docs/reference/versions.md`, `docs/reference/architecture.md`, `docs/reference/examples.md`, fixture READMEs
- [x] 5.2 Rewrite `CONTRIBUTING.md` "Releases" for GitHub Packages publishing, package access, and reruns; add the breaking change to `CHANGELOG.md` "Unreleased" (renamed, npmjs no longer published, rc.1–rc.7 stay public)

## 6. Verification

- [x] 6.1 Run `npm run verify`, `npm run docs:build`, and `npm run stele -- check --change private-distribution` until green

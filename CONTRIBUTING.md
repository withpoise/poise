# Contributing

Use Node.js 24 or newer, npm 11 or newer, and Go 1.24 or newer. This repository uses npm and `package-lock.json`; do not mix pnpm or Yarn into the checkout. Install the exact dependency tree with `npm ci`, then run `npm run verify` before opening a pull request.

Node 24 lets the package tooling and integration tests run directly as native `.mts` files. If another package manager moved or replaced `node_modules`, restore the committed dependency tree with:

```bash
npm ci
npm run verify
npm run docs:dev
```

To preview the production documentation build locally:

```bash
npm run docs:build
npm run docs:preview
```

Every build embeds the first-party language adapters of the `stele-languages` release pinned in `internal/stele/languages.pin.json`, so building needs read access to the releases of the private `withpoise/stele-languages` repository. Authenticate with `gh auth login`, or set `GH_TOKEN` or `STELE_RELEASE_TOKEN` to a token that can read them. `npm run languages:stage` (run by `npm test` and `npm run build`) downloads the pinned asset once into the gitignored `.cache/stele-languages/`, verifies it against the pin, and stages it for embedding; a fresh checkout compiles without it, but the Go tests and every executable need it. To move to a new adapter release, update the pin with the release's manifest and the SHA-256 from its `.sha256` file, and check that `npm run verify` passes: packing proves the embedded adapters against the canonical and recorded conformance cases. The recorded cases in `fixtures/language-adapter/recorded/` are the adapters' answers that Stele's own tests rely on; regenerate one only after reviewing the change in binding it shows.

Useful contributor commands:

| Command | Purpose |
|---|---|
| `npm run build` | Stage the pinned language adapters and compile the native `dist/stele` executable |
| `npm run languages:stage` | Download, verify, and stage the pinned language adapters for embedding |
| `npm run lint` | Run the pinned Go and TypeScript lint policies |
| `npm run typecheck` | Run Go vet and strict TypeScript checking |
| `npm run type-coverage` | Require 100% TypeScript type coverage |
| `npm run test:coverage` | Run every Go test once with the race detector, and require 100% core coverage |
| `npm run test:node` | Test the installed CLI from Node |
| `npm run test:package` | Test the packed-package boundary in Go |
| `npm run verify` | Run the complete local CI gate |
| `npm run docs:build` | Build the documentation site |

Keep `cmd/stele/main.go` as a small composition root. Put private product code in `internal/stele` while it remains one cohesive verifier package. Place Go tests beside their implementation using the standard `foo_test.go` naming convention. Split packages only when a component has an independent responsibility and dependency direction, such as a future report server or another specification adapter.

The package distribution smoke test uses the `integration` build tag because it runs npm and builds a separate consumer project.

Tests never run Git in this repository. Git exports `GIT_DIR`, `GIT_INDEX_FILE`, and other `GIT_` variables to its hooks, pointing at the repository being committed to, and a Git command that inherits them acts on that repository whatever its working directory. The pre-commit hook clears them before `npm test`, each test process clears them on start (`TestMain` in Go, the top of `tests/cli.test.mts`), and Go tests create fixture repositories only through `fixtureGit`, which pins Git to the fixture's own `.git` directory. `TestFixtureGitNeverReachesTheInheritedRepository` reruns the fixture repository tests with these variables pointing at a sentinel repository and requires it to be unchanged.

`npm ci` installs the repository's Git hooks. The `next` branch carries the Poise CLI preview. Use Conventional Commit subjects such as `ci(release): add npm publishing workflow`, and branch names such as `feat/my-change` or `release/0.1.0-rc.1`. The commit hook checks the subject, the push hook checks the branch name, and the required CI lint job checks branch name, pull request title, and commit subjects. The hooks provide early feedback; CI is the merge gate.

Changes to verification behavior need meaningful tests for both success and failure paths. The coverage gate requires 100% statement coverage for the Go core, while assertions and review remain responsible for test quality. `golangci-lint` 2.13.2 enforces Go formatting, correctness, modernization, and readability rules. ESLint, the TypeScript compiler, and `type-coverage` enforce the corresponding MTS quality gates.

Consumer fixtures use TypeScript or Go. Preserve their existing behavioral IDs. Code that implements a requirement uses `@implements req.…` beside a compatible declaration; a test that verifies a scenario uses `@verifies scn.…` beside an independently selectable named test, a TypeScript `test(...)` call or a Go `TestXxx` function. Stele verifies its own implementation this way, using the published package pinned as the `stele-published` development dependency:

1. Plan a change under `openspec/changes/<change>/`: proposal, delta specs with Verification-IDs, a design, tasks, and the change's own version 2 `linkage-plan.json` whose evidence entries the maintainer approved with `stele approve`. Check it with `npm run stele:published -- verify --stage proposal --change <change>`.
2. Implement it on the same branch, and merge the change complete: approved, implemented, and passing. Review the plan on the branch or in a draft pull request. CI checks every active change at the implementation stage, so a plan-only or partly implemented change fails every pull request once it is on `main`. Until a release contains the behavior the change relies on, check it with the local build: `npm run stele -- check --change <change>`.
3. Archive the change with the `stele-archive` skill once all its tasks are complete, usually in the pull request that finishes it: `npm run stele:published -- validate --change <change>`, then `npx openspec archive <change> --yes`, then `npm run stele:published -- annotate --specs --targets-from openspec/changes/archive/<date>-<change>` (OpenSpec drops the annotation line from newly created specifications, and keeps only the first line of merged ones, so this restores the annotation and each capability's targets), then `npm run stele:published -- validate --specs`. OpenSpec merges its specs into `openspec/specs/` and moves the change, including its linkage plan, to `openspec/changes/archive/`.
4. CI runs two Stele gates on GitHub-hosted macOS 26, for pull requests and pushes to `main`, each as its own job in parallel with the tests, so one gate never hides the other:
   - `npm run verify:self` builds the CLI under test and runs `stele check --specs` with the published package: IDs, annotations, and validation of all archived behavior, judged by a verifier the pull request cannot change.
   - `npm run check:changes` runs `stele check --change <change>` with the Stele built from the same commit for every active change: plan completeness and approval, IDs, annotations, anchors, removed behavior, and evidence. Only the local build understands a change that uses features the published package lacks; it grades itself until the next release moves the change under `verify:self`. The current specifications are left to `verify:self`, so the two gates do not run the same tests twice.

   Run both locally before you push. In GitHub Actions, findings of both gates appear as annotations on the pull request diff.

`stele.config.json` has no default change, so plain `stele verify` requires `--change` or `--specs`.

See [Build a verified change](docs/guide/verified-change.md) for the complete workflow.

## CI runners

All workflows use GitHub-hosted macOS 26 runners. The release cross-compiles Linux binaries. Run `npm run verify` on Linux to catch platform-specific regressions. Only trusted, same-repository pull requests have access to checks that need private dependencies. Drafts skip lint and verify. The summary job posts one comment per non-draft pull request using the job token.

The workflow guard tests require GitHub-hosted macOS 26 for the release and the gates. The release installs its pinned npm in the job's temporary directory.

## Releases

Release source changes through a reviewed pull request into `main`. The [release workflow](.github/workflows/release.yml) runs when a version tag such as `v0.1.0-rc.16` points to a commit on `main`. It checks that the tag matches `package.json`, runs the complete verification and documentation build, packs the main package `@jensvansteen/stele-spec` and the four platform packages (`@jensvansteen/stele-darwin-arm64`, `-darwin-x64`, `-linux-arm64`, `-linux-x64`, each with one binary) from one build, publishes them, checks that they are private, and then creates a GitHub Release for the same tag with the four binaries and five archives.

Stele is private. Releases publish only to GitHub Packages (`https://npm.pkg.github.com`) with `secrets.STELE_PACKAGES_TOKEN`, a classic personal access token for jensvs's user-owned `@jensvansteen` packages with `write:packages` and `read:packages`; the workflow requests no OIDC token and publishes nothing to npmjs.com. The repository's `package.json` stays `private`, so `npm publish` from a checkout refuses; only the packed manifests, which name GitHub Packages in `publishConfig`, are publishable. `scripts/publish-packages.mts` publishes the platform packages before the main package. A prerelease uses the `next` dist-tag and a GitHub prerelease; until a stable version exists, it also moves `latest` to the new candidate so a plain `npm install @jensvansteen/stele-spec` resolves to it. A stable version uses `latest` and a normal GitHub Release. A version that is already published with the same archive is skipped and one with a different archive fails, so a release that failed after publishing some packages can run again: re-run the failed workflow run.

After publishing, `scripts/package-visibility.mts` asks GitHub for the visibility of each of the five packages and fails the release, naming the package, unless all are `private`, or when it cannot read the visibility. Every package keeps its `repository` link to this private repository, which makes new packages private and linked here. If a package is not private, make it private in its package settings and re-run the workflow. The visibility step uses the same `STELE_PACKAGES_TOKEN` as `GH_TOKEN`. The organization repository's `GITHUB_TOKEN` cannot publish to or read these user-owned packages.

Consumers need read access to all five packages. A person uses a classic personal access token with `read:packages`; consuming workflows also use a classic PAT from an account with read access to all five packages. The public `stele-spec` candidates rc.1 to rc.7 were removed from npmjs.com. This repository's `stele-published` self-verification pin is a released `@jensvansteen/stele-spec` from GitHub Packages, so `npm ci` here reads them too: the committed `.npmrc` points the `@jensvansteen` scope at GitHub Packages and takes the token from `NODE_AUTH_TOKEN`, a classic personal access token with `read:packages` locally. CI and documentation builds run [scripts/install-ci.sh](scripts/install-ci.sh) with read access to this repository. It verifies the CLI and host platform archives from the pinned GitHub Release against `package-lock.json` before caching them for `npm ci`. Move the pin to a newer release with `npm install --save-dev --save-exact stele-published@npm:@jensvansteen/stele-spec@<version>` when a gate needs behavior that release added.

Configure these Actions secrets on `withpoise/stele` before running CI or a release:

- `STELE_PACKAGES_TOKEN`: a classic PAT with `read:packages` and `write:packages`, owned by an account with access to all five `@jensvansteen` packages. Only the release job requires this secret. It checks for it before checkout and uses it as `NODE_AUTH_TOKEN` for npm and `GH_TOKEN` for package visibility checks.
- `STELE_RELEASE_TOKEN`: read access to private release assets and source in `withpoise/stele-languages` and `withpoise/stele-ui`. It remains separate from the package-registry token.

The automatic repository `GITHUB_TOKEN` still handles repository operations such as CI run lookup, PR summaries, check publication, and GitHub Release creation. It does not authenticate the user-owned package registry. Never put either secret's value in a tracked file or log.

A release that changes the bundled OpenSpec version follows the [OpenSpec upgrade checklist](docs/reference/versions.md#upgrading-openspec-is-a-stele-release) first.

Never reuse or move a published version tag. Update both `package.json` and `package-lock.json` for each new candidate or final release, merge the change, then create the matching tag on `main`. After the workflow succeeds, confirm the GitHub release and the dist-tags with `npm view @jensvansteen/stele-spec dist-tags`, with the `.npmrc` from [Getting started](docs/guide/getting-started.md#set-up-a-project).

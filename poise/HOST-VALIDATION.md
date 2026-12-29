# Poise CLI next local validation

Use Node 24, npm and Go. From the root of the next worktree, run the following in zsh.

```zsh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
(
  set -e
  cd poise
  npm ci --ignore-scripts
  npm run build
  npm test
  npm run pack:cli -- --reuse-native
  archive="dist/withpoise-cli-$(node -p 'require("./package.json").version').tgz"
  (cd dist && shasum -a 256 -c "${archive##*/}.sha256")
  node ci/trial.mjs "$archive"
  node ci/upgrade.mjs "$archive"
  node ci/browser-trial.mjs "$archive" 1.62.0
  node ci/browser-trial.mjs "$archive" 1.63.0
  npm publish "./$archive" --dry-run --ignore-scripts --access public --tag next
  npm run starter
  node ci/test-starter.mjs
)
```

The first trial installs the archive in two clean directories with npm offline.
The upgrade trial downloads two checksum-pinned public predecessors. To use
local copies instead, pass their paths after the candidate in release order.
It tests the verifier, a regression and repair, review requirements, screen
links, missing IDs and verifier corruption. The hosted workflow runs separately.

For the existing Stele gates use the usual host shell with GitHub Packages read access.

```zsh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run lint
git diff --cached --check
git diff --cached --stat
# Only after review and authorization
git commit -m "feat(cli): add Poise next with linked documents and external browser journeys"
```

Keep normal commit hooks enabled. The Poise workflow tests the packed CLI on GitHub Actions. Publication is a separate maintainer decision. Only the generated preview archive is distributable.

## Native assertion linkage

From the repository root with Node 24 and dependencies installed, run the following.

```zsh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
go test ./internal/poise ./cmd/poise
npm run verify
cd poise
npm run build
npm test
npm run pack:cli -- --reuse-native
```

In a disposable device project, follow ADAPTERS.md to exercise both platform builds. Verify that changing a checked value requires review and skipping a linked assertion produces incomplete evidence even if the method passes.

For comparison diagnostics, use synthetic numeric data. Run the same intentional failure with and without capture enabled, then restore the fixture. The command should exit 1 both times.

```zsh
unset POISE_FAILURE_VALUES
poise check --save --json
poise show --rule "$RULE_ID" --last
poise coverage --rule "$RULE_ID" --last --json
POISE_FAILURE_VALUES=0 poise check --save --json
poise show --rule "$RULE_ID" --last --json
```

Check that the failure includes a numeric comparison by default and omits it with capture disabled. Confirm the failure points at the original call site and that later unexecuted assertions stay incomplete.

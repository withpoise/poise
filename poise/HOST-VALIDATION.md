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
  node ci/trial.mjs dist/withpoise-cli-1.0.0-next.1.tgz
  node ci/browser-trial.mjs dist/withpoise-cli-1.0.0-next.1.tgz 1.62.0
  node ci/browser-trial.mjs dist/withpoise-cli-1.0.0-next.1.tgz 1.63.0
  npm publish ./dist/withpoise-cli-1.0.0-next.1.tgz --dry-run --access public --tag next
  npm run starter
  node ci/test-starter.mjs
)
```

The trial installs the archive in two clean directories with npm offline.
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

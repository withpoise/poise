# Journey outcomes · 22 December 2026

Includes outcome reconciliation, explicit fingerprint repairs and local Playwright helpers. Run from the root of this worktree using Node 24.

```zsh
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run lint
npm run verify
npm run docs:build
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
)
git diff --cached --check
git diff --cached --stat
# After authorization only
git commit -m "feat(cli): connect journey outcomes to rules"
```

# Hosted CI migration · 2026-12-20

Draft for review only. Review changed verification requirements with Jens before committing. Do not bypass hooks or publish. Validate the hosted jobs on private branches before disconnecting the five runner services. A workflow change alone cannot revoke runner access.

```zsh
cd "$(git rev-parse --show-toplevel)"
export MISE_GO_VERSION=1.24.13 MISE_GOLANGCI_LINT_VERSION=2.13.2
npm ci
npm run lint
git diff --cached --check
git diff --cached --stat
# After authorization only
git commit -m "chore: prepare hosted CI and sanitize public examples"
```

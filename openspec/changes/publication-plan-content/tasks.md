## 1. Approval and setup

- [ ] 1.1 Show the plan with `stele approve --change publication-plan-content --show`, get Jens's explicit approval of the levels, and record it; verify `stele verify --stage proposal --change publication-plan-content` reports no `PLAN_UNAPPROVED`.
- [ ] 1.2 Confirm `github-integration` is implemented on this branch (it is, on `feat/agent-events`) and decide open question 1 of design.md (merge into core pull request 128 or stack); verify `go test ./internal/stele -run GitHub` passes before any edit.

## 2. Core

- [ ] 2.1 Add `GitHubCheckOutput` (`title`, `summary`, `annotations`, never `null`) to `GitHubCheckRun` in `github_checks.go`, remove the unexported `annotations` and `summary` fields, and make `publishCheckRun` build every request from `Output`; verify the plan-equals-requests test against the stand-in API passes and the existing batch and update tests still pass.
- [ ] 2.2 Set the document's `schemaVersion` to `2`, add `limits` from the existing batch constants, and keep `title`, `annotations`, and `annotationsLeftOut`; verify the offline plan, version, and limits tests pass.
- [ ] 2.3 Add `fixtures/github-publication/v2` (inputs and `expected.json` with generic example scopes), `tools/githubfixtures` with a `--check` mode, the Go test that runs the same check, and the `files` entry of `package.json`; verify `go run ./tools/githubfixtures --check` passes and fails after one byte of `expected.json` changes.

## 3. Documentation and installed-CLI test

- [ ] 3.1 Document the version 2 document in `docs/reference/cli.md` (the `output` and `limits` fields, the stability rule, the slicing sequence, exact-text rule for publishers) and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 3.2 Add the installed-CLI test of the printed plan to `tests/cli.test.mts` (two runs, equal bytes, `output` equal to the files); verify it passes.

## 4. Gates

- [ ] 4.1 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change publication-plan-content`.
- [ ] 4.2 Hand the shape to the Stele Cloud `github-app` change: point its design at `fixtures/github-publication/v2` and replace its `annotations: planned N, sent 0` fallback; verify by reading the fixture from the packed package in a scratch consumer test.

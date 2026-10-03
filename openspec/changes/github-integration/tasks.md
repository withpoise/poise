## 1. Approval and setup

- [x] 1.1 Show the plan with `stele approve --change github-integration --show`, get Jens's explicit approval of the levels, and record it; verify `stele verify --stage proposal --change github-integration` reports no `PLAN_UNAPPROVED`.
- [x] 1.2 Confirm `agent-events` is implemented on this branch or merged first (this change reads its feed and `approvalCurrent`); verify `stele events --json` works on the branch.

## 2. Core

- [x] 2.1 Add `sourceRange` to requirements and scenarios in the specification parser and the review snapshot, outside `reviewDigestInput`; regenerate `fixtures/review-snapshot/v1` with `go run ./tools/reviewfixtures` and verify digests are unchanged and the range test passes.
- [x] 2.2 Add `github_api.go` (net/http client, token from `GITHUB_TOKEN` only, https except loopback, `Link` pagination with a page bound, timeouts, one redactor) and the `github` configuration key with strict decoding; verify `github_api_test.go` against an httptest stand-in, including the planted-token cases.
- [x] 2.3 Add `github_cli.go` (`stele github publish --from --base --dry-run --output-file --json`, skip reasons, fork detection, failure collection, exit codes, the publication document) and help text; verify `github_cli_test.go` for skip, dry-run determinism, and exit codes.
- [x] 2.4 Add `github_checks.go` (report and summary pairing, conclusion, annotations in batches of 50 up to 500, update of an existing run, placeholder name and title); verify `github_checks_test.go`.
- [x] 2.5 Add `github_comments.go` (paginated review comments, reply roots, head-commit and side rules, innermost range lookup, no bodies); verify `github_comments_test.go`.
- [x] 2.6 Add `github_labels.go` (touched changes since the merge base, label derivation from approvals, events, and `approvalCurrent`, reconciliation of the four managed labels, placeholder definitions) and `github_dispatch.go` (added event files between `before` and head, payloads, off by default); verify `github_labels_test.go` and `github_dispatch_test.go`, including the GitHub-approval case with byte-identical repository files.

## 3. CI and documentation

- [x] 3.1 Make `scripts/check-changes.mjs` also write `--report-file` beside each summary, keep the `pr-summary` job's input working, and add the `stele-github` job (needs `check-changes`, job token only, `checks: write`, `pull-requests: write`, `issues: write`, `contents: read`, trusted non-draft pull requests and pushes); verify the workflow guard tests and a dry run on this branch's pull request.
- [x] 3.2 Document the job, permissions, skip behavior, dispatch and deduplication, `--annotations never` with check runs, and the surfaces pending design in `docs/guide/continuous-integration.md`; `stele github publish` and the `github` key in `docs/reference/cli.md`; `sourceRange` in the snapshot reference; `CHANGELOG.md`; verify `npm run docs:build`.
- [x] 3.3 Add the installed-CLI test in `tests/cli.test.mts` against a Node stand-in API; verify it passes.

## 4. Gates

- [x] 4.1 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify`, `npm run stele -- check --change github-integration`, and, because the snapshot changes, the renderer tests with `STELE_EMBED_REVIEW_UI=1`.

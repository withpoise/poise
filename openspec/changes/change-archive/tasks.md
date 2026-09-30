## 1. Specification changes projection

- [ ] 1.1 Record RENAMED `TO` names and each delta requirement's section in the parser; add `review_spec_changes.go` computing `specChanges` with `before`/`after` blocks; add the field to `ReviewSnapshotV1` and the digest input; verify `review_spec_changes_test.go`.
- [ ] 1.2 Add the `revise` fixture project and regenerate `fixtures/review-snapshot/v1` with `go run ./tools/reviewfixtures`; verify `--check` and the fixture README.

## 2. Archive eligibility

- [ ] 2.1 Add `archive.go` with `ArchiveEligibility` (plan, evidence, check, review, worktree blockers in deterministic order); verify `archive_test.go` for every blocker and the eligible case with a temporary git repository.

## 3. Archive execution and command

- [ ] 3.1 Add digest-checked `ArchiveChange` under the mutation lock: stale conflict, blocked refusal, bundled OpenSpec archive, in-process annotate repair, history manifest check; verify the stub-runner unit tests and the real OpenSpec integration test.
- [ ] 3.2 Add `stele archive` (`archive_cli.go`, help text, option parsing) with dry-run, JSON, and approval-mode rules including `approval.agents: false`; verify `archive_cli_test.go`.

## 4. Host routes

- [ ] 4.1 Add `review_host_archive.go` with `GET/POST api/archive`, the `{ error: { code, message } }` bodies, 404 `unavailable`, and one wiring point in the host (A's hook after rebase); verify `review_host_archive_test.go`.
- [ ] 4.2 Add `POST api/ui-approve` through `approveUIMappings` with phase-bound digest, `via: local-review`/`remote-review`, and accept both in UI plan validation; verify the host tests and the existing UI approval tests.

## 5. Documentation and gates

- [ ] 5.1 Document `stele archive` in `docs/reference/cli.md`, the routes and `specChanges` in `docs/guide/mcp-review.md`, update the `stele-archive` skill to use `stele archive`, and add `CHANGELOG.md` entries; verify `npm run docs:build`.
- [ ] 5.2 Anchor every requirement and evidence entry; verify `npm run verify`, `npm run stele -- check --change change-archive`, and, because review is touched, the renderer-only tests with `STELE_EMBED_REVIEW_UI=1`.

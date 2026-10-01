## 1. Contract and validation

- [x] 1.1 Add `advisory.go` with the AdvisoryV1 types (including optional `overview.impact`), strict decoding, `{ code, message, path? }` problems with `ADVISORY_*` codes, limits, plain-text and restricted Markdown v1 checks (`validateAdvisoryDocument`), and the snapshot checks (`validateAdvisoryAgainst`: change, phase, requirement IDs and duplicates, `changedFiles` or present plan artifact paths); verify `advisory_test.go` for acceptance, the change-level impact, and every rejection.

## 2. Storage, projection, and isolation

- [x] 2.1 Add `isAdvisoryPath` and the canonical temp-file-and-rename writer for `openspec/changes/<change>/advisory/<phase>.json`; verify replacement leaves the other phase byte-identical.
- [x] 2.2 Exclude advisory files from `reviewedDigest` (`inputs.go`), `reviewChangeSet` (`review_git.go`), and `WORKTREE_DIRTY` (`archive.go`).
- [x] 2.3 Add the optional `advisory` field to `ReviewSnapshotV1` as the flat object (`{ state, ...AdvisoryV1 }` or `{ state: "invalid", problems }`), projected in `finalizeReview` after `full.Digest`, not in `reviewDigestInput`; confirm `go run ./tools/reviewfixtures --check` is unchanged; verify the digest, stale, invalid, and verdict-isolation tests.

## 3. Generation and recording

- [x] 3.1 Parse `advisory.command`/`timeoutSeconds` in `stele.config.json` strictly.
- [x] 3.2 Add `advisory_generate.go`: input (whole-change snapshot without `advisory`, bounded diffs through the host's diff function), the non-blocking project advisory lock, the process-group runner with timeout, context cancellation, 1 MiB output and 4 KiB stderr bounds, core-stamped fields, validation, and the locked write; verify with stand-in advisor scripts for success, failure, timeout, invalid output, and bounds.
- [x] 3.3 Add `stele advise` (`advisory_cli.go`, help text): `--change`, `--phase`, `--json`, `--print-input`, `--record FILE`, exit codes `0`/`1`/`2`; verify `advisory_cli_test.go`.
- [x] 3.4 Add the MCP tool `stele_record_advisory` (schema, digest guard, `requestedBy` `mcp`); verify in `mcp_tools_test.go` and update the tool list tests.

## 4. Host routes

- [x] 4.1 Add `review_host_advisory.go` registering `GET api/advisory` (advisory object, `404 unavailable` when none) and `POST api/advise` (stored advisory object) through `workspaceHostRoutes`, with `requestedBy` from `hostActor`, `409 stale`/`busy`, `404 unavailable`, `422 failed` (failure or timeout) and `422 invalid` with problems, request-context cancellation, and `api/advise` in the session's routes only when a command is configured; workspace host only; verify `review_host_advisory_test.go` and the session route list.

## 5. Example advisor and documentation

- [x] 5.1 Add `scripts/advisory/claude-advisor.mjs` and `advisory-prompt.md` (shipped through `files`); verify the e2e test in `tests/cli.test.mts` with a stand-in `claude` on `PATH`.
- [x] 5.2 Add `docs/guide/advisory-review.md` (advisory, model-authored, input-bound, never a verdict; setup; agent path), `docs/reference/advisory.md` (AdvisoryV1, limits, input, routes, MCP tool), `stele advise` and the `advisory` key in `docs/reference/cli.md`, the routes in `docs/guide/mcp-review.md`, the docs sidebar, and `CHANGELOG.md` (Unreleased); verify `npm run docs:build`.

## 6. Gates

- [x] 6.1 Anchor every requirement (`@implements`) and evidence entry (`@verifies`); verify `npm run verify`, `npm run stele -- check --change advisory-assessment`, and, because review and MCP are touched, the renderer-only tests with `STELE_EMBED_REVIEW_UI=1`.

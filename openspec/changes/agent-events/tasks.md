## 1. Approval and setup

- [ ] 1.1 Show the plan with `stele approve --change agent-events --show`, get Jens's explicit approval of the levels, and record it; verify `stele verify --stage proposal --change agent-events` reports no `PLAN_UNAPPROVED`.

## 2. Event contract, storage, and isolation

- [x] 2.1 Add `events.go`: the EventV1 types and kinds, canonical encoding, content-derived IDs, the injectable `eventClock` with `max(now, newest + 1 ms)` ordering, the temp-file-and-rename writer `appendEvent`, and the validating reader with `{ code, message, path }` problems; verify `events_test.go` for ordering in one millisecond, tamper detection, and byte-identical archived files.
- [x] 2.2 Rename `isAdvisoryPath` to `isCoordinationPath` covering `advisory/` and `events/`, used by `reviewedDigest`, `reviewChangeSet`, and `WORKTREE_DIRTY`; verify the digest and `changedFiles` test and the malformed-event `check` test.

## 3. Decision points

- [x] 3.1 Write `plan.approved` and `plan.rejected` from `ApprovePlanEntries`, `review.recorded` from `RecordReviewDecision`, `ui.approved` from `approveUIMappings`, and `change.archived` from `ArchiveChange` (into the archived directory), each under the held lock and only on success; verify `events_decisions_test.go` across CLI, MCP, and host entry points, including the remote login and the refused-decision case.
- [x] 3.2 Parse `agents.onPlanApproved` strictly, add `--start`/`--no-start` to `stele approve`, `startImplementation` to `api/approve` (both hosts) and `stele_approve_plan`, record the resolved boolean in the event only; verify the decision ID and `approval-log.json` are unchanged by the intent and the invalid-policy exit code.

## 4. Consumers of events

- [x] 4.1 Add `stele events` (`events_cli.go`: `--since`, `--change`, `--kind`, `--json`, `--wait`, `--timeout`, derived `approvalCurrent`) with help text; verify the CLI tests and the installed-CLI test in `tests/cli.test.mts` for `--wait`.
- [x] 4.2 Add `review_host_events.go` with `GET api/events` through `workspaceHostRoutes` and the session route listing; verify `review_host_events_test.go`.
- [x] 4.3 Add the MCP tool `stele_list_events`; verify the MCP tests and the tool list tests.
- [ ] 4.4 Add the event and reviewer note steps to the `stele-apply` template and the installed copy in `.agents/skills/`; verify `init_test.go`.

## 5. Contract gaps found by the first renderer

- [x] 5.1 Make `repository.dirty` ignore event files: `gitState` reads the null-separated Git status with all untracked files, strips the project's prefix inside a larger repository, and skips `events/` paths; verify `events_test.go` for the clean, dirty, and nested cases and `TestGitState`.
- [x] 5.2 Add `limit` to `api/events` and refuse a limit that is not a positive whole number; verify `review_host_events_test.go`.
- [x] 5.3 Add `agents.onPlanApproved` to `api/session`; verify `review_host_workspace_test.go`.
- [ ] 5.4 Answer `startImplementation` from `api/approve` in place of the removed `implementRequest`; verify `review_host_events_test.go`.

## 6. Withdraw agent requests

- [ ] 6.1 Remove request files and `requests/` handling, `stele requests`, the request MCP tools, `api/requests` and `api/requests/withdraw`, the `request.*` events and `canWithdraw`, the claim lock rule, and the `requests/` exclusion from `repository.dirty`; verify `go vet` and that no request name remains in code, tests, skills, or docs.
- [ ] 6.2 Record `startImplementation` as a boolean in `plan.approved` and remove the implement request an approval opened; verify `events_decisions_test.go`.

## 7. Reviewer annotations

- [ ] 7.1 Add `annotations.go`: the annotation types, the per-user store location (macOS application support, Linux state directory) as an overridable function, the lock, the atomic read-modify-write with refusal of an unreadable store, and `CreateAnnotation` with its validation; verify `annotations_test.go` for the location, project separation, the unreadable store, the digest and verdict isolation, and every refusal.
- [ ] 7.2 Add anchor re-resolution (`current`: matches, moved, changed with fallback, missing) through the specification parser; verify `annotations_resolve_test.go`.
- [ ] 7.3 Add `review_host_annotations.go` with the four routes, the author from `hostRequester`, the `DELETE` same-origin rule in `authorize`, and the session route listing; verify `review_host_annotations_test.go` and the host guard tests.
- [ ] 7.4 Add `stele annotations` and `stele annotations clear` with help text; verify `annotations_cli_test.go`.
- [ ] 7.5 Add `stele_list_annotations` and `stele_clear_annotations`; verify `mcp_annotations_test.go` and the tool list tests.

## 8. Documentation and gates

- [ ] 8.1 Update `docs/guide/agents.md`, `docs/reference/events.md` (events, annotations, routes, MCP tools), `docs/reference/cli.md`, `docs/guide/mcp-review.md`, the sidebar, and `CHANGELOG.md`; verify `npm run docs:build`.
- [ ] 8.2 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change agent-events`, with only plan approval failing.

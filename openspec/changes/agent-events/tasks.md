## 1. Approval and setup

- [x] 1.1 Show the plan with `stele approve --change agent-events --show`, get Jens's explicit approval of the levels, and record it; verify `stele verify --stage proposal --change agent-events` reports no `PLAN_UNAPPROVED`.

## 2. Event contract, storage, and isolation

- [x] 2.1 Add `events.go`: the EventV1 types and kinds, canonical encoding, content-derived IDs, the injectable `eventClock` with `max(now, newest + 1 ms)` ordering, the temp-file-and-rename writer `appendEvent`, and the validating reader with `{ code, message, path }` problems; verify `events_test.go` for ordering in one millisecond, tamper detection, and byte-identical archived files.
- [x] 2.2 Rename `isAdvisoryPath` to `isCoordinationPath` covering `advisory/`, `events/`, and `requests/`, used by `reviewedDigest`, `reviewChangeSet`, and `WORKTREE_DIRTY`; verify the digest and `changedFiles` test and the malformed-event `check` test.

## 3. Decision points

- [x] 3.1 Write `plan.approved` and `plan.rejected` from `ApprovePlanEntries`, `review.recorded` from `RecordReviewDecision`, `ui.approved` from `approveUIMappings`, and `change.archived` from `ArchiveChange` (into the archived directory), each under the held lock and only on success; verify `events_decisions_test.go` across CLI, MCP, and host entry points, including the remote login and the refused-decision case.
- [x] 3.2 Parse `agents.onPlanApproved` strictly, add `--start`/`--no-start` to `stele approve`, `startImplementation` to `api/approve` (both hosts) and `stele_approve_plan`, record `{ value, source }` in the event only; verify the decision ID and `approval-log.json` are unchanged by the intent and the invalid-policy exit code.

## 4. Requests

- [x] 4.1 Add `requests.go`: request types and kinds, target resolution against the snapshot (attention `{ code, subject }`, requirement, scenario, review event, change), note limits, digest check, immutable storage, and `request.created`; verify `requests_test.go` for creation and both refusals.
- [x] 4.2 Add state folding (`open`, `claimed`, `done`, `declined`, `blocked`, derived `stale`, earliest claim wins, digest currency), `claimRequest`, `answerRequest`, and `withdrawRequest` under the mutation lock; verify the state sequence, staleness, concurrent claim (two goroutines with separate lock handles), answer refusals, and withdrawal.
- [x] 4.3 Add `refuseWhileClaimed` to the approval, review, UI approval, and archive services, the `plan` request `done` rule, and the implement request a start intent opens; verify the refused agent approval with byte-identical files and the single implement request.

## 5. Consumers

- [x] 5.1 Add `stele events` (`events_cli.go`: `--since`, `--change`, `--kind`, `--json`, `--wait`, `--timeout`, derived `approvalCurrent`) and `stele requests` (`requests_cli.go`: list, create, claim, answer, withdraw, exit codes) with help text; verify the CLI tests and the installed-CLI tests in `tests/cli.test.mts` for `--wait` and the claim and answer round trip.
- [x] 5.2 Add `review_host_events.go` with `GET api/events`, `GET api/requests`, `POST api/requests`, and `POST api/requests/withdraw` through `workspaceHostRoutes`, requester from `hostActor`, `403`/`409`/`400` refusals, and session route listing; verify `review_host_events_test.go`.
- [x] 5.3 Add the MCP tools `stele_list_events`, `stele_list_requests`, `stele_claim_request`, and `stele_answer_request` with provenance `mcp`; verify `mcp_tools_test.go` and update the tool list tests.
- [x] 5.4 Add the event and request steps to the `stele-apply` template and the installed copy in `.agents/skills/`; verify `init_test.go`.

## 6. Documentation and gates

- [x] 6.1 Add `docs/guide/agents.md` (events, requests, start intent, state over events, pulling before claiming, the human-only rule while claimed), `docs/reference/events.md` (EventV1, request schema, routes, MCP tools), `stele events`/`stele requests` and the `agents` key in `docs/reference/cli.md`, the routes in `docs/guide/mcp-review.md`, the sidebar, and `CHANGELOG.md`; verify `npm run docs:build`.
- [x] 6.2 Anchor every requirement (`@implements`, at most six per declaration) and evidence entry (`@verifies`); verify `npm run verify` and `npm run stele -- check --change agent-events`.

## 7. Contract gaps found by the first renderer

- [x] 7.1 Make `repository.dirty` ignore event and request files: `gitState` reads the null-separated Git status with all untracked files, strips the project's prefix inside a larger repository, and skips `events/` and `requests/` paths; verify `events_test.go` for the clean, dirty, and nested cases and `TestGitState`.
- [x] 7.2 Add `limit` to `api/events` and refuse a limit that is not a positive whole number; verify `review_host_events_test.go`.
- [x] 7.3 Add `agents.onPlanApproved` to `api/session`; verify `review_host_workspace_test.go`.
- [x] 7.4 Return the opened implement request from the approval and add `implementRequest` to the hosts' `api/approve` response; verify `review_host_events_test.go`.
- [x] 7.5 Add `canWithdraw` and the `reviewer` parameter to the request routes through one shared withdrawal rule; verify `review_host_events_test.go`.
- [x] 7.6 Update `docs/reference/events.md`, `docs/guide/agents.md`, and `CHANGELOG.md`; verify `npm run docs:build`, `npm run verify`, and `stele check --change agent-events` with only plan approval failing.

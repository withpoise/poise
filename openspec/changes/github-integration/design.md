## Context

See proposal.md for motivation. What exists:

- `stele check|validate|verify` write a JSON report (`--report-file`), a Markdown pull request summary (`--summary-file`, `--summary-base`, `--step-summary`), and workflow-command annotations (`--annotations github`). `scripts/check-changes.mjs` writes one summary per active change to `artifacts/pr-summary/`, and the `pr-summary` job posts them as one comment with `gh api` and only the job token. Gates run on the self-hosted `stele-mac` runners; forked pull requests never reach them.
- `agent-events` (this change depends on it) adds the committed event feed below each change, derived `approvalCurrent`, and requests. Events are notifications; authority stays in `linkage-plan.json`/`approval-log.json` and the review record.
- Core already makes outbound HTTP with the standard library and no SDK (`artifacts_push.go`, SigV4 to S3-compatible storage), with credentials only from the environment.
- `stele-ui` `github-backed-review` reads threads with the user's `gh` in the review UI host and maps them to requirements "only through snapshot-supplied line ranges"; it raised the missing ranges as a Stele contract gap (its task 1.2), and plans a user-confirmed `stele:plan-approved` label.
- Jens will design the GitHub-facing presentation (2026-10-03). This change is plumbing and data.

## Goals / Non-Goals

**Goals:** a single CI command that turns gate output and committed events into GitHub check runs, labels, and dispatches with the job token; a deterministic comment-to-ID mapping shared with the review UI; graceful absence everywhere else; no token exposure; no GitHub state flowing back into Stele decisions.

**Non-Goals:** see proposal.md. In particular no App, no webhooks, no linked-issue mirroring, no new presentation.

## Decisions

### 1. One command, in its own job, after the gates

`stele github publish --from DIR` reads what the gates wrote; it never runs tests or verification itself. It runs in a separate `stele-github` job (`needs: check-changes`), like `pr-summary`, so the job holding `checks: write`, `pull-requests: write`, and `issues: write` never holds `STELE_RELEASE_TOKEN` or any other secret, and the gates never hold write permissions. The job checks out the head commit with history (for the merge base and the events) and runs the Stele built from that commit (or the published one in consumer projects).

`check-changes.mjs` adds `--report-file artifacts/stele/<change>.json` beside its existing `--summary-file`, now `artifacts/stele/<change>.md` (the `pr-summary` artifact path is kept by copying or by pointing the comment job at the new directory; task 3.1). Pairs are matched by file name stem; a report without a summary still gets a check run with an empty output text.

- Alternative: publish from inside `stele check` when in Actions. One step fewer, but every gate would need write permissions next to the release secret, and a failing GitHub call would mix with the verdict's exit code. Rejected.
- Alternative: keep everything in workflow shell with `gh`. No core code, but the comment mapping, label derivation, and dispatch selection need Stele's parsers and event model, and would be untestable shell. Rejected; the existing comment job stays as it is.

### 2. A minimal HTTP client with the token only from the environment

`github_api.go` is about 200 lines over `net/http`: bearer token from `GITHUB_TOKEN`, `Accept: application/vnd.github+json`, `X-GitHub-Api-Version`, `Link`-header pagination with a page bound, a 30-second timeout per request, and no retries (a `403`/`429` with `Retry-After` is reported, not waited on). The base URL comes from `GITHUB_API_URL` (GitHub Enterprise works), must be `https` except on loopback (tests), and the token is never in argv. Every error string passes through one redactor that replaces the token value, as do the publication document and standard error. A planted-token test covers all outputs.

- Alternative: `go-github`. A large dependency for six endpoints. Rejected (dependency-light).
- Alternative: shell out to `gh`. `gh` is not on every runner and would put process handling and its own auth discovery in the path. Rejected for CI; `stele-ui` keeps `gh` for the interactive UI host.

### 3. Graceful absence and forks

Publishing is skipped, with exit `0` and a one-line reason on standard error, when not in Actions, without a token, without an event payload, or for a pull request whose head repository is not `GITHUB_REPOSITORY` (the job token is read-only there). On a push without a pull request, only check runs are published. A failure of one GitHub request is collected, the rest continue, and the command exits `2` at the end so the job shows red without hiding the gate's own result.

### 4. Check runs reuse the gate output as-is

One check run per scope, conclusion from the report's verdict. The output text is the summary file byte for byte, today's `pr-summary` Markdown, which is already bounded to 64,000 bytes (`Keep the summary within GitHub's limits`), inside the 65,535 characters a check run's output text allows. Annotations come from the report's findings that have a `source` (path, line), with the finding's message; at most 50 per request (GitHub's limit) and 500 per check run, with the remainder counted in the publication document. An existing check run of the same name on the head commit created by this workflow's app is updated (`GET commits/{sha}/check-runs?check_name=…`, then `PATCH`), so re-runs do not stack.

Workflow-command annotations (`--annotations github`) stay available. A project that publishes check runs can set `--annotations never` on its gates to avoid seeing findings twice; the guide says so, and nothing changes by default.

### 5. Comment mapping is data, ranges are shared

`sourceRange` is computed by the specification parser while it reads a file (heading line to the last non-blank line before the next requirement, scenario, or section heading) and added to the requirement and scenario objects of the review snapshot after the digest is computed, outside `reviewDigestInput`, so existing digests stay the same; the canonical fixtures gain the field and are regenerated with `tools/reviewfixtures`.

Publishing lists `pulls/{n}/comments` (100 per page, at most 30 pages), resolves replies to their root, and maps a root comment only when its path is a specification file, its side is `RIGHT`, and its `commit_id` is the head commit; it then looks up the innermost range at the head commit's specification parse. Everything else is `file` or `outdated`. Bodies, which are untrusted and may mention people, are never copied. The mapping is written to the publication document only; showing it in the check run or a comment is pending design.

- Alternative: use GitHub's `position` and diff hunks. Fragile and diff-relative; `line` with `side` and `commit_id` is the current API. Rejected.

### 6. Labels are derived state, written idempotently

Labels are a projection, recomputed on every publish from the head commit, never an append-only mirror of events: a missed or re-run publish converges. Touched changes are the change directories with any file changed since the merge base, active or archived at the head. `stele:plan-approved` comes from the authoritative plan approvals; `stele:start-implementation` and `stele:changes-requested` come from events plus `approvalCurrent`, because review decisions are often not committed while their events are. Only the four managed names are ever removed; all others are untouched. Missing label definitions are created (`POST /labels`) with placeholder color `ededed` and description "Managed by Stele (pending design)".

Multi-change pull requests: `plan-approved` and `archived` need every touched change ("the whole pull request is approved / archived"), `start-implementation` and `changes-requested` need any touched change ("someone has work to do"). Per-change detail is in the publication document and in dispatch payloads.

- Alternative: commit statuses (`stele/plan-approved`) instead of labels. Statuses are per commit and reset on push; loops and people filter pull requests by label. Labels now; statuses are an open question.
- Alternative: one label per change (`stele:plan-approved:reserve-books`). Precise but floods the label list. Rejected.

### 7. Dispatch because job-token labels start no workflow

GitHub does not start workflows for events caused by `GITHUB_TOKEN`, except `workflow_dispatch` and `repository_dispatch`. A label added by this job therefore cannot wake a Claude Code GitHub Action or a runner workflow in the same repository. With `github.dispatch: true`, publishing sends one `repository_dispatch` per event file added by the push (`before..after` from the event payload), event type `stele.<kind>`, payload `{ change, event, kind, startImplementation?, pullRequest? }` (within GitHub's ten-property limit). This needs `contents: write`, so it is off by default. Re-runs dispatch again; consumers deduplicate by event ID (documented). Loops that run on the self-hosted runners can instead use `stele events --wait` directly.

### 8. GitHub is never a decision source

Publishing makes no `GET` on reviews and treats labels only as the current set to reconcile. It writes nothing to the working tree. GitHub's Approve, labels, and comments therefore never reach `approval-log.json`, the review record, or a verdict. Approvals from GitHub (a `/stele approve` comment committing a record under the commenter's identity) need a GitHub App and are a later change.

### 9. Pending design

Jens designs the GitHub-facing presentation. Until then this change ships these placeholders and decides nothing visual:

| Surface | Placeholder now | Waits for |
|---|---|---|
| Check run name and title | `Stele / <scope>`, the summary's first line | naming and title design |
| Check run output text | today's pull request summary, byte for byte | check run summary layout |
| Annotation wording | the finding's existing message | annotation copy, if any |
| Comment mapping on GitHub | not shown; publication document only | how mapped threads appear (check run section, PR comment, or neither) |
| Label descriptions and colors | `ededed`, "Managed by Stele (pending design)" | label visuals |
| The `pr-summary` comment | unchanged | PR comment layout and wording |

The data behind each surface (verdicts, annotation list, mapping, label set, events) is in the publication document so a design can be implemented later without changing the plumbing.

### 10. Overlap with `stele-ui`

- `sourceRange` gives `github-backed-review` decision 10 its line ranges.
- `agent-events` gives its phase 3 decision identity (event ID, decision ID, scope, outcome, digest).
- Both changes would write `stele:plan-approved`. Core's mirror is derived and automatic in CI; `stele-ui`'s is user-confirmed from the review host. Recommended: `stele-ui` reads the core label as a GitHub label and drops its own write (open question for Jens; it is a `stele-ui` change).

### 11. Anchor placement

Each requirement is implemented by its own file's entry function (`publishCheckRuns`, `mapReviewComments`, `deriveLabels`/`reconcileLabels`, `dispatchEvents`, `skipReason`, `parseGitHubConfig`, the range computation in the specification parser), so no declaration needs more than six stacked anchors.

### 12. A change is a pull request moving through its lifecycle (design input, 3 October 2026)

Jens described the intended GitHub workflow: the plan is a draft pull request whose discussion is review comments on specification lines (mapped to requirements and scenarios, never copied into the repository); the plan decision is taken on GitHub (a pull request review Approve, later `/stele approve` through a GitHub App; Request changes as `plan.rejected`) and recorded by core in `approval-log.json` under the reviewer's Git identity; implementation commits land on the same branch; the pull request leaves draft when `stele check` passes at the implementation stage; the implementation review is again a GitHub review recorded as `review.recorded`; merging archives.

This change implements the parts that need no GitHub App and no new decision path: the comment mapping, the labels and dispatches that let a loop react, and check runs. Recording a GitHub review as a Stele decision contradicts the approved requirement "Keep GitHub state out of Stele decisions" as long as the record is written by CI with the job token: the commit would not carry the reviewer's identity, and anyone who can review could approve. It belongs with the GitHub App change, which can commit under the reviewer's identity and check their permission; that change will modify that requirement. Leaving draft on a passing implementation check and archiving on merge are follow-ups of the same change. Recorded as follow-ups, not built here.

**Several pull requests per change.** With specification stores (a specification repository separate from application repositories, one change touching several repositories), a change will have a plan pull request in the store and one implementation pull request per target repository. The data model stays open for that: the publication document names a pull request as a link record `{ repository, number, draft }` and reports per touched change what it derived, so a later version can add `target` and `role: plan | implementation` to the link and list several links per change, and "which pull requests belong to which change" stays derivable from the changes a pull request touches and the event feed. Nothing is stored per pull request.

Parts that assume one repository today: touched changes are the change directories that differ from the merge base in the same repository; labels are derived only from that repository's approvals and events; dispatches go to the same repository; comments map only to specification files of the same checkout. The store flow is not built now.

## Risks / Trade-offs

- [Token leak] → Environment only, one redactor on every output path, https enforced, planted-token tests at unit and installed-CLI level.
- [Labels raced by two runs] → Concurrency group per ref cancels superseded runs; reconciliation is idempotent.
- [GitHub outage fails the job] → Separate job; gate results unaffected; failures listed.
- [Label noise on multi-change pull requests] → Any/every rules in decision 6; detail in data.
- [Forged committed events steering labels] → `plan-approved` from approvals; `start-implementation` requires `approvalCurrent`.
- [Presentation churn after design] → Plumbing separated from rendering; placeholders listed in decision 9.
- [Duplicate dispatches on re-run] → Documented deduplication by event ID.

## Migration Plan

Additive and opt-in by adding the job. In this repository: add `--report-file` to `check-changes.mjs`, add the `stele-github` job, and leave `pr-summary` unchanged. Rollback: remove the job; labels and check runs stay on past pull requests.

## Resolved questions (Jens, 3 October 2026)

- Multi-change label rules as in decision 6.
- `dispatch` stays off by default; no labels on linked issues; no commit statuses.
- `stele-ui` reads core's `stele:plan-approved` and drops its own write (a `stele-ui` follow-up).
- `sourceRange` stays in this change.

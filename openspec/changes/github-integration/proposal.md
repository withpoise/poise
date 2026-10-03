## Why

A Stele pull request today explains itself through workflow annotations and one summary comment, posted by a shell step. GitHub cannot see Stele's verdict as a check of its own, review comments that reviewers leave on specification lines are not connected to the requirement or scenario they discuss, and the decisions `agent-events` records (plan approved, start implementation, changes requested, archived) are invisible to loops that live on GitHub: the Claude Code GitHub Action, Codex cloud, or a workflow on the self-hosted runners. Stele should publish its verdict and its events to GitHub from CI, as plumbing and data, without GitHub becoming a place where Stele decisions are made: approvals stay in the repository, and GitHub's own Approve is not a Stele approval.

## What Changes

- Add `stele github publish`, run in GitHub Actions with the job token only (no repository secret, no GitHub App). Without a token, outside Actions, or for a forked pull request it writes nothing, says why, and exits `0`, so every other Stele command stays offline. `--dry-run` computes everything offline and prints the planned writes.
- **Check runs:** one check run per checked scope on the head commit, from the report and summary files a gate already wrote (`stele check --report-file`, `--summary-file`): the verdict as the conclusion, the findings with a source as annotations on specification and code lines, and today's pull request summary as the output, unchanged. A re-run updates the check run instead of adding one.
- **Review comments → Verification-IDs:** read the pull request's review comments through the GitHub API and map each comment on a specification line to the scenario or requirement whose block contains it, or to its file, or mark it outdated. The mapping is data: it is in the command's output document, for a later presentation and for the review UI. Comment bodies are never copied.
- **Specification source ranges in review snapshots:** each requirement and scenario a review snapshot lists gains its specification path and line range, excluded from the digest, so the review UI's own GitHub adapter (`stele-ui` `github-backed-review`) maps threads with the same rule core uses in CI. This closes that change's line-range contract gap.
- **Event mirroring:** derive the pull request's Stele labels (`stele:plan-approved`, `stele:start-implementation`, `stele:changes-requested`, `stele:archived`) from the approval state and the `agent-events` feed of the changes the pull request touches, add the missing ones, and remove managed labels that no longer hold, never touching any other label. Optionally send each new event as a `repository_dispatch`, because labels added with the job token do not start other workflows.
- **Configuration:** a `github` object in `stele.config.json` turns each part on or off.
- **Presentation is pending design.** Jens will design the GitHub-facing surfaces. This change reuses the existing pull request summary as the check run output byte for byte, uses existing finding messages for annotations, and decides no new layout, wording, or visual. Check run names and titles, label descriptions and colors, and any view of the comment mapping are minimal placeholders marked pending design.

## Non-goals

- A GitHub App, OAuth, or webhooks, and `/stele approve` comment commands that would record an approval under the commenter's identity. Later, as its own change.
- Reading GitHub reviews, approvals, labels, or comments as Stele decisions, or writing any repository file from GitHub state.
- Mirroring to issues linked from the pull request. Pull request labels first.
- The review UI's GitHub backing (threads, replies, mirrored records), which stays in `stele-ui` `review-backing` and `github-backed-review`.
- Changing the existing `pr-summary` comment job or the summary's content.
- Final GitHub-facing presentation (pending Jens's design).

## Capabilities

### New Capabilities

- `github-integration`: `stele github publish` and its token handling and graceful absence, check runs from gate reports, review comment mapping, specification source ranges in review snapshots, label mirroring from events and approval state, optional dispatch of new events, the rule that GitHub state is never a Stele decision, and the `github` configuration.

### Modified Capabilities

None. The snapshot's source ranges are specified as an added requirement of `github-integration`, so no requirement that another active change modifies (`review-service` "Compose canonical phase-aware review snapshots" is modified by `review-contract-enrichment`) is touched.

## Impact

- **Go core (`internal/stele`):** new `github_cli.go` (`stele github publish`), `github_api.go` (a small `net/http` client: token from the environment only, HTTPS, redaction, pagination bounds), `github_checks.go`, `github_comments.go`, `github_labels.go`, `github_dispatch.go`, the `github` configuration key, and `sourceRange` in the review snapshot composer (outside `reviewDigestInput`), with regenerated `fixtures/review-snapshot/v1`. Standard library only.
- **CI:** a `stele-github` job in this repository's `ci.yml` beside `pr-summary`, holding only the job token with `checks: write`, `pull-requests: write`, `issues: write`, and `contents: read` (`contents: write` only if dispatch is on).
- **Renderer (`stele-ui`):** additive `sourceRange` fields; `github-backed-review` can use them instead of waiting for task 1.2, and its plan-approval label should defer to the core-mirrored `stele:plan-approved` (see design, open questions).
- **Docs:** `docs/guide/continuous-integration.md` (the publish job, permissions, what is pending design), `docs/reference/cli.md`, `CHANGELOG.md`.

## Depends on

- agent-events

## Sources

- Source: conversation 2026-10-03 planning brief from Jens Van Steen — Actions-only first; check runs, comment mapping, and event mirroring; GitHub Approve is not a Stele approval.
- Source: conversation 2026-10-03 update from Jens Van Steen — he designs the GitHub-facing presentation; plan plumbing and data, reuse today's summary, mark presentation pending design.
- Source: stele-ui openspec/changes/github-backed-review — threads map through snapshot-supplied line ranges; plan-approval label default `stele:plan-approved`.

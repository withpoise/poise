## Why

A local Stele workspace shows one checkout. Plans that live on other local and remote branches, in other worktrees, or in open GitHub pull requests are invisible until someone switches, stashes or clones by hand — which risks the reviewer's own uncommitted work and makes it easy to review or approve the wrong revision. Cloud mirrors pull requests for teams that use it, but a local user must be able to find and open every plan of a repository without Cloud, including work that exists only locally and was never pushed.

## What Changes

- Add a **repository plan catalog**, read-only and offline-capable: every active change found in the current checkout (with its uncommitted work as a separate item), in every other local branch and linked worktree, in branches the configured remote advertises (with or without a pull request; shown as not inspected until fetched), and in every open pull request the user's local GitHub access can list. An item is identified by repository, change and head revision; the same change on two heads is two items.
- Report each item's plan stage and approval counts as core derives them from the files at that head, read from Git objects without checking anything out and without running repository-configured commands.
- Discover open pull requests through the user's locally authenticated `gh`, never through Cloud and never storing credentials, and report `available`, `offline`, `unauthenticated`, `denied` or `unavailable` instead of an empty list. Provider fields stay in the catalog, outside canonical project and review snapshots.
- **Open for review**: materialize the selected head in a Stele-owned detached worktree (fetching a pull request head into a Stele-owned ref when needed), with Git hooks disabled, and serve it as a read-only workspace session. Decisions are not accepted there.
- **Start working**: reuse the worktree where the branch is already checked out, or create a writable worktree for the branch; report a diverged local branch or a fork pull request instead of resetting, forcing or guessing.
- Never switch, stash, reset, merge, clean or delete the current checkout or any worktree the user did not ask Stele to remove; never execute evidence or repository commands when listing or opening.
- List and remove Stele-created worktrees explicitly; removal refuses uncommitted work.
- Expose the catalog and actions as `stele plans` (with `--json`) and as workspace host routes `api/plans` and `api/plans/open`; every workspace session reports which checkout it serves and whether it is read-only.

## Capabilities

### New Capabilities

- `repository-plans`: the local catalog of plans across revisions, optional pull request discovery through local credentials, safe materialization for review and for work, worktree ownership and cleanup, and the host and command-line surfaces.

### Modified Capabilities

None. Existing workspace routes, project and review snapshots and their digests are unchanged; the new routes and the session's checkout description are additive.

## Impact

New `internal/stele` files for catalog discovery, commit-backed reads, pull request discovery through `gh`, worktree materialization and the `plans` CLI; additive workspace host routes and session fields; co-located unit tests, real-Git integration tests and an installed CLI/workspace journey; CLI reference documentation. Runtime: `git` (required, already used) and optional `gh`. No Cloud dependency. The stele-ui companion `repository-plans` presents the catalog and navigation. Remote writes (pull request comments, pushing decisions) are out of scope.

## Sources

- Source: conversation Jens 2026-10-05 — Local Stele must show all plans in a repository, including other local and remote branches/worktrees and open GitHub PRs, to review and open/start working on the correct revision while preserving current local work; independent of Cloud; local-only work must remain discoverable; no implicit checkout switching, stashing, resetting, merging or evidence execution when opening a plan.
- Source: research openspec/investigations/workspace-ux-2026-10-05.md — Catalog identity repository/change/head, dirty overlays explicit, offline local browsing, honest provider states, provider metadata outside canonical snapshots, detached review worktree and writable work worktree.
- Source: stele internal/stele/review_host_changes.go — `api/changes` lists only the served checkout's active and archived changes.
- Source: stele internal/stele/review_host_source.go — Source reads at a commit exist; no full review composes at another revision.
- Source: stele internal/stele/files.go — Composition reads through the `repoFiles` interface, which a commit-backed reader can implement.
- Source: stele-ui openspec/changes/github-backed-review/proposal.md — Host-side, authenticated `gh` reads; it resolves a pull request for a selected scope and does not catalog plans or manage worktrees.

- Source: conversation Jens 2026-10-06, note ann-39208edd1d5e88f0 — “Even check for remote branches, not just PR's”. Include branches without PRs and show honestly when their plans have not been inspected.

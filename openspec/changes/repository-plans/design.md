## Context

See proposal.md — Why. The workspace host (`review_host_workspace.go`) serves one root under one session token; `api/changes` (`review_host_changes.go`) lists that root's changes; `api/source` reads a file at a commit but no composition runs at another revision. Composition reads through `repoFiles` (`files.go`), with `diskFiles` as the only production reader. Core already shells out to `git` (`review_git.go`) and has a token-based GitHub client used only by `stele github publish` in CI (`github_api.go`). Stele Cloud implements GitHub App mirrors and queued, head- and digest-guarded decisions; this change neither uses nor replaces them. In stele-ui, `review-backing` and `github-backed-review` (both approved, unimplemented) plan provider-neutral, host-side PR enrichment through `gh` for a selected scope, not a repository-wide catalog or worktree management.

## Goals / Non-Goals

**Goals:** discover every plan of a repository offline; add pull requests when local GitHub access allows; open any revision read-only, or a branch writable, without touching existing work or running repository code; keep provider data out of canonical snapshots.

**Non-Goals:** remote writes of any kind (comments, pushes, decision mirroring — those stay with `github-backed-review` phases 2–3 and Cloud; workflow-status labels are a possible later consumer of core `change-workflow-status`, not of this change); workflow status itself (catalog items gain it in `change-workflow-status`, which depends on this change); importing GitHub reviews as Stele decisions; merging or rebasing; fork work worktrees; other providers; a persistent on-disk catalog cache; renderer implementation (stele-ui companion `repository-plans`).

## Decisions

### 1. Catalog item identity and sources

Identity is `(repository, changeId, head)`, where `head` is a full revision, or `working-tree` for the served checkout's uncommitted state. Sources are enumerated with plumbing only: `git for-each-ref refs/heads`, `git worktree list --porcelain`, and `git --no-optional-locks status --porcelain` per worktree (no index refresh writes). Remote branches without PRs are included, as requested in Jens's note ann-39208edd1d5e88f0. Read the configured repository remote with bounded `git ls-remote --heads` requests; never run `git fetch` while listing. Enumerate cached `refs/remotes` locally for offline display, clearly marked as cached with freshness unknown. Remote status is separate from PR status. A head not available in the object store is an uninspected branch item (identity repository/remote/branch/head, no guessed change ID, stage or counts). Once explicitly opened, its fetched commit can be summarized into real change items. Heads already present reuse the commit-backed summary cache. "Repository" is the common Git directory, so linked worktrees and the served checkout form one catalog.

### 2. Commit-backed reads for summaries, not checkouts

A new `commitFiles` implements `repoFiles` over `git ls-tree`/`git cat-file --batch` for one revision. The catalog computes only what the project outline already derives per change (stage, task counts, evidence approval counts), through a summary path that never reaches language adapters, OpenSpec, runners or advisors. Results are cached in memory by revision (immutable), so repeated listings cost one `for-each-ref`/`worktree list` plus status checks. The served working tree uses the existing validated project cache. This keeps listing cheap and side-effect free; materializing a worktree per branch just to list it would be slow and would write to disk.

### 3. Pull request discovery through `gh`, read-only, in core

Options: (a) the renderer calls GitHub — rejected by the UI boundary (renderer is credential- and network-free); (b) stele-ui `github-backing` in a Node host — the only local host today is core's Go workspace host and `apps/local-review` is a placeholder, so the feature would not be usable locally; (c) core calls the user's `gh` (`gh pr list --json number,title,url,isDraft,baseRefName,headRefName,headRefOid,isCrossRepository,files --state open`) with a timeout and no token handling; (d) `git ls-remote refs/pull/*/head` — gives heads but not open state or titles. Choose (c), with (d)'s ref namespace used for fetching. Core never stores or prints credentials; `gh` absence, non-GitHub remotes, auth failures (exit/status text), HTTP 403/404 and network errors map to the five states. Discovery runs on demand with a short in-memory cache and never blocks the project routes. `github-backing` keeps owning rich PR context (threads, discussion, records) for hosts that adopt it; it can consume this catalog's identity rather than duplicate discovery. This is the one decision listed for Jens (where the PR client lives).

### 4. Materialization: Stele-owned locations and refs

Review worktrees: `git -c core.hooksPath=<empty Stele dir> worktree add --detach <review-root>/<short-revision> <revision>`, then `git worktree lock --reason "stele review"` so `git worktree prune` does not remove it unexpectedly; no `submodule update`, no LFS fetch beyond the user's own configured filters. Pull request heads not present locally are fetched with `git fetch --no-tags --no-recurse-submodules <remote> +refs/pull/<n>/head:refs/stele/pull/<n>/head` — a namespace no user branch or remote-tracking ref uses. Work worktrees: `git worktree add <work-root>/<branch-slug> <branch>`, or `-b <branch> --track <remote>/<branch>` after fetching that branch when it exists only remotely; hooks are disabled during creation too, since Stele should never be the one to run them. Default roots: a visible sibling folder `<repository-parent>/<repository-name>.stele-worktrees/{review,work}`, overridable by `repositoryPlans.worktreeRoot` in `stele.config.json`; ownership is recorded in a small `stele-worktrees.json` in the Git common directory (path, kind, revision, created), never in the repository tree.

### 5. Sessions per root on one host

The host gains a session registry: token → `{root, kind, readOnly, origin session}`. Each opened worktree gets its own token and its own `mcpReviewBackend` rooted there, so every existing route works unchanged below that token, and the renderer navigates to the new session path. A read-only session's route list omits `api/approve`, `api/record`, `api/run`, `api/ui-approve` and note-writing routes, and its router refuses them with `403 read-only` before any file is read. Review sessions compose the plan phase; the implementation phase is served only when the project needs no external language adapter (built-in Go/TypeScript scanning is in-process), otherwise it answers `unsupported` with that reason. Remote requests may list and open for review; `work` and removal are local-only because they create writable state on the host's machine.

### 6. Safety assertions are tested as invariants

Tests snapshot each existing worktree's `HEAD`, symbolic ref, index checksum, `status --porcelain` and `git stash list` before and after every action, and plant marker-writing hooks and adapter commands in the materialized revision. Real Git in temporary repositories is the outside tool that carries the risk, so those scenarios are integration-level; the `gh` boundary is a recorded stand-in executable on `PATH` in tests, never the network.

### 7. Naming

The command is `stele plans`, with `plans remove PATH`; `stele plan migrate` keeps its meaning. Catalog JSON is versioned separately (`schemaVersion: 1`) from `ProjectSnapshotV1`.

## Risks / Trade-offs

- [Disk use from review worktrees] → Reuse per revision, list them with sizes later, explicit removal; no automatic deletion that could lose work.
- [Untrusted fork content on disk] → Never executed by Stele; hooks disabled; the session is read-only; the user still owns what they run afterwards.
- [`gh` output format drift] → Request explicit `--json` fields and treat parse failure as `unavailable` with the reason.
- [Large repositories with many branches] → Summaries are per unique revision and cached; listing does no fetch.
- [A visible sibling folder may surprise users] → Configurable root; reported in every item and session.

## Migration Plan

Additive: new command, routes and session fields; existing snapshot bytes unchanged. Ship core first; the stele-ui companion detects `api/plans` in `api/session.routes` and hides the catalog on older hosts. Rollback leaves created worktrees as ordinary Git worktrees removable with `git worktree remove`.

### Remote branches: discovery and verification

Opening rechecks the advertised head before fetching; a moved head is refused. Fetch an exact branch into `refs/stele/branches/<remote>/<branch>` with no tags or submodules, then verify the fetched object equals the expected revision before creating a worktree. A race during fetch may update the Stele-owned ref, but must never open the wrong revision or update user refs. Remote-only Start working uses a separate local tracking branch and the existing divergence protections. A Git ref alone cannot reveal unknown plan IDs: the catalog must show “plans not inspected”, not an invented empty list.

The two new scenarios use integration evidence with real Git and a local bare remote, without network or real credentials. This proves discovery without fetch, honest offline/cache behavior, safe materialization, tracking branches and moved-head refusal. It does not add a duplicate end-to-end journey; the existing installed workspace journey proves command/route wiring.

<!-- stele: spec v2 -->
## Purpose

Find plans across local branches, worktrees and open pull requests. Open the right revision to review or start work, without disturbing your current checkout or requiring Stele Cloud.
## ADDED Requirements

### Requirement: See plans across local branches and worktrees
<!-- id: req.repositoryplans.6e25e1198851 -->

Stele SHALL list the repository's active plans from:

- The current checkout's last commit.
- Uncommitted changes in that checkout, when they differ from the commit.
- Every other local branch's latest commit.
- Every linked worktree's checked-out commit.

Each plan SHALL show its source, branch, revision, plan stage and test-plan approval counts. If its branch is checked out in a worktree, it SHALL also show the path and whether it has uncommitted work.

The same plan on different revisions SHALL appear separately. Uncommitted work SHALL be clearly labelled and never presented as a commit. Heads pointing to the same revision SHALL share one stage calculation.

`stele plans --json` and `GET api/plans` SHALL return the same version-1 catalog. Each item SHALL identify its repository, change ID and head revision. Its source kind SHALL be `checkout`, `working-tree`, `branch`, `worktree`, `remote-branch` or `pull-request`. Known plans SHALL keep their repository/change/revision identity; an uninspected remote branch SHALL use repository/remote/branch/revision identity until its plans are known.

#### Scenario: List plans across branches and worktrees
<!-- id: scn.repositoryplans.2290156c27bd -->

- **WHEN** a repository has change A on its current branch, change B only on another local branch, change A modified on a branch checked out in a linked worktree, and an uncommitted edit to change A in the current checkout
- **THEN** the catalog lists A at the current head, A as an uncommitted working-tree item, B at the other branch's head, and A at the linked worktree's head as separate items, each with its own revision, stage and approval counts, and names the linked worktree's path

#### Scenario: Find unpushed local work without a network
<!-- id: scn.repositoryplans.0f6a4f232f21 -->

- **WHEN** the catalog is requested with no network access and no GitHub access, for a repository whose plan exists only on a local branch that has never been pushed
- **THEN** that plan is listed with its branch and head, and the response reports the pull request source as unavailable or offline rather than failing

### Requirement: Browse plans without changing or running the project
<!-- id: req.repositoryplans.06bfbae6fe8d -->

Listing plans SHALL leave every checkout, index and Git ref unchanged. For revisions outside the served working tree, Stele SHALL read stage and approval counts directly from committed Git files, without checking them out.

Listing SHALL NOT fetch, run tests, start adapters or advisors, invoke OpenSpec or hooks, or run any repository-configured command. A host SHALL reuse results for an unchanged revision.

#### Scenario: List another branch without touching any checkout
<!-- id: scn.repositoryplans.fbf3076bce4c -->

- **WHEN** the catalog is listed for a repository with a dirty current checkout and a linked worktree, where a branch's committed configuration names a language adapter command that would write a marker file
- **THEN** the current checkout's and the linked worktree's HEAD, index, branch and working-tree status are unchanged, no marker file exists, and no fetch occurred

#### Scenario: Reuse results for unchanged heads
<!-- id: scn.repositoryplans.ac76a087876c -->

- **WHEN** the catalog is listed twice while no ref moves, then once more after one branch gains a commit
- **THEN** the second listing reads no commit content again, and the third reads only the moved branch's revision

### Requirement: Include open GitHub pull requests using local access
<!-- id: req.repositoryplans.f5829d72b378 -->

For a GitHub repository, Stele SHALL list open pull requests using the user's installed, authenticated `gh`. Requests SHALL be read-only. Stele SHALL NOT store credentials or require Stele Cloud.

Each item SHALL show the PR number, title, URL, draft status, base branch, head branch and revision, fork status, and change IDs identified by changed files under `openspec/changes/`.

Stele SHALL show the plan stage only when the PR's head revision is already available locally. Otherwise, it SHALL say **not fetched**.

The PR source SHALL report `available`, `offline`, `unauthenticated`, `denied` or `unavailable`, with a reason. A failed source SHALL NOT look like an empty list. PRs SHALL belong to the remote's base repository. Their provider data SHALL stay in the catalog and SHALL NOT change project or review snapshots or their digests.

#### Scenario: List open pull requests with their revisions
<!-- id: scn.repositoryplans.e04e0679b049 -->

- **WHEN** `gh` lists two open pull requests, one from a branch of the same repository and one from a fork, each changing files of one change
- **THEN** both items carry number, title, URL, draft flag, base and head branch, head revision, fork flag and change ID, the fork is marked as a fork, and each is reported as not fetched until its head exists locally

#### Scenario: Report every pull request source failure honestly
<!-- id: scn.repositoryplans.56b808b0e140 -->

- **WHEN** `gh` is not installed, the remote is not GitHub, `gh` is not authenticated, the request is denied, and the network is unreachable, in turn
- **THEN** each catalog reports the matching `unavailable`, `unavailable`, `unauthenticated`, `denied` or `offline` state with a reason, still lists every local item, and never reports an empty `available` pull request list

#### Scenario: Keep provider data out of canonical snapshots
<!-- id: scn.repositoryplans.c3af32de5082 -->

- **WHEN** a project snapshot and a review snapshot are composed with and without pull request discovery available
- **THEN** both snapshots and their digests are byte for byte identical

### Requirement: Include remote branches even without a pull request
<!-- id: req.repositoryplans.d9753c97a24a -->

Stele SHALL list branches advertised by the repository's configured remote, whether or not they have a PR. Discovery SHALL use read-only Git access with a timeout and SHALL NOT fetch or update refs.

Each remote branch SHALL show its remote name, branch and head revision. If that revision is available locally, Stele SHALL list its active plans with their stage and approval counts. Otherwise, it SHALL show **not fetched — plans not inspected**, without guessing change IDs, stages or approvals.

Remote discovery SHALL report availability and failure reasons separately from PR discovery. Cached remote-tracking refs may still be shown offline, but SHALL be labelled as cached with freshness unknown. Neither a failed request nor an uninspected branch SHALL be presented as having no plans. Local plans SHALL stay available without network access or Stele Cloud.

Choosing **Open for review** on an uninspected branch SHALL check its expected remote head, fetch only into a Stele-owned ref, and open a read-only workspace where the branch's plans can be inspected. Choosing **Start working** SHALL use the existing safe worktree and tracking-branch rules. Neither action SHALL replace existing local work.

#### Scenario: Discover a remote branch that has no pull request
<!-- id: scn.repositoryplans.fac93118fa23 -->

- **WHEN** the repository's remote advertises a branch with no PR whose head is not present locally, and remote access later fails
- **THEN** the first listing shows that branch, remote and revision as not fetched with plans not inspected, without fetching or changing refs; the later listing reports the remote failure, labels any cached refs with freshness unknown and keeps local plans visible

#### Scenario: Inspect and start work on a remote branch without a pull request
<!-- id: scn.repositoryplans.7388777bcf4d -->

- **WHEN** a user opens an unfetched remote branch for review, then starts work on its unchanged revision with no local branch of that name, and later tries to open the earlier revision after the remote head moves
- **THEN** review fetches only into a Stele-owned ref and shows its plans in a read-only workspace; starting work creates a separate tracking branch and worktree; the moved-head request is refused before fetch or worktree creation; existing checkouts, uncommitted work and refs remain unchanged by review

### Requirement: Open another revision for read-only review
<!-- id: req.repositoryplans.1aced97564b8 -->

Opening a plan for review SHALL use the revision shown in the list. If the local branch, remote branch or PR has moved, Stele SHALL refuse and show the current revision.

For a committed revision, Stele SHALL create a separate detached worktree in its review location, or reuse a clean one for that revision. A missing PR or remote-branch head SHALL be fetched only into a Stele-owned ref. Existing branches SHALL stay unchanged.

The new workspace SHALL be read-only. It SHALL show the plan, grant no decision, approval, record, run or note-writing route, and refuse those requests. It SHALL show implementation review only if that can be composed without repository-configured commands. Uncommitted plans SHALL open in their existing served checkout instead of being copied.

Opening SHALL NOT switch, stash, reset, merge or clean any existing checkout. Hooks SHALL be disabled in the detached worktree; submodules, tests and other repository-configured steps SHALL NOT run.

#### Scenario: Review another branch's plan beside uncommitted work
<!-- id: scn.repositoryplans.7fb45ae99a6b -->

- **WHEN** a reviewer with uncommitted edits in the current checkout opens for review a change at another local branch's head
- **THEN** a detached worktree at that revision exists in the review location, a read-only session serves its plan review, the current checkout's HEAD, branch, index and working-tree content are unchanged, and no stash entry, reset or merge occurred

#### Scenario: Fetch and review a fork pull request safely
<!-- id: scn.repositoryplans.55045dd15420 -->

- **WHEN** a reviewer opens for review a fork pull request whose head is not present locally and whose committed hooks path and configuration name commands that would write marker files
- **THEN** the head is fetched only into a Stele-owned ref, no local branch or remote-tracking branch changes, the detached worktree is created at the head revision, no marker file exists, and its session refuses an approval request with a read-only error

#### Scenario: Refuse to open a moved head
<!-- id: scn.repositoryplans.d86a11f239b3 -->

- **WHEN** a reviewer opens an item for review whose branch gained a commit after the catalog was listed
- **THEN** nothing is created or fetched and the refusal names the current head revision

### Requirement: Start work without disturbing another checkout
<!-- id: req.repositoryplans.79ef816197a0 -->

Starting work SHALL open a writable workspace for the plan's branch:

- If the branch is already checked out, use that worktree, including the served checkout, without changing it.
- Otherwise, create a worktree for the existing local branch.
- For a remote branch of this repository, including one with a PR, create a missing local branch at the selected head and track that remote branch.

If an existing local branch differs from the selected remote or PR head, Stele SHALL report whether it is ahead, behind or diverged. It SHALL NOT update, reset or force that branch. Fork PRs SHALL be available for review only.

Starting work SHALL NOT switch the served checkout, check out a branch twice, stash, reset, merge or delete. It SHALL NOT run tests or repository-configured commands. Decisions in the work session SHALL be written only to that worktree's files and SHALL NOT be described as pushed or recorded on the PR.

#### Scenario: Reuse the worktree where the branch is already checked out
<!-- id: scn.repositoryplans.4665995ae966 -->

- **WHEN** a user starts work on an item whose branch is checked out in a linked worktree with uncommitted edits
- **THEN** the session serves that worktree, its uncommitted edits are unchanged, and no new worktree or branch is created

#### Scenario: Create a work worktree for a pull request branch
<!-- id: scn.repositoryplans.81be662dd106 -->

- **WHEN** a user starts work on a same-repository pull request whose branch does not exist locally
- **THEN** a local branch at the pull request head tracking the remote branch and a worktree for it are created in the Stele-owned work location, the served checkout is unchanged, and the writable session's plan review shows that revision

#### Scenario: Refuse to overwrite a diverged local branch or a fork
<!-- id: scn.repositoryplans.5614bf82f9b7 -->

- **WHEN** a user starts work on a pull request whose local branch has a commit the pull request lacks, and then on a fork pull request
- **THEN** the first is refused as diverged with both revisions named and the branch unchanged, and the second is refused as review-only, with no worktree created in either case

### Requirement: Remove only clean worktrees created by Stele
<!-- id: req.repositoryplans.ebf72b437247 -->

The catalog SHALL mark Stele-created worktrees and show their kind (`review` or `work`), path, revision, branch, creation time and uncommitted-work status.

`stele plans remove PATH` and its host action SHALL remove a worktree only if Stele created it and it has no uncommitted work. Removal SHALL NOT force anything and SHALL keep its branch and commits.

Stele SHALL NOT remove user-created worktrees or clean up implicitly while listing, opening or serving plans.

#### Scenario: Remove a clean review worktree and refuse the rest
<!-- id: scn.repositoryplans.f3d7c23bd3a3 -->

- **WHEN** a user removes a clean Stele review worktree, a Stele work worktree with uncommitted edits, and a worktree the user created by hand
- **THEN** only the clean review worktree is removed, its revision's commits and refs remain, and the other two are refused with reasons and left unchanged

### Requirement: Keep plan browsing and workspace sessions consistent
<!-- id: req.repositoryplans.47dcceda24e4 -->

The workspace host SHALL grant `api/plans` and `api/plans/open` with its existing session-token, loopback, Host, Origin and remote-identity protections.

`POST api/plans/open` SHALL accept the item identity, expected head revision and mode (`review` or `work`). It SHALL return the opened session's URL path, or explain the conflict.

Remote reviewers SHALL be allowed to list plans and open them for review. They SHALL NOT start work or remove worktrees remotely.

Every session SHALL report its checkout through `api/session`: kind (`served`, `review` or `work`), path, branch, head revision, read-only status and originating session URL path. Loading the catalog SHALL NOT delay or rebuild the served project's snapshot.

#### Scenario: Open a plan through the installed workspace host
<!-- id: scn.repositoryplans.10e5ae5b4f70 -->

- **WHEN** a user starts the installed `stele open --workspace --no-browser` in a repository with a plan on another local branch, reads `api/session`, lists `api/plans`, opens that item for review, and reads the new session's `api/session` and plan review
- **THEN** both routes are granted, the catalog lists the item, the open answer names a new session path, the new session reports kind `review`, the branch, the head revision and read-only, its plan review is that revision's, its approval request is refused, and the original session's checkout is unchanged

#### Scenario: Refuse work and removal from a remote reviewer
<!-- id: scn.repositoryplans.76236f9276e4 -->

- **WHEN** a request through the configured remote origin asks to open an item for work and to remove a review worktree
- **THEN** both are refused with nothing created, removed or fetched, while listing and opening for review are answered

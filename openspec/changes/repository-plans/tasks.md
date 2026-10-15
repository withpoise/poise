## 1. Confirm the plan and the open decision

- [x] 1.1 Present the 18 evidence entries (5 unit, 12 integration, 1 e2e) and digest from `stele approve --change repository-plans --show` to Jens, together with design decision 3 (pull request discovery through `gh` in core) and decision 4 (default worktree location); record nothing until he approves himself, then verify `stele verify --stage proposal --change repository-plans` reports no `PLAN_UNAPPROVED`.

## 2. Local catalog

- [x] 2.1 Add `commitFiles` (a `repoFiles` over Git objects) and an execution-free change summary; verify reads trigger no planted hook or adapter command and leave every worktree unchanged (`scn.repositoryplans.fbf3076bce4c`).
- [x] 2.2 Enumerate checkout, working tree, local branches and linked worktrees into catalog items with a per-revision cache; verify `2290156c27bd`, `0f6a4f232f21` and read counts in `ac76a087876c`.
- [x] 2.3 Add `stele plans --json` and `docs/reference/cli.md`; verify CLI output in the installed journey of task 5.2 and run `npm run docs:build`.

## 3. Remote branches and pull requests

- [x] 3.1 Add read-only `gh` discovery with timeouts, the five source states and change-ID extraction; verify `e04e0679b049` and `56b808b0e140` with a recorded `gh` stand-in, never the network.
- [x] 3.2 Keep provider fields in the catalog only; verify snapshot bytes and digests with and without discovery (`c3af32de5082`).

- [x] 3.3 Discover remote branches without PRs using bounded read-only Git queries, retain honestly labelled cached refs offline and avoid guessing unfetched plans; verify `scn.repositoryplans.fac93118fa23`.

## 4. Materialization

- [x] 4.1 Add the ownership record and Stele-owned roots (`repositoryPlans.worktreeRoot` override), detached review worktrees with hooks disabled, and Stele-owned pull request refs; verify `7fb45ae99a6b`, `55045dd15420`, `d86a11f239b3`.
- [x] 4.2 Add start-working resolution (reuse checked-out branch, create tracking branch, refuse diverged and fork); verify `4665995ae966`, `81be662dd106`, `5614bf82f9b7`.
- [x] 4.3 Add `stele plans remove PATH` limited to clean Stele-created worktrees; verify `f3d7c23bd3a3`.

- [x] 4.4 Open and start work on remote-only branches with expected-head checks, Stele-owned refs and tracking-branch safeguards; verify `scn.repositoryplans.7388777bcf4d`.

## 5. Host sessions

- [x] 5.1 Add the session registry, read-only sessions, `api/plans`, `api/plans/open`, checkout description in `api/session`, and local-only `work`/removal; verify `76236f9276e4` in `review_host_plans_test.go`.
- [x] 5.2 Add the installed journey `10e5ae5b4f70` to `tests/cli.test.mts`.

## 6. Gate

- [x] 6.1 Run `stele check --change repository-plans` and `stele validate --change repository-plans`, then `npm run verify` under the shared verify lock; report resolved anchors, passing evidence and pending human implementation review separately.

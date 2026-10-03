## 1. Shared inputs of one composition

- [ ] 1.1 Add `trackedFiles`, a `repoFiles` wrapper that memoizes `readFile`, `isFile`, `children`, and the unfiltered listing of each directory for `walk`, and the optional `computationMemo` interface. Wrap the files of `ComposeProjectSnapshot` and `ComposeReviewSnapshot` in it for the length of one composition. Verify: `scn.workspaceperformance.c9b2157085a7.unit` passes, and the existing project and review tests pass unchanged.
- [ ] 1.2 Memoize the shared computations through `computationMemo`, each keyed by the inputs it reads: the change graph, the declared identities, the input digest and the reviewed digest, the anchor request digests, and the design coverage inventory. Before each, list the fields of `verificationScope` the function reads and key by those. Verify: `scn.workspaceperformance.7f45a57b5447.unit` passes for the outline, the complete snapshot, and a capability page.
- [ ] 1.3 Compute the Git change set (`reviewChangeSet`) and `gitState` once per composition. Verify: `scn.workspaceperformance.135ce9004eb3.integration` passes with N and 2N changes.
- [ ] 1.4 Measure `stele project --outline` and `stele project` before and after on a project with about 40 active changes (file reads, directory listings, Git and adapter launches, and wall, user, and system time) and write the figures under a `Results` heading in `design.md`. Verify: the figures are in `design.md` and the counts meet the budgets of `scn.workspaceperformance.c9b2157085a7` and `scn.workspaceperformance.135ce9004eb3`.

## 2. Read sets and stamps

- [ ] 2.1 Add `fileStamp` and `dirStamp` (size, modification time, change time, inode and device, and the stamp of a symbolic link and of its target), `stat_unix.go` for the change time and inode on macOS and Linux, and the racy rule that keeps a content digest for a stamp within 2 s of when it was taken. Verify: the stamp tests pass, including the overwrite with the same size and the modification time set back, which is `scn.workspaceperformance.65d35b75253f.integration` in its host form in task 3.3.
- [ ] 2.2 Record the read set in `trackedFiles`: stamps of files read, stamps of directories listed or walked, paths found missing, and each Git command with a digest of its output, with `current()` comparing them with the project. Audit the direct `os` reads reachable from a composition, route them through `repoFiles`, and add a test that fails when a recorded composition touches the disk by any other path. Verify: the read set tests pass for a read, a listing, a missing path, a rename, and a Git output change, and the audit test passes.
- [ ] 2.3 Move the size and modification time comparison of `lspFiles.refresh` into the shared stamp helper that the read set uses. Verify: the existing language server tests pass unchanged.

## 3. Validated cache and single flight

- [ ] 3.1 Add `validatedCache` to `diskMCPReviewBackend` and answer `GetProject`, `Project`, and `GetReview` through it: entries hold the value and its read set, every request validates before answering, a finished composition validates its own read set and composes again up to three times when it was overtaken, a failure is not kept, file content is kept up to a byte limit with least-recently-used eviction, and the entries a host write invalidates are dropped. Verify: the scenarios `Repeat a request for an unchanged project`, `Answer every page from one snapshot`, `Exceed the limit on kept content`, and `Recover after a failure` pass.
- [ ] 3.2 Add single flight per key under the host's context, with the rule that a request joins an in-flight composition only when the partial read set and the Git commands still validate. Verify: the three scenarios of `Join concurrent requests for the same state` pass.
- [ ] 3.3 Add the differential suite: a fixture project in a real Git repository with the real language adapters, an edit for every kind of input, a new and a deleted change folder, a commit, a stash, an untracked file, a same-size overwrite with the modification time restored, and an edit during a composition, comparing the host's `api/changes`, `api/project`, and `api/snapshot` bytes with a backend that has nothing kept after every step. Add the installed-binary journey: `stele open --workspace` with a local renderer fixture, a request, an edit, and a second request. Verify: the scenarios of `Never serve state older than the project` and `Stay correct without file notifications` pass, including `scn.workspaceperformance.144f00ccf064.e2e` in `npm run test:node`.

## 4. The change list

- [ ] 4.1 Split `compose()` into `composeChanges` and the rest, and make `api/changes` call `composeChanges` when no complete snapshot is kept, projecting identifier, stage, and task counts. Verify: both scenarios of `List the changes without composing the book of specifications` pass, and the existing `api/changes` tests pass unchanged. If task 1.4 shows the list already fast enough, drop this task and the requirement.

## 5. Source analysis per file

- [ ] 5.1 Confirm that the project snapshot uses only the anchors and file errors of `languageScan`, and not the adapter list or the output digest. Then give the per-file analysis cache its own switch, apart from the tolerance of the language server, keep the cached results in the backend keyed by adapter, version, artifact, path, and file digest, and drop them when the adapter, its version, or a file it names as input changes. Verify: the three scenarios of `Analyze only the source files that changed` pass, and the language server tests pass unchanged.

## 6. Parallel workers

- [ ] 6.1 Compose the change scopes on a pool of `min(GOMAXPROCS, 4)` workers, with the shared input loaded first, results merged by index, and the memo single-flight. Measure it on the large project and keep it only if the count budgets hold and it is faster. Verify: both scenarios of `Compose the changes of a snapshot on parallel workers` pass, and `go test -race` over `internal/stele` passes.

## 7. Background check

- [ ] 7.1 Validate the kept entries every `lspPollInterval` while the host has served a request recently, and compose again when one is stale. Drop this task, with no loss of correctness, if the measurement of task 1.4 and 3.1 shows that it adds nothing. Verify: `scn.workspaceperformance.48a80d654688.unit` passes, and the host stops its timer when it stops.

## 8. Documentation and traceability

- [ ] 8.1 Describe what the workspace host keeps and why it is never stale in `docs/guide/mcp-review.md`, and add a `CHANGELOG.md` entry. Verify: `npm run docs:build` passes.
- [ ] 8.2 Add `@implements` anchors for the requirements and `@verifies` anchors for the evidence, and run `stele validate --change workspace-performance`. Verify: it passes, and so does `npm run verify`.
- [ ] 8.3 Re-run the measurement of task 1.4 and record the final figures in `design.md`. Verify: the figures are in `design.md`.

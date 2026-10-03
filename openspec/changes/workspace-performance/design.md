## Context

See proposal.md for the motivation. This section records what the workspace routes do today and what measuring them showed.

### How a request is answered today

- `api/changes` calls `GetProject(Outline: true)`, `api/project` calls `Project(...)`, and both end in `ComposeProjectSnapshot`, which composes the complete snapshot and then pages it. `api/snapshot` calls `ComposeReviewSnapshot` for one scope. The host owns one `diskMCPReviewBackend` for its lifetime and keeps nothing in it.
- `projectComposition.compose` composes the current specifications as one scope and then each active change as its own scope. For each scope, `loadReviewContext` calls `loadIndex`, which parses the scope's specifications (and, through `resolveSpecLinks`, every change's), computes the declared identities and the input digest, and scans anchors. `composeImplementationReview` then walks the design coverage inventory, and `reviewChangedFiles` runs four Git queries.
- A change's stage is derived from facts that need the whole review: plan approval, whether any anchor resolves, the verification verdicts, and the human review state. The human review state compares the stored decision with the review digest, and the digest covers the changed files of the working tree. So the stage of a change cannot be known without composing its review, and a Git change in the working tree can change it.
- The language adapters are already reused inside one process (`languageMemo`), keyed by the whole analyze request and the digests of every file. A request builds that key by reading and hashing every source file again.
- The language server keeps a stamped snapshot of the project files (`lspFiles`: size and modification time per file, content read once) and a per-file analysis cache. It learns of changes from client notifications when the client supports them, and otherwise polls every `lspPollInterval` (2 s) with `lspFiles.refresh`.

### Profile

Measured read-only on the maintainer's Mac mini (10 cores, load average 28 to 44 during the runs) with the binary built from this repository's main (0.1.0-rc.24), over a copy of the Stele repository's own specifications: 39 active changes, 21 specifications, about 1,400 anchor-scanned source files, 834 files in the language server's tracked set. A scratch test file and Go's CPU profiler were used; none of it is committed. Seconds are indicative, because the machine was loaded; the counts are not.

| Measurement | Result |
| --- | --- |
| `stele project --outline` from a terminal | 16.2 s wall, 7.6 s user, 5.5 s system. The complete `stele project --json` took 23.5 s and is 1.5 MB (the outline is 94 KB). |
| One snapshot in a warm process (adapter results already memoized) | 12.1 s, then 11.9 s. A warm process does not help. |
| Routes called one after the other on one backend | `api/changes` 22.2 s then 12.6 s; `api/project` 12.6 s then 9.3 s; `api/snapshot` for one change 0.31 s then 0.28 s (plan phase 0.26 s then 0.22 s). |
| The three routes at once | `api/changes` 20.7 s, `api/project` 16.0 s, `api/snapshot` 0.44 s. Each snapshot is composed on its own: three compositions run at the same time. |
| File reads per outline snapshot | 78,277 reads of 744 MB, 5,854 directory walks, 12,122 directory listings, 1,939 existence checks. That is about 1,950 reads and 14.5 MB per scope, for 40 scopes. |
| One scope on its own | Loading the index reads 1,503 files (14.6 MB), mostly the source files that are hashed to key the adapter memo. The change graph reads 148 files (1 MB). The input digest reads 371 files (4.4 MB). Composing the review reads 3 more. |
| Processes started by one cold `stele project --outline` | 158 `git` (4 queries times 39 changes, plus `rev-parse HEAD` and `status --porcelain`), 2 language adapters (the Go adapter and the TypeScript adapter under Node.js), 0 OpenSpec, 0 other Node.js. A warm host process starts 0 adapters and the same 158 `git`. |
| The four Git queries | `symbolic-ref refs/remotes/origin/HEAD`, `merge-base`, `diff --name-status`, and `ls-files --others` depend on the project root and not on the change, so the 39 copies are identical. |
| CPU profile of two snapshots (18.1 s of samples) | 57% in system calls, 47% in `open(2)`; `os.ReadFile` 41%, `os.ReadDir` 15%, `filepath.WalkDir` 12%. Of the 13.4 s of composition, per-change `loadIndex` is 8.1 s: the change graph reloaded per scope 5.0 s, the input digest 2.7 s, spec parsing 2.1 s, the anchor scan 1.75 s, the declared identities 1.2 s. The design coverage walk adds 2.1 s. |
| Cost of checking whether anything changed | The language server's stat scan of its 834 tracked files took 15 to 37 ms, so about 0.2% of one composition. |

What the numbers say:

1. The seconds go to the file system, not to subprocesses. Language adapters and OpenSpec are not the problem on these routes: adapters launch twice in a cold process and never again, and OpenSpec is never launched. Caching subprocess output would save about two launches.
2. The repeat is the problem. Each scope redoes the shared work, so one snapshot costs about 40 times what one scope's shared inputs cost. Each of the 39 Git queries is the same query.
3. Nothing is kept or joined. `api/changes` and `api/project` compose the same complete snapshot twice per page load, and a polling renderer composes several at once, which is how 12 s becomes 73 s on a machine with a load of 45.
4. A check for change is cheap. A stat of the tracked files costs a few tens of milliseconds, so validating a kept result on every request is affordable, and a validated result never needs a timer to be correct.

## Goals / Non-Goals

**Goals:**

- A warm request costs a stat of what the last composition read and a constant number of Git queries, whatever the number of changes.
- A cold composition costs about one pass over the project, not one pass per change.
- The result is byte-identical to today's, and never older than the files.
- Correctness does not depend on a watcher, a timer, or the clock's resolution.
- Every performance claim has a test that counts something that does not vary with load.

**Non-Goals:**

- A new route, field, schema version, flag, or configuration key. No fixture of `fixtures/project-snapshot/v1/` or `fixtures/review-snapshot/v1/` changes.
- An operating-system file notification API or any new dependency.
- A persistent on-disk cache of adapter or snapshot results across processes. The profile does not justify it (see Decision 7).
- Reusing one change's composed review after an edit to another change (see Decision 8).
- Speeding up `stele verify`, `stele check`, or test execution. They profit from the shared-input saving where they compose through the same functions, but they are not measured here.

## Decisions

### 1. Hang the shared computations on the file layer, not on new parameters

Many shared computations sit deep in call chains that already take a `repoFiles` and a root: `loadChangeGraph`, `DeclaredIdentities`, `computeInputDigest`, the anchor request, `reviewDesignCoverage`. Passing a new holder through every signature touches dozens of call sites for one feature.

Add a `trackedFiles` type that implements `repoFiles` around a base `repoFiles` for the duration of one composition. It memoizes `readFile` (content and error), `isFile`, `children`, and the unfiltered listing of each directory for `walk` (the `accept` predicate is applied to the memoized listing, which is valid because `walkFiles` applies it only to files). It also offers an optional interface, `computationMemo`, with `memoize(key, compute)`. The shared computations ask for it with a type assertion and fall back to computing directly. The language analysis already does the same with `languageFileCache`, so the pattern is established.

`ComposeProjectSnapshot`, `ComposeReviewSnapshot`, and the host backend wrap their files in `trackedFiles`, so the command line gets the same saving without any cache between runs.

Alternatives: pass an explicit `*composition` through the call chain (clearer types, a large mechanical diff, and every call site changes at once); a package-level memo keyed by path (global state across projects and tests, and a stale-data risk this design cannot bound).

Memoized values keyed by function and by exactly the inputs the function reads. A computation that reads the scope (`loadChangeGraph(root, scope)`) is keyed by the parts of the scope it uses, and the first task is to check each one. A key that omits an input would give a wrong result for some scope; the "shares nothing" scenario compares every page against a composition without sharing to catch it.

### 2. Run the Git change set once per composition

`reviewChangeSet` does not depend on the change, so it is computed once per composition through the same memo. The result is exactly what each scope computed, because every scope of one composition sees the same repository state. The Git queries are not cached across compositions (Decision 4).

### 3. Make the stage list a subset of the complete composition, not a second derivation

A cheaper way to learn a change's stage than composing its review would need its own copy of the stage rules, and the profile shows why that is unsafe: the `reviewed` stage depends on the review digest, which depends on the Git change set and everything else. A second derivation would drift.

Instead, split `compose()` into `composeChanges(ids)` (the change scopes, the shared verification input, and the Git change set) and the rest (the book of specifications, folders, dependencies, source coverage, attention ordering, and UI). `compose()` calls both. `api/changes` calls `composeChanges` only when no complete snapshot is kept, and projects the fields it needs, so it never composes the book of current specifications, and its identifiers, stages, and task counts come from the same code as the complete snapshot.

The saving of this path alone is small next to Decisions 1 and 4: the book of specifications is one scope in 40. It matters on a cold host because the page asks for the list first, and it removes the second composition per page load when the complete snapshot is not yet needed. If a measurement after Decision 1 shows the list is already fast enough, the task is dropped and the requirement with it.

Rejected: reading only `tasks.md` and the plan to report a stage (wrong for every change above `approved`); a stage cache keyed by the change's own files (it must also key on anchors, the input digest, the changed files, and every other change's specifications, which is Decision 4).

### 4. Keep a validated result between requests

The backend owns a `validatedCache`. Its entries are a composed value (the complete `ProjectSnapshotV1` before paging, or a `ReviewSnapshotV1` per phase, scope, and selection) and the read set of the composition that made it.

**The read set is recorded, not listed.** Every read through `trackedFiles` adds to the set: the stamp of each file read, the stamp of each directory listed or walked, each path looked up and found missing, and each Git command with a digest of its output. A hand-written list of watched paths (the language server's `trackedPath`) could miss an input a later feature reads, and a missed input is a stale answer. Recording follows the code instead. The cost is a leak: a read that bypasses `repoFiles` is invisible. Task 2.2 audits the direct `os` calls reachable from a composition (the profile found them concentrated in `files.go`) and routes them through `repoFiles`, and a test fails if a composition touches the disk through any other path while recording is on.

**A stamp is more than a modification time.** A file stamp is the size, the modification time in nanoseconds, the change time, and the inode and device, taken with `stat` before the file is read, so a change after the stamp and before the read is caught by the next check (the entry is stale, never wrong). A symbolic link records the stamp of the link and of its target, because the host resolves links. The change time cannot be set back by a tool that restores modification times, which is what makes "same size, modification time restored" detectable. It comes from `syscall.Stat_t`, in one file with a build tag for the two supported platforms (macOS and Linux). A missing path is recorded as missing, so creating it invalidates the entry. A directory stamp is its modification time, change time, and inode, which change when an entry is created, deleted, or renamed in it.

**Racy timestamps are compared by content.** If a stamp's modification or change time is within a window (2 s) of the time it was taken, the stamp cannot prove the file unchanged on a file system with coarse timestamps, so the entry also keeps the content digest and the check re-reads that file. Git does the same for its index. Files that were quiet for 2 s are checked by `stat` alone.

**Validation on every request.** Before answering, the cache compares the read set with the project (a `stat` per entry, and the Git commands again). A Git command's recorded output is compared with the fresh output, so a commit, a checkout, a stash, or an untracked file that changes the change set invalidates the entry without anything watching `.git`. A constant number of Git processes is the price (4 to 6, not 158). The profile's 15 to 37 ms for 834 files, plus a few `git` launches, replaces 12 to 22 s.

**A computation that is overtaken is repeated, and is not kept as current.** The read set stamps each file before reading it. When a composition finishes it validates its own read set once more. If a file it read has changed, the composition ran across an edit and its result may mix the old and new state, so it composes again, up to three attempts, and returns the first attempt whose read set is still current. If all three are overtaken (a project being rewritten continuously) the last result is returned and not kept, so the next request composes again. A result is therefore either a composition of one consistent state or a response to a project that never stood still, and in neither case is it kept as current for a file that changed.

**Failures are not kept.** A failed composition is not stored, so a repaired file is picked up and a failure never outlives its cause.

**Writes.** The host's own writes (`api/approve`, `api/record`, `api/run`) change files the next validation sees. The backend also drops the entries it knows it invalidated, which is an optimization the validation makes unnecessary.

**Single flight and joining.** Requests for a key that is not valid join one computation per key. A request that arrives while a computation runs validates the computation's read set so far, with the Git commands again. If every stamp so far is still current, the computation can only read files at or after the request's start from here on, so the request joins it. If one differs, the computation has read state older than the request, so the request starts its own. The computation runs under the host's context and not under a request's, so one cancelled waiter does not stop the others, and the host stopping cancels it.

**Memory.** The kept file content is bounded by a byte limit (default 128 MiB, a constant) with least-recently-used eviction. An evicted file is read again the next time and its stamp is compared as before, so the limit changes speed only. The kept composed values are one complete snapshot (about 1.5 MB as JSON for the profiled project) and the reviews that were requested, each bounded by the number of changes.

Alternatives: reuse `lspFiles` as the `repoFiles` of the composition (it exists, is tested, and caches content, but it keeps a hand-maintained set of tracked paths, no directory stamps, and no Git, so a new input would be a stale answer by omission); rely on the poller (a 2 s window of stale data breaks the correctness requirement); content-hash every file on every request (always correct, and about the cost of reading the project, which is the cost being removed); watch with `kqueue` or `inotify` (a new platform-specific dependency, and a notification can be lost under load, so a stat would still be needed).

### 5. Check in the background to prewarm, not to be correct

The existing watcher has two modes. Client notifications need a client, and a browser host has none. The poller needs a timer. The host reuses the poller's idea and constant: while it has served a request recently, it validates the kept entries every `lspPollInterval` and, if one is stale, composes it again, so the next request finds a current result instead of waiting for a composition. Correctness does not depend on it (Decision 4 validates on every request), so a host without it, a stopped timer, or a missed tick costs only latency. The stamp comparison of `lspFiles.refresh` becomes a shared helper used by both, so the language server and the host agree on what changed. The background check is the last task and is dropped without loss of correctness if it proves not worth its complexity.

### 6. Analyze only the source files that changed

`languageMemo` is keyed by the whole request and every file's digest, so an edit to one source file analyzes all of them again (two processes and every file's anchors). The language server avoids this with a per-file cache (`cachedRun`), but it also tolerates files that cannot be analyzed (`kept != nil` selects tolerant mode), which the command line and the host must not, or an unreadable file would silently drop out of the anchors.

Separate the two. Give the per-file cache its own switch, so the host keeps the strict error and the language server keeps tolerance. The cache key stays the adapter name, version, artifact, path, and file digest, and a change to the adapter or a file it lists in `Inputs` drops the cached results of that adapter (the "change the adapter" scenario). The cached results live in the backend, beside the content cache, and the evidence's `OutputDigest` (only computed when a whole response exists) is not part of the project snapshot, so the snapshot's bytes do not change. Task 5.1 confirms that against the project snapshot's use of `languageScan` before the change is made.

### 7. No persistent adapter or OpenSpec cache

The profile shows two adapter launches per cold process and none per warm one, and no OpenSpec launch on these routes. A disk cache would save about two launches on a cold `stele project`, and add a store that has to be invalidated by adapter version, file digest, and configuration, with permissions and cleanup. If Decision 6 leaves a cold `stele project` slow, a persistent per-file analysis cache is the natural next change, because Decision 6 already has the key.

### 8. Compose changes on a bounded worker pool, last

After Decisions 1 to 4 a cold composition is mostly per-scope parsing and review composition (about 0.08 s a scope in the profile). Compose the change scopes on `min(GOMAXPROCS, 4)` workers, with the shared verification input and the Git change set loaded first, results written to a slice by index (the sorted change order), and `composition.relying` and the memo guarded by a mutex or built per worker and merged in order. A failure that affects every scope is returned from the first change in order, as today.

The gain is bounded by free cores. On a machine with a load of 45 on 10 cores it is close to nothing, and it makes the CPU profile harder to read, so it is the last milestone and is measured before it is kept. The result must not depend on the worker count; the test runs 1 and 8 workers. `languageMemo` is a `sync.Map` already, and the memo needs a single-flight of its own so two workers do not compute the same shared input.

Rejected: reuse of a change's composed result after an edit to a different change. Every scope's review reads every change's specifications (the change graph) and the input digest, so an edit to one change legitimately changes what the others depend on; per-scope read sets would need a dependency graph between computations.

### 9. Test what counts, and compare against a cold composition

Wall-clock budgets fail on a loaded runner, so the performance tests count instead. A counting `repoFiles`, a counting `executeReviewGit`/`runGit` seam, a counting language adapter command, and a composition counter are test seams that already have precedent in the repository's tests. The budgets:

- one composition reads each file and lists each directory at most once, for a project with N and 2N changes;
- the Git processes of one composition are the same for N and 2N changes;
- a repeat request does zero compositions, zero adapter and OpenSpec launches, and zero content reads, and the Git queries are the constant number;
- one edit means one recomputation; one edited source file means one file sent to the adapter;
- eight concurrent requests on a cold host mean one composition;
- never more workers than the limit.

The freshness tests are differential: on a fixture project with a real Git repository and real adapters, apply a sequence of edits (configuration, a current specification, a delta specification, the plan, `tasks.md`, the approval log, the review record, stored evidence, a source file with an anchor, a new change folder, a deleted change folder, a commit, a stash, an untracked file, a same-size overwrite with the modification time restored, an edit during a composition) and after each compare the host's `api/changes`, `api/project`, and `api/snapshot` bytes with those of a fresh backend that has nothing kept. No byte may differ. Every input kind appears at least once, so a missed input fails a test.

## Risks / Trade-offs

- [A read that bypasses `repoFiles` makes an entry stale without notice] → The audit task, a test that fails on any disk access outside the tracked layer during a recorded composition, and the differential suite over every input kind.
- [A memo key omits an input and gives a scope another scope's value] → Key by the exact inputs; compare every page with a composition that shares nothing, with 1 and with 8 workers.
- [A coarse timestamp hides an edit] → The change time, the inode, and the racy-window comparison by content, with a test that overwrites a file with the same size and sets the modification time back.
- [The Git queries on every request are slow on a very large repository] → They are constant, not per change. If one proves slow, a later change can skip them while `.git` and the working tree are quiet; this design does not rely on that.
- [The kept state is memory the host did not use before] → A byte limit with least-recently-used eviction; the host runs only while a reviewer is looking at it and stops after its idle timeout.
- [Concurrency makes a composition non-deterministic] → Results are merged by index in change order, the memo is single-flight, and the worker count is a test parameter.
- [Gains smaller than hoped on this loaded machine] → The first milestone is measured alone on the same project and recorded in the change; later milestones are kept only if their count budgets and their measurements justify them.

## Migration Plan

Nothing migrates: no file format, route, or flag changes, and the cache lives in memory for the life of one host. The work lands in milestones that each pass `npm run verify` and each leave every response unchanged:

1. Shared inputs of one composition (Decisions 1 and 2), which already speeds the command line.
2. The validated cache and single flight (Decision 4), which is what makes a repeat request cheap.
3. The change list as a subset of the composition (Decision 3).
4. Per-file analysis reuse (Decision 6).
5. Parallel workers (Decision 8) and the background check (Decision 5), each only if its measurement justifies it.

Rollback is reverting a milestone: every one is an addition behind the same function signatures.

## Open Questions

- Whether the racy window of 2 s and the content limit of 128 MiB suit the projects on the maintainer's other machines. Both are constants and can change without touching a requirement.
- Whether the other workspace routes that compose project state (`api/ui`, `api/approvals`, `api/history`) should use the same cache. They are not slow in the profile, so they are left for a later change if they become so.

## Why

The browser workspace host (`stele open --workspace`) is too slow to use on a project with many changes. On a loaded 10-core Mac, over a project with about 38 active changes and 21 specifications, `api/changes` took 73 s, `api/project` 24 s, and `stele project --outline` 15 s from a terminal. Even on the same machine with the load average at about 30, a single `api/changes` took 12 to 22 s.

The cause is how the host answers. Every request builds a complete project snapshot from the files again, and nothing is kept between requests:

- A snapshot composes each change as its own scope, and each scope loads the shared inputs again: every change's specifications, the declared identities, the input digest, the anchor scan, the design coverage walk, and the same four Git queries. The work grows with the number of changes times the size of the project.
- `api/changes` and `api/project` both compose the complete snapshot, the first only to list identifiers, stages, and task counts, so one page load pays twice.
- Concurrent requests compose side by side, so a renderer that polls three routes makes the machine do three snapshots at once.

The measured profile is in `design.md`. A reviewer who opens the workspace waits tens of seconds for the list, and the wait grows with every change in flight.

## What Changes

- **Compose each shared input once.** One project snapshot reads each file, lists each directory, and runs each Git query at most once, however many changes the project has, and gives exactly the bytes it gives today.
- **Keep the complete snapshot between requests.** The workspace host keeps what it composed, together with what the composition read: the stamp of every file and directory it read, every file or directory it found missing, and the output of every Git query it ran. A request that finds nothing changed gets the kept result without recomputation, without starting a language adapter or OpenSpec, and without reading file contents.
- **Never serve state older than the files.** Every request first checks the kept read set against the project. An edit, creation, deletion, rename, or Git move that happened before the request starts is never missed, with or without a file watcher. A timestamp too recent to trust is compared by content.
- **One computation per project state.** Concurrent requests that need the same state wait for one computation. A request that starts after a change never joins a computation that began before it.
- **A list that shows only what the list shows.** `api/changes` composes the changes' stages and task counts without composing the book of current specifications, folders, dependencies, or the attention list, and returns what the complete snapshot gives for those fields.
- **Analyze only changed source files.** After an edit to one source file, the language adapter analyzes that file, not every source file of the project, and the anchors stay the ones a full analysis gives.
- **Compose changes on parallel workers.** The changes of one snapshot compose on a bounded number of workers and merge in change order, so the result does not depend on the number of workers.
- **Bound what the host keeps.** The kept state has a byte limit. Exceeding it costs speed, never correctness.
- **Measure counts, not seconds.** Tests assert counts of file reads, Git and adapter launches, recomputations, and shared computations on a fixture project, which do not vary with machine load. The wall-clock figures stay in `design.md` as measurements.

No route, field, schema, or digest changes. `stele project`, `stele review`, and the MCP tools return the same bytes; `stele project` gets the shared-input saving.

Deferred, with the reasons in `design.md`: a persistent on-disk cache of adapter results across processes, per-change reuse inside one snapshot after a partial edit, an operating-system file notification API, and the other workspace routes that compose project state.

## Capabilities

### New Capabilities

- `workspace-performance`: How fast and how fresh the browser workspace host answers: shared inputs composed once, a validated cache of the project snapshot and per-change review between requests, one computation per project state, parallel composition, and results identical to an uncached composition.

### Modified Capabilities

None. The requirements of `workspace-host` and `project-snapshot` belong to active changes of the same names, and this change adds its behavior in its own capability so that it can archive in either order. Its requirements restate no route or field.

## Impact

- **Code:**
  - `internal/stele/project.go` and `project_stage.go`: the shared-input composition, the change-list path, and the worker pool.
  - `internal/stele/review_git.go`, `review.go`, `review_implementation.go`, `index.go`, `inputs.go`, `speclinks_changes.go`, `language_anchors.go`: the shared computations of one snapshot, reached through one per-composition holder.
  - New `internal/stele/read_tracking.go` (the tracked and memoized `repoFiles`), `internal/stele/validated_cache.go` (stamps, read sets, the single-flight cache), and `internal/stele/stat_unix.go` (inode and change time).
  - `internal/stele/mcp.go` and `review_host_changes.go`: the disk backend owns the cache, and `api/changes` uses the list path.
  - `internal/stele/lsp_watch.go` and `lsp_workspace.go`: the stat comparison the poller uses becomes a shared helper.
- **Behavior:** responses are byte-identical to today's. A warm request takes about the time of a stat of the project's files plus a handful of Git queries.
- **Dependencies:** none added. The Go standard library and the `git` executable only, as today.
- **Docs:** `docs/guide/mcp-review.md` (what the workspace host keeps and why it is never stale), and the changelog.
- **Tests:** a differential suite that compares the cached host with a cold composition after every kind of edit, and count budgets on a fixture project. The coverage gate stays at 100%.

## Depends on

- browser-workspace-host
- project-snapshot

## Sources

- Source: profile design.md Profile — where the seconds and the file reads of a workspace request go, measured on a project with 38 active changes.
- Source: stele internal/stele/review_host_changes.go changes — builds the complete project snapshot to list each change's identifier, stage, and task counts.
- Source: stele internal/stele/lsp_watch.go — the existing poller and client watch registration, and the stat comparison of `lspFiles.refresh`.

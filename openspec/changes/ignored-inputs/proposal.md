## Why

A pilot team's end-to-end results went stale the moment each run finished. Their Playwright suite writes session state to `apps/web/e2e/.state/*.json`, which the project's `.gitignore` ignores. The suite had no `inputs` entry, so its executions used the repository input set, and that set sweeps the test runner's folder without asking Git what it ignores: the files the run itself wrote changed its input digest. No setting excluded them, and declaring `inputs` was the only way out.

Files Git ignores are by definition not part of the project a commit records, so they cannot be what a result is bound to.

## What Changes

- The repository input set leaves out every untracked file that Git ignores in the project's worktree (`.gitignore` files, `.git/info/exclude`, the global excludes file). A tracked file stays even when an ignore pattern matches it.
- A project root outside a Git worktree, or where Git cannot run, keeps the set as before.
- Scoped input sets are unchanged: a file a test reaches through its imports, or that an `inputs` entry declares, stays an input whether Git ignores it or not, because such a file is known to affect the run (a generated route table, a declared fixture).
- Evidence recorded before is read as before. A widened execution whose repository input set held an ignored file is stale once, because the set's member list changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `execution` (in flight, change `scoped-staleness`, which defines the repository input set): a new requirement leaves files Git ignores out of the repository input set.

## Impact

- **Code:** `internal/stele/files.go` (`inputFiles`) and a Git query for the ignored files, run once per composition through the tracked Git queries.
- **Docs:** `docs/reference/cli.md` (inputs of an execution) and the changelog.
- **Contracts:** none; evidence keeps schema version 5.

## Depends on

- scoped-staleness

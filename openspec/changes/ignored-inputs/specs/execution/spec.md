<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Leave files Git ignores out of the repository input set
Verification-ID: req.execution.2378720ec667

The repository input set SHALL NOT contain an untracked file that Git ignores in the worktree that holds the project root, through a `.gitignore` file, `.git/info/exclude`, or the global excludes file. A file that Git tracks SHALL stay in the set even when an ignore pattern matches it. When the project root is not inside a Git worktree, or Git cannot list the ignored files, the set SHALL be computed without this exclusion. Scoped input sets SHALL keep every file they reach through dependencies or an `inputs` entry, whether Git ignores it or not.

#### Scenario: Keep end-to-end evidence current when the run writes ignored state
Verification-ID: scn.execution.8d6db286a765

- **WHEN** a Playwright test in `e2e/` with `e2e` evidence and no matching `inputs` entry runs with `stele test`, the project's `.gitignore` lists `e2e/.state/`, and the run writes `e2e/.state/session.json`
- **THEN** the execution has scope `repository`, its input set holds no file below `e2e/.state/`, and `stele verify` reports it current after the run writes the file again with other content

#### Scenario: Keep a tracked file that an ignore pattern matches
Verification-ID: scn.execution.63aeda03fe76

- **WHEN** `.gitignore` lists `*.json`, Git tracks `tests/fixtures/cart.json` and not `tests/fixtures/local.json`, and a widened execution was recorded
- **THEN** the repository input set holds `tests/fixtures/cart.json` and not `tests/fixtures/local.json`, and a change to `tests/fixtures/cart.json` makes the execution `stale`

#### Scenario: Keep the set unchanged outside Git
Verification-ID: scn.execution.a47182b6824d

- **WHEN** the project root is not inside a Git worktree and holds `.gitignore` listing `e2e/.state/` and the file `e2e/.state/session.json`
- **THEN** the repository input set holds `e2e/.state/session.json`

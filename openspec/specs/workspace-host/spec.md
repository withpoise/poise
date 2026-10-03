<!-- stele: spec v1 -->
# workspace-host Specification

## Purpose
Serve the whole project to the Stele browser workspace from one host, locally or through Tailscale Serve, so a reviewer can browse changes, specifications, source, diffs, and history and act through core's recorded services, without the browser inferring any fact, verdict, or decision.

## Requirements

### Requirement: Open the project workspace
Verification-ID: req.workspacehost.f0f1862cd007
The `stele open --workspace` command SHALL start one host for the whole project, with no fixed change or selection, and SHALL reject `--workspace` together with `--change`, `--specs`, `--phase`, `--path`, `--requirement`, or `--scenario`. `--port N` SHALL listen on `127.0.0.1:N`, for the scoped and the workspace host alike, and without it the operating system SHALL choose the port; the host SHALL never listen on another address. The command SHALL print one URL with the per-session token on standard output and SHALL honour `--no-browser` and `--idle-timeout` as the scoped host does. The page at the URL SHALL load the renderer's workspace entry, `workspace/index.js` and `workspace/stylex.css`, through a host-authored module that calls the entry's `mount` with the host's base URL. `GET api/session` SHALL report the workspace mode, whether the request is remote, the viewer's approver name and login for a remote request, and the routes the host grants. A port that cannot be opened, or an invalid option, SHALL exit with code `2` without serving.

#### Scenario: Serve the workspace on a chosen port
Verification-ID: scn.workspacehost.acc24fce3f2f
- **WHEN** `stele open --workspace --port 7420 --no-browser` runs with a renderer that has a workspace entry
- **THEN** it listens only on `127.0.0.1:7420`, prints one URL with the session token, starts no browser, the page loads `workspace/index.js` and `workspace/stylex.css` from the host, and `api/session` reports the workspace mode, a local request, and the granted routes

#### Scenario: Refuse invalid workspace options before serving
Verification-ID: scn.workspacehost.1ff3381b60bd
- **WHEN** `stele open --workspace` receives `--change`, a port outside 1 to 65535, or a port another process holds
- **THEN** it names the problem, serves nothing, starts no browser, and exits with code `2`

### Requirement: Serve a renderer's workspace entry
Verification-ID: req.workspacehost.53b2c305f484
The host SHALL serve renderer files from the embedded renderer or, with `--renderer DIR`, from that local build directory, which SHALL be resolved once at start. Before listening, the host SHALL require every entry file it serves to be a regular file inside the renderer directory: `full/index.js` and `full/stylex.css` for a scoped host, `workspace/index.js` and `workspace/stylex.css` for a workspace host. A workspace host SHALL additionally serve exactly the files that `workspace/manifest.json` lists under `assets`, each a regular file named `assets/<name>` with a JavaScript, CSS, WOFF2, SVG, or PNG extension, with the matching content type. A missing entry file, a listed asset that is missing, not regular, outside `workspace/assets/`, or of another type, or an unreadable manifest SHALL stop the command with exit code `2` before listening; an embedded renderer without a workspace entry SHALL be refused for `--workspace` with a message naming `--renderer`. Any other renderer path SHALL be answered as not found.

#### Scenario: Serve a local renderer build and its listed assets
Verification-ID: scn.workspacehost.78c70eec691d
- **WHEN** `stele open --workspace --renderer DIR` runs with a DIR whose manifest lists `assets/chunk.js` and `assets/icons.svg`, and the page requests them and an unlisted `assets/other.js`
- **THEN** the host serves the entry files and both listed assets with JavaScript and SVG content types from DIR, and answers not found for the unlisted file

#### Scenario: Refuse an unusable renderer
Verification-ID: scn.workspacehost.5d264dc91f82
- **WHEN** `--renderer` names a directory without `workspace/index.js`, a manifest lists `../secret.js`, a symbolic link out of the directory, or a `.html` asset, or `--workspace` runs without `--renderer` on an embedded renderer that has no workspace entry
- **THEN** the command names the problem, opens no port, and exits with code `2`

### Requirement: Accept remote reviewers only through Tailscale Serve identity
Verification-ID: req.workspacehost.5be97a2ac66f
With `--origin URL`, which SHALL be an `https` origin with a host name, an optional port, and no path, query, fragment, or credentials, and which SHALL be accepted only with `--workspace`, the host SHALL answer a request only when its peer is a loopback address, its `Host` equals the origin's host and port exactly, its `Origin`, when present, equals the origin exactly, and it carries exactly one `Tailscale-User-Login` header whose value `review.remote.people` in `stele.config.json` maps to an approver name; `127.0.0.1:<port>` SHALL then be refused. `review.remote.people` SHALL map each login to a valid reviewer name, and `--origin` SHALL be refused with exit code `2` when the project configures no people or configures them invalidly. Every other request guard of the host SHALL still apply. For a remote request, a plan approval and a review decision SHALL record the mapped approver as reviewer, `via: remote-review`, and the login, and a reviewer name in the request that differs from the mapped approver SHALL be refused. Plan validation SHALL accept `remote-review` approvals. Without `--origin`, the host SHALL ignore identity headers, and its plan approvals and review decisions SHALL record `via: local-review` and no login.

#### Scenario: Record a remote reviewer's decisions
Verification-ID: scn.workspacehost.142259186c8a
- **WHEN** a request through `--origin https://mac-mini.example.ts.net:7443` with `Tailscale-User-Login: jens@example.com`, which `review.remote.people` maps to `jensvansteen`, approves a pending plan entry and records an `approved` implementation decision
- **THEN** the plan approval records approver `jensvansteen`, `via: remote-review`, and the login, the review decision in `artifacts/review.json` records reviewer `jensvansteen`, `via: remote-review`, and the login, `api/session` names the viewer, and proposal verification of the change reports no `PLAN_EVIDENCE_INVALID` for the approval

#### Scenario: Refuse unidentified or misdirected remote requests
Verification-ID: scn.workspacehost.81ee67bec431
- **WHEN** a host with `--origin` receives a request without `Tailscale-User-Login`, with an unlisted login, with two login headers, with `Host: 127.0.0.1:<port>`, with another origin's `Host` or `Origin`, from a non-loopback peer, or naming a reviewer other than the mapped approver
- **THEN** each is refused with no project file read, no evidence run, and no approval or decision written

#### Scenario: Ignore identity headers without an origin
Verification-ID: scn.workspacehost.c58ae540d1f3
- **WHEN** a workspace host started without `--origin` receives a request with a `Tailscale-User-Login` header, and records a review decision
- **THEN** the header has no effect, `api/session` reports a local request with no viewer login, and the decision records the reviewer the request names and `via: local-review` with no login

#### Scenario: Refuse an invalid remote configuration
Verification-ID: scn.workspacehost.a4edc8f429fc
- **WHEN** `stele open` runs with `--origin http://host`, an origin with a path, `--origin` without `--workspace`, or `--origin` in a project without `review.remote.people`
- **THEN** it names the problem, opens no port, and exits with code `2`

### Requirement: List the project's changes
Verification-ID: req.workspacehost.3914c0e1ddec
`GET api/changes` SHALL return the saved revision, whether the working tree is dirty, the active changes from the project snapshot, each with its identifier, stage, and completed and total task counts, and the archived changes under `openspec/changes/archive/`, each with its identifier, archive folder, archive date, and the capabilities its delta specifications name, active changes by identifier and archived changes newest first.

#### Scenario: List active and archived changes
Verification-ID: scn.workspacehost.eb0d86cc67a5
- **WHEN** a project has two active changes, one with three of five tasks done, and two archived changes from different dates
- **THEN** `api/changes` lists both active changes with the stage and task counts the project snapshot reports, and both archived changes with their folders, dates, and capabilities, the newer first

### Requirement: Review any change of the workspace
Verification-ID: req.workspacehost.00b0a9059b07
A workspace host SHALL serve `api/snapshot` and `api/ui` for the change a `change` query parameter names, or for the current specifications with `specs`, with the phase and an optional requirement or scenario selection, and the result SHALL have the same digest `stele review` reports for the same selection and saved state. `api/record`, `api/approve`, and `api/run` SHALL act on the scope and selection their body names, through the same services and digest checks as the scoped host, and `media/<digest>` SHALL resolve a digest within the scope a `change` or `specs` query parameter names. A change that does not exist, an unsupported phase, or a scope without a UI plan SHALL be answered `404` with code `unavailable`; a stale digest SHALL be answered `409` with code `stale` and the current digest, and nothing written. Every workspace error SHALL be JSON with an `error` object holding a `code` and a `message`. The scoped host's routes and responses SHALL be unchanged.

#### Scenario: Review and act on a named change
Verification-ID: scn.workspacehost.3f51e841fcee
- **WHEN** the workspace requests the plan snapshot of change `checkout`, approves one of its pending entries with that snapshot's digest, and requests its implementation snapshot and UI review
- **THEN** each snapshot has the digest `stele review --change checkout --phase <phase> --json` reports, the approval is recorded through the shared approval service, and the UI review is that change's `UiReviewV1`

#### Scenario: Answer unknown and stale workspace requests honestly
Verification-ID: scn.workspacehost.f43b09a36de5
- **WHEN** the workspace requests a snapshot of a change that does not exist, a phase other than plan or implementation, a UI review of a change without a UI plan, or approves with a digest the project no longer has
- **THEN** the first three are answered `404` with code `unavailable`, the approval is answered `409` with code `stale` and the current digest, and nothing is written

### Requirement: Serve source text at a revision
Verification-ID: req.workspacehost.0972e8bda666
`GET api/source` SHALL return the bytes of the file at `path` as it is in the commit `revision`, a full 40-character hexadecimal commit name of the repository, with an `X-Stele-Blob` header naming its blob. The path SHALL be repository-relative, SHALL name a regular file tracked at that revision, and its content SHALL be at most 1 MiB of UTF-8 text without NUL bytes. `revision=worktree` SHALL serve the saved working-tree file only while the working tree is dirty, and only a tracked or not-ignored file contained in the repository without a symbolic link. Any other request SHALL be refused without returning file content: a malformed revision or path, a path with `..`, an absolute path, an untracked or ignored path, a directory, a symbolic link, a submodule, binary or oversized content, or `worktree` while the tree is clean.

#### Scenario: Serve a tracked file at a commit
Verification-ID: scn.workspacehost.0fa839620063
- **WHEN** the workspace requests `api/source` for a tracked Go file at the snapshot revision, after the file changed in a later commit
- **THEN** the response is the file's bytes at that revision as text, with the blob name in `X-Stele-Blob`

#### Scenario: Refuse unsafe or unsupported source requests
Verification-ID: scn.workspacehost.5c71cd0b6e8d
- **WHEN** `api/source` is requested with `../outside.txt`, an absolute path, a path untracked at the revision, a directory, a symbolic link, a binary file, a file larger than 1 MiB, an abbreviated or unknown revision, or `worktree` while the working tree is clean
- **THEN** each is refused with a JSON error and no file content

### Requirement: Serve the diff of a changed file
Verification-ID: req.workspacehost.e5715d9859fa
`GET api/diff` SHALL return, for a `path` in the named change's changed-file list, the base, the snapshot revision, the path, its change status, and the unified diff of that path between the base and the saved working tree, where the base is the same merge base core uses for that changed-file list and an added untracked file is diffed against an empty file. A path outside the changed-file list, a change that does not exist, or a repository where core reports no changed-file list SHALL be answered `404` with code `unavailable`.

#### Scenario: Diff a modified and an added file
Verification-ID: scn.workspacehost.608cd4cdcfdc
- **WHEN** a change's implementation snapshot lists a modified tracked file and an added untracked file, and the workspace requests the diff of each
- **THEN** each response names the merge base core used for the changed-file list, the snapshot revision, the path, and its status, and its diff shows the file's changes against that base, the added file against an empty file

#### Scenario: Refuse a diff of an unchanged path
Verification-ID: scn.workspacehost.336fda5cbe14
- **WHEN** the workspace requests the diff of a path that is not in the change's changed-file list, or of a change that does not exist
- **THEN** the response is `404` with code `unavailable` and no diff

### Requirement: Serve archived change history
Verification-ID: req.workspacehost.606788b976be
`GET api/history?change=<archived id>` SHALL return an archived change's documents as text: its proposal, design, tasks, delta specifications by path, and its `linkage-plan.json` and `approval-log.json` when present, reading only files inside that archive folder without following a symbolic link out of it. `GET api/history?capability=<id>` SHALL list the archived changes whose delta specifications include that capability, newest first, with each identifier, archive folder, and date, and an empty list for a current capability no archived change touched. An archived change that does not exist, or a capability that is neither a current specification nor named by an archived change, SHALL be answered `404` with code `unavailable`.

#### Scenario: Read an archived change's documents
Verification-ID: scn.workspacehost.003b1bf74191
- **WHEN** the workspace requests the history of an archived change with a proposal, tasks, two delta specifications, and a linkage plan but no design
- **THEN** the response carries those documents' text, the delta specifications by capability path, and no design

#### Scenario: Navigate from a capability to its history
Verification-ID: scn.workspacehost.b86b486ab214
- **WHEN** the workspace requests the history of a capability that two archived changes touched, of a current capability no archived change touched, and of a capability that does not exist
- **THEN** the first response lists both changes newest first with their folders and dates, the second is an empty list, and the third is `404` with code `unavailable`

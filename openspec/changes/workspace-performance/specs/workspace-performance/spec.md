<!-- stele: spec v1 -->
## Purpose

Keeps the browser workspace host fast and fresh on a project with many changes: shared inputs of one snapshot are composed once, a validated result is kept between requests, concurrent requests share one computation, and every response equals what a composition from scratch gives.

## ADDED Requirements

### Requirement: Compose each shared input of a snapshot once
Verification-ID: req.workspaceperformance.7e6de2b6bb3e
One composition of the project snapshot SHALL read each file at most once, list each directory at most once, and run each Git query at most once, however many active changes the project has. A change's scope SHALL use what the composition already read for the current specifications, the other changes' specifications, the declared identities, the input digest, the anchors, the design coverage inventory, and the Git change set, instead of loading it again. The work of a composition SHALL therefore grow with the size of the project, not with the number of changes times the size of the project. The canonical JSON of every page of the snapshot SHALL equal the bytes of a composition that gives each scope its own reads and shares nothing.

#### Scenario: Read each file once
Verification-ID: scn.workspaceperformance.c9b2157085a7
- **WHEN** the project snapshot is composed for a project with N active changes
- **THEN** no file is read from disk more than once and no directory is listed more than once, for every N

#### Scenario: Run the same Git queries for any number of changes
Verification-ID: scn.workspaceperformance.135ce9004eb3
- **WHEN** the project snapshot is composed for a project with N active changes and for a project with 2N active changes in the same repository state
- **THEN** both compositions start the same number of Git processes, which does not depend on the number of changes

#### Scenario: Give the bytes of a composition that shares nothing
Verification-ID: scn.workspaceperformance.7f45a57b5447
- **WHEN** the outline, the complete snapshot, and a page of one capability are composed for a project, once shared and once with every scope reading on its own
- **THEN** each page has identical canonical JSON in both compositions

### Requirement: Answer an unchanged project from the kept result
Verification-ID: req.workspaceperformance.ab2124d8ed58
The workspace host SHALL keep the complete project snapshot it composed and the review of each change it composed, together with what the composition read. A request for `api/changes`, `api/project`, or `api/snapshot` that finds the project's files and Git state unchanged since that composition SHALL be answered from the kept result with no composition, no language adapter or OpenSpec process, and no read of file contents. The outline, the complete snapshot, a capability page, and the change list SHALL all be answered from the one kept complete snapshot. The host SHALL keep at most a fixed number of bytes of file content, and a project that exceeds it SHALL get the same responses, more slowly.

#### Scenario: Repeat a request for an unchanged project
Verification-ID: scn.workspaceperformance.aacc916bd4da
- **WHEN** the host has answered `api/changes`, `api/project`, and `api/snapshot` for change C, and none of the project's files and none of its Git state has changed
- **THEN** the same three requests are answered with the same bytes, with no composition, no adapter or OpenSpec process, and no file content read

#### Scenario: Answer every page from one snapshot
Verification-ID: scn.workspaceperformance.6b3a3386b1aa
- **WHEN** `api/project` is requested as an outline, then as the complete snapshot, then as a page of one capability, and `api/changes` is requested, for an unchanged project
- **THEN** the project snapshot is composed once for all four requests

#### Scenario: Exceed the limit on kept content
Verification-ID: scn.workspaceperformance.25a7142d4265
- **WHEN** the file content a composition reads is larger than the host's limit
- **THEN** the host keeps no more than the limit of file content, and every response equals the response of a composition from scratch

### Requirement: Never serve state older than the project
Verification-ID: req.workspaceperformance.1460b4d2b53e
A request that starts after a change to the project SHALL be answered with a result equal to a composition from scratch of the project as it is when the request starts or later. A change is an edit, a creation, a deletion, or a rename of a file or directory the composition read or looked up, including one that is missing, and any change of the Git state the composition read. Before every answer the host SHALL compare what the composition read with the project. Two states SHALL count as the same only when every file and directory it read has the same size, modification time, change time, and inode, every file it found missing is still missing, and every Git query gives the same output. A file whose modification time lies too close to the time it was read for the timestamp to prove it unchanged SHALL be compared by content. A composition during which a file it read changed SHALL NOT be kept as current for that file. A failed composition SHALL NOT be kept.

#### Scenario: Edit a file after the first request
Verification-ID: scn.workspaceperformance.144f00ccf064
- **WHEN** a specification file is edited after the host has answered `api/changes` and `api/project`
- **THEN** the next `api/changes` and `api/project` equal the responses of a composition from scratch of the edited project

#### Scenario: Create or delete a file the composition looked up
Verification-ID: scn.workspaceperformance.2dec3ca78e05
- **WHEN** a change folder is created, a change folder is deleted, and a source file that carries an anchor is created, each between two requests
- **THEN** the request after each equals the response of a composition from scratch

#### Scenario: Replace a file with different content of the same size
Verification-ID: scn.workspaceperformance.65d35b75253f
- **WHEN** a file the composition read is overwritten with different content of the same size, and its modification time is set back to the earlier value
- **THEN** the next request equals the response of a composition from scratch, which shows the new content

#### Scenario: Move the Git state
Verification-ID: scn.workspaceperformance.2ed2a1fa0e19
- **WHEN** a commit is made, a file outside the specifications is edited in the working tree, and an untracked file is added, each between two requests
- **THEN** the request after each equals the response of a composition from scratch, including the revision, the dirty flag, and every human review state that depends on the changed files

#### Scenario: Change a file while a composition reads
Verification-ID: scn.workspaceperformance.95970f1c9709
- **WHEN** a file is edited after a composition has read it and before the composition finishes
- **THEN** the composition that read it is repeated or is not kept as current, and the next request equals the response of a composition from scratch

#### Scenario: Recover after a failure
Verification-ID: scn.workspaceperformance.a619dbfe0b23
- **WHEN** a request fails because a file cannot be read, and the file is then repaired
- **THEN** the next request succeeds with the response of a composition from scratch, and the failure is not served again

### Requirement: Stay correct without file notifications
Verification-ID: req.workspaceperformance.03838d3ef6ca
The host SHALL not depend on notifications of file changes for the correctness of a response. When it has no notifications, every response SHALL be checked against the project as the requirement "Never serve state older than the project" says. The host MAY also check the project in the background at a fixed interval while it is serving requests, and compose again when it finds a change, so that the next request finds a current result. A request that arrives during such a composition SHALL be answered from it only when it started after the last change, and otherwise SHALL start or join a composition that did, so that no request is answered from older state.

#### Scenario: Edit a file with no notification
Verification-ID: scn.workspaceperformance.b9784709aa30
- **WHEN** a file is edited between two requests and the host has received no notification of the change and has run no background check
- **THEN** the second request equals the response of a composition from scratch

#### Scenario: Join a background composition
Verification-ID: scn.workspaceperformance.48a80d654688
- **WHEN** the background check has found a change and is composing again, and a request arrives
- **THEN** the request is answered from that composition when it started after the change, and the project is composed once

### Requirement: Join concurrent requests for the same state
Verification-ID: req.workspaceperformance.a1682e636779
Concurrent requests that need the same composition of the same project state SHALL share one computation. A request that starts after a change SHALL NOT join a computation that started before it. A computation SHALL continue for the other requests waiting on it when one of them is cancelled, and SHALL stop when none is waiting and the host stops.

#### Scenario: Request the snapshot many times at once
Verification-ID: scn.workspaceperformance.e3689cd3c116
- **WHEN** eight requests for `api/changes` and `api/project` arrive together on a host with nothing kept
- **THEN** the project is composed once and all eight requests are answered with their responses

#### Scenario: Do not join a computation that started before a change
Verification-ID: scn.workspaceperformance.cf834e8d59d3
- **WHEN** a file is edited while the project is being composed and a request arrives afterward
- **THEN** the request is answered by a composition that began after the edit

#### Scenario: Cancel one of two waiting requests
Verification-ID: scn.workspaceperformance.4e15c08122e7
- **WHEN** two requests wait for the same computation and the first is cancelled
- **THEN** the second is answered from the computation

### Requirement: List the changes without composing the book of specifications
Verification-ID: req.workspaceperformance.ced3d71b4add
`api/changes` SHALL compose the stage and the task counts of each active change without composing the book of current specifications, the folders, the dependencies between changes, the source coverage, or the attention list, when it has no kept complete snapshot. Its response SHALL equal the response made from the complete snapshot. A change that cannot be composed SHALL stay listed with the stage the complete snapshot gives it.

#### Scenario: List the changes of a project that was not composed
Verification-ID: scn.workspaceperformance.5b8afaa3f3de
- **WHEN** `api/changes` is requested on a host with nothing kept, for a project with N active changes
- **THEN** the response lists each change with the stage and task counts the complete snapshot gives it, and no capability of the book of current specifications is composed

#### Scenario: List a change that cannot be composed
Verification-ID: scn.workspaceperformance.199f51e7915a
- **WHEN** one active change has a linkage plan that cannot be read, and `api/changes` is requested on a host with nothing kept
- **THEN** that change is listed with the stage and task counts the complete snapshot gives it, and the other changes are listed as usual

### Requirement: Analyze only the source files that changed
Verification-ID: req.workspaceperformance.a99282a99667
When the host composes again, it SHALL send to a language adapter only the source files whose content, or whose adapter and its other inputs, changed since the analysis it kept, and SHALL reuse the kept analysis of the others. The anchors, and the error for a file an adapter cannot analyze, SHALL equal those of an analysis of every file. A change to an adapter, to its version, or to a file it names as an input SHALL analyze every file it handles again.

#### Scenario: Edit one source file
Verification-ID: scn.workspaceperformance.27d12f5c70fd
- **WHEN** one of M source files that carry anchors is edited after a request, and the host composes again
- **THEN** the adapter receives that file alone, and the anchors equal those of an analysis of all M files

#### Scenario: Fail on a file the adapter cannot analyze
Verification-ID: scn.workspaceperformance.d99c00081b04
- **WHEN** a source file the adapter cannot analyze is edited after a request, and the host composes again
- **THEN** the request fails as an analysis of every file does, and no tolerant result is kept

#### Scenario: Change the adapter
Verification-ID: scn.workspaceperformance.bca42488f7d4
- **WHEN** the language adapter configuration changes between two requests
- **THEN** every file the adapter handles is analyzed again

### Requirement: Compose the changes of a snapshot on parallel workers
Verification-ID: req.workspaceperformance.4cd3bf599ebe
The changes of one snapshot SHALL compose on at most a fixed number of workers, and their results SHALL be merged in the order of the change identifiers. The canonical JSON of every page SHALL NOT depend on the number of workers. A failure that affects every scope SHALL fail the snapshot exactly as it does with one worker.

#### Scenario: Compose with one worker and with many
Verification-ID: scn.workspaceperformance.b3af20aeef03
- **WHEN** the project snapshot of a project with N active changes is composed with one worker and with eight workers
- **THEN** every page has identical canonical JSON in both compositions

#### Scenario: Bound the workers
Verification-ID: scn.workspaceperformance.91750b074725
- **WHEN** the project snapshot of a project with more active changes than the worker limit is composed
- **THEN** no more changes than the limit are being composed at any moment

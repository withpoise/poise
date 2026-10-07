<!-- stele: spec v2 -->
## Purpose

Allow a workspace renderer to detect whether its displayed project state needs refreshing without requiring the host to compose another complete project snapshot.

## ADDED Requirements

### Requirement: Check a displayed project identity
<!-- id: req.workspacefreshness.d18bc711b898 -->
The workspace host SHALL offer `GET api/freshness?digest=<project digest>&inputDigest=<repository input digest>`. Both query values SHALL be a lowercase `sha256:` digest of 64 hexadecimal characters. A successful response SHALL be JSON with `schemaVersion: 1` and `state` equal to `unchanged` or `refresh`. The host SHALL answer `unchanged` only when it retains a successfully composed complete project snapshot with both supplied identities and proves that snapshot's recorded inputs unchanged at the check. Otherwise it SHALL answer `refresh`, including when no snapshot is retained or its inputs cannot be validated. The hint SHALL NOT supply replacement content or an approval or execution verdict, and SHALL NOT guarantee freshness after the check.

#### Scenario: Recognize a retained unchanged identity
<!-- id: scn.workspacefreshness.fb3d4da4ad11 -->
- **WHEN** a caller checks the two identities of a retained complete project snapshot and all inputs that snapshot read are unchanged
- **THEN** the response has `schemaVersion: 1` and `state: unchanged`

#### Scenario: Notice a changed saved input
<!-- id: scn.workspacefreshness.6ac105d4a579 -->
- **WHEN** a file or directory the retained snapshot read or looked up is edited, replaced with different content of the same size and restored modification time, created, deleted or renamed before the caller checks its identities
- **THEN** the response has `state: refresh`, including when the host has received no file notification

#### Scenario: Notice a changed Git input
<!-- id: scn.workspacefreshness.847c0a453de0 -->
- **WHEN** the retained snapshot's observed revision, working-tree change set or previously missing revision content changes before the caller checks its identities
- **THEN** the response has `state: refresh` without deriving new review or approval states

#### Scenario: Handle a missing or different retained identity
<!-- id: scn.workspacefreshness.8f12a6f8840e -->
- **WHEN** the host has no retained snapshot, the retained snapshot has been evicted, its inputs cannot be validated, or either supplied identity differs from the retained snapshot's identity
- **THEN** the response has `state: refresh` and does not claim that the caller's displayed state is current

### Requirement: Keep freshness checks read-only and bounded
<!-- id: req.workspacefreshness.52e3b5b23f36 -->
A freshness request SHALL perform only validation of already retained snapshot inputs and SHALL NOT compose or wait for a replacement snapshot, parse specifications, start language adapters or OpenSpec, execute evidence, fetch remote data, write project files or grow the retained snapshot set. Validation SHALL retain the existing safeguards for file timestamp ambiguity, missing paths and Git state; uncertainty SHALL yield `refresh`. Any repeated validation query for the same recorded Git input within one request SHALL run at most once. A replacement snapshot SHALL be requested through the existing snapshot routes.

#### Scenario: Check freshness without rebuilding the project
<!-- id: scn.workspacefreshness.c9a00b398220 -->
- **WHEN** a caller requests freshness of a retained project snapshot, once before and once after a saved input changes
- **THEN** neither request starts a composition, parser, adapter, OpenSpec process, evidence execution, remote fetch or project write, and each recorded Git query is run at most once per request

#### Scenario: Check while a replacement is being composed
<!-- id: scn.workspacefreshness.0e9481f8bcd3 -->
- **WHEN** another request is composing a project snapshot and a freshness request cannot prove the caller's identity current from an already retained snapshot
- **THEN** the freshness response is `refresh` without joining or waiting for that composition and without installing a new retained snapshot

### Requirement: Preserve workspace authentication and compatibility
<!-- id: req.workspacefreshness.92c3656987f6 -->
The workspace session SHALL advertise `api/freshness` in its granted routes. The freshness route SHALL apply the same session token, loopback, Host, Origin and configured remote-identity guards as other workspace reads before accessing project inputs. Missing, duplicate or malformed identity query values SHALL receive `400` with a JSON error and no project-input access. Scoped hosts SHALL NOT advertise this workspace-only route. Existing project and review snapshot formats, bytes and stale-decision protections SHALL remain unchanged.

#### Scenario: Refuse untrusted or malformed freshness requests
<!-- id: scn.workspacefreshness.f38f33bf2407 -->
- **WHEN** a freshness request fails a workspace request guard or supplies missing, duplicate or malformed identity query values
- **THEN** it is refused before project-input validation, returns no project content, starts no execution and records no decision, with malformed query values receiving `400` and a JSON error

#### Scenario: Discover freshness through the installed workspace entry point
<!-- id: scn.workspacefreshness.1a59c5ba8197 -->
- **WHEN** a user starts the installed `stele open --workspace --no-browser` command, reads its session, loads a project snapshot, checks its identities, saves a changed specification and checks again
- **THEN** the session advertises `api/freshness`, the first hint is `unchanged`, the second is `refresh`, the ordinary project and review responses keep their existing canonical contracts, and the freshness requests record no approval or execution

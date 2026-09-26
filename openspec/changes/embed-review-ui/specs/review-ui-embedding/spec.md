<!-- stele: spec v1 -->
## Purpose

Integrate a versioned `stele-ui` renderer into Stele release artifacts while preserving the structured contract and server authority.

## ADDED Requirements

### Requirement: Serve a verified embedded review renderer
Verification-ID: req.mcpreview.1b27d18e09f9

A Stele release build SHALL embed the review renderer from one exact version of `@stele/review-ui`, together with a manifest naming the package version, the digest of every embedded file, and the review snapshot versions the renderer supports. The build SHALL fail when the embedded files do not match the manifest or when the renderer does not support the snapshot version Stele emits. Installed Stele SHALL serve the MCP Apps resource and local full review from embedded files without npm or network access. Builds without a renderer SHALL keep structured data and mutation tools working and SHALL advertise no UI resource.

#### Scenario: Serve the embedded renderer offline
Verification-ID: scn.mcpreview.4c97750e21ee
- **WHEN** installed Stele with no network or npm access opens a compact review and then the full review
- **THEN** both load from embedded files whose digests match the manifest

#### Scenario: Refuse an incompatible renderer bundle
Verification-ID: scn.mcpreview.c3445d2f415a
- **WHEN** a renderer bundle's files do not match its manifest digests, or its manifest does not list the snapshot version Stele emits
- **THEN** the build fails, names the mismatch, and produces no executable

#### Scenario: Degrade to structured review without a renderer
Verification-ID: scn.mcpreview.f84c1dd59d4a
- **WHEN** Stele is built without an embedded renderer and an MCP client opens a review
- **THEN** the review result advertises no UI resource and every data and mutation tool still works

### Requirement: Expose the compact renderer and full-review handoff
Verification-ID: req.mcpreview.f38699b957ad

When a verified renderer is embedded, opening a review SHALL return the canonical snapshot as structured tool content and reference its `text/html;profile=mcp-app` resource through MCP Apps metadata. The compact surface SHALL initialize through the MCP Apps bridge, render from tool results, call declared Stele tools for actions, and re-render from each authoritative snapshot. It SHALL show phase, scope, independent states, attention items with a shown-of-total count, offered actions, and a server-owned Open full review action.

#### Scenario: Open an interactive review
Verification-ID: scn.mcpreview.b848e5375a77
- **WHEN** an MCP Apps-capable host calls the review-opening tool for a change
- **THEN** it renders the embedded compact surface from the returned snapshot with the selected phase and scope, independent states, attention disclosure, and offered actions

#### Scenario: Run evidence from the interface
Verification-ID: scn.mcpreview.345c7a257004
- **WHEN** the reviewer chooses Run scenario in the rendered interface
- **THEN** the interface calls the declared execution tool with the snapshot's exact targets, shows progress when supported, and replaces its state with the refreshed snapshot

### Requirement: Open full review through a server-owned target
Verification-ID: req.mcpreview.934577649ea6

The renderer SHALL call `stele_open_full_review` with phase, scope, selection, and expected digest. On a current digest, the server SHALL return an opaque target preserving phase, scope, focused selection, repository revision, and snapshot digest. Renderer code SHALL NOT construct repository, pull-request, or local URLs. The loopback host SHALL enforce an unguessable process token, loopback peer, `Host`, `Origin`, root containment, and a no-network CSP, and SHALL route actions through the shared guarded services.

#### Scenario: Open the full review with its context
Verification-ID: scn.mcpreview.0f542a974775
- **WHEN** a reviewer focused on one scenario chooses Open full review
- **THEN** the server returns a loopback target, and loading it yields a full review for the same phase, scope, focused scenario, revision, and snapshot digest

#### Scenario: Refuse a stale full-review request
Verification-ID: scn.mcpreview.86bfd0f14cdb
- **WHEN** the project changes after the compact snapshot was composed and the reviewer chooses Open full review
- **THEN** the server returns a stale-snapshot conflict with the current digest and no target

#### Scenario: Reject unauthorized local review requests
Verification-ID: scn.mcpreview.b20631628495
- **WHEN** a request reaches the local full review without the process token, with a foreign host or origin, or from a non-loopback address
- **THEN** Stele rejects it before reading project data or performing any action

### Requirement: Render the canonical fixture corpus
Verification-ID: req.mcpreview.56220f85d117

Release verification SHALL render every canonical plan-phase and implementation-phase fixture through the installed embedded renderer in both compact and full surfaces, showing phase, scope, states, attention items, and offered actions.

#### Scenario: Render every canonical fixture
Verification-ID: scn.mcpreview.56220f85d117
- **WHEN** release verification runs against the embedded renderer
- **THEN** every canonical fixture renders in compact and full surfaces through the installed server

### Requirement: Keep presentation out of open Stele
Verification-ID: req.mcpreview.b7f336f20b8c

The public source tree and packed source distribution SHALL contain the versioned review contract and renderer integration boundary but SHALL NOT contain product renderer source, styling, browser build pipeline, presentation dependencies, or presentation tests. Those belong in `stele-ui`.

#### Scenario: Exclude product presentation from open Stele
Verification-ID: scn.mcpreview.b7f336f20b8c
- **WHEN** the public source tree and packed source distribution are inspected
- **THEN** they contain no product renderer source, styling, browser build pipeline, presentation dependency, or presentation test

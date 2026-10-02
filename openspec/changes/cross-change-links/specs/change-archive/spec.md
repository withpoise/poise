<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Archive changes in dependency order
Verification-ID: req.changearchive.db699e2916e6

In addition to the conditions of `Compute archive eligibility in core`, the archive service SHALL report, after them:

- `UPSTREAM_UNARCHIVED` for each active change that the change depends on, as `Derive dependencies between active changes` defines dependencies, targeting that change's ID and naming the links or the `## Depends on` entry that make it a dependency;
- `DEPENDENCY_CYCLE` once when the change is part of a dependency cycle, targeting the change and naming every member of the cycle in ID order.

`stele archive --dry-run` SHALL list them, and `stele archive` SHALL refuse while they apply, as for every blocker. Archiving the upstream change first SHALL need no other step: its dependents' links then resolve to the current specifications.

#### Scenario: Archive the upstream change first
Verification-ID: scn.changearchive.bb79edb8bb93

- **WHEN** a requirement of `admin-charges` relies on a requirement of the active change `charges`, both changes are otherwise eligible, `stele archive --change admin-charges --dry-run --json` runs, then `charges` is archived, and the dry run runs again
- **THEN** the first run lists one `UPSTREAM_UNARCHIVED` blocker targeting `charges` and `stele archive --change admin-charges` refuses, and after `charges` is archived the second run lists no blocker

#### Scenario: Refuse to archive a member of a cycle
Verification-ID: scn.changearchive.4cbecc488c24

- **WHEN** `charges` and `admin-charges` each rely on a requirement only the other declares, and `stele archive --dry-run` runs for each
- **THEN** each result lists `UPSTREAM_UNARCHIVED` for the other change and one `DEPENDENCY_CYCLE` naming `admin-charges` and `charges`, and is not eligible

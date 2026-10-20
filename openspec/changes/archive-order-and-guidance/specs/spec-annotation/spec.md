<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Restore the annotation after archiving
Verification-ID: req.specannotation.1707277552af

`stele archive` SHALL run `stele annotate --specs --targets-from` with the directory the archive created after OpenSpec's archive, and the `stele-archive` skill SHALL archive through `stele archive` and SHALL NOT archive with OpenSpec directly. The archive guidance that `stele init` merges into `openspec/config.yaml` SHALL name the same step. After a change that creates a new capability is archived, `stele annotate --specs` SHALL restore the annotation on the current specification that the archive created, and SHALL keep a merged current specification's existing annotation as the only one. `stele annotate --specs --targets-from <archived-change-directory>` SHALL also set the `targets` field of each current specification to the `targets` field of the same capability's delta spec in that archived change, adding the annotation when it is missing, removing the field when the delta spec has none, and preserving every other byte. The archive guidance SHALL pass `--targets-from` with the directory the archive created.

#### Scenario: Archive through Stele restores the annotation
Verification-ID: scn.specannotation.3baa32066f7a

- **WHEN** an agent follows `stele-archive`
- **THEN** it archives with `stele archive`, which runs the annotation repair with the new archive directory, never archives with OpenSpec directly or runs the repair itself, and finishes with `stele validate --specs`

#### Scenario: Direct OpenSpec archiving names the repair step
Verification-ID: scn.specannotation.23d533778e10

- **WHEN** `stele init` merges its guidance into `openspec/config.yaml`
- **THEN** the archive guidance tells the agent to run `stele annotate --specs --targets-from` with the new archive directory before `stele validate --specs`

#### Scenario: Restore the annotation on a new current specification
Verification-ID: scn.specannotation.b7e05fe76741

- **WHEN** OpenSpec archives an annotated change that creates one new capability and modifies another whose current specification is annotated, and `stele annotate --specs` runs afterwards
- **THEN** both current specifications start with exactly one `<!-- stele: spec v1 -->` line, and `stele validate --specs` reports no annotation diagnostic

#### Scenario: Restore the targets of archived delta specs
Verification-ID: scn.specannotation.0020f5fc5ce4
- **WHEN** OpenSpec archives a change whose new capability's delta spec declares `targets: api, web` and whose delta spec of an existing capability changes its targets from `ios` to `ios, android`, and `stele annotate --specs --targets-from` runs with the archive directory
- **THEN** the new current specification starts with `<!-- stele: spec v1; targets: api, web -->`, the existing one's first line declares `targets: ios, android` with every other byte unchanged, and a second run changes nothing

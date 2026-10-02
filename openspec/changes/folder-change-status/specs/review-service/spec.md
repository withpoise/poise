<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Select every specification below a folder
Verification-ID: req.reviewservice.7c44baa8edac

The path of a review selection MAY name a capability folder: a path relative to `openspec/specs/`, such as `domain/charges`, that names no specification file of the scope. A folder SHALL select every specification of the scope whose capability path equals the folder or starts with the folder followed by `/`, so `domain/charges` selects `domain/charges` and `domain/charges/charge-types` but not `domain/charges-archive`. A path that names a specification file of the scope SHALL keep its meaning, selecting that file only. A folder that selects no specification of the scope SHALL be rejected as a path outside the selected scope, before any partial data is returned. A requirement or scenario selected together with a folder SHALL lie below it. The snapshot SHALL name the folder, cleaned of a trailing `/`, as its `selection.path`, and SHALL present every selected specification, its requirements, scenarios, evidence, and attention, in canonical order, as the whole-scope snapshot does. `stele review --path`, the MCP review tools, and the workspace host's `api/snapshot` with `change` or `specs` SHALL accept a folder alike.

#### Scenario: Read a folder of a change and of the current specifications
Verification-ID: scn.reviewservice.67c561e94e26

- **WHEN** a change specifies `domain/charges/charge-types`, `domain/charges/discounts`, and `domain/charges-archive`, the current specifications hold `domain/charges/charge-types` and `catalog`, and `stele review --change <change> --path domain/charges --json`, the host's `api/snapshot?change=<change>&path=domain/charges/`, and its `api/snapshot?specs=1&path=domain/charges` run
- **THEN** the change snapshots present the specifications of `domain/charges/charge-types` and `domain/charges/discounts` and not `domain/charges-archive`, the CLI and the host return the same snapshot with `selection.path` `domain/charges`, and the current-specifications snapshot presents only `domain/charges/charge-types`

#### Scenario: Reject a folder that selects nothing
Verification-ID: scn.reviewservice.a9588959296c

- **WHEN** `stele review --change <change> --path domain/billing` runs for a change that specifies nothing below `domain/billing`, and `--path domain/charges --requirement <id>` runs for a requirement of `catalog`
- **THEN** both exit with an error naming the selection and print no snapshot

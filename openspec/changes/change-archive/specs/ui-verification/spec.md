<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Approve UI mappings explicitly
Verification-ID: req.uiverification.54c3d4cf9e98

A UI scope SHALL be approved separately from verification-plan entries and human review. An approval record SHALL hold:

- the approver;
- the date;
- `via`, with the value `cli`, `agent-confirmed`, `local-review`, or `remote-review`;
- optionally the revision;
- a mapping digest;
- the current adapter inventory digest.

The mapping digest covers:

- the scope kind, linked requirement and scenario IDs, and whitespace-normalized linked behavior text;
- the design provider, locator, selector, and digest;
- the implementation or runner entrypoint and target;
- every variant with its environment values;
- the behavioral evidence IDs;
- the canonical adapter inventory digest.

Both stages SHALL report `UI_INVENTORY_MISSING` when a scope has no current adapter inventory, `UI_MAPPING_UNAPPROVED` when it has no approval, and `UI_MAPPING_APPROVAL_STALE` when its mapping or inventory digest no longer matches. These findings are errors.

The `stele ui approve --change <change>` command SHALL write approval records with the same interaction rules as `stele approve`:

- interactive review in a terminal, showing linked behavior, scope kind, design locator and digest, entrypoint, variants, inventory summary, and added, removed, reordered, or changed members;
- `--confirmed-in-chat` for a confirmation that a human gave in an agent conversation;
- `--all --yes` without prompts;
- otherwise, it approves nothing and exits with code `2`.

The review host SHALL approve UI mappings through the same service, bound to the digest of the UI review the reviewer saw, recording `via: local-review`, or `via: remote-review` for a request the host accepted as remote. Verification SHALL accept an approval recorded with any of these `via` values and SHALL reject any other value.

For every selected scope, approval SHALL atomically write the reviewed current inventory as `ui-inventories/<ui-id>.json` beside the UI plan. It SHALL reject approval when no current inventory exists or when the expected review digest is stale. The approved inventory snapshot and approval record SHALL either both be written or neither be written.

The following SHALL NOT create, refresh, or remove a UI approval:

- verification-plan approval;
- human review decisions;
- viewing a design or preview;
- running captures;
- a matching capture result;
- accepting or updating a baseline.

UI approval SHALL NOT approve verification-plan entries.

#### Scenario: Report an unapproved mapping
Verification-ID: scn.uiverification.9df9288386b7
- **WHEN** a UI scope has no approval record
- **THEN** proposal verification reports `UI_MAPPING_UNAPPROVED` naming the scope, its linked behavior, and its design locator

#### Scenario: Make an approval stale when the design or mapping changes
Verification-ID: scn.uiverification.e6f8a50f31f4
- **WHEN** an approved scope's design digest, selector, entrypoint, variant list, linked behavior, or inventory changes, while another approved scope's scenario only changes whitespace
- **THEN** verification reports `UI_MAPPING_APPROVAL_STALE` for the first scope, and the second scope keeps its approval

#### Scenario: Record a UI approval confirmed in the conversation
Verification-ID: scn.uiverification.abb9fde76845
- **WHEN** `stele ui approve --change checkout --confirmed-in-chat` runs after the human confirmed the shown mappings
- **THEN** every pending or stale scope gets an approval record and canonical inventory snapshot with the approver, date, mapping digest, inventory digest, and `via: agent-confirmed`, the output names each approved scope, and `linkage-plan.json` is byte-identical

#### Scenario: Never infer a UI approval
Verification-ID: scn.uiverification.cccc8149ecec
- **WHEN** `stele approve --confirmed-in-chat`, `stele ui show`, `stele ui discover`, and `stele ui capture` run, and every capture of a pending scope matches its expected image
- **THEN** the scope remains `UI_MAPPING_UNAPPROVED`

#### Scenario: Refuse silent UI approval
Verification-ID: scn.uiverification.1f0f00472cd6
- **WHEN** `stele ui approve` runs without an interactive terminal and without `--confirmed-in-chat` or `--all --yes`
- **THEN** it approves nothing, exits with code `2`, and explains how to confirm

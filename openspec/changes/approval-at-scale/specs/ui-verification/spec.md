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

The `stele ui approve --change <change>` command SHALL write approval records with the same interaction rules as `stele approve`, for every pending or stale scope or for the scopes its arguments name:

- interactive review in a terminal, showing linked behavior, scope kind, design locator and digest, entrypoint, variants, inventory summary, and added, removed, reordered, or changed members;
- `--show` prints the same for every selected pending or stale scope, then the digest of the plan-phase UI review and the command that approves exactly what was shown; it writes nothing and needs no terminal;
- `--all` in an interactive terminal prints that summary and asks once whether to approve every scope shown;
- `--all --expect-digest DIGEST` approves every scope the summary with that digest showed, without prompts;
- `--confirmed-in-chat --expect-digest DIGEST` for a confirmation that a human gave in an agent conversation about the summary with that digest; without `--expect-digest`, `--confirmed-in-chat` approves nothing, exits with code `2`, and names `stele ui approve --show`;
- `--all --yes` without prompts;
- otherwise, it approves nothing and exits with code `2`.

Every UI approval decision, from the command line or the review host, SHALL be recorded as one decision in `approval-log.json` beside the UI plan, written together with the approval records and inventory snapshots or not at all. The decision SHALL hold kind `ui-mapping`, an ID that is the digest of its own content, the reviewer, the date, `via`, the revision when there is one, the phase and digest of the UI review it is bound to (the expected digest, or the review as composed when the command started), and every decided scope with its outcome (`approved`, `rejected`, or `skipped`), its mapping digest, and its inventory digest. A decision that approves and rejects nothing SHALL write nothing. A log that holds a UI mapping decision SHALL have schema version `2`; plan decisions keep their format, and a Stele that reads only version `1` refuses such a log instead of rewriting it.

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
- **WHEN** `stele ui approve --change checkout --confirmed-in-chat --expect-digest <digest>` runs with the digest of the summary shown, after the human confirmed the shown mappings
- **THEN** every pending or stale scope gets an approval record and canonical inventory snapshot with the approver, date, mapping digest, inventory digest, and `via: agent-confirmed`, the output names each approved scope, and `linkage-plan.json` is byte-identical

#### Scenario: Never infer a UI approval
Verification-ID: scn.uiverification.cccc8149ecec
- **WHEN** `stele approve --confirmed-in-chat --expect-digest <digest>`, `stele ui show`, `stele ui discover`, and `stele ui capture` run, and every capture of a pending scope matches its expected image
- **THEN** the scope remains `UI_MAPPING_UNAPPROVED`

#### Scenario: Refuse silent UI approval
Verification-ID: scn.uiverification.1f0f00472cd6
- **WHEN** `stele ui approve` runs without an interactive terminal and without `--confirmed-in-chat`, `--all --yes`, or `--all --expect-digest`
- **THEN** it approves nothing, exits with code `2`, and explains how to confirm

#### Scenario: Approve every shown UI mapping in one decision
Verification-ID: scn.uiverification.d39905ece00a
- **WHEN** `stele ui approve --change checkout --show` prints a digest for three pending scopes and `stele ui approve --change checkout --all --expect-digest <digest>` runs next without an interactive terminal, and in a second project one scope's inventory changes between the two commands
- **THEN** in the first project the three scopes are approved with `via: cli` and their inventory snapshots, and `approval-log.json` holds one `ui-mapping` decision listing the three scopes with their mapping and inventory digests; in the second project the command exits with code `2` and no plan, snapshot, or log file changes

#### Scenario: Refuse a UI confirmation without the shown digest
Verification-ID: scn.uiverification.b47ba4b7412e
- **WHEN** `stele ui approve --change checkout --confirmed-in-chat` runs without `--expect-digest`
- **THEN** it approves nothing, exits with code `2`, writes no plan, snapshot, or log file, and names `stele ui approve --show`

#### Scenario: Record a UI mapping decision from the review host
Verification-ID: scn.uiverification.2ac8baf920b5
- **WHEN** the browser posts `api/ui-approve` for two pending scopes with the displayed UI review digest
- **THEN** both scopes are approved with `via: local-review`, and `approval-log.json` holds one `ui-mapping` decision with the reviewer, the phase, that digest, and both scopes

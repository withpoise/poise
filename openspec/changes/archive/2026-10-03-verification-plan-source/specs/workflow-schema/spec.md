<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Guide apply and archive through OpenSpec configuration
Verification-ID: req.workflowschema.db5e762d55ea

`stele init` SHALL merge Stele guidance into `openspec/config.yaml`:

- `operations.apply.guidance`: confirm the verification levels first, add `@implements` and `@verifies` anchors while coding, and run `stele validate --change` before reporting the change done;
- `operations.archive.guidance`: `stele validate --change` must pass before archiving, and `stele validate --specs` runs afterwards;
- rules for the `verification` artifact;
- rules for the `design` artifact: evidence entries and their approval belong in the change's `linkage-plan.json`, and `design.md` explains the technical approach, discussing verification strategy only where it explains a design decision.

It SHALL keep every existing value and comment, add only missing entries, and leave the file byte-for-byte unchanged when nothing is missing.

#### Scenario: Merge guidance into existing configuration
Verification-ID: scn.workflowschema.6ffeeaa11cce

- **WHEN** `openspec/config.yaml` already has a context, comments, and user rules
- **THEN** after `stele init` the file keeps all of them and also contains the Stele guidance

#### Scenario: Merge guidance only once
Verification-ID: scn.workflowschema.61671da05c73

- **WHEN** `stele init` runs again on a configuration that already contains the guidance
- **THEN** the file is byte-for-byte unchanged

#### Scenario: Deliver guidance through OpenSpec itself
Verification-ID: scn.workflowschema.b184c4d2986a

- **WHEN** an agent asks OpenSpec for the apply or archive instructions of a change after `stele init`
- **THEN** the JSON output's `operationGuidance` contains the Stele guidance for that operation

#### Scenario: Keep evidence entries out of the design instructions
Verification-ID: scn.workflowschema.d0bd5c9ec410
- **WHEN** an agent asks OpenSpec for the `design` artifact instructions of a change after `stele init`
- **THEN** the JSON output's rules say that evidence entries and their approval belong in `linkage-plan.json` and that `design.md` explains the technical approach

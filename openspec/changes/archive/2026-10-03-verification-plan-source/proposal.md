## Why

Every planned evidence entry is written twice today: once in `linkage-plan.json`, which Stele validates and approves, and once as a row of a verification table in `design.md`, which nothing checks. The `stele-plan` skill requires the table under "The plan" and then tells the agent to "mark the design table approved" after `stele approve`. In browser design review (jensvansteen/stele#85) this shows the same scenario, level, rationale, and placement twice, under behavior review and again under architectural context, and the Markdown copy can disagree with the approval state that core actually recorded. The `PLAN_UNAPPROVED` fix line and the getting-started guide even send people to `design.md` to review levels, although approval is recorded only in the plan.

Stele treats specifications as code in English and verdicts as deterministic. A second, hand-maintained copy of the plan in prose is the opposite of that: the structured plan should be the one source, and `design.md` should explain the technical approach.

## What Changes

- **One source for evidence proposals and approvals.** `linkage-plan.json` is the only place a change records its scenario-level evidence entries (level, rationale, advisory placement, target) and their approval state. The `stele-plan` skill stops asking for a verification table in `design.md` and drops the "mark the design table approved" step. `design.md` keeps the technical approach, decisions, alternatives, and trade-offs, and may discuss verification strategy where it explains an architectural choice, without repeating every entry or any approval state.
- **Guidance at the design step.** `stele init` adds a rule for the `design` artifact to `openspec/config.yaml`, so OpenSpec's own design instructions say the same thing before an agent writes the design. The `stele` schema, its `verification` step, and the apply and archive guidance are otherwise unchanged.
- **Point reviewers at the plan.** The `PLAN_UNAPPROVED` fix line asks a human to review the planned levels in `linkage-plan.json` instead of `design.md`. Guides, the README, and the CLI reference stop describing a verification table and stop saying approval is recorded in `design.md`.
- **Historical tables are tolerated, never rewritten.** Stele never read the table, and it still does not: a table in an existing or archived `design.md` is design prose, carried unchanged in the plan review's design artifact, and it never changes an approval, a diagnostic, or a verdict. No migration command, and no archived record is edited.
- **Evidence beside each scenario in the review contract.** `ReviewSnapshotV1` already carries every plan-phase entry with its scenario, level, rationale, placement, approval state, and approval record. This change adds, additively and optionally, the entry's `target` for targeted specifications in both phases, and the `rationale`, `target`, and `approvalRecord` on implementation-phase evidence, so a renderer can show the same evidence card beside its scenario in both phases without parsing IDs or reading Markdown. A new canonical plan fixture covers a targeted plan whose design carries a stale historical table. The snapshot schema version stays 1.
- **Future plan editing, design only.** A review surface may later propose levels or rationales. The design records that such edits go through a core operation that writes `linkage-plan.json` with the plan validator and leaves entries unapproved; nothing is built here.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `verification-strategy`: MODIFIES "Guide planning and approval with the stele-plan skill" (the skill names the plan as the only source and asks for no design table; existing scenarios keep their text) and ADDS "Keep the verification plan the only source of evidence proposals and approvals".
- `workflow-schema`: MODIFIES "Guide apply and archive through OpenSpec configuration" to add rules for the `design` artifact; existing scenarios keep their text.
- `review-service`: ADDS "Carry each scenario's verification plan in review snapshots".

## Impact

- **Skills and templates:** `internal/stele/templates/stele-plan.md` and the repository's installed copies under `.agents/skills/stele-plan/` (`.claude/skills` links to it), and `internal/stele/templates/openspec-extend.mjs` with this repository's `openspec/config.yaml`. Projects that already installed `stele-plan` keep their copy (`stele init` never overwrites skills); the changelog says how to refresh it.
- **Go core (`internal/stele`):** the `PLAN_UNAPPROVED` fix text, and optional fields on `ReviewPlanEntry` and `ReviewEvidence`. No new dependency; plan validation and every approval path (`stele approve`, `--confirmed-in-chat`, MCP, local review host) are unchanged.
- **Contract:** additive optional JSON fields, one new file under `fixtures/review-snapshot/v1/`; existing fixtures change only where an implementation-phase evidence entry gains `rationale` or `approvalRecord`.
- **Documentation:** README, `docs/guide/getting-started.md`, `build-todo.md`, `openspec.md`, `mcp-review.md`, `docs/reference/cli.md`, and `CHANGELOG.md`. Example applications in `stele-examples` are updated separately.
- **Other in-flight changes:** `review-contract-enrichment` and `mcp-review-interface` MODIFY or ADD other `review-service` requirements, `adoption-feedback` ADDS a `verification-strategy` requirement about the same fix line and MODIFIES "Install the Stele workflow schema", and `mcp-review-interface` and `review-host` MODIFY "Record and enforce approvals". This change touches none of those requirements, so every archive order works. `adoption-feedback`'s fix-line test keeps passing because the new text still asks a human, names `stele approve`, and omits `--confirmed-in-chat`. `design-coverage` and UI review sections are unaffected.

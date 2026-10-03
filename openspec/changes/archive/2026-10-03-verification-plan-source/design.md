## Context

See proposal.md for the problem. The current state that shapes the approach:

- **Only the skill asks for the table.** `internal/stele/templates/stele-plan.md` ("The plan" and step 4 of "Approval") is the only instruction to write a verification table in `design.md` and to mark it approved. The `stele` schema's `design` and `verification` instructions (`openspec/schemas/stele/schema.yaml`, `internal/stele/templates/openspec-extend.mjs`) never mention a table. The repository's `.agents/skills/stele-plan/SKILL.md` is a byte-identical copy of the template, and `.claude/skills` links to `.agents/skills`.
- **Core never reads the table.** No Go code parses a table in `design.md`. The plan review carries `design.md` verbatim as a `design` artifact, and `review_links.go` scans design and task lines only for requirement IDs. Plan validation, approval digests, and every approval path (`stele approve`, `--confirmed-in-chat`, the MCP approval tool, the local review host) read and write `linkage-plan.json` only.
- **Two places still send people to `design.md`.** The `PLAN_UNAPPROVED` fix line ("review the levels in design.md") in `diagnostics.go`, and `docs/guide/getting-started.md` ("records your approval in `design.md`"), which is wrong today.
- **The plan snapshot is almost sufficient.** `ReviewPlanEntry` carries evidence ID, scenario, requirement, path, level, rationale, placement, approval state, suggestion flag, and approval record, and each `ReviewPlanScenario` lists its `evidenceIds`. The committed fixture `plan-change.json` already comes from a design without a table. Missing: the entry's `target` for targeted specifications (a renderer would have to parse it out of the evidence ID). Implementation-phase `ReviewEvidence` has level, approval, and placement, but no rationale, target, or approval record.
- **`stele init` never overwrites installed skills** (`scn.verificationstrategy.9dad8263a6c0`), and merges `openspec/config.yaml` additively.
- **In-flight changes.** `adoption-feedback` ADDS a requirement about the `PLAN_UNAPPROVED` fix line (ask a human, name `stele approve`, never `--confirmed-in-chat`) and MODIFIES "Install the Stele workflow schema"; `review-contract-enrichment` MODIFIES the two existing plan and implementation snapshot requirements; `mcp-review-interface` and `review-host` MODIFY "Record and enforce approvals". This change modifies none of those requirements.

## Goals / Non-Goals

**Goals:**

- `linkage-plan.json` is the single source of scenario-level evidence proposals and approval state; new changes carry no second evidence table.
- `design.md` explains technical approach, decisions, alternatives, and trade-offs.
- Deterministic plan validation and attributed approval paths are unchanged.
- Existing and archived records stay readable and unmodified.
- `ReviewSnapshotV1` alone lets a renderer show each scenario's evidence (level, rationale, placement, target, approval state and record) beside the scenario, in both phases.

**Non-Goals:**

- Browser layout or renderer changes (`stele-ui` can use the structured entries now).
- Any Markdown-derived or browser-created approval state.
- A migration command, or edits to archived changes and to active changes' existing tables in this repository.
- Refreshing already-installed skills automatically (`stele init` keeps its never-overwrite rule).
- Editing the plan from a review surface (see Decision 6).
- The visual review section: UI mappings, variants, design coverage, and their approvals already live in `ui-verification-plan.json` and `designCoverage` and are untouched.

## Decisions

### 1. The skill names the plan as the only record; design keeps architecture

**Chosen:** rewrite "The plan" in `stele-plan.md`: evidence entries (scenario, level, rationale, advisory placement, target) exist only in `linkage-plan.json`; `design.md` may explain a verification strategy where it motivates a design decision (for example, why a boundary is stubbed so it can be unit tested), but never lists the entries or an approval state. Approval step 4 becomes "run `stele approve --change <change> --confirmed-in-chat`" with nothing else to mark. The approval step still shows the pending entries in the conversation as a table: that is a transient view of the plan, not a stored copy.

*Alternative: keep the table but generate it from the plan.* Rejected: a generated copy in a hand-edited Markdown file still drifts the moment someone edits either side, and the review already renders the plan.

*Alternative: keep the table and have `verify` compare it with the plan.* Rejected: it makes a prose format part of the verdict, and it keeps the duplication the maintainer asked to remove.

### 2. Guidance at the design step through OpenSpec configuration

**Chosen:** `openspec-extend.mjs` appends one `rules.design` entry to `openspec/config.yaml`: "Stele: keep evidence entries and their approval in the change's linkage-plan.json, as the stele-plan skill describes; design.md explains the technical approach and discusses verification strategy only where it explains a design decision." OpenSpec returns artifact rules in `openspec instructions design --json`, the same way it already returns the `verification` rule, so OpenSpec's own propose skill sees it when it writes the design, before the verification step runs. The merge stays additive and idempotent, so existing projects gain the rule on the next `stele init`, and this repository's `openspec/config.yaml` gets it too.

*Alternative: patch the forked `design` instruction in `schema.yaml`.* Rejected: the fork is created once and only re-patched with `--refresh-schema`, so existing projects would not get it, and it edits OpenSpec's text instead of adding Stele's.

*Alternative: skill text only.* Rejected: an agent using OpenSpec's `openspec-propose` writes `design.md` before it reads `stele-plan`.

### 3. Historical tables are tolerated as prose; nothing is rewritten

**Chosen:** no migration. Core keeps not reading tables, which is now a stated requirement, with a test that a table claiming a different level and an approval changes no finding, verdict, or byte of `design.md`. Archived changes and this repository's active changes keep their tables as the record of what was reviewed then. The plan review keeps showing `design.md` verbatim, so a reader sees an old table as design text, next to the structured entries that are authoritative.

*Alternative: `stele plan migrate-design` that strips tables.* Rejected: rewriting archived records destroys review history, and active changes can drop their table by hand when they next edit the design.

*Alternative: a `DESIGN_TABLE_DEPRECATED` warning.* Rejected: detecting "a verification table" in free Markdown is a heuristic, not a deterministic check, and it would warn on every archived change.

### 4. `PLAN_UNAPPROVED` points to the plan

**Chosen:** the fix line becomes "ask a human to review the planned levels in linkage-plan.json and approve them with `stele approve {scope}`; an agent never approves without the human's explicit yes". It still satisfies `adoption-feedback`'s requirement (asks a human, names `stele approve`, no `--confirmed-in-chat`), so both changes archive in any order.

*Alternative: name `stele review --phase plan`.* Rejected for the fix line: `{scope}` can be `--specs`, which the plan phase rejects. The guides mention the plan review.

### 5. Additive snapshot fields, same in both phases

**Chosen:** `ReviewPlanEntry` gains optional `target`. `ReviewEvidence` (implementation phase) gains `rationale`, optional `target`, and optional `approvalRecord`, read from the scope's plan the same way the plan phase reads it. Absent values are omitted, so untargeted, unapproved output keeps its fields; `rationale` is always present in v2 plans and is added to implementation fixtures. The digest covers the new fields as it covers all snapshot content. `schemaVersion` stays 1, as in earlier additive changes (`spec-links`, `design-coverage`).

A new canonical fixture, `fixtures/review-snapshot/v1/plan-targets.json`, is composed from a small committed project with an `ios`/`android` targeted specification, one approved and one pending entry, and a `design.md` that still carries a stale historical verification table. It shows renderers the target field and that the table never reaches the entries.

*Alternative: a `plan` sub-object per scenario grouping entries.* Rejected: `evidenceIds` plus the flat `entries` list already give that grouping; restructuring would break the v1 contract.

*Alternative: leave implementation evidence as is.* Rejected: the same scenario card in the implementation review would lose its rationale and who approved it, pushing renderers to cross-read a plan-phase snapshot with a different digest.

### 6. Future plan editing from a review surface: a core seam, not built

A review UI may later let a reviewer propose a level or rewrite a rationale. The contract for that, recorded here only:

- The renderer never writes `linkage-plan.json` or Markdown. It calls a core operation (a CLI command, MCP tool, or review-host endpoint) that takes the evidence ID, the proposed fields, and the current snapshot digest.
- Core validates the edit with the same plan validator as `stele verify --stage proposal`, writes the plan atomically, and leaves the edited entry unapproved (an edit changes the approval digest, so an approved entry becomes stale).
- Approval stays a separate action through the shared approval service.

The stable keys that operation needs, evidence IDs and the snapshot digest, already exist, so this change adds no placeholder code or field.

## Risks / Trade-offs

- [Projects keep an installed `stele-plan` that still asks for the table] → `stele init` never overwrites skills by design. The changelog tells users to delete `.agents/skills/stele-plan` and rerun `stele init`; the new `design` rule reaches them on the next `stele init` regardless, and a table they still write is harmless because core ignores it.
- [Agents lose a readable summary of the plan in the design] → the plan review (`stele review --phase plan`, `stele open`) and `stele approve` show every entry with its scenario, and the approval conversation still shows them as a table.
- [Renderers read an old table as authoritative] → the snapshot requirement says the table is design text only, and the new fixture proves it with a table that disagrees with the plan.
- [Implementation fixtures change bytes] → additive fields only; `stele-ui` pins fixtures by Stele version.

## Migration Plan

Nothing to migrate. Existing tables stay. To pick up the new skill text in an existing project, delete `.agents/skills/stele-plan/` and run `stele init`. Rollback is reverting the template, config rule, fix line, and optional fields; no stored state depends on them.

## Verification strategy

The evidence entries for this change, with their levels, rationales, placements, and approval, live only in `linkage-plan.json`; this change is the first planned without a design table. Skill text is embedded template content, so unit tests over the installed skill prove it; the configuration rule must reach agents through the bundled OpenSpec CLI, so its scenario is an integration test; snapshot composition is in-process over temporary repositories.

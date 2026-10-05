---
name: stele-plan
description: Reference for planning Stele verification of OpenSpec scenarios and for confirming the planned levels. Used by stele-propose, stele-apply, and the stele schema's verification step.
---

# Plan Stele verification

Read the change's proposal, delta specs, and design before planning.

## Identities

Run `stele ids --change <change>`. Never write or edit a `Verification-ID` by hand: an ID names the behavior, not its wording. A version 2 specification (`<!-- stele: spec v2 -->`) keeps each ID in an `<!-- id: … -->` comment below its heading, so rendered Markdown reads as prose; a version 1 specification keeps it on a visible `Verification-ID:` line. `stele ids` writes the form of the file.

## Specification wording

Write requirement and scenario text that describes the system's behavior generically, with no mock domain data. Name things by their role: "a change C", "screens A and B", "a flow of three steps", "a key K", not an invented person, product, or screen.

Keep a concrete value only when its exact value is the behavior: file names, routes, flags, field names, status names, labels, event names, exit codes, and counts that a test asserts.

Invented example data belongs in test fixtures, tests, and documentation walkthroughs, never in the specification. A fixture's domain is test detail: in a specification it adds noise and lets unrelated or private naming leak in.

## Levels

Choose, per scenario, the lowest level that convincingly proves it. Levels are defined by what the test reaches:

- **unit**: calls code directly, in process, possibly with temporary files or stubbed dependencies.
- **integration**: exercises the code together with one real outside tool or service.
- **e2e**: uses the real product through its user-facing entry point: the UI for applications, the installed executable or package for command-line tools.

Propose one or more evidence entries per scenario. Give each a rationale that names the risk it covers and why its level is the lowest convincing one. Add a second level only for a distinct risk the first cannot cover, and say which.

## Placement

Read the project's `AGENTS.md`, `CLAUDE.md`, installed skills, and existing code and test layout, and suggest where each implementation and test should live, with a reason tied to those conventions. Placement is advisory: Stele never checks it. Project skills beside this one may add placement rules.

## The plan

`openspec/changes/<change>/linkage-plan.json` is the only record of the change's evidence entries and their approval. Never copy the entries into `design.md` as a verification table, and never write an approval state there. The design explains the technical approach; discuss verification strategy there only where it explains a design decision, such as why a boundary is stubbed so a unit test can prove it. Reviews show every entry beside its scenario from the plan.

Write the plan in schema version 2:

```json
{
  "schemaVersion": 2,
  "changeId": "<change>",
  "scenarios": {
    "scn.todo.0a1b2c3d4e5f": {
      "evidence": [
        {
          "id": "scn.todo.0a1b2c3d4e5f.unit",
          "level": "unit",
          "rationale": "Normalization is pure logic; no I/O is needed.",
          "placement": "tests/todo.test.mts, beside the existing Todo tests"
        }
      ]
    }
  }
}
```

- List every scenario of the change. Requirements are not listed; their `@implements` anchors are checked during implementation.
- The evidence ID is the scenario ID plus the level, such as `.unit`. A second entry of the same level uses `.unit.2`, then `.unit.3`.
- Never write code or test locations other than the advisory `placement`, and never write an `approval`: only `stele approve` records approvals.

## Targets

Skip this section unless the change's specifications declare targets on their first line, such as `<!-- stele: spec v1; targets: ios, android -->`. Targets are optional: without them a specification describes the project itself. A target is a place that produces evidence, configured in `stele.config.json` with its `paths`.

Where differences between targets belong:

- **Behavior differences go in the specification**, as separate scenarios narrowed with a `Targets:` line under one shared requirement. Put `Targets:` directly below the heading, next to its Verification-ID. It stays a visible line in both versions, because it changes what the behavior means for a reader. It may only narrow its parent, never widen it.
- **Testing differences go in the plan**, as evidence levels per target: iOS may prove a scenario with a unit test while Android uses an integration test.

A scenario of a targeted specification needs one or more entries for every target it applies to. Each entry has a `target`, and its evidence ID puts the target between the scenario and the level: `scn.share.3c4d5e6f7a8b.ios.unit`, then `….ios.unit.2`. Ordinals count per scenario, target, and level. Do not plan a target a scenario does not apply to (`PLAN_TARGET_NOT_APPLICABLE`).

```json
{
  "id": "scn.share.3c4d5e6f7a8b.android.integration",
  "target": "android",
  "level": "integration",
  "rationale": "The share intent needs the real Android framework.",
  "placement": "android/app/src/androidTest, beside the list tests"
}
```

Three patterns:

- **Replicas**: the same behavior built for several targets, such as `vscode`, `zed`, and `jetbrains`. Every target needs its own evidence entry, test, and `@implements` anchor. Example: `scn.lens.0a1b2c3d4e5f.vscode.e2e`, `….zed.integration`, and `….jetbrains.integration`, plus one platform-only scenario per replica narrowed with `Targets: vscode`.
- **Split**: one behavior divided over parts, such as `api` and `web`. Narrow each requirement to its side with `Targets: api` or `Targets: web`. A contract requirement lists both sides, and each proves its own side: `….api.integration` shows the handler serves the documented shape, and `….web.unit` shows the client parses it against a stub built from the same contract.
- **Journey**: an end-to-end flow across everything, narrowed to a `system` target that is `evidenceOnly` in the configuration. It has one entry, such as `….system.e2e`, anchored in the end-to-end suite. The requirement still needs one `@implements` anchor anywhere in the project.

Run `stele verify --stage proposal --change <change>` and fix what it reports. Until the human approves, it reports `PLAN_UNAPPROVED` for every new entry; that is expected and is resolved only by the approval step.

## Links

Skip this section unless a requirement of the change has a link, which names a requirement it builds on, such as a Reservations screen relying on a reservation rule. A version 2 specification writes it as `<!-- relies-on: <requirement-id> (<title>) -->` below the heading, and version 1 as a `Relies on:` line.

- A requirement proves its own behavior, and the relied-on rule stays proven in its own capability. Plan evidence for the relying behavior only, for example that the screen shows the pickup dates the reservation rule produces, with the pickup-date computation real or stubbed. Never plan a second proof of the relied-on rule.
- A change that modifies a relied-on requirement reports each relying requirement it keeps as `SPEC_LINK_UPSTREAM_CHANGED`. Tell the human which requirements rely on it; change them in the same change only if their behavior changes too.
- A change that removes a relied-on requirement fails with `SPEC_LINK_REMOVED` until it modifies or removes each relying requirement.
- A link may name a requirement that another active change plans. The relying change then depends on that change and can be archived only after it (`UPSTREAM_UNARCHIVED`); plan and implement it independently. Name a dependency that no link carries, such as the new behavior of a current requirement the other change modifies, in the proposal's `## Depends on` section, one change per list item. Never merge changes or restate a rule only to avoid a link.

## Sources

Record where the behavior you plan came from, so a reviewer can check it against its origin. Most of the time a reference is attribution only: it says what you read, and Stele resolves nothing.

- Cite a source as `<source> <reference>`: a source name, such as `notion` or `refactor`, and free text naming what you read, such as a requirement code, a glossary term, or a file: `Source: notion BOOK-001`, `Source: refactor hold_days (schema/shop/hold-config.ts)`. Without `sources` in `stele.config.json`, any source name works.
- End a reference with a note when it helps a reviewer: ` — ` and a few words saying what the source states, such as `Source: notion BOOK-001 — Create/edit/retire reward types without code.` The note follows the resolve part, if any. It is text: Stele never resolves or checks it.
- Put the ticket, message, or document that motivated the change in the proposal's `## Sources` section, one reference per line: `- Source: linear ENG-412`. A change-level reference covers every requirement and scenario the change adds, modifies, or renames.
- Add a reference to a requirement or scenario only for a more specific source, such as the legacy code a rule was taken from. Write it in the metadata block below the heading, next to its ID: `<!-- source: legacy reserve rule -->` in a version 2 specification, `Source: …` in version 1. A `Source:` line anywhere else stays text.
- Reference only what you actually read. For behavior you inferred, write `<!-- source: none -->`, optionally followed by a short reason: `<!-- source: none inferred from the legacy admin UI -->`. Never cite a source you did not read to cover a guess.
- When the behavior deliberately differs from its source, say so in the requirement's text. A reference has no relation.
- Add a third part only when you have one: the link you opened (`Source: notion BOOK-001 https://www.notion.so/…`), which is shown as a link and never resolved, or `<source>:<locator>` for a source with an adapter in `stele.config.json` (`Source: legacy reserve rule legacy:app/models/hold.rb#L10-L42`), which Stele resolves and locks.
- Before reporting a plan with a locator, run `stele sources resolve`. For a `recorded` source you reached through your own tools, such as a Notion page read through a connector, record exactly what you read: `stele sources record <source> <locator>` with `{"title": …, "url": …, "text": …}` on standard input.
- When verification reports `SOURCE_DRIFT`, show the recorded and the observed content from the review's `sourceEntries`, say whether the behavior still holds, and ask the human before running `stele sources accept <source> <locator>`. Never accept drift silently.

## Approval

At the start of applying a change, before any implementation:

1. Run `stele approve --change <change> --show`. It lists every entry reported as `PLAN_UNAPPROVED` or `PLAN_APPROVAL_STALE`, grouped by requirement and scenario, and ends with the review digest. It writes nothing. For a plan of more than 20 such entries, run `stele approve --change <change> --show --group requirement` instead: one line per requirement with its counts, every stale entry in full, and the digest.
2. Show the entries in the conversation as a table: scenario, level, why, and suggested placement, or for a large plan the groups with their counts. For a stale entry, show what changed since it was approved. Show the review digest. For a large plan, also offer the human the grouped review in a terminal, `stele approve --change <change> --group requirement`, and the browser review, `stele open --change <change> --phase plan`, where the human can approve directly.
3. Ask: "Approve these levels and start implementing?", or for a large plan which groups to approve.
4. Only after an explicit yes, run `stele approve --change <change> --confirmed-in-chat --expect-digest <digest>` with the digest you showed, once: narrow it with `--requirement`, `--capability`, `--level`, or `--target` to what the human approved, and add `--skip <evidence-id>` for each entry they left out. It records the decision in `linkage-plan.json` and `approval-log.json`; there is nothing else to mark. Every decision changes the digest, so a second command with the same digest is refused.
5. If Stele refuses because the plan changed since you showed it, show it again and ask again. If it refuses because the project requires a human to approve, ask the human to approve in a terminal with `stele approve --change <change>` or in the browser review, wait, and run the proposal check again. Never work around the refusal.
6. Otherwise, revise the plan with the `openspec-update-change` workflow, run the proposal check again, and ask again.
7. Never approve silently, and never treat a request to apply or implement as approval.

Changing a scenario's wording, or an entry's level or rationale, makes its approval stale, so it comes back in step 1.

## Approval policy

Skip this section unless `stele.config.json` sets `approvalPolicy`. The policy only decides who may approve the plan; when it does not allow an agent, the steps of the Approval section stay a person's.

1. After the proposal check, run `stele approve --change <change> --show` and read its "Approval policy" part: the effective rating with its source and whether it is current, the facts, and which provenances the evaluation allows.
2. If the rating is `unrated` and a classifier is configured, run `stele classify --change <change>`, then run `stele approve --change <change> --show` again. A rating recorded for an earlier version of the plan counts as missing.
3. If the evaluation allows `policy`, run `stele approve --change <change> --policy --expect-digest <digest>` with the digest it printed. It approves every pending entry without a human step and records whether an agent may start implementing, as every approval does.
4. If the evaluation allows only `agent-confirmed`, use the conversational approval of the Approval section, after the human's explicit yes.
5. If only `ui` and `cli` are allowed, hand the approval to the human, in a terminal with `stele approve --change <change>` or in the browser review, say which rating or rule requires it, and wait.
6. After an approval under the policy, tell the human which rule or rating allowed it, and that the implementation review and the archive stay with a person. Stop at the implementation review.
7. Never edit `approvalPolicy`, the classifier command, or a classification, never override a rating, and never loosen a rule in order to make a plan qualify.

## UI verification

Skip this section unless appearance is part of the behavior the change specifies, such as a flow, a family of screens, or a component catalog that a design defines. Never add one OpenSpec scenario per screen or component: the scenario states the behavior, and a UI scope covers how it looks.

- Plan high-level UI scopes in `openspec/changes/<change>/ui-verification-plan.json`: a `flow`, a `surface-set`, or a `component-set`, each linked to the requirements or scenarios it presents, with its design source, entrypoint, and variants. The project's UI adapter discovers the detailed checkpoints, screens, or components.
- List only the variants that carry distinct risk, such as a dark theme or a compact device, not every combination. A variant is required only where the discovered inventory declares it.
- Leave out `id` and run `stele ui ids --change <change>`. Never write a UI identity by hand.
- When one screen appears in more than one scope, such as a flow checkpoint and a surface-set screen, have the adapter declare the same `screen` key on those members (it takes the key from the mapping it already keeps), so `stele ui map` shows them as one screen. Apps are the folders below `openspec/specs/apps/` (or the ones `ui.apps` declares), so put a requirement of an app under its folder, such as `apps/rider/book-ride`, and keep shared logic in capabilities outside `apps/`. A screen key is part of the inventory digest and is approved with the mapping. Run `stele ui catalog` to list designed screens that no scope presents yet, and offer to plan a scope for each one worth specifying; the map shows them as unspecified and never as a failure.
- A capture never replaces behavioral evidence. Captures have a kind, not a level: plan the behavior's unit, integration, or e2e evidence in `linkage-plan.json` as usual, and list it under `behaviorEvidence` only to show both side by side.
- Run `stele ui discover --change <change>`, then show the scopes with `stele ui show --change <change> --phase plan`.
- If some designs must exist before approval, set `designCoverage` on the scope (`{"missing": "required"}`, with per-variant `variants` exceptions) or `ui.designCoverage.missing` in `stele.config.json`. Each `missing-required` cell is `UI_DESIGN_MISSING`. Never ask the adapter to mark a gap `notApplicable` to silence it; only the human decides that a variant needs no design.
- To let the human see how the current implementation compares with the design before deciding, run `stele ui capture --preview --change <change>` and point to the "Preview captures" section of `stele ui show --change <change>`. A preview never counts as a capture and never approves a mapping.

UI mapping approval is separate from level approval. After the levels are approved:

1. Run `stele ui approve --change <change> --show` and show each pending or stale UI mapping in the conversation: linked behavior, kind, design locator, variants, the inventory's members and changes, and its design coverage: per member and variant `present`, `missing-required`, `missing-optional`, or `not-applicable`, a flow's recording row, and every `missing-required` gap. Show the UI review digest it printed.
2. Ask: "Approve these UI mappings?"
3. Only after an explicit yes, run `stele ui approve --change <change> --confirmed-in-chat --expect-digest <digest>` with the digest you showed.
4. A level approval never approves a UI mapping, and neither does a matching capture.

## Version 1 plans

Plans with `schemaVersion` 1 map each ID to a `path#selector` target. They are accepted with a `PLAN_V1_DEPRECATED` warning until Stele 0.2.0. Convert one with `stele plan migrate --change <change>`, review the migrated levels and rationales, and approve them.

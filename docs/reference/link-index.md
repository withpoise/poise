# Link index

`stele index` prints one JSON document with every link between specifications, code, and tests, for editors and review tools. An editor can show a requirement's text and a scenario's steps when the cursor rests on an ID, like a doc comment, jump from a scenario to its implementation and tests, and offer to run a scenario with `stele test <id>`.

```bash
npx stele index --change todo-basics            # the change and the current specifications
npx stele index --specs                         # the current specifications only
npx stele index --all --output-file index.json  # every scope, written to a file
```

The document is deterministic: identical inputs give identical bytes, with no timestamps. Run the command again whenever you need fresh data; Stele does not watch files.

## Document

```json
{
  "schemaVersion": 1,
  "scopes": [
    { "id": "todo-basics", "kind": "change" },
    { "id": "specs", "kind": "specs" }
  ],
  "specFiles": [
    {
      "scope": "todo-basics",
      "path": "openspec/changes/todo-basics/specs/todo/spec.md",
      "annotation": "annotated",
      "version": "v1"
    },
    { "scope": "specs", "path": "openspec/specs/todo/spec.md", "annotation": "missing", "version": null }
  ],
  "requirements": [
    {
      "id": "req.todo.22b616c90f42",
      "scope": "todo-basics",
      "title": "Add a todo",
      "text": "The system SHALL add a todo with the entered title.",
      "source": { "path": "openspec/changes/todo-basics/specs/todo/spec.md", "line": 4 },
      "specVersion": "v1",
      "scenarios": ["scn.todo.20d9cd2785a4"],
      "implementations": [{ "path": "src/todo.mts", "line": 7, "selector": "addTodo" }]
    }
  ],
  "scenarios": [
    {
      "id": "scn.todo.20d9cd2785a4",
      "scope": "todo-basics",
      "requirement": "req.todo.22b616c90f42",
      "title": "Non-empty title",
      "text": "- **WHEN** the user enters a non-empty title\n- **THEN** a todo with that title is added",
      "steps": [
        { "keyword": "WHEN", "text": "the user enters a non-empty title" },
        { "keyword": "THEN", "text": "a todo with that title is added" }
      ],
      "source": { "path": "openspec/changes/todo-basics/specs/todo/spec.md", "line": 9 },
      "specVersion": "v1",
      "evidence": [
        {
          "id": "scn.todo.20d9cd2785a4.unit",
          "level": "unit",
          "approval": "approved",
          "placement": "tests/todo.test.mts",
          "tests": [{ "path": "tests/todo.test.mts", "line": 5, "selector": "adds a todo" }],
          "execution": { "state": "executed", "outcome": "passed" }
        }
      ]
    }
  ],
  "anchors": [
    {
      "id": "req.todo.22b616c90f42",
      "scope": "todo-basics",
      "annotation": "implements",
      "kind": "code",
      "path": "src/todo.mts",
      "line": 7,
      "selector": "addTodo",
      "status": "linked"
    },
    {
      "id": "scn.todo.20d9cd2785a4",
      "scope": "todo-basics",
      "annotation": "verifies",
      "kind": "test",
      "path": "tests/todo.test.mts",
      "line": 5,
      "selector": "adds a todo",
      "evidenceId": "scn.todo.20d9cd2785a4.unit",
      "level": "unit",
      "status": "linked"
    }
  ]
}
```

## Scopes

`scopes` lists the scopes in order: with `--change`, the change and then the current specifications when there are any; with `--specs`, only `specs`; with `--all`, `specs` and then every active change in directory order. Every requirement, scenario, and anchor carries the `scope` it belongs to. A requirement that a change modifies appears once per scope with the same ID, so an editor can show the current and the proposed text side by side.

## Specification files

`specFiles` lists each specification file once per scope, in scope order and then by path, with its [annotation](/concepts/spec-format) state: `annotated`, `missing`, `misplaced`, `malformed`, or `unsupported`. `version` is the declared version of an annotated or unsupported file, and otherwise `null`. Field values are not listed.

`specFiles` and `specVersion` were added within schema version 1; readers that do not know them can ignore them.

## Requirements and scenarios

Requirements and scenarios follow spec order within a scope. Lines are 1-based.

- A requirement's `text` is the Markdown under its heading, without the `Verification-ID` line and without its scenarios.
- A scenario's `text` is its raw Markdown below the heading, without the `Verification-ID` line. `steps` has one entry per `- **KEYWORD** …` bullet, with the keyword in upper case (`GIVEN`, `WHEN`, `THEN`, `AND`, …). A bullet that continues on following lines is one step with the lines joined by spaces. A bullet without a bold keyword is a step with an empty `keyword`, and a scenario without text has an empty `text` and no steps.
- `implementations` lists the requirement's `@implements` anchors, each physical anchor once.
- `implementationFlow` appears only when an `@implements` anchor of the requirement has a step or a description; see [Implementation flows](#implementation-flows).
- `specVersion` is the format version of the item's file, such as `v1`, or `null` unless the file is annotated with a supported version.
- `reliesOn` and `reliedOnBy` appear only on requirements with [specification links](#specification-links).

## Implementation flows

An `@implements` anchor can carry a step and a description, such as `@implements req.checkout.123456789abc.2 Reserve inventory` (see the [CLI reference](/reference/cli#implementation-flows)). A requirement with such anchors has an `implementationFlow`:

```json
{
  "steps": [
    {
      "step": 1,
      "contributors": [
        { "path": "src/cart.ts", "line": 18, "selector": "validateBasket", "description": "Validate basket" }
      ]
    },
    {
      "step": 2,
      "contributors": [
        { "path": "src/stock/repository.ts", "line": 3, "selector": "lock", "description": "Lock the rows" },
        { "path": "src/stock/service.ts", "line": 12, "selector": "reserve", "description": "Reserve inventory" }
      ]
    }
  ],
  "unnumbered": [
    { "path": "src/checkout.ts", "line": 40, "selector": "checkout", "description": "Coordinates checkout" }
  ]
}
```

- `steps` are in numeric order, so step 10 follows step 2. Each lists its `contributors` by path, line, selector, and description. Gaps and repeated steps are shown as written.
- `unnumbered` lists the described anchors without a step, after the steps, and is absent when there are none. Unnumbered anchors without a description appear only in `implementations`.
- A contributor that repeats another on the same declaration, with the same step and description, is listed once in the flow; `implementations` and `anchors` still list every physical anchor.

The flow is review metadata. It never changes linkage, execution, or the verdict.

Every location in `implementations` and in an evidence entry's `tests`, and every entry in `anchors`, can carry the anchor's `step` and `description`. All of these fields are absent when empty, so the index of a project whose anchors have no steps or descriptions is byte-identical to the one earlier releases printed, apart from the Stele version. They were added within schema version 1; readers that do not know them can ignore them.

## Evidence

Each scenario lists its evidence:

- Under a version 2 plan, one entry per planned evidence ID, with its `level`, advisory `placement`, and `approval`: `approved`, `unapproved`, or `stale` (the scenario or entry changed since it was approved).
- Otherwise one entry per evidence ID that its test anchors name, or the scenario ID for bare anchors. `approval` is `v1` when a version 1 plan targets the scenario, with that plan's `target`, and `unplanned` when no plan does.

`tests` lists the test anchors of an entry, with each anchor's optional `description`. A named test that carries anchors for several entries is listed under each, with the description of that entry's anchor. `execution` is the last known outcome from `artifacts/test-results.json`:

| `state` | `outcome` | Meaning |
|---|---|---|
| `executed` | `passed` or `failed` | Every test of the entry ran with the current inputs |
| `stale` | `passed` or `failed` | The last outcome, recorded before one of its inputs changed |
| `not-run` | `not-run` | A test of the entry has no recorded execution |

Each execution is bound to its own [input set](/reference/cli#inputs-of-an-execution): the files its test can reach and the configuration of its run. Editing a file no test of the entry reaches leaves the outcome current. A `stale` execution has a `reason`, [the codes and files](/reference/cli#why-evidence-is-stale) that made it stale, combined over the entry's tests.

## Targets

These fields appear only when a scope has [targeted](/guide/targets) specifications, so the index of a project without targets is unchanged:

- `targets` at the top level lists the configured targets by name, with their `paths` and `evidenceOnly`.
- A specification file lists its `targets` field in the written order.
- Each requirement and scenario of a targeted specification has `declaredTargets`, its own `Targets:` line or `null` without one, and `applicableTargets`, the targets it applies to after narrowing, ordered by name.
- A targeted evidence entry has its `target`. For a version 1 entry, `target` is still the planned path, until 0.2.0.
- A test anchor with a targeted evidence ID has its `target`.
- Each scope in `scopes` has a `matrix`: `targets`, the columns ordered by name, and `rows`, one per targeted scenario in specification order, with its `scenario`, `requirement`, `title`, `capability`, and one cell per target.

```json
{
  "target": "android",
  "state": "missing",
  "evidence": []
}
```

A cell's `state` is `n/a` when the scenario does not apply to the target, `missing` without a plan entry or with an approved entry that no `@verifies` anchor resolves, `unapproved` while an entry is unapproved or stale, and otherwise the worst execution state of its entries: `failed`, `stale`, `not-run`, or `passed`. When the entries of a cell differ, the order `failed`, `missing`, `unapproved`, `stale`, `not-run`, `passed` decides. `evidence` lists the cell's evidence IDs.

With `--target`, the index contains only the selected targets' columns, evidence entries, and anchors, the scenarios and requirements that apply to them, and `selectedTargets` names the selection. Untargeted items stay.

## Specification links

These fields appear only on requirements with [`Relies on:` links](/guide/spec-links), so the index of a project without links is unchanged. `--target` does not narrow them.

- `reliesOn` lists the requirement's links in line order. Each has the named `id`, the `title` written on the line or `null`, and a `status`: `linked`, or `unknown` when no requirement of the scope's view declares the ID. A linked entry also has the relied-on requirement's `scope`, `capability` path, `requirementTitle`, and `source`.
- `reliedOnBy` lists the requirements whose links resolve to this one, each with its `id`, `scope`, `capability`, `title`, and `source`, ordered by the index's scope order, then path, then line.

A link of a change resolves against the change's requirements, then the current requirements it keeps, and then the requirements of other active changes, so a current requirement that relies on a requirement the change modifies appears in the `reliedOnBy` of the change's version too. A link that only one other active change resolves is `linked` with that change's ID as its `scope`. The index of a change also lists, after the entries of the indexed scopes, every requirement of another active change whose link names one of its requirements, with that change's ID as `scope`. See [Links between active changes](/guide/spec-links#links-between-active-changes).

```json
{
  "id": "req.communityrents.4a5b6c7d8e9f",
  "scope": "rents",
  "reliesOn": [
    {
      "id": "req.domainbilling.1a2b3c4d5e6f",
      "title": "Charge rent on the first day of the month",
      "status": "linked",
      "scope": "specs",
      "capability": "domain/billing",
      "requirementTitle": "Charge rent on the first day of the month",
      "source": { "path": "openspec/specs/domain/billing/spec.md", "line": 9 }
    }
  ]
}
```

Review snapshots carry the same `reliesOn` and `reliedOnBy` lists on each requirement, and a requirement that a change modifies carries `impact`: the current requirements that rely on it and that the change keeps, and the requirements of other active changes that rely on it. Entries of other active changes are left out of the review digest. The review of a change also carries `dependsOn` and `dependedOnBy`, the changes it depends on and that depend on it, as the [project snapshot](/reference/project-snapshot#changes) describes them; they are not part of the digest.

### Capability links

A requirement with [capability links](/guide/spec-links#rely-on-a-whole-capability) has a `reliesOnCapabilities` list in line order, separate from `reliesOn`. Each entry has the named `path` and a `status`, `linked` or `unknown`. A linked entry also has its `scope`, `specs` for a current capability or a planned folder and otherwise the change that adds the capability; `planned: true` for a planned folder; and the target's `purpose` when it has one: the `## Purpose` section of its specification, or the [purpose of the folder](/reference/project-snapshot#folders). Review snapshots carry the same list on each requirement. The field is absent without capability links.

```json
"reliesOnCapabilities": [
  { "path": "domain/fees/recurring-fees", "status": "linked", "scope": "specs",
    "purpose": "A fee type configured on an account or on one of its sub-accounts." },
  { "path": "domain/fees/ledger-codes", "status": "linked", "scope": "specs", "planned": true,
    "purpose": "Categories and ledger codes on fees." },
  { "path": "domain/fees/unknown", "status": "unknown" }
]
```

## Anchors

Anchors are sorted by scope, path, and line. An anchor appears once per scope whose specifications declare its ID, and otherwise once without a `scope`, after the others.

| `status` | Meaning |
|---|---|
| `linked` | An indexed scope declares the ID and the anchor is attached to a declaration |
| `unresolved` | An indexed scope declares the ID, but the anchor has no `selector`: no declaration follows it, or the test has no exact name |
| `other-scope` | Only a change or specification outside the index declares the ID |
| `undeclared` | No specification under `openspec/` declares the ID, often a typo |

## UI scopes

When an indexed scope has a [UI plan](/guide/ui-verification), `uiScopes` lists each of its UI scopes with its `scope`, `kind`, `title`, `target`, `links`, mapping `approval` (`approved`, `pending`, or `stale`), the number of discovered `members`, and its `presents` and `producers`: the locations of its `@presents` and `@captures` anchors, each listed once. The detailed checkpoints, screens, or components come from the approved inventory, not from anchors; `stele ui show --json` prints them. Without a UI plan the field is absent. The `@presents` and `@captures` anchors do not appear in `anchors`.

## Using the index in process

The index is built by one function over parsed specifications, anchors, plans, and evidence, without reading files itself. A future `stele lsp` language server will call it in memory to serve hover cards, go-to-definition, run buttons, and diagnostics without starting a process for every request.

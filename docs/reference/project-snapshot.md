# Project snapshot

`ProjectSnapshotV1` is one deterministic JSON document that describes a whole project. It presents the current specifications as a readable book: capabilities, their requirements, and their scenarios, with every link to code, tests, and evidence and the live status of each scenario. It also lists every active change with its lifecycle stage, and everything in the project that needs attention. A Stele browser renders it. For one change's plan or implementation review, use [`ReviewSnapshotV1`](/guide/mcp-review) instead: the project snapshot reuses its building blocks and leaves excerpts, decision history, and actions to it.

```bash
npx stele project                                  # the complete snapshot
npx stele project --outline                        # every capability, without requirements
npx stele project --capability catalog --output-file project.json
```

Over MCP, the read-only tool `stele_get_project` returns the same snapshot; it takes `{"outline": true}` or `{"capabilities": ["catalog"]}`.

The snapshot is composed from saved repository state only. Composing it never runs a test, writes a file, or contacts a remote. Identical saved state gives identical bytes.

## Document

```json
{
  "schemaVersion": 1,
  "project": { "name": "bookshop" },
  "revision": "d5d685bc0ec868840d73888aadea4e1685e1b134",
  "repository": { "dirty": true, "inputDigest": "sha256:c518c40a…" },
  "digest": "sha256:5d9253c1…",
  "selection": {},
  "capabilities": [ … ],
  "changes": [ … ],
  "attention": [ … ],
  "attentionTotal": 6
}
```

| Field | Meaning |
|---|---|
| `project.name` | The project root's directory name. The absolute path is never included: it differs per machine and would leak the local home directory. |
| `revision` | The commit at `HEAD`; left out outside a Git repository. |
| `repository` | Whether the worktree has uncommitted changes, and the input digest of the verified inputs. No remote, branch hosting, or pull request is ever included. |
| `digest` | See [Digest](#digest). |
| `selection` | The page: `{}` for the complete snapshot, `{"outline": true}`, or `{"capabilities": [...]}`. |
| `ui` | Present only when a scope has a UI verification plan. See [UI scopes](#ui-scopes). |

## Capabilities

Each current specification under `openspec/specs` is one capability, in path order. A specification is a file named exactly `spec.md` in a capability directory, such as `openspec/specs/platform/billing/spec.md`; a `README.md` or any other Markdown file beside it is never a capability.

| Field | Meaning |
|---|---|
| `id` | The specification's directory relative to `openspec/specs`, such as `catalog`. |
| `path` | The specification file. |
| `purpose` | The text of its `## Purpose` section, or `""`. |
| `changes` | The active changes whose delta specifications modify this capability. |
| `counts` | Requirements, scenarios, and scenarios per aggregate execution: `passed`, `failed`, `stale`, `notRun`. |
| `humanReview` | The current human decision on the specification file, without history. |
| `requirements` | The chapter. Left out, not empty, for a capability presented as outline. |

A requirement is a review requirement (`id`, `title`, `text`, `source`, `linkage`, `implementations`, `implementationFlow`, `humanReview`) with its `declaredTargets` and `applicableTargets` when the project uses [targets](/guide/targets). Each implementation carries its `path`, `line`, `selector`, and a short `summary`. The `implementationFlow` is the ordered flow described in the [link index](/reference/link-index#implementation-flows).

A scenario is a review scenario (`id`, `title`, `text`, `steps`, `source`, `linkage`, `execution`, `evidence`, `humanReview`) with its targets. Its `execution` is the aggregate status of its evidence: `passed`, `failed`, `stale`, or `not-run`. Each evidence entry carries its `level`, `target` for a targeted specification, `rationale`, `approval` with its `approvalRecord` once approved, `placement`, `tests` with their locations and last run, including its attachments, `execution` (`status`, `freshness`, `runRevision`, and, when stale, `staleReason`: [why its inputs changed](/reference/cli#why-evidence-is-stale)), and `sourceComparison`, exactly as in the review snapshot. Plan approval, linkage, execution, source comparison, and human review are separate states; none implies another.

## Changes

Every active change, in ID order.

```json
{
  "id": "returns",
  "stage": "reviewed",
  "basis": {
    "planApproval": { "status": "approved", "approved": 1, "stale": 0, "total": 1 },
    "tasks": { "done": 2, "total": 2 },
    "anchored": true,
    "verdicts": { "linkage": "pass", "execution": "passed", "overall": "pass" },
    "humanReview": "approved"
  },
  "blockedBy": [],
  "counts": { "requirements": 1, "scenarios": 1 },
  "attentionTotal": 0,
  "capabilities": ["returns"]
}
```

### Lifecycle stages

The stage is derived from saved state only, never recorded. It is the highest stage whose conditions, and those of every lower stage, hold:

| Stage | Condition |
|---|---|
| `planned` | The change exists. |
| `approved` | Every planned evidence entry has a current approval. A change without planned entries meets this condition. An entry that an approval decision [skipped or rejected](/reference/cli#decisions-and-the-approval-log) is unapproved, so a partly approved change stays `planned` with `plan-unapproved`. |
| `implementing` | A task in `tasks.md` is checked, or a requirement or scenario of the change has a resolved anchor. |
| `verified` | `tasks.md` has at least one task and none unchecked, and the change's implementation verdict from its stored evidence is `pass`. A change without delta specifications has nothing to verify: it meets this condition and reports its verdicts as `none`. |
| `reviewed` | A current, not stale, implementation-phase change-level human `approved` decision exists. |

Because every stage requires the lower ones, a stage moves back when state regresses: a reviewed change whose test source changes becomes `implementing`, with stale evidence and a stale human review.

`basis` holds every fact the stage rests on. `blockedBy` lists every unmet condition of the stages above the current one, in ladder order:

| Code | Stage it blocks | Meaning |
|---|---|---|
| `plan-unapproved` | `approved` | Some planned entries have no approval. |
| `plan-approval-stale` | `approved` | Some approvals no longer match the plan or scenario text. |
| `not-started` | `implementing` | No task is checked and nothing is anchored. |
| `tasks-missing` | `verified` | `tasks.md` has no task checkbox. |
| `tasks-incomplete` | `verified` | Some tasks are unchecked. |
| `linkage-failing` | `verified` | The linkage verdict is `fail`. |
| `evidence-failing` | `verified` | The stored execution failed. |
| `evidence-stale` | `verified` | The stored execution ran on inputs that have changed since. |
| `evidence-not-run` | `verified` | Some evidence has not run. |
| `human-review-pending` | `reviewed` | No reviewer has approved the implementation. |
| `human-review-stale` | `reviewed` | The approval was made on inputs that have changed since. |
| `changes-requested` | `reviewed` | The newest decision requests changes. |
| `unreadable` | every stage | The change could not be composed; see `error.reason`. |

A change Stele cannot compose, for example because its `linkage-plan.json` is not valid JSON, is listed at stage `planned` with `error.reason` and without `basis`, and never makes the snapshot fail.

## Attention

`attention` lists what needs a look across the project, ordered by class (`failure`, `staleness`, `missing`, `pending-decision`, `suggestion`), then by scope (the current specifications first, then each change by ID), then in canonical order. Each item names its `scope`, `class`, `code`, a readable `reason`, and its `target`.

- The current specifications contribute their review attention: failing and stale evidence, missing implementation or evidence, stale approvals, stale or change-requesting human decisions. The standing "not signed off" item of the current specifications as a whole is left out.
- Each change contributes one item per condition: `change-unreadable`, `evidence-failed`, `evidence-stale`, `plan-approval-stale`, `plan-unapproved`, `human-review-stale`, and `changes-requested`. Its per-evidence detail is in its review snapshot; `attentionTotal` on the change counts it.

At most the first 100 items are listed; `attentionTotal` always counts every item, so a browser can say it shows 100 of 130.

## UI scopes

When the current specifications or a change have a UI verification plan, `ui.scopes` lists each UI scope with its project `scope`, `id`, `kind`, `title`, `target`, `links` to requirements and scenarios, mapping `approval`, number of `members`, capture `verdict`, and, once its inventory has been discovered, `designCoverage`: the number of design coverage cells that are `present`, `missingRequired`, `missingOptional`, and `notApplicable`. Without any UI plan the `ui` field is absent. Captures and inventories themselves are in [`stele ui show --json`](/guide/ui-verification).

## Folders

`folders` lists, in path order, every directory under `openspec/specs` that contains a `README.md`, and `openspec/specs` itself as `.`. It is for navigation only: a folder is never a capability and takes no part in verification, counts, attention, or lifecycle stages. A project without any such README leaves `folders` out.

```json
{ "path": "loyalty", "planned": true,
  "readme": { "markdown": "# Loyalty\n\nPlanned: …", "digest": "sha256:4d6c9547…" } }
```

| Field | Meaning |
|---|---|
| `path` | The directory relative to `openspec/specs`, or `.` for `openspec/specs` itself. |
| `planned` | `true` when the directory has no `spec.md`: a capability folder whose specification is not written yet. Always `false` for `.`. A folder with a `spec.md` of its own is `false` even when it also groups other capabilities. |
| `readme.markdown` | The README as [restricted Markdown version 1](/guide/mcp-review#restricted-markdown-version-1), at most 16 KiB, cut at a UTF-8 character boundary. Left out in an outline or capability page. |
| `readme.digest` | The `sha256:` digest of the complete README file. |
| `readme.truncated` | `true` when the text was cut; left out otherwise. |

## Size and paging

Apart from the bounded README text of [folders](#folders), the snapshot never carries source excerpts, file contents, planning artifact text, human decision history, or review actions; those are in the per-scope review snapshot. Its size grows with the number of requirements, scenarios, evidence entries, and anchors, and the attention list is capped.

A large project can be read in pages. `--outline` lists every capability with its purpose, changes, and counts but no requirements. `--capability ID`, which may be repeated, presents the selected capabilities in full and the others as in the outline. Every page contains the complete project identity, changes, attention, and UI section, and every folder without its README text; fetch the complete snapshot for README text. An unknown capability, or `--outline` with `--capability`, exits with code `2`. `--change`, `--specs`, and `--all` are rejected: the snapshot always covers the whole project.

## Digest

The digest covers the complete snapshot, before paging, except the digest itself, the revision, the worktree state, and the selection. Every page of one repository state therefore carries the same digest, so a browser can tell that pages fetched separately belong together. Unlike a review digest, it covers human review, because a new decision changes what the book shows. It also covers the folders and their README text, so editing a README changes the digest.

## Compatibility

Version 1 grows only by additive, optional fields, as `ReviewSnapshotV1` does. A reader must ignore fields it does not know. Fields planned for later include requirement relations (`relies-on`, `relied-on-by`) and scoped staleness reasons; the requirement and evidence entries inherit them from the review snapshot.

## Canonical fixtures

`fixtures/project-snapshot/v1/` holds a complete snapshot, an outline, and one capability page, composed by the real composer from the committed `projects/bookshop` project, with a change at every lifecycle stage. They ship in `@jensvansteen/stele-spec` so a browser can pin the contract by Stele version.

```bash
go run ./tools/reviewfixtures                              # regenerate
go run ./tools/reviewfixtures --check                      # fail when a fixture is not current
go run ./tools/reviewfixtures --materialize DIR --project bookshop  # prepare the fixture project in DIR
```

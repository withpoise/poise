## Context

See `proposal.md` for motivation and `specs/project-snapshot/spec.md` for the contract. Stele already computes every fact the snapshot needs, in separate places:

- `loadIndex` / `BuildIndex` (`internal/stele/index.go`) joins specifications, anchors, planned evidence, approvals, execution state, targets, and UI scopes for any set of scopes.
- `composeImplementationReview` (`internal/stele/review_implementation.go`) turns one scope's index into `ReviewSpecification` → `ReviewRequirement` → `ReviewScenario` → `ReviewEvidence`, with exact execution, freshness, run revision, source comparison, and nested human review, and `deriveReviewAttention` orders attention.
- `verifyScope` and `runEveryScope` (`verify.go`, `cli.go`) produce the deterministic linkage, execution, and overall verdicts per scope from stored evidence; `loadSharedVerifyInput` already loads the language analysis, declared identities, input digest, and evidence once for many scopes.
- The review record store (`review_record.go`) projects human decisions; `gitState` gives the revision and worktree state.
- `tools/reviewfixtures` builds a deterministic Git fixture project and composes canonical `ReviewSnapshotV1` files, checked by `TestCommittedFixturesAreCurrent`.

What is missing is one composition over all scopes with a contract a browser can pin, plus the lifecycle stage, which exists nowhere today.

## Goals / Non-Goals

**Goals:**

- One deterministic, versioned document per repository state, reusing review building blocks so a browser shares rendering code between the project book and a change review.
- A lifecycle stage every client derives identically, because Stele derives it.
- Predictable size, with explicit, deterministic paging.
- Room for the fields in-flight changes will add, without implementing them.

**Non-Goals:**

- Any rendering, human text output, or browser code; the Stele browser lives in `stele-ui`.
- Running tests, recording approvals or decisions, or any other mutation through the project snapshot.
- Changing `ReviewSnapshotV1`, `stele review`, the link index schema, or the `mcp-review` and `review-service` specifications.
- Requirement relations, design coverage, and scoped staleness reasons (owned by `spec-links`, `design-coverage`, and `scoped-staleness`).
- Archived-change history or a timeline of past stages.

## Decisions

### 1. A new command, `stele project`, not `stele review --project`

`stele review` always prints a `ReviewSnapshotV1`, and its options (`--phase`, `--path`, `--requirement`, `--scenario`) and the actions and digests it returns are about deciding on one scope. The project snapshot is a different contract with its own schema version, no phase, and no mutations. Putting it behind a `review` flag would make one command print two schemas depending on a flag, and every review option would need a "not with `--project`" rule.

`stele project` sits beside `stele index`: both are read-only JSON documents over the whole project. It prints JSON by default and accepts `--json` for consistency, as `stele review` does.

**Alternatives:** `stele review --project` (rejected above); extending `stele index --all` (rejected: the index is a flat link document for editors with its own schema and no lifecycle, attention, or human review; changing it would ripple through the language server).

### 2. Reuse review building blocks, and strip what makes them large

`ProjectSnapshotV1` reuses, unchanged: `ReviewRepository` for the repository, `ReviewRequirement`, `ReviewScenario`, `ReviewEvidence`, `ReviewSource`, `ReviewExecution`, `ReviewSourceComparison`, `ReviewSourceRun`, `IndexImplementationFlow`, `ScenarioStep`, `Source`, `HumanReviewState`, `ReviewAggregate`, and the attention classes and `ReviewTarget`. The capabilities are built by composing the current specifications' implementation review in process and then removing excerpts (`ReviewSource.Excerpt`), human review history (`HumanReviewState.History`), and actions (`Actions`, which are bound to a review digest the project snapshot does not carry). A client that wants excerpts, history, or actions asks for the review snapshot of that scope, which it can do by ID.

Shape (all names final unless review changes them):

```text
ProjectSnapshotV1
  schemaVersion: 1
  project: { name }
  revision?                      (as ReviewSnapshotV1)
  repository: ReviewRepository   { dirty, inputDigest }
  digest
  selection: { outline?: true, capabilities?: [id] }   (empty object = complete)
  capabilities: [ProjectCapability]
    id, path, purpose, changes: [changeId], counts, humanReview, requirements?: [ReviewRequirement]
  changes: [ProjectChange]
    id, stage, basis, blockedBy: [code], counts, attentionTotal, capabilities: [id], error?: { reason }
  attention: [ProjectAttentionItem]  (scope + ReviewAttentionItem fields), attentionTotal
  ui?: { scopes: [ProjectUiScope] }
```

`requirements` is omitted, not empty, for a capability shown as outline, so an outline capability is distinguishable from a capability without requirements.

**Alternative:** new project-specific requirement and scenario types. Rejected: the review types already carry exactly these facts, and a browser would otherwise need two renderers for the same requirement.

### 3. Project identity without absolute paths

`project.name` is the base name of the project root. The absolute root is left out: it differs per machine, would make fixtures and digests machine-dependent, and leaks the local home directory into a document that may be shared. The client already knows which root it asked for. Remote URLs, branch hosting, and pull requests stay out, as in `ReviewSnapshotV1`.

### 4. The lifecycle ladder

The stage is the highest rung of the ladder in the specification whose conditions, and all lower ones, hold. The facts come from existing services: plan approval from the linkage plan entries (`approved` only when every entry is current, as `aggregatePlanApproval`), tasks from counting `- [x]` and `- [ ]` checkbox lines in the change's `tasks.md` (the format OpenSpec's apply phase already tracks), linked anchors and verdicts from the change's implementation-mode verification report over stored evidence, and human review from the change-level implementation review state.

`blockedBy` names every unmet condition of the rungs above the current one, in ladder order, with stable codes: `plan-unapproved`, `plan-approval-stale`, `not-started`, `tasks-missing`, `tasks-incomplete`, `linkage-failing`, `evidence-failing`, `evidence-stale`, `evidence-not-run`, `human-review-pending`, `human-review-stale`, `changes-requested`, and `unreadable`. A `reviewed` change has none. Listing every unmet condition, not only the next rung's, lets a browser show at once everything between a change and its review.

A change without planned evidence entries meets the `approved` condition vacuously, and a change without delta specifications has nothing to verify: it meets the verdict condition of `verified` and reports its verdicts as `none` (maintainer decision, 2026-09-30). Such a change progresses by its tasks. A linkage plan that exists but cannot be read makes the change unreadable instead of empty, so a malformed plan never counts as vacuously approved.

Because each rung also requires the lower ones, a stage can move backwards when state regresses (spec scenario "Never report a stage whose conditions no longer hold"); the snapshot never remembers a previously reached stage.

**Alternatives:** a stage recorded by the user (rejected: not deterministic from repository state); using the `check` command's result (rejected: `check` also runs tests, and the snapshot must never execute anything, so it uses the verification verdict over stored evidence, which is what `check` reports when evidence is current); counting the `implementing` rung only from tasks (rejected: agents often write anchored code before ticking tasks, so linked anchors also count).

### 5. Compose all scopes from one shared load

The composer loads the configuration, language analysis, declared identities, input digest, stored evidence, and review record once, as `runEveryScope` and `loadSharedVerifyInput` do, then builds the index and verification report per scope. It reuses `composeImplementationReview` for the current specifications and for each change's review attention total. Per-change failures are caught and reported on the change (`error.reason`, stage `planned`, blocker `unreadable`) so one broken change cannot hide the rest of the project.

As built, each scope's review is composed with the same steps as `ComposeReviewSnapshot` (so its digest and human review state are exactly the ones a reviewer sees), the verification input shared by every report is loaded once, and the process-wide language-analysis memo (`languageMemo`) answers every later analysis of unchanged files without running an adapter again.

**Alternative:** call `ComposeReviewSnapshot` and `verifyScope` per scope unchanged. Rejected because each would read the review record and Git state again per scope.

### 6. Project attention

Current-specification items are the specs-scope review attention items with the scope-level `human-review-pending` item removed (the current specifications are not signed off as a whole, so that item would always be present). Change items are one per change and condition, with codes `change-unreadable` (failure), `evidence-failed` (failure), `evidence-stale` (staleness), `plan-approval-stale` (staleness), `plan-unapproved` (pending-decision), `human-review-stale` (staleness), and `changes-requested` (pending-decision). Per-evidence detail of a change stays in its review snapshot, reachable through `attentionTotal` on the change. Items are ordered by class, then scope (`specs` first, then changes by ID), then canonical order, and the list is capped at 100 with `attentionTotal`.

### 7. Paging and bounded size

The digest is computed over the complete snapshot, before paging, with the selection, revision, and worktree state excluded. Every page therefore carries the same digest, and a browser can tell whether pages fetched separately belong together. Paging is by capability because a capability is the natural chapter of the book and its IDs are stable; offset paging was rejected because inserting a requirement would shift every later page.

The size of a snapshot is linear in the number of requirements, scenarios, evidence entries, and anchors, with no file contents. The attention list is capped. Human review keeps only the current decision.

### 8. MCP: one read-only tool

`stele_get_project` takes `{ "outline"?: boolean, "capabilities"?: [string] }` with a closed schema and returns `{ "snapshot": ProjectSnapshotV1 }`. It is registered with the read-only annotation, like `stele_get_review`, on the same server and backend interface (`mcpReviewBackend` gains `GetProject`). It needs no digest and no reviewer because it cannot mutate. It is specified in the new capability rather than as a modification of `mcp-review`, so this change does not conflict with the in-flight changes that edit `mcp-review`.

### 9. Fixtures: a second corpus in `tools/reviewfixtures`

`fixtures/project-snapshot/v1/` gets its own `fixture.json`, a committed `projects/bookshop` project (two current capabilities, five active changes at the five stages), and the files `project.json`, `project-outline.json`, and `project-capability.json`. The corpus has no UI plan: a UI scope needs a design source and an adapter inventory to be meaningful, and the UI summary is proved by unit tests; a UI page can be added when the visual lens is specified. Verification-plan approvals are committed in the fixture project's plans (recorded with `stele approve`, `via: cli`), and the project is prepared in a directory named `bookshop`, because the snapshot names a project by its directory. `tools/reviewfixtures` reads both corpora and `--check` covers both, so the Git setup, approvals, runs, and decisions it scripts are reused instead of copied into a second tool. The package `files` list, the package install test, and the public source-tree boundary test add the new directory.

**Alternative:** a separate `tools/projectfixtures`. Rejected: it would duplicate the deterministic Git fixture code and give contributors two commands to remember.

### 10. Room for in-flight changes

The contract is additive within version 1, as `ReviewSnapshotV1` is: a later field is added with `omitempty`, and a reader ignores fields it does not know. The places where the in-flight changes are expected to add fields, none of which this change creates:

- `spec-links`: `relations` on `ReviewRequirement` (relies-on, relied-on-by), which the project snapshot inherits.
- `design-coverage`: coverage on `ProjectCapability` and `ProjectChange.basis`.
- `scoped-staleness`: stale reasons on `ReviewExecution`, which the project snapshot inherits, and possibly a finer `evidence-stale` blocker.

The reference page documents the additive rule so the browser tolerates these fields before they exist.

## Risks / Trade-offs

- **[Composing every scope is slow in a large repository]** → One shared language analysis and evidence read (decision 5); the composer never runs tests or reads Git history beyond the revision, worktree state, and the test sources the review composer already reads at the latest run's revision.
- **[The ladder hides nuance, such as a change that is approved but whose verification plan was edited]** → `basis` and `blockedBy` carry the facts; attention carries stale approvals; the stage is a summary, never a verdict.
- **[Task checkboxes are author-maintained]** → They only gate `implementing` and `verified`, never a deterministic verdict; `verified` also requires the verification verdict `pass`.
- **[Other in-flight changes edit the review composer and MCP server]** → The spec delta is a new capability only. Code conflicts are likely in `review_implementation.go` and `mcp.go` with `scoped-staleness`, `spec-links`, and `review-host`; merge `origin/main` before implementing and again before pushing, and let the project snapshot inherit their new review fields rather than duplicating them.
- **[Dropping `human-review-pending` for the current specifications hides that they are never signed off]** → Intended: current specifications are signed off per change; the specs-scope human review states of capabilities, requirements, and scenarios still appear in the book.

## Migration Plan

Additive: a new command, tool, fixture directory, and document. Nothing existing changes shape, so no migration or rollback beyond reverting the change is needed. A renderer pins `fixtures/project-snapshot/v1/` by `stele-spec` version.

## Dependencies

- No archive-order dependency on other changes: the delta only adds the `project-snapshot` capability.
- Implementation reads `ReviewSnapshotV1` types as they are on `main`; if `review-contract-enrichment`, `scoped-staleness`, or `spec-links` merge first, the project snapshot inherits their additive fields and the fixtures are regenerated.
- `embed-review-ui` and `review-host` edit `internal/stele/mcp.go`; the new tool is one registration beside `stele_get_review`.

## Verification Plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
|---|---|---|---|---|
| Read the current specifications as a book | unit | `scn.projectsnapshot.9da53b623100.unit` | `internal/stele/project_test.go`, beside the new composer | Composition joins index, evidence, and review data in process; a temporary project with anchors and stored evidence proves every field without another process. |
| Keep the project snapshot deterministic | unit | `scn.projectsnapshot.7d2788949eba.unit` | `internal/stele/project_test.go` | Composing identical inputs twice in process proves byte and digest stability. |
| Carry only local repository identity | unit | `scn.projectsnapshot.e2e7b04814d9.unit` | `internal/stele/project_test.go`, using `fixtureGit` | Identity comes from the existing `gitState` helper on a fixture repository; asserting present and absent fields needs no outside tool beyond the helper the review tests already use. |
| Place each change on the ladder | unit | `scn.projectsnapshot.385cf72e1017.unit` | `internal/stele/project_stage_test.go` | The ladder is a deterministic rule over plan, tasks, verdicts, and human review; five fixture changes prove each rung and its blockers. |
| Never report a stage whose conditions no longer hold | unit | `scn.projectsnapshot.6e377c8ed0d3.unit` | `internal/stele/project_stage_test.go` | Editing a test source in a temporary project and recomposing proves the regression and stale review in process. |
| Keep an unreadable change visible | unit | `scn.projectsnapshot.b001af4a695c.unit` | `internal/stele/project_stage_test.go` | A malformed plan file in a temporary project directly proves per-change error isolation. |
| Order attention across the project | unit | `scn.projectsnapshot.ec49e6855279.unit` | `internal/stele/project_attention_test.go` | Ordering is a pure function of the composed state. |
| Cap the attention list and disclose the total | unit | `scn.projectsnapshot.c012ff27443e.unit` | `internal/stele/project_attention_test.go` | The cap is a pure rule; a generated list of 130 items proves it. |
| Summarize a change's UI scope | unit | `scn.projectsnapshot.00ab69838bda.unit` | `internal/stele/project_test.go`, reusing the UI plan fixtures of `ui_plan_test.go` | The summary is read from the loaded UI model; an in-process fixture proves it without an adapter process. |
| Omit the UI section without UI plans | unit | `scn.projectsnapshot.0a7766c6a4c2.unit` | `internal/stele/project_test.go` | Absence of the section is a serialization rule proved in process. |
| Leave excerpts and history to the review snapshot | unit | `scn.projectsnapshot.a8c6f9883c15.unit` | `internal/stele/project_test.go` | Recorded decisions and a linked source in a temporary project prove the stripped fields in process. |
| Page a large project by capability | unit | `scn.projectsnapshot.2d6473e314e0.unit` | `internal/stele/project_test.go` | Paging is a projection of the composed snapshot; comparing three compositions proves shape and shared digest. |
| Print the project snapshot | e2e | `scn.projectsnapshot.4974c307e285.e2e` | `tests/cli.test.mts`, beside the `stele review` command tests | The contract covers the installed command, standard output, the output file, and the exit code. |
| Reject an invalid project selection | e2e | `scn.projectsnapshot.36a524100b37.e2e` | `tests/cli.test.mts`, beside the `stele review` failure tests | User-visible diagnostics and exit code `2` are properties of the installed command. |
| Fetch the project snapshot through MCP | integration | `scn.projectsnapshot.0cf15a00bb1b.integration` | `internal/stele/mcp_server_test.go`, using paired MCP streams | A real MCP client over JSON-RPC streams proves the tool listing, read-only annotation, result, and error together, as the existing review tool tests do. |
| Keep the committed fixtures current | integration | `scn.projectsnapshot.faa675e79c62.integration` | `tools/reviewfixtures/main_test.go`, beside `TestCommittedFixturesAreCurrent` | Generation builds a real Git repository for the fixture project, so Git is the one real outside tool involved. |
| Ship the fixtures in the package | integration | `scn.projectsnapshot.a54b6676bb57.integration` | `tests/package_install_test.go`, beside the review fixture checks | Only `npm pack` over the real `files` list proves what the package contains. |

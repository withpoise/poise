## Context

See `proposal.md` for motivation. The language server currently derives hover, definition, references, CodeLens, diagnostics, commands, and `stele/index` from one in-memory index. `stele/index` is deliberately byte-for-byte equal to `stele index --json --all`, so adding source excerpts there would enlarge every refresh and change a public CLI contract for one focused editor workflow.

Stele links implementations to requirements and tests to scenario evidence. It does not claim that one region of a requirement implementation belongs exclusively to one scenario. Open documents can differ from saved files, while stored execution outcomes deliberately describe saved inputs.

## Goals / Non-Goals

**Goals:**

- Give any capable editor one deterministic, versioned request for reviewing a requirement or scenario.
- Preserve Stele ownership of parsing, status, linkage, source selection, and run targets.
- Make CodeLens labels express their actual scope and reduce duplicate actions.
- Bound response size and protect the workspace boundary.
- Preserve all existing clients and the `stele/index` contract.

**Non-Goals:**

- Rendering an editor-specific review interface.
- Parsing language syntax to return a complete function or test AST node.
- Assigning a requirement implementation to an individual scenario.
- Recomputing execution evidence from unsaved buffers.
- Adding source excerpts to the global link index.

## Decisions

### 1. Add an on-demand, versioned `stele/review` request

The request accepts `{root, id, scope?, schemaVersion: 1}` and returns `{schemaVersion: 1, items: [...]}`. It is advertised alongside `stele/index` under `experimental.stele.requests`.

The item model contains kind, stable ID, scope, title, Markdown or structured steps, source location, parent requirement where applicable, combined status, implementations, scenarios, and evidence. Locations use repository-relative paths plus one-based lines in the model; the LSP handler also supplies document URIs and ranges where clients need remote-workspace-safe navigation.

**Alternative considered:** extend `stele/index`. Rejected because Test Explorer needs the whole lightweight project model, while review needs bounded text for one selection and may use unsaved buffers.

### 2. Build review data from the existing index and project snapshot

A pure composer selects the requested identities and status from `Index`. A small excerpt reader resolves anchor declaration lines against the project's current file view. Open-document overlays supply displayed text; saved-file hashes continue to determine stale execution.

For a scenario, implementations are copied from its parent requirement and labelled accordingly. This communicates what Stele actually knows.

### 3. Return bounded previews instead of syntax nodes

An excerpt begins at a resolved declaration line, excludes the anchor comment, and includes at most 24 lines. It carries language, start, end, focus line, text, truncation, availability, and document state. Unresolved anchors and unreadable content remain as location records without text.

**Alternative considered:** add parsers for every supported source language. Rejected because exact syntax-node boundaries are not needed for review and would couple the protocol to language-specific parsers.

### 4. Enforce project containment before reading excerpts

Every resolved path is normalized and checked against the workspace root before reading. Binary data, oversized lines, unreadable files, and outside-root paths produce explicit unavailable states. The response never includes their bytes.

### 5. Split CodeLens construction by document scope

Specification, requirement, scenario, and anchor lenses use separate builders. The specification title targets its `spec.md` path. Requirement and scenario headings target their IDs. Test anchors target their evidence IDs. Evidence-level actions appear only when more than one distinct level exists.

Status aggregation and command arguments remain unchanged, limiting compatibility risk to labels and placement.

### 6. Keep hover focused

Hover continues to expose readable behavior and linked locations for clients without a review surface. It does not embed multi-line source excerpts. Clients that advertise review support can add an Open Review action without changing the underlying hover contract.

## Review response outline

```json
{
  "schemaVersion": 1,
  "items": [{
    "kind": "scenario",
    "id": "scn.todo.0123456789ab",
    "scope": "todo-basics",
    "title": "Save entered text",
    "source": {"path": "openspec/changes/todo-basics/specs/todo/spec.md", "line": 9},
    "requirement": {"id": "req.todo.0123456789ab", "title": "Add a todo"},
    "status": {"linkage": "linked", "approval": "approved", "execution": "passed"},
    "implementations": [{"relationship": "requirement", "path": "src/todo.mts", "line": 7, "selector": "addTodo", "excerpt": {"language": "typescript", "startLine": 7, "endLine": 20, "focusLine": 7, "text": "...", "truncated": false}}],
    "evidence": [{"level": "unit", "runTargets": ["scn.todo.0123456789ab.unit"], "tests": []}]
  }]
}
```

## Risks / Trade-offs

- [Unsaved excerpts can differ from stored evidence] → Return `documentState: modified` and keep saved execution semantics explicit.
- [A preview can end before a long declaration ends] → Mark truncation and always retain an exact Open location.
- [The same ID can exist in several scopes] → Keep scope in every item and accept it explicitly in the request.
- [A future response shape can drift from clients] → Require a schema version and reject unsupported versions clearly.
- [CodeLens title changes can affect brittle clients] → Preserve commands and argument shapes; document that titles are presentation text.
- [Review requests could expose arbitrary files] → Normalize and contain every path before reading, and return availability states instead of content on failure.

## Migration Plan

1. Release the additive request and contextual lenses in Stele.
2. Existing clients continue using standard LSP features and `stele/index` unchanged.
3. Review-capable clients check the advertised request and schema version before enabling their review surface.
4. A client connected to an older Stele version disables only review and explains how to update the project-pinned package.
5. Rollback removes the new request and restores previous labels without migrating stored project data.

## Verification strategy

Status: proposed, awaiting approval. The plan uses the lowest level that reaches each distinct risk.

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
|---|---|---|---|---|
| Show one specification-level run action | unit | `scn.languageserver.ab6b352f21da.unit` | `internal/stele/lsp_codelens_test.go` | Lens placement and path targeting are deterministic index transformations. |
| Name requirement and scenario actions by scope | unit | `scn.languageserver.d6ed56e3f800.unit` | `internal/stele/lsp_codelens_test.go` | Labels and targets are pure CodeLens output. |
| Show distinct evidence-level actions | unit | `scn.languageserver.a6a59070dc60.unit` | `internal/stele/lsp_codelens_test.go` | A fixture directly proves single-level suppression and multi-level expansion. |
| Show run actions and status on a scenario | unit | `scn.languageserver.f584d3ec6c44.unit` | `internal/stele/lsp_codelens_test.go` | Mixed outcomes prove status aggregation while the renamed action retains the same target. |
| Summarize a requirement | unit | `scn.languageserver.f1cf94d0c1d6.unit` | `internal/stele/lsp_codelens_test.go` | Aggregation remains pure over indexed scenarios. |
| Run one evidence entry from a test | unit | `scn.languageserver.cdca0ea9f34c.unit` | `internal/stele/lsp_codelens_test.go` | The risk is an incorrect evidence target. |
| Summarize the linked scenario above a test | unit | `scn.languageserver.28e44f61a51f.unit` | `internal/stele/lsp_codelens_test.go` | Step selection and shortening are pure. |
| Show the specification from a summary lens | unit | `scn.languageserver.53ed0e506ce6.unit` | `internal/stele/lsp_codelens_test.go` | Recorded in-process clients prove both capability branches. |
| Review a scenario with implementation and test excerpts | unit | `scn.languageserver.b5ae66687039.unit` | `internal/stele/lsp_review_test.go` | A temporary project reaches the complete composer without an external process. |
| Review a requirement and its scenarios | unit | `scn.languageserver.9be4258f646a.unit` | `internal/stele/lsp_review_test.go` | Composition and ordering are deterministic. |
| Keep unavailable and planned evidence visible | unit | `scn.languageserver.6e31d85d6a25.unit` | `internal/stele/lsp_review_test.go` | Injected readers prove safe fallback states. |
| Bound long source excerpts | unit | `scn.languageserver.48d29dc24c00.unit` | `internal/stele/lsp_review_test.go` | Bounded slicing and range reporting are pure. |
| Reflect an unsaved source edit | integration | `scn.languageserver.a058f797d6ca.integration` | `internal/stele/lsp_review_test.go` | Real LSP document notifications must meet the saved evidence model. |
| Distinguish matching scopes | unit | `scn.languageserver.0a6e740505d6.unit` | `internal/stele/lsp_review_test.go` | Scope filtering is pure selection over a multi-scope index. |
| Serve the review contract from the installed executable | integration | `scn.languageserver.0a5b6f9bfc74.integration` | `tests/cli.test.mts` | The executable, stdio framing, initialization, and request handler meet only at this boundary. |

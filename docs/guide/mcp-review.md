# Review changes through MCP

Stele reviews a change twice: its plan before implementation and its implementation afterwards. Both reviews use the phase-aware `ReviewSnapshotV1` contract composed from the saved repository. RC.8 exposes the enriched contract through structured local MCP tools; the rendered MCP Apps and full-review surfaces are added by the follow-up `embed-review-ui` integration in `stele-ui`.

## Start the local server

```bash
npx stele mcp --root /absolute/path/to/project
```

The host starts a standard-input/standard-output MCP server. Standard output carries only MCP protocol messages; diagnostics go to standard error. The configured project root is fixed for the process, and paths or identities outside the selected scope are rejected before anything is read, run, or written.

Stele has no hosted MCP transport. The server runs next to the repository; internet-hosted review, authenticated synchronization, and remote repository authorization are not supported.

## The six structured tools

| Tool | Result or action |
|---|---|
| `stele_list_reviews` | Lists current specifications and active changes with each review phase's digest, states, and attention total. |
| `stele_get_review` | Returns the canonical snapshot for a phase, scope, and focused selection. |
| `stele_open_review` | Returns the same canonical snapshot for a client to present. RC.8 does not attach a UI resource. |
| `stele_run_evidence` | Runs exactly one run action the snapshot offers, reports progress, and returns the refreshed snapshot. |
| `stele_approve_plan` | Approves explicitly named verification-plan entries with `via: mcp-ui`. |
| `stele_record_review` | Records a human `approved` or `changes-requested` decision for the displayed phase and scope. |

Every tool takes `phase` (`plan` or `implementation`, default `implementation`), `scope` (`{"kind":"change","id":"..."}` or `{"kind":"specs","id":"specs"}`), and an optional `selection` with a specification path, requirement ID, or scenario ID. Schemas are closed, so unknown fields are rejected.

## Plan and implementation review

A plan snapshot is one revision-bound bundle of proposal, delta specifications, design, tasks, and verification-plan entries. It carries both the unchanged artifact text and structured requirements with nested scenarios. The original flat scenario list remains available for RC.7 consumers. Requirement links point only to exact Verification-ID occurrences in the saved design and tasks; Stele does not infer them from titles or prose. Unapproved entries remain suggestions. A plan snapshot carries no implementation excerpts or execution outcomes.

An implementation snapshot presents implementation sources owned by requirements and evidence sources owned by scenarios. For change scopes, it also lists files changed from the merge base of `HEAD` and the local default branch through the saved worktree. This includes committed, staged, unstaged, removed, and untracked paths. The default branch must resolve through the local `origin/HEAD`; Stele never contacts a remote or guesses a base, and omits `changedFiles` when the base is unavailable. Focused reviews retain the complete change-level list.

It preserves ordered implementation flows, multiple sources, deterministic summaries, exact stored execution state, source freshness comparisons, attention ordering, human decisions, and repository provenance without inventing pull-request fields.

## Restricted Markdown version 1

Plan snapshots declare `markdownVersion: 1`. Version 1 permits headings, paragraphs, ordered and unordered lists, code spans, fenced code blocks, emphasis, strong emphasis, and block quotes. Links, images, raw HTML, tables, and footnotes are outside the vocabulary and must render as literal text. Stele preserves the source exactly; downstream renderers own presentation and safe literal fallback.

## Review state and stale actions

Verification-plan approval, linkage, execution, source freshness, and human review remain separate states. Human decisions are stored in `artifacts/review.json` with phase, scope, reviewer, date, decision, note, snapshot digest, and repository revision. Only a current implementation-phase change-level approval sets the report review stage.

Every mutation names the digest it was shown. Stele recomposes the snapshot under a project lock; if anything changed, it writes nothing and returns a `stale-snapshot` conflict with the current digest. Only one evidence run executes in a project at a time. Cancelling a run stops its test process tree and writes no evidence.

## Rendered review integration

The RC.8 contract release intentionally has no renderer pin, browser host, `ui://` resource, or full-review URL. The follow-up `embed-review-ui` change adds those capabilities after `stele-ui` publishes a compatible `@stele/review-ui` build. That change owns exact package verification, offline embedding, MCP Apps rendering, the loopback full-review host, and visual evidence.

## Canonical fixtures

`fixtures/review-snapshot/v1/` holds plan and implementation snapshots for change-wide and focused scopes, composed by the real composer from committed fixture projects. The fixtures ship in `stele-spec` so `stele-ui` can pin the contract by Stele version.

Regenerate them with:

```bash
go run ./tools/reviewfixtures
go run ./tools/reviewfixtures --check
```

## Review from the command line

```bash
npx stele review --change my-change --json
npx stele review --change my-change --phase plan --json
npx stele review --change my-change --scenario scn.example.0123456789ab --json
npx stele review --specs --path openspec/specs/example/spec.md --output-file review.json
```

See [`stele review`](/reference/cli#stele-review) for every option.

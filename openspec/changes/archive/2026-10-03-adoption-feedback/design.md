## Context

Feedback from the rc.9 pilot in a pnpm monorepo, items 2–4, 7–9, 12–14 (partly), 16, and 17 of its report. See `proposal.md`.

## Decisions

### 1. Declarations are named by the first code line

The TypeScript scanner already reads the first line after an anchor. It now reads the line's code with comments removed (a lexer pass that keeps strings and templates), skips lines without code, and counts only blank lines against the six-line window. Comment-only lines are unbounded because JSDoc length is not a sign of a stale anchor; blank lines stay bounded so an orphan anchor does not bind to a declaration far below it. Declaration patterns gain `const`/`let`/`var` with a single name, `type`, `interface`, `enum`, `export default function`, generators, and `abstract` classes. The name is on the first line in every formatter style, so multi-line initializers need no parsing; the declaration line is that first line. Destructuring declares several names and stays unresolved.

### 2. Wrapped titles are read from the next code line

When a line is exactly an opening `test(`, `it(`, `describe(`, or `test.describe(` call, its text is joined with the next line of code before the title patterns run. The describe-block tracker uses the same joined text, so title paths work for wrapped describe blocks. The selector's declaration line stays the line of the call.

### 3. `stele test` always stores evidence

Without `--evidence-file`, a whole-scope run now uses the default evidence path and merges like a selected run, keeping other scopes' executions. An explicit `--evidence-file` keeps the old behavior for scripts that expect a file with one scope. This removes the costly surprise of `test` then `verify` reporting not run.

### 4. The test execution line counts scenarios not run

The line previously counted stored executions only. It now adds `N scenarios not run` from the report's scenario states and marks the line as a warning, so it agrees with the execution verdict.

### 5. Runner environments and heartbeats

`env` is a strictly decoded string map; names that start with `STELE_` are reserved. Configured runners also receive `STELE_TEST_FILE` and `STELE_TEST_NAMES` (a JSON array of selectors), feedback item 11, so a wrapper need not match the Playwright file regular expression. A heartbeat goroutine per batch reports `RUNNING <batch> (<elapsed>)` every 30 seconds to observers that show it; the ticker is a seam for tests. Streaming the wrapper's standard error was rejected: it interleaves with the terminal progress line and duplicates what the incomplete-batch tail already keeps.

### 6. Init, packaging, and approval text

- `Config.Change` is omitted when empty.
- When `.claude/skills` is a real directory, init links every missing skill folder of `.agents/skills` into it (`../../.agents/skills/<skill>`), leaving the project's own skills alone; a link or file stays unchanged with a warning.
- `prepack` builds and then strips `package.json` to the `postinstall` script, backing it up to `.package.json.unpacked`; `postpack` restores it. npm runs `postpack` from the manifest it read before packing, so the restore always runs after a successful pack.
- The approval fix text asks a human to approve and names no agent command. A configuration switch that forbids agent approval (feedback item 14) is left for a follow-up: it changes the approval model and the lifecycle skills.

### 7. Scoped input digests (not implemented)

Feedback item 10 asks for per-scope digests, so editing one capability does not stale a five-minute Playwright run of another. This change does not implement it. Today every execution records the repository-wide digest, and staleness, merging, the review snapshot, and the language server compare digests for equality. A scoped digest needs:

- a definition of an execution's inputs that is deterministic and conservative: the test file, the runner configuration and lock files, the files of the anchors of the evidence's scenarios, and the folders of their packages (`package.json` boundaries), or an explicit per-runner `inputs` glob list;
- import-graph awareness, or a documented under-approximation, because a test depends on modules it imports that no anchor names; a package-folder rule over-approximates within a package but misses cross-package imports unless dependencies' folders are included;
- a new evidence schema version that records the digest kind and the input list per execution, with readers that treat schema 3 evidence as repository-wide;
- matching changes in `mergeEvidence`, `withStoredExecutions`, stale detection in reports, the review service, and the language server.

The safe next step is an opt-in per-runner `inputs` glob list (default: the whole repository, as now) with the digest computed over the matched files plus `stele.config.json` and lock files, recorded as `inputScope` on each execution. It should land as its own change with its own compatibility tests.

### 8. Title literals are parsed, not matched

Test and describe titles were read with a pattern that stopped at the first quote character of any kind, so `it("shows the resident's contract", …)` was cut at the apostrophe and reported as `test-not-executed`. A small parser now reads the literal that starts the call's first argument up to its own closing quote, resolving escapes. Titles whose runtime value the scanner cannot know exactly, such as hexadecimal or Unicode escapes, line continuations, and interpolations, stay unresolved. Node's TAP reporter escapes `#` and `\` in names, so the Node batch reader reverses that escaping.

Regular-expression literals are a separate limitation of the comment lexer, not the cause of this defect, and stay as documented: recognizing them needs a division-versus-regex heuristic that could change which comments hold anchors.

## Risks / Trade-offs

- [Newly resolving anchors] Anchors above `const` declarations or long comments that were reported as `ANCHOR_TARGET_MISSING` now resolve, which is the intent; an anchor meant for a later declaration now binds to the first one.
- [Evidence file writes] `stele test` now writes `artifacts/test-results.json` in projects that previously relied on it not being written; the directory is conventionally ignored.
- [Interrupted pack] If packing fails after the strip, `package.json` stays stripped until the next `postpack`; the backup file makes the state visible and restorable.

## Verification plan

Approved by Claude (agent) — pending Jens review.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Anchor constant declarations | unit | `scn.tsanchors.d9c63d091a3e.unit` | `internal/stele/adoption_test.go` | The scanner is pure over file text. |
| Leave statements unresolved | unit | `scn.tsanchors.f389d6548fcf.unit` | `internal/stele/adoption_test.go` | Scanner logic; guards against over-resolution. |
| Skip a long JSDoc block | unit | `scn.tsanchors.8b541d74e7dc.unit` | `internal/stele/adoption_test.go` | Scanner logic over comment forms. |
| Stop after blank lines | unit | `scn.tsanchors.2ff9c29045b7.unit` | `internal/stele/adoption_test.go` | Scanner logic; keeps the orphan-anchor bound. |
| Select a wrapped test title | unit | `scn.tsanchors.7e8598c30bdc.unit` | `internal/stele/adoption_test.go` | Scanner logic. |
| Name a wrapped test inside a wrapped describe block | unit | `scn.tsanchors.c07beb72adc3.unit` | `internal/stele/adoption_test.go` | Scanner and title-path logic. |
| Verify after testing a whole change | unit | `scn.execution.6ae3bce08aab.unit` | `internal/stele/adoption_test.go` | The CLI flow runs in process with a recording runner; execution itself is covered elsewhere. |
| Show scenarios that were not run | unit | `scn.terminalreport.8cdd5040b550.unit` | `internal/stele/adoption_test.go` | Rendering a report fixture proves the line. |
| Give a wrapper its environment | unit | `scn.testrunners.11274956e5d9.unit` | `internal/stele/adoption_test.go` | The contract is the planned command's environment. |
| Reject an invalid environment | unit | `scn.testrunners.5d7228d6822a.unit` | `internal/stele/adoption_test.go` | Decoding and exit code run in process. |
| Report a batch that provisions a stack | unit | `scn.testrunners.f1da8dfa3c16.unit` | `internal/stele/adoption_test.go` | A controlled ticker and process stream make the heartbeat deterministic. |
| Write a configuration without a change | unit | `scn.init.f14457cb5d02.unit` | `internal/stele/adoption_test.go` | The written file is checked byte for byte; the packed-package test checks it again. |
| Pack without development scripts | e2e | `scn.distribution.b51579c78185.e2e` | `tests/package_install_test.go` | Only a real `npm pack` and install prove the lifecycle scripts and the restore. |
| Ask a human to approve | unit | `scn.verificationstrategy.1a9227d92021.unit` | `internal/stele/adoption_test.go` | The catalogue text is data. |
| Create new changes with the Stele schema | integration | `scn.workflowschema.b4a054dbe512.integration` | `internal/stele/workflowschema_test.go` | Unchanged scenario of the modified requirement; the existing test runs the bundled OpenSpec. |
| Plan verification as a workflow artifact | integration | `scn.workflowschema.270587f7a4c3.integration` | `internal/stele/workflowschema_test.go` | Unchanged scenario; existing OpenSpec test. |
| Block apply until the verification plan exists | integration | `scn.workflowschema.a444787573ca.integration` | `internal/stele/workflowschema_test.go` | Unchanged scenario; existing OpenSpec test. |
| Keep existing changes and customized schemas | integration | `scn.workflowschema.3aef78a653b4.integration` | `internal/stele/workflowschema_test.go` | Unchanged scenario; existing OpenSpec test. |
| Initialize OpenSpec when missing | integration | `scn.workflowschema.779f1d7cebcb.integration` | `internal/stele/workflowschema_test.go` | The skill links depend on the real OpenSpec initialization; the existing test now also checks links into an existing `.claude/skills`. |
| Select titles with embedded quotes | unit | `scn.tsanchors.9d13fb101ff4.unit` | `internal/stele/quoted_titles_test.go` | The scanner is pure over file text; one fixture covers every quote kind, escapes, wrapped titles, a Vitest title path, and the literals that must stay unresolved. |
| Run a Node test whose title has quotes and a hash | integration | `scn.tsanchors.c8f952c6dcbb.integration` | `internal/stele/quoted_titles_test.go` | The risk is Node's TAP escaping of `#` and quotes in the reported name; only a real `node --test` run proves the selector matches it. |
| Run a Vitest test whose title has an apostrophe | integration | `scn.tsanchors.2b2f3b83692c.integration` | `internal/stele/quoted_titles_test.go` | The risk is the real Vitest name filter and report for titles with apostrophes, the pilot's failure; only a real Vitest run proves it. |
| Keep a long Node test running | integration | `scn.testrunners.d4997f4ed550.integration` | `internal/stele/jest_runner_test.go` | The risk is a hidden time limit on a real Node process; a real `node --test` run longer than several shortened heartbeat intervals proves both the absence of a limit and the heartbeat. |

## 1. Preconditions

- [x] 1.1 Show the verification levels and get the human's explicit approval as the `stele-plan` skill describes. Verify that `stele verify --stage proposal --change scoped-staleness` reports no `PLAN_UNAPPROVED`.
- [ ] 1.2 `git fetch` and merge `origin/main` once `project-snapshot` (#76) has merged (main is merged; #76 is still open) ("chore: merge main into feat/scoped-staleness"). Verify that `npm run verify` passes on the merge before any change.

## 2. Repository input set (#78)

- [x] 2.1 Replace `digestSource` with the resolved language set's extensions plus `.json`, `.yaml`, `.yml`, `.md`; drop `openspec` from the digest scan roots and `artifacts/linkage-plan.json` from the root files; encode the set with the `stele-inputs/1` recipe (design Decisions 3 and 6). Verify with `scn.execution.bfd33f77fb58.unit` in `internal/stele/files_test.go` and `scn.execution.a09ae061d5db.unit` in `internal/stele/inputs_test.go`.

## 3. Input sets

- [x] 3.1 Add `internal/stele/inputs.go`: the dependency graph from the analyses' `dependencies`, extra analysis rounds for reached files outside discovery (dependencies only, no anchors), directory expansion for Go packages and other directories, Go same-directory members, and iterative Tarjan condensation with a per-component closure. Verify with `scn.execution.de4d375cb67a.unit`, `scn.execution.c2bc906ee03f.unit`, and `scn.execution.4c41682d746e.unit`.
- [x] 3.2 Add seeds (test file and the `@implements` files of the proven scenarios' requirements) and configuration members: manifests, lockfiles, `tsconfig*`/`jsconfig*`, Go module files, runner configuration files per runner, command files, adapter-reported inputs, `stele.config.json`, and adapter identities. Verify with `scn.execution.2f84d0feaf72.unit`, `scn.execution.6170a6c21543.unit`, and `scn.execution.08e266827f32.unit`.
- [x] 3.3 Add the per-command file digest cache and per-seed-set memoization. Verify with `scn.execution.9a00f2ddefa2.unit` (one request per adapter per round, one read per file).
- [x] 3.4 Add widening: the external rule (Node built-ins of Node.js 24, `package.json` dependency maps, Go standard library, `go.mod` requires without local `replace` or `go.work`), `unanalyzed-file`, and `undeclared-e2e` for `e2e` and level-less evidence. Verify with `scn.execution.0e3a21c69771.unit`, `scn.execution.902c9f75194c.unit`, `scn.execution.9236faff432d.unit`, and `scn.execution.56e12e212987.unit`.
- [x] 3.5 Add `internal/stele/inputs_config.go`: strict decoding of `inputs` beside `runners` and `languages`, glob matching with the `runners` syntax and root containment, declared members, and the scope effect for `e2e`. Verify with `scn.execution.d72cff03cfa1.unit`, `scn.execution.0ff37a37b8f5.unit`, and `scn.execution.e47c6fd4b1e6.unit` in `internal/stele/inputs_config_test.go`.

## 4. Evidence schema version 5

- [x] 4.1 Write version 5 from `assembleEvidence`: `inputFiles`, deduplicated `inputSets` with seeds, files, adapters, and widening reasons, and each execution's set digest; keep `languageAdapters`. Verify with `scn.languageadapters.1d62c0fc9823.unit` (the size of a pilot-sized evidence file is left to be measured on the pilot; see design Risks).
- [x] 4.2 Read versions 1 to 4 as stale with `evidence-format`; merge a version 4 file into version 5. Verify with `scn.execution.14299b803987.unit` and `scn.languageadapters.68816f943f6e.unit`.
- [x] 4.3 Replace digest equality in `scenarioOutcomes`, `mergeEvidence`, `staleExecutions`, `storedExecutions`, `indexExecutions`/`evidenceExecution`, and the matrix with the per-execution staleness function. Verify with `scn.execution.a70f24b45cfe.unit`, `scn.execution.c70fddeb1cbc.unit`, and `scn.languageadapters.205f5315b4a0.unit`.

## 5. Explained staleness

- [x] 5.1 Compute reasons (`inputs-changed`, `adapters-changed`, `scope-changed`, `evidence-format`) with capped, sorted lists; add `reason` to `ExecutionState`, the JSON report and link index, the human report's stale tests, and the language server's `EXECUTION_STALE` message and hover. Verify with `scn.execution.65d0fc9f2865.unit` and `scn.execution.7973cc8fff5b.unit`.
- [x] 5.2 Add `staleReason` to `ReviewExecution`, update `reviewRuns.sourceRun` to per-execution freshness, and regenerate `fixtures/review-snapshot/v1` with `tools/reviewfixtures`. Verify with `scn.execution.c6e57ee2839d.unit`, and run the renderer tests with `STELE_EMBED_REVIEW_UI=1`.
- [ ] 5.3 Carry the reason into the project snapshot's evidence freshness and its `evidence-stale` attention items. Verify with `scn.execution.4b89406cc9f8.unit` in `internal/stele/project_test.go`.

## 6. Real adapters and the installed package

- [x] 6.1 Add the transitive-import case with the pinned adapters (TypeScript extension mapping, `tsconfig` `paths`, a Go package directory). Verify with `scn.execution.de4d375cb67a.integration` in `tests/languages_builtin_test.go`.
- [x] 6.2 Add the installed-CLI round trip: `stele test`, edit an unrelated file and a guide, `stele verify` passes; edit an imported file, `stele verify` names it. Verify with `scn.execution.08e266827f32.e2e` in `tests/cli.test.mts`.

## 7. Stele's own configuration, documentation, and gates

- [x] 7.1 Add `inputs` entries to Stele's own `stele.config.json` for what its tests read at runtime (`fixtures/**`, `docs/reference/cli.md`, `node_modules/@fission-ai/openspec/**` for the scope tests, and the product folders its end-to-end tests drive). Verify that `stele test` then `stele verify` of this change reports no widened execution except those with a recorded reason, and that editing `docs/guide/getting-started.md` stales nothing.
- [x] 7.2 Update `docs/reference/cli.md` (evidence format version 5, `inputs`, report reasons), `docs/concepts/verification-evidence.md`, `docs/reference/language-adapters.md` ("How Stele uses an analysis": dependencies and what cannot be seen), `docs/reference/versions.md`, `docs/reference/link-index.md`, `docs/guide/mcp-review.md`, and `CHANGELOG.md` under "Unreleased". Verify with `npm run docs:build`.
- [x] 7.3 Move `@implements req.execution.7e4755bd8f60` and add the new requirement anchors on the implementing functions. Verify with `npm run stele -- check --change scoped-staleness`, `npm run verify`, and `npm run docs:build`.

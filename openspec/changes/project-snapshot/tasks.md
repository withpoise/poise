## 0. Plan approval

- [ ] 0.1 Present the proposed evidence levels to the maintainer, record explicit approval with `stele approve --change project-snapshot --confirmed-in-chat` only after an explicit yes, mark the design table approved, and verify `stele verify --stage proposal --change project-snapshot` passes

## 1. Contract and composer

- [ ] 1.1 Add the `ProjectSnapshotV1`, `ProjectCapability`, `ProjectChange`, `ProjectAttentionItem`, and `ProjectUiScope` types in `internal/stele/project.go`, reusing the review building blocks, with `@implements req.projectsnapshot.3c595956a7a6`, and verify canonical JSON omits every optional field when absent
- [ ] 1.2 Load the configuration, language analysis, declared identities, input digest, stored evidence, and review record once and build the index and verification report per scope, and verify one composition analyzes the project's languages once
- [ ] 1.3 Compose the capabilities from the current specifications' implementation review with excerpts, decision history, and actions removed, add purpose text, modifying changes, and counts, and verify `scn.projectsnapshot.9da53b623100.unit` and `scn.projectsnapshot.a8c6f9883c15.unit` pass
- [ ] 1.4 Add the project identity and the digest over the complete snapshot without digest, revision, worktree state, and selection, and verify `scn.projectsnapshot.7d2788949eba.unit` and `scn.projectsnapshot.e2e7b04814d9.unit` pass

## 2. Lifecycle stages

- [ ] 2.1 Count checked and unchecked tasks in a change's `tasks.md`, derive the ladder, basis, and `blockedBy` codes in `internal/stele/project_stage.go` with `@implements req.projectsnapshot.fce252b417ee`, and verify `scn.projectsnapshot.385cf72e1017.unit` and `scn.projectsnapshot.6e377c8ed0d3.unit` pass
- [ ] 2.2 Isolate per-change composition errors as an unreadable change at stage `planned`, and verify `scn.projectsnapshot.b001af4a695c.unit` passes

## 3. Attention, UI, and paging

- [ ] 3.1 Derive project attention from the specs review attention and per-change conditions, order it by class, scope, and canonical order, cap it at 100 with its total, with `@implements req.projectsnapshot.ad5d43cbe4a1`, and verify `scn.projectsnapshot.ec49e6855279.unit` and `scn.projectsnapshot.c012ff27443e.unit` pass
- [ ] 3.2 Summarize UI scopes from the index and report of each scope with `@implements req.projectsnapshot.cee6d4c9301c`, and verify `scn.projectsnapshot.00ab69838bda.unit` and `scn.projectsnapshot.0a7766c6a4c2.unit` pass
- [ ] 3.3 Add outline and capability selection as a projection after the digest, rejecting unknown capabilities, with `@implements req.projectsnapshot.8d8ca1f3b27f`, and verify `scn.projectsnapshot.2d6473e314e0.unit` passes

## 4. Command line and MCP

- [ ] 4.1 Route `stele project` with `--json`, `--output-file`, `--outline`, and repeatable `--capability`, rejecting `--change`, `--specs`, `--all`, and `--outline` with `--capability`, with `@implements req.projectsnapshot.fbb9089aee79`, and verify `scn.projectsnapshot.4974c307e285.e2e` and `scn.projectsnapshot.36a524100b37.e2e` pass in `tests/cli.test.mts`
- [ ] 4.2 Add `GetProject` to the MCP review backend and register the read-only `stele_get_project` tool with a closed input schema and output schema, with `@implements req.projectsnapshot.78eb05e262d2`, update the exact tool-set tests, and verify `scn.projectsnapshot.0cf15a00bb1b.integration` passes

## 5. Fixtures and package

- [ ] 5.1 Add `fixtures/project-snapshot/v1/` with `fixture.json`, a `projects/bookshop` fixture project with two current capabilities and a change at every lifecycle stage, and a README, extend `tools/reviewfixtures` to generate and check both corpora with `@implements req.projectsnapshot.54fad93b06e3`, and verify `scn.projectsnapshot.faa675e79c62.integration` passes
- [ ] 5.2 Add `fixtures/project-snapshot/v1/` to the package `files`, the package install test, and the source-tree boundary test, and verify `scn.projectsnapshot.a54b6676bb57.integration` passes with `npm run test:package`

## 6. Documentation

- [ ] 6.1 Add `docs/reference/project-snapshot.md` covering the shape, identity, lifecycle ladder and blocker codes, attention codes, paging, digest, bounded-size rules, and the additive-field rule, link it from the sidebar, the CLI reference (`stele project`, `stele mcp` tool list), and the MCP guide's tool table, add a CHANGELOG "Unreleased" entry, and verify `npm run docs:build` passes

## 7. Final verification

- [ ] 7.1 Merge `origin/main` if it moved, regenerate the fixtures, and verify `npx openspec validate project-snapshot --strict`, `npm run verify`, `npm run docs:build`, and `npm run stele -- check --change project-snapshot` pass with every scenario's evidence current

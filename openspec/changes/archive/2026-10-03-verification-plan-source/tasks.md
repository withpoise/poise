## 0. Plan approval

- [x] 0.1 Present the proposed evidence levels, decisions, and the open question to the maintainer; record approval with `stele approve --change verification-plan-source --confirmed-in-chat` only after an explicit yes (the approval lives in `linkage-plan.json` only; nothing in `design.md` is marked), and verify `npm run stele -- verify --stage proposal --change verification-plan-source` reports no `PLAN_UNAPPROVED`. Start no task in sections 1-5 before this.
- [x] 0.2 Merge `origin/main` if it moved, rerun `npm run stele -- ids --change verification-plan-source`, `npx openspec validate verification-plan-source --strict`, and the proposal check; any `PLAN_APPROVAL_STALE` entry is re-approved by the maintainer.

## 1. Planning guidance

- [x] 1.1 Rewrite "The plan" in `internal/stele/templates/stele-plan.md`: `linkage-plan.json` is the only record of evidence entries and their approval, `design.md` may discuss verification strategy only where it explains a design decision, and no verification table; remove "and mark the design table approved" from approval step 4; copy the template byte-for-byte to `.agents/skills/stele-plan/SKILL.md`. Verify the existing `init_test.go` planning tests pass and the new `@verifies scn.verificationstrategy.4377fdfc72bc.unit` test asserts the plan-only wording and the absence of "verification table" and "design table".
- [x] 1.2 Add the `rules.design` entry to `internal/stele/templates/openspec-extend.mjs` and to this repository's `openspec/config.yaml`; verify the existing merge tests (`6ffeeaa11cce`, `61671da05c73`, `b184c4d2986a`) pass and a new `@verifies scn.workflowschema.d0bd5c9ec410.integration` test in `workflowschema_test.go` reads the rule from `openspec instructions design --change demo --json` via the bundled OpenSpec.

## 2. Diagnostics and tolerance

- [x] 2.1 Change the `PLAN_UNAPPROVED` fix line in `internal/stele/diagnostics.go` to point to `linkage-plan.json`; update `report_test.go` and `docs/reference/cli.md`; verify `TestApprovalGuidanceAsksAHuman` still passes and a new `@verifies scn.verificationstrategy.db32a6eec740.unit` test asserts `linkage-plan.json` and no `design.md`.
- [x] 2.2 Add the `@verifies scn.verificationstrategy.417f1b5fbda8.unit` test in `plan_test.go`: proposal verification of a temporary change with and without a conflicting "approved" design table yields identical findings and verdict, and `design.md` bytes are unchanged; anchor `@implements req.verificationstrategy.e6a2f9170bc7` on the plan loader that is the only source of entries and approvals.

## 3. Review snapshot contract

- [x] 3.1 Add optional `target` to `ReviewPlanEntry` in `internal/stele/review_plan.go`; verify `@verifies scn.reviewservice.0b0ea0e12cac.unit` and `scn.reviewservice.d48d9f27b11d.unit` tests in `review_plan_test.go` (targeted change, approval written through the approval service; conflicting historical table stays design text, entry pending with a suggestion attention item).
- [x] 3.2 Add `rationale`, optional `target`, and optional `approvalRecord` to implementation-phase `ReviewEvidence`, read from the scope's plan; anchor `@implements req.reviewservice.405e5406809a`; verify the `@verifies scn.reviewservice.5a08b0bb34ed.unit` test in `review_test.go` and that untargeted, unapproved evidence omits `target` and `approvalRecord`.
- [x] 3.3 Add the `share` fixture project, composed into `plan-targets.json` (targeted `ios`/`android` spec, one approved and two pending entries, a stale historical design table), to `fixtures/review-snapshot/v1/fixture.json`, regenerate with `go run ./tools/reviewfixtures`, update the fixture README, the package file list in `tests/package_install_test.go`, and verify `go run ./tools/reviewfixtures --check` is byte-stable.

## 4. Documentation

- [x] 4.1 Update `README.md`, `docs/guide/getting-started.md` (approval is recorded in `linkage-plan.json`, not `design.md`), `docs/guide/build-todo.md` (replace the table example with the plan and the plan review), `docs/guide/openspec.md`, and `docs/guide/mcp-review.md` (evidence fields beside each scenario, historical tables are design prose, future plan edits go through core); add a `CHANGELOG.md` "Unreleased" entry including how to refresh an installed `stele-plan` skill; verify `npm run docs:build` succeeds.

## 5. Traceability and gates

- [x] 5.1 Add `@implements` anchors for `req.verificationstrategy.ace39f5009c6`, `req.verificationstrategy.e6a2f9170bc7`, `req.workflowschema.db5e762d55ea`, and `req.reviewservice.405e5406809a`, and `@verifies` anchors for all fourteen planned entries; verify `npm run stele -- check --change verification-plan-source` passes.
- [x] 5.2 Run `npm run verify` (lint, format, vet, race tests, 100% core coverage, 100% type coverage, native build, CLI and package tests) and `npm run docs:build`, and confirm both pass.

## 1. Compatibility baseline

- [x] 1.1 Before any code change, record the outputs of `stele validate --specs --json`, `stele index --change <change>`, and an implementation-phase `stele review --change <change>` of a link-free fixture project with the unchanged build under `tests/fixtures/spec-links-compatible/`, and add the `tests/cli.test.mts` comparison (version normalized) carrying `@verifies scn.speclinks.646dd7a196ab.e2e`; verify it passes on the unchanged build.

## 2. Syntax and parsing

- [x] 2.1 Parse `Relies on:` lines in a requirement's metadata block (any order with `Verification-ID:` and `Targets:`, one ID and an optional parenthesized title per line) into the parsed requirement, keep them out of requirement and scenario text, and verify `internal/stele/speclinks_test.go` asserts line order, titles, text exclusion, and a `Targets:` line after a `Relies on:` line.
- [x] 2.2 Report `SPEC_LINK_MALFORMED` (non-requirement ID, unclosed title, own ID, repeated ID) and `SPEC_LINK_MISPLACED` (outside a requirement's metadata block, under a scenario heading) with file and line, add both to the diagnostic catalogue, and verify the table-driven test covers each form.
- [x] 2.3 Add the integration test that runs the bundled OpenSpec's strict validation and archive on a change with `Relies on:` lines and asserts both lines survive in the current specification; verify it passes with `go test -run` on the test.

## 3. Link graph and verification

- [x] 3.1 Add the pure link graph component: resolution view per scope (current specs, or the change plus the current requirements it does not remove, with modified requirements resolving to the change's version), `reliesOn` edges with `linked`/`unknown` status and capability paths, reverse `reliedOnBy` edges, and deterministic order; verify unit tests cover nested capability paths, cross-target links, and a two-requirement cycle.
- [x] 3.2 Report `SPEC_LINK_UNKNOWN` (error, naming the active change that alone declares the ID) and `SPEC_LINK_TITLE_STALE` (warning, naming the current title) in the specification stage, unaffected by `--target`; verify unit tests for both and a `--target` run that still reports them.
- [x] 3.3 Add the removal guard: `SPEC_LINK_REMOVED` at the removed name for each current relying requirement the change neither declares again nor removes, reusing `removedBehavior`; verify the reject and accept scenarios in `internal/stele/speclinks_test.go`.
- [x] 3.4 Add impact: detect modified requirements by comparing normalized requirement text, links, and scenario titles and text with the current version, and report one `SPEC_LINK_UPSTREAM_CHANGED` warning per direct relying requirement the change does not declare; verify unit tests for the unchanged-block, self-updated, and one-hop cases, and that no approval digest changes.
- [x] 3.5 Add the `tests/cli.test.mts` end-to-end test for the installed CLI reporting two upstream warnings in the human report and JSON with exit code `0`; verify it passes against `dist/stele`.

## 4. Index and review

- [x] 4.1 Add optional `reliesOn` and `reliedOnBy` to index requirements from the link graph, omitted when empty and not narrowed by `--target`; verify `internal/stele/index_test.go` asserts both directions, scopes, capability paths, and the `unknown` entry.
- [x] 4.2 Add optional `reliesOn`, `reliedOnBy`, and `impact` to implementation-phase and plan-phase review requirements, and `upstream-changed` attention items of class `pending-decision`; verify `internal/stele/review_test.go` and `review_attention_test.go` assert both phases, attention order, the scenario lens, and a changed digest when a link changes.
- [x] 4.3 Verify in `internal/stele/review_plan_test.go` that a plan snapshot shows a relied-on requirement's scope and capability path and lists no entry for its scenarios.

## 5. Documentation, skills, and traceability

- [x] 5.1 Write `docs/guide/spec-links.md` (syntax, resolution, removal, impact, prove-once, nested capability layout using the domain/feature example, cross-repository future work), add it to the documentation sidebar, and update `docs/concepts/spec-format.md`, `docs/reference/link-index.md`, the diagnostic list in `docs/reference/cli.md`, and `CHANGELOG.md` "Unreleased"; verify `npm run docs:build` succeeds.
- [x] 5.2 Add a "Links" section to `internal/stele/templates/stele-plan.md` (and its installed copy under `.claude/skills/stele-plan/`) telling agents to plan evidence only for the relying behavior; verify the skill template tests pass.
- [x] 5.3 Add `@implements` anchors for all seven requirements and `@verifies` anchors for all fourteen planned evidence entries; verify `npm run stele -- check --change spec-links` passes.
- [x] 5.4 Run `npm run verify` and confirm lint, formatting, vet, race tests, 100% core coverage, 100% type coverage, native build, CLI, and package tests pass.

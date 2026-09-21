## 0. Before implementing

- [ ] 0.1 Archive `verification-targets` (and the implemented `ci-gates`/`fast-runs` if still active) first, then recheck this change's `verify` MODIFIED block against `openspec/specs/verify/spec.md`; verify with `openspec validate ui-verification --strict`
- [x] 0.2 Show the pending entries from `stele verify --stage proposal --change ui-verification`, ask "Approve these levels and start implementing?", and only after an explicit yes run `stele approve --change ui-verification --confirmed-in-chat` and mark the design table approved; verify the proposal stage passes

## 1. UI plan model and identities

- [ ] 1.1 Add the strict `ui-verification-plan.json` v1 model (high-level `flow`/`surface-set`/`component-set` scopes, links, design source, entrypoint, target, defaults, variants, approval, `baselines`/`baselineDir`) with canonical encoding and `UI_PLAN_INVALID`/`UI_PLAN_UNSUPPORTED` validation; verify `scn.uiverification.fc10ea964edd.unit` passes
- [ ] 1.2 Add canonical `UiAdapterInventoryV1` validation and derive required captures `<ui-id>.<member-key>.<variant>.<kind>` only from member-declared variants and kinds; verify `scn.uiverification.fb6ba4142c6a.unit`, `scn.uiverification.fa1fa58d0759.unit`, and `scn.uiverification.3588b496a49b.unit`
- [ ] 1.3 Load the plan for change and `--specs` scopes (archive-order merge like `scope.go`), and cross-check scenarios, behavioral evidence IDs, and target applicability with `UI_PLAN_UNKNOWN_ID`; verify `scn.uiverification.50b4054eebcf.unit` and `scn.uiverification.3b955bb096ab.unit`
- [ ] 1.4 Add `stele ui ids --change <id> [--check] [--json]` using the `stele ids` hash generator; verify `scn.uiverification.734bf2667c87.unit`, `scn.uiverification.a36895d8d930.unit`, and `scn.uiverification.65d3f4dd64f6.unit`
- [ ] 1.5 Prove that linkage-plan bytes and approvals are untouched by a UI plan; verify `scn.uiverification.e848d1fec0eb.unit`

## 2. Configuration and reference safety

- [ ] 2.1 Add the strictly decoded `ui` config object (providers with `allowedPrefixes`, `adapter.command`, `limits` with defaults and hard caps), with exit `2` on malformed configuration; verify by config unit tests in `ui_reference_test.go`
- [ ] 2.2 Add a shared workspace-containment helper (normalize, reject absolute and `..`, `EvalSymlinks`, recheck prefix) that reads no bytes on rejection; verify `scn.uiverification.a472be88529e.unit`
- [ ] 2.3 Validate remote locators (declared provider, prefix, no user information, no secret-bearing query or fragment) with redaction in every output; verify `scn.uiverification.05d0ad6ffaa3.unit`
- [ ] 2.4 Add the `file` provider digest check `UI_DESIGN_DIGEST_MISMATCH`, and ensure no network code path exists; verify `scn.uiverification.83e126874807.unit` and `scn.uiverification.dedddc918274.unit`
- [ ] 2.5 Add a packed-distribution boundary check that rejects concrete design-tool, browser, editor, and native-app adapters or dependencies in Stele while the synthetic external command still satisfies the protocol; verify `scn.uiverification.1f0737d45671.unit`

## 3. Anchors and linkage

- [ ] 3.1 Extend the TypeScript and Go scanners with a separate `@presents`/`@captures` alternation for `ui.` identities, keeping the existing regex behavior byte-identical; verify `scn.uiverification.c78835670b72.unit` and existing anchor tests
- [ ] 3.2 Add implementation-stage `UI_SURFACE_MISSING`, `UI_CAPTURE_PRODUCER_MISSING`, `ANCHOR_UI_UNPLANNED`, cross-family `ANCHOR_KIND`, removed-behavior handling for UI IDs, and target path checks; verify `scn.uiverification.dd461db9d7aa.unit`, `scn.uiverification.06710551a588.unit`, and `scn.uiverification.f56b97fd9e01.unit`

## 4. UI mapping approval

- [ ] 4.1 Compute the mapping digest (scope kind, linked behavior and normalized text, design, entrypoint, target, variants, behavioral links, approved inventory digest; excluding title and preview) and report `UI_INVENTORY_MISSING`/`UI_MAPPING_UNAPPROVED`/`UI_MAPPING_APPROVAL_STALE` in both stages; verify `scn.uiverification.9df9288386b7.unit`, `scn.uiverification.e6f8a50f31f4.unit`, and `scn.uiverification.b7f3bace7aa3.unit`
- [ ] 4.2 Add `stele ui approve` reusing selection, confirmation, approver, revision, and atomic write helpers; atomically write approval records plus canonical snapshots under `ui-inventories/`; verify `scn.uiverification.abb9fde76845.unit` and `scn.uiverification.1f0f00472cd6.unit`
- [ ] 4.3 Prove no other command writes UI approvals; verify `scn.uiverification.cccc8149ecec.unit`

## 5. Discovery, capture protocol, and result manifests

- [ ] 5.1 Compute the per-scope UI input digest over the `@presents`/`@captures` files, mapping digest, approved inventory digest, and `file` design bytes
- [ ] 5.2 Define canonical `UiAdapterRequestV1`, `UiAdapterInventoryV1`, and `UiAdapterResultV1`, write deterministic requests under `artifacts/ui/requests/`, and keep these contracts in open Stele
- [ ] 5.3 Implement one core adapter service with `discover` and `capture` operations for the CLI and trusted review hosts; run `ui.adapter.command` without a shell through an injectable process starter and keep adapter commands and credentials out of browser code
- [ ] 5.4 Implement repeatable discovery: validate and store current inventories, compare them with durable approved snapshots, and emit deterministic added/removed/moved/changed member deltas; verify `scn.uiverification.b0a189e5a7e7.unit`, `scn.uiverification.3c43da0d9b57.integration`, and `scn.uiverification.a4eae5dcc395.integration`
- [ ] 5.5 Classify missing command, spawn failure, exit `3`, and missing inventory or manifest as `unavailable`, preserving prior inventories after failed refresh; verify `scn.uiverification.6ee91cb91d35.integration`
- [ ] 5.6 Write the synthetic Node adapter test helper (inventory v1/v2, matched, mismatched, exit 3, no output, unsafe reference modes) and discovery/capture integration tests; verify `scn.uiverification.3c43da0d9b57.integration`, `scn.uiverification.a4eae5dcc395.integration`, `scn.uiverification.cc1fe22b46de.integration`, and `scn.uiverification.6ee91cb91d35.integration`
- [ ] 5.7 Validate manifests and merge them into `artifacts/ui/results.json`:
  - statuses and digests;
  - environment comparison;
  - local reference hashing;
  - `artifacts/ui/` and `baselineDir` placement.
  
  Verify `scn.uiverification.4237e73a75e7.unit`, `scn.uiverification.a7d95d88facb.unit`, `scn.uiverification.e0692d81fce1.unit`, `scn.uiverification.0e6d07325fcc.unit`, `scn.uiverification.d4b07ded3c43.unit`, and `scn.uiverification.9c39cb9dda5b.unit`
- [ ] 5.8 Add media bounds, the media-type allowlist, and minimal PNG/JPEG/WebP header readers; verify `scn.uiverification.40f66954c8fc.unit`
- [ ] 5.9 Add the batched `git ls-files` check for `UI_GENERATED_MEDIA_TRACKED`; verify `scn.uiverification.1519021fc54d.integration`

## 6. Verdicts and reports

- [ ] 6.1 Add the `ui` verdict with `failed > stale > unavailable > not-run > passed` precedence, fold it into `overall` and per-target verdicts, and make `validate` require `passed` when a UI plan exists; verify `scn.verify.4394ef644471.unit`, `scn.verify.b20a6703b8c8.unit`, `scn.verify.f13c27a61a95.unit`, and the existing `scn.verify.140b21cbc3f0.unit`, `scn.verify.a7ae8afade0a.unit`, and `scn.verify.05d59c6b97af.unit`
- [ ] 6.2 Keep reports without a UI plan free of new fields, and add the UI check line and capture failures to the human report; verify `scn.verify.d75b2b5656e1.unit`
- [ ] 6.3 Add every new diagnostic code to the `diagnostics.go` guides and `docs/reference/cli.md`; verify `TestEveryDiagnosticCodeHasGuidance`

## 7. Review presentation

- [ ] 7.1 Add the pure `UiReviewV1` composer and `stele ui show [--phase] [--json]` for scope summaries, member drill-down, approved/current inventory digests, and member deltas; verify `scn.uiverification.874ae9d7b5a9.unit` and `scn.uiverification.d73c6a50648b.unit`
- [ ] 7.2 Add plain terminal rendering: one line per capture, workspace-relative references, and unavailable reasons; verify `scn.uiverification.c03835575954.unit`
- [ ] 7.3 Add capability-gated trusted-host discovery and capture entrypoints over the core service with expected-digest checking and refreshed `UiReviewV1`; verify `scn.uiverification.8fe6d5131dad.integration`
- [ ] 7.4 Document host-trigger options (manual, local file watcher, provider webhook, polling) without implementing provider-specific scheduling in Stele
- [ ] 7.5 Record in `mcp-review-interface` (via the update-change workflow, not code) the follow-up to embed `UiReviewV1` fragments, UI attention items, host discovery/capture actions, and a `via: mcp-ui` UI-mapping approval mutation; verify that change's artifacts reference this contract

## 8. Guidance, documentation, and end-to-end evidence

- [ ] 8.1 Add the UI verification section to the embedded `stele-plan` skill template; verify `scn.uiverification.02baa6bd8b1e.unit`
- [ ] 8.2 Update the documentation:
  - `docs/concepts/verification-evidence.md` (kinds vs levels, UI captures);
  - a new UI verification guide with a `file`-provider example, high-level scope guidance, synchronization and delta behavior, and an external-adapter author contract that states concrete adapters are not shipped by Stele;
  - the CLI reference for `stele ui`;
  - the configuration reference;
  - the changelog.
  
  Verify with `npm run docs:build`
- [ ] 8.3 Add the installed-CLI journey (plan, `ui ids`, discover, approve, rediscover a component update, approve, capture, show, validate) to `tests/cli.test.mts`; verify `scn.uiverification.cc1fe22b46de.e2e`
- [ ] 8.4 Add the no-UI-plan compatibility comparison against `stele-published` to `tests/cli.test.mts`; verify `scn.uiverification.e0d99391f32f.e2e`
- [ ] 8.5 Run `npm run verify` (lint, format, vet, race tests, exact 100% core coverage, build, CLI and package tests) and `stele verify --change ui-verification`; verify both pass with no generated media under version control

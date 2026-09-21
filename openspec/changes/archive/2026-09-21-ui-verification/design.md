## Context

See `proposal.md` for motivation and `specs/` for the behavior contract.

Current constraints that shape the approach:

- **Plan.** `linkage-plan.json` v2 decodes leniently. `stele approve` and `stele plan migrate` rewrite it through fixed structs, so any unknown field a consumer adds is silently dropped on the next approval (`plan.go:50-79`, `approve.go:180-187`). Its approval digest hashes ID, target, level, rationale, and whitespace-normalized scenario text (`plan.go:182-193`). The level set `unit|integration|e2e` is closed in the plan grammar, the anchor regex, and report counts.
- **Anchors.** The anchor grammar recognizes only `@implements` and `@verifies` on `req.`/`scn.` identities (`anchors.go:13-16`). It binds TypeScript anchors lexically and Go anchors through `go/parser`. `ANCHOR_KIND` already reports a mismatch between the anchor family and the identity kind.
- **Freshness.** Freshness is one repository input digest over source and planning text files (`files.go:16-38, 155-172`). Images are not hashed.
- **Artifacts.** Execution evidence lives in the ignored `artifacts/` directory. `stele init` creates it but never edits `.gitignore`.
- **Path handling.** `resolveWithin` has no containment check. Only target globs reject `..`. No network or URL code exists apart from LSP `file://` URIs.
- **Targets.** Targets are implemented: a strictly decoded config registry, applicability, per-target verdicts, and the matrix (`targets.go`). The `verification-targets` change is not yet archived.
- **Verdicts and exit codes.** Report verdicts are `linkage`, `execution`, and `overall` (`pass|fail|incomplete`). `verify` exits on linkage only; `validate` requires linkage and execution.
- **Review.** Review surfaces are only planned. `editor-review-experience` defines `stele/review` excerpts, and `mcp-review-interface` defines the unreleased phase-aware `ReviewSnapshotV1`, review records, and a private renderer.
- **Private design context.** The selected product review handoff treats Evidence as a flat section whose items keep a precise kind such as Unit test or Recording. A missing optional recording is not a failure, and viewing media records no approval. Only this product intent is used here. No private design source, asset, or format is copied.
- **Code layout.** All Go code is one flat `package stele` with exact 100% coverage. Tests build fixtures in `t.TempDir()`, and there are no `testdata/` directories. Installed-CLI tests live in `tests/cli.test.mts`, and packed-package tests live in `tests/package_install_test.go`.

## Goals / Non-Goals

**Goals:**

- One provider-neutral contract that fits Figma nodes, local images, Storybook stories, web routes, VS Code webviews, native Mac screens, and later providers, without Stele depending on any of them.
- Keep the contract and orchestration in open Stele so the CLI, MCP host, editor hosts, and private review UI all use one interpretation of mappings, requests, results, currentness, and verdicts.
- Keep these as separate, individually visible facts: design source, implementation surface, capture evidence, visual comparison, recording, UI mapping approval, verification-plan approval, and human review.
- Keep behavioral levels intact and keep captures from ever counting as behavioral evidence.
- Deterministic, offline, workspace-contained validation of provider output.
- Leave existing projects and `linkage-plan.json` v1/v2 untouched.

**Non-Goals:**

- Pixel comparison, perceptual diffing, or threshold tuning inside Stele.
- Fetching design data from Figma or any remote service during verification. Resolving a design into a digest or preview is an external adapter's job, done outside `stele verify`.
- Shipping or selecting a Figma, browser, editor, or native-app adapter. This change defines the boundary those external adapters implement; concrete adapters are separate follow-up work.
- Letting untrusted browser code execute adapters, hold provider credentials, fetch arbitrary resources, or decide Stele approval and verification states.
- Bundled capture drivers such as Playwright, XCUITest, or Storybook test-runner. Projects configure their own.
- Rendering the review UI. That belongs to the private client and editor adapters, which consume `UiReviewV1` and `ReviewSnapshotV1`.
- Automatic baseline management, or deciding for consuming projects whether to commit baselines.
- Accessibility or interaction *policy*. Stele validates that the planned result exists, is current, and reports a status. The rules applied are the provider's.

## Decisions

### 1. A separate `ui-verification-plan.json`, not a linkage-plan extension

The UI plan is a new file beside `linkage-plan.json`, with its own `schemaVersion: 1`. It links to linkage-plan evidence by ID.

**Why separate:**

- **Different subject.** Linkage-plan entries answer "which test level proves this behavior". A UI scope answers "which flow, related surfaces, or component collection presents this behavior, where does it run, and which variants matter". Its adapter inventory answers which detailed members currently exist. These records have different fields, reviewers, and staleness triggers. A design or inventory change must stale the UI mapping, not the chosen test levels.
- **Compatibility is free.** Adding fields to v2 entries would require a v3. The alternative, adding them as `omitempty` fields, would be dropped by older Stele versions on the next `stele approve` rewrite. It would also risk staling every approval if any digest input changed. A separate file keeps v1/v2 bytes, digests, and approvals unchanged, and older Stele versions ignore it.
- **Opt-in.** Projects with no UI never see the file.
- **Precedent.** The review-record store in `mcp-review-interface` is also kept apart from the linkage plan for the same reason.

**Alternatives considered:**

- *An `ui` block inside linkage-plan v2.* Rejected because of silent field loss in older rewrites and coupled approvals.
- *A new evidence level such as `visual`.* Rejected: it conflates *how* with *where*, and it would make a screenshot able to satisfy a scenario's required evidence.
- *A linkage-plan v3.* Rejected as a forced migration for every project, including those without a UI.

**Migration.** None is required. Existing v1/v2 plans keep working. A project adopts UI verification by adding the file and running `stele ui ids`. `stele plan migrate` is unchanged. If a later release unifies evidence kinds in one policy file, as `docs/concepts/verification-evidence.md` sketches, it can import `ui-verification-plan.json` without changing capture IDs, anchors, or manifests.

### 2. Plan shape

```json
{
  "schemaVersion": 1,
  "changeId": "checkout",
  "baselines": "generated",
  "scopes": [
    {
      "id": "ui.checkout.0a1b2c3d4e5f",
      "kind": "flow",
      "links": {
        "requirements": ["req.checkout.1a2b3c4d5e6f"],
        "scenarios": ["scn.checkout.4f5e6d7c8b9a"],
        "behaviorEvidence": ["scn.checkout.4f5e6d7c8b9a.e2e"]
      },
      "title": "Checkout journey",
      "design": {
        "provider": "figma",
        "locator": "https://www.figma.com/design/AbCdEf/Shop",
        "selector": "checkout-flow",
        "digest": "sha256:…"
      },
      "entrypoint": {"kind": "web-flow", "ref": "checkout/happy-path"},
      "target": "web",
      "defaults": {"theme": "light", "locale": "en-US", "fixture": "fixtures/cart-empty.json"},
      "variants": [
        {"key": "light-wide", "viewport": {"width": 1440, "height": 900, "scale": 1}},
        {"key": "dark-compact", "theme": "dark", "device": "iphone-15"}
      ],
      "approval": {"approver": "…", "date": "…", "digest": "sha256:…", "inventoryDigest": "sha256:…", "via": "agent-confirmed"}
    }
  ]
}
```

- **Scope kinds.** `flow` covers an ordered user journey; `surface-set` covers related screens or states; `component-set` covers a component catalog. OpenSpec links remain high-level. Detailed membership comes from discovery.
- **Opaque tokens.** `design.provider` and `entrypoint.kind` are opaque lowercase tokens. Stele interprets only the built-in `file` provider. Every other provider must be declared in configuration (Decision 7), and its meaning belongs to an external adapter.
- **Variants.** Variants inherit `defaults` and override single fields. `viewport` and `device` are mutually exclusive. A member declares which variants and capture kinds apply, so Stele never multiplies every member across every variant implicitly.
- **Canonical form.** The plan is decoded strictly with `DisallowUnknownFields`, like target definitions. It is written in canonical form: scopes sorted by ID and variants kept in authored order, so identity assignment and approval rewrites never lose data.

Discovery produces a generated `UiAdapterInventoryV1`, abbreviated:

```json
{
  "schemaVersion": 1,
  "scope": "ui.checkout.0a1b2c3d4e5f",
  "provider": "figma",
  "providerVersion": "1.0.0",
  "members": [
    {"key": "cart", "kind": "checkpoint", "order": 1, "title": "Cart", "sourceDigest": "sha256:…", "variants": {"light-wide": ["render"], "dark-compact": ["render"]}},
    {"key": "payment", "kind": "checkpoint", "order": 2, "title": "Payment", "sourceDigest": "sha256:…", "variants": {"light-wide": ["render"], "dark-compact": ["render", "recording"]}},
    {"key": "confirmation", "kind": "checkpoint", "order": 3, "title": "Confirmation", "sourceDigest": "sha256:…", "variants": {"light-wide": ["render"]}}
  ],
  "digest": "sha256:…"
}
```

The current inventory is generated evidence under `artifacts/ui/inventories/`, not handwritten OpenSpec. Stele computes its digest over canonical members rather than trusting an adapter-supplied digest. On approval, Stele copies the reviewed canonical inventory to `ui-inventories/<ui-id>.json` beside the plan and binds that digest in the approval. This durable snapshot makes member-level comparison reproducible across machines even when generated artifacts are cleaned. Member changes are reviewable drift, not new OpenSpec scenarios.

Every member includes a source digest for the provider object or local definition it represents. Stable keys preserve identity while source digests make edits visible. Repeated discovery compares the latest current inventory with the approved snapshot and emits a canonical delta:

- `added`: a current key absent from the approved snapshot;
- `removed`: an approved key absent from the current inventory;
- `moved`: an ordered member whose position changed;
- `changed`: a stable key whose canonical fields, including source digest, changed.

This is the synchronization primitive. Open Stele does not run a watcher or understand Figma/Elyx. A trusted host decides when to rediscover: an Elyx adapter can react to local file changes, while a Figma adapter can poll or react to a webhook and fetch the remote resource. Both return the same inventory contract.

### 3. Identities and capture IDs

Scope identity is `ui.<capability>.<12 hex>`, assigned once by `stele ui ids` and never derived from the design locator. Like `Verification-ID`, it names the planned verification intent, not its current design or inventory. Member identity is derived as `<ui-id>.<member-key>`. A capture ID is `<ui-id>.<member-key>.<variant>.<kind>`, where `kind ∈ {render, recording, accessibility, interaction}`. Captures carry no level, and the plan grammar rejects `level`.

The anchor regex gains a separate alternation for `@presents` and `@captures` on `ui.` identities. This keeps `@implements` and `@verifies` byte-for-byte as strict as before. A cross-family mix reuses `ANCHOR_KIND`.

### 4. Kinds, not levels, and no substitution

Evidence *kind* and *level* are orthogonal, as in `verification-evidence.md`. Behavioral evidence keeps `unit|integration|e2e` in the linkage plan. UI captures have kinds only.

- A capture producer is often an e2e-style driver, but its capture is not "e2e evidence". If the same driver also proves behavior, it carries a separate `@verifies <scn>.e2e` anchor for the planned behavioral entry.
- `behaviorEvidence` links the two for review only. It is validated to exist and is never used to satisfy either side.
- Reports count captures separately from tests.

### 5. Surfaces: `@presents` plus a runtime entrypoint

`@presents` binds the scope to a code declaration such as a flow entrypoint, route collection, view, or component catalog. `@captures` binds the scope once to its discovery/capture suite. The adapter inventory may add contained implementation references for individual members; Stele validates their paths and digests but does not require source anchors for every screen or component. `entrypoint.ref` is the runtime locator the adapter needs and remains opaque.

A `@presents` anchor never satisfies `@implements`. The requirement still needs its own implementation anchor, which may sit on the same declaration.

### 6. Capture protocol: request file in, result manifest out

Open Stele owns four versioned contracts and their deterministic orchestration:

- `UiAdapterRequestV1`: a `discover` or `capture` operation, selected scopes or captures, mappings, environments, digests, revision, safe output root, and opaque provider and entrypoint locators;
- `UiAdapterInventoryV1`: the detailed members of a flow, surface-set, or component-set, with stable keys, ordering where applicable, and member-specific variants and capture kinds;
- `UiAdapterResultV1`: provider identity/version, per-capture observations, comparison outcome, media references, and environment;
- `UiReviewV1`: the validated, phase-aware projection consumed by review clients.

The core adapter service is the single entrypoint. The CLI calls it directly; MCP and editor hosts expose it as capability-gated discover/capture actions and return the refreshed review projection. A concrete adapter runs only in a trusted host process. It may authenticate to and fetch from its provider, resolve design selectors, enumerate detailed members, invoke a browser/editor/native render driver, perform pixel or semantic comparison, and produce diffs or recordings. It cannot approve a mapping, mutate a plan, record human review, or decide Stele verdicts.

`stele ui discover|capture [--change X|--specs] [selections…]`:

1. Resolves selected scopes, members, or captures.
2. For discovery, requests and validates a canonical inventory, stores it as current, and compares it with the approved snapshot. For capture, requires the current inventory digest to be approved.
3. Computes each scope's *UI input digest*: the SHA-256 of the files carrying its `@presents` and `@captures` anchors, the scope mapping digest, approved inventory digest, and `file` design bytes. The broad repository digest is not used, so unrelated edits do not stale every capture.
4. Writes `artifacts/ui/requests/<hash>.json`.
5. Runs `ui.adapter.command` without a shell, from the root, with the argument `--request <path>` and the environment variable `STELE_UI_REQUEST`.

The operation is intentionally repeatable rather than stateful. A CLI user can refresh manually; a trusted local or cloud host can call the same discovery service from a file watcher, provider webhook, or polling loop. `verify`, `validate`, `ui show`, and identity assignment never invoke the adapter, so routine verification stays deterministic and offline.

The adapter writes `artifacts/ui/results/<hash>.json`. Stele validates that manifest and merges it into `artifacts/ui/results.json`, keyed by capture ID. This mirrors how `stele test` merges evidence.

Exit code `3` is reserved for "provider unavailable": a missing simulator, browser, or license. Stele also treats a missing command, a spawn failure, or a missing manifest as unavailable. Other non-zero exits with a valid manifest keep the manifest's statuses. A non-zero exit without a manifest gives `error`.

Manifest entry, abbreviated:

```json
{
  "capture": "ui.checkout.0a1b2c3d4e5f.payment.dark-compact.recording",
  "scope": "ui.checkout.0a1b2c3d4e5f",
  "member": "payment",
  "status": "matched",
  "inventoryDigest": "sha256:…",
  "designDigest": "sha256:…",
  "inputDigest": "sha256:…",
  "revision": "abc123",
  "environment": {"target": "web", "theme": "dark", "device": "iphone-15", "locale": "en-US", "fixture": "fixtures/cart-empty.json", "platform": "chromium-128"},
  "expected": {"ref": "artifacts/ui/cart-empty.expected.png", "digest": "sha256:…", "mediaType": "image/png", "bytes": 81234, "width": 390, "height": 844},
  "actual":   {"ref": "artifacts/ui/cart-empty.actual.png", "…": "…"},
  "diff":     {"ref": "artifacts/ui/cart-empty.diff.png", "…": "…", "metric": "pixel-ratio", "value": "0.0000"},
  "recording": {"ref": "artifacts/ui/cart-empty.webm", "digest": "sha256:…", "mediaType": "video/webm", "bytes": 1203344, "durationMs": 4200}
}
```

- **What Stele checks.** For every local reference, Stele hashes the bytes and checks dimensions and duration against the declared metadata, within bounded read sizes. It never decodes pixels beyond reading image headers. Video duration is trusted from the manifest but bounded.
- **Determinism.** The stored results exclude provider timestamps. Two identical manifests produce identical stored bytes.
- **Default limits:** 20 MB per image, 200 MB and 120 s per recording, 16384 px per side, and 1000 captures per manifest. Projects can lower or raise them within hard caps in `ui.limits`.

### 7. Configuration and reference safety

```json
"ui": {
  "providers": {
    "figma": {"allowedPrefixes": ["https://www.figma.com/design/AbCdEf/"]}
  },
  "adapter": {"command": ["node", "scripts/stele-ui-adapter.mjs"]},
  "limits": {"imageBytes": 20000000, "recordingBytes": 200000000, "recordingMs": 120000}
}
```

- **Decoding.** The `ui` object is decoded strictly. A malformed configuration is a command error with exit code `2`, as with targets.
- **Workspace containment.** A new shared helper normalizes, rejects absolute paths and `..` escapes, resolves symbolic links with `EvalSymlinks`, and rechecks the prefix before any read. `UI_REFERENCE_UNSAFE` is the only outcome for a violation, and no bytes are read.
- **Remote locators.** URLs are parsed with `net/url`. A locator must start with an allowlisted prefix and have no user information. Query parameters and fragments are allowed only when no key matches a secret pattern (`token`, `key`, `sig`, `signature`, `auth`, `password`, `secret`, `credential`, or `access`, case-insensitive), and never with `X-Amz-*`. Diagnostics redact the rejected part.
- **No network.** No code path in `verify`, `show`, `ids`, or `approve` performs I/O on a remote locator. A test injects a failing dialer to prove this.
- **Tracked-file check.** `UI_GENERATED_MEDIA_TRACKED` uses `git ls-files --error-unmatch` in one batched call, and only when Git is present. It is a warning because some consuming projects intentionally archive evidence elsewhere.

### 8. Currentness, synchronization, and staleness

- **Mapping approval.** Approval is stale when the mapping digest changes: scope kind, linked behavior and normalized scenario text, design fields, entrypoint, target, variants, or approved inventory digest. Title and preview are presentation fields and are excluded. A `file` preview is still hashed as part of the capture's UI input when it is also the design locator.
- **Inventory synchronization.** Every completed discovery preserves the latest current inventory and its delta against the durable approved snapshot. A changed current digest makes the mapping stale. Review shows the exact member keys and delta classes rather than only a generic digest mismatch. A provider revision or ETag may be carried as opaque metadata for adapters and hosts, but Stele currentness depends on canonical content digests.
- **Captures.**
  - A capture is `stale` when its stored UI input digest differs from the current one.
  - A capture reports `UI_RESULT_DESIGN_MISMATCH` when its observed design digest differs from the planned one. That is a failure, not staleness, because the provider rendered against the wrong design.
  - Planned `file` design bytes that differ from the plan report `UI_DESIGN_DIGEST_MISMATCH`, a linkage error, before any capture is judged.
- **Old results stay visible.** Previous results remain in `results.json` and in the review view, labelled stale. They never silently become current.

### 9. Approval is its own command and record

`stele ui approve` reuses the selection, confirmation, approver, date, revision, and atomic write helpers of `approve.go`. It atomically writes `ui-verification-plan.json` plus each selected scope's canonical approved inventory snapshot under `ui-inventories/`. It shares the `via` values `cli` and `agent-confirmed`. When `mcp-review-interface` lands, its shared approval service gains a UI-mapping mutation with `via: mcp-ui` and the same digest guard.

The following never write UI approvals:

- `stele approve`;
- review records;
- `ui show`;
- `ui capture`;
- a matching result.

Stele has no command that accepts a baseline. A consuming project's baseline update is a normal source change, and it stales captures through the digest.

### 10. Verdicts

The UI verdict is computed per scope from required captures of approved scopes and their inventory members:

- Unapproved or inventory-stale scopes already fail linkage in both stages, so their captures are not judged as current.
- The precedence is `failed > stale > unavailable > not-run > passed`.
- Folding into `overall` follows the `verify` delta. `unavailable` gives `incomplete`, never `pass`, and it leaves `execution` and every non-UI scenario untouched.
- `verify` still exits on linkage. `validate` additionally requires `ui: passed` when a UI plan exists. `check` and `--all` inherit this through `validate`.
- **Targets.** Each scope has at most one target. Member captures appear in the per-target verdicts of their target. The scenario × target matrix is unchanged, because UI is a separate column family in human output, not a new cell state.

### 11. Review integration: `UiReviewV1`

`stele ui show --json` emits `UiReviewV1`: scopes in canonical order, the phase, and per scope its linked behavior, design, entrypoint, variants, approval state, approved and current inventory digests, member delta, and detailed members. In the implementation phase it also includes `@presents` locations and member captures with references and states. It is a pure composer over the plan, approved and current inventories, anchors, and stored results. It reads through the same contained file view as the review excerpts.

- **ReviewSnapshotV1.** When `mcp-review-interface` lands, `ReviewSnapshotV1` embeds matching `UiReviewV1` scope fragments under linked behavior: design and inventory summaries in the plan phase, member captures in the implementation phase. It adds attention items `ui-failed`, `ui-stale`, `ui-unavailable`, and `ui-mapping-pending` in the existing classes. Because `ReviewSnapshotV1` has not shipped, this is additive, and that work is a task in whichever change lands second. This change ships `UiReviewV1` and the CLI independently.
- **Host actions.** A trusted host may expose the core service as capability-gated `ui.discover` and `ui.capture` actions. The renderer sends only selected scope/member/capture identities plus the expected snapshot digest. The host checks the digest, calls the core service, and returns a refreshed `UiReviewV1`. Adapter commands, network access, and credentials never enter browser code.
- **Opening the surface.** Opening the implementation surface uses the `@presents` location. Opening media uses workspace-relative references, which the local full-review endpoint serves only from `artifacts/ui/` or the declared `baselineDir`, with a correct media type and no directory listing.
- **Plain terminal.** Terminal output follows the report style: one capture per line, state glyph, variant, kind, and references. It degrades cleanly with `--color never`.

### 12. Archive and the current-specifications scope

`stele-archive` moves `ui-verification-plan.json` and its approved `ui-inventories/` snapshots with the change, as OpenSpec does for every change file. The `--specs` scope merges archived UI plans by archive order, exactly as `scope.go` merges linkage plans, and reports duplicate scope IDs as `UI_PLAN_INVALID`. Scopes linked only to removed behavior are reported with the existing removed-behavior rules, extended to UI IDs.

### 13. Tests: synthetic provider, no proprietary tools

- **Unit tests.** Co-located `ui_*_test.go` files cover the plan model, identities, safety, anchors, approval, the manifest judge, verdicts, and the composer, with injected file views, git, dialer, and process starter.
- **Integration tests.** They use a synthetic adapter: a small Node script that the test writes into a temporary project. It reads discovery and capture requests, writes deterministic inventories, PNG, WebM-header, and manifests, and supports member-update, matched, mismatched, unavailable (exit `3`), no-manifest, and unsafe-reference modes. It is a real child process, the one outside tool at that boundary. Node is already required by the repository.
- **End-to-end tests.**
  - One installed-CLI journey in `tests/cli.test.mts`: plan, then ids, discover, approve, rediscover an update, approve, capture, show, and validate.
  - A compatibility check against the pinned previous release (`stele-published`) for a project without a UI plan.
- No Figma, browser, or simulator appears in open tests.

### 14. Concrete design-tool adapters are deferred and external

A Figma-shaped locator is the public example for an opaque design source: a later external adapter may fetch the selected collection, enumerate components or screens with stable keys and source digests, and invoke the consuming project's render driver. An Elyx adapter can perform the same discovery against local structured files and use file watching as its refresh trigger. Storybook, browser, editor, native, and private design-tool integrations use the same boundary and may be packaged or hosted by `stele-ui`. None is selected, implemented, packaged, or shipped by this change. Open Stele does ship the shared adapter contracts, inventory comparison, and orchestration, documents them with the `file` provider and a Figma-shaped example, and proves them with the synthetic harness.

## Risks / Trade-offs

- **[Two plan files can drift]** → The UI plan validates every scenario and behavioral evidence ID against the linkage plan and specs. `stele ui show` lists both states side by side.
- **[A provider could lie about matching]** → Stele verifies digests of every local reference and binds results to design and input digests. Stele is not the visual oracle, and the human review of the diff remains separate. The docs state this plainly.
- **[Large media bloats artifacts or review payloads]** → Bounded metadata, hard caps, references instead of embedded bytes, and generated media under ignored `artifacts/ui/`.
- **[Secret-bearing design URLs leak into commits or reports]** → Allowlisted prefixes, secret-pattern rejection, redaction, and no fetching.
- **[An unavailable provider masks regressions]** → `unavailable` is never `pass`. It makes the overall verdict `incomplete`, and `validate` fails. Other scenarios keep their own verdicts.
- **[Many variants make planning heavy]** → Only explicit variants are required. The skill tells agents to plan only variants that carry distinct risk.
- **[Anchor regex changes could loosen existing anchors]** → A separate alternation, plus unit tests proving that every previously rejected `@verifies` form stays rejected.
- **[Coverage of media-header parsing]** → Keep header readers minimal (PNG IHDR, JPEG SOF, WebP VP8X) and table-test each branch to keep exact 100% coverage.

## Migration Plan

1. Land the plan model, safety helper, and identities (`stele ui ids`). These have no effect without a plan file.
2. Add discovery, durable approved inventory snapshots, inventory deltas, anchors, UI approval, and linkage diagnostics, and fold the UI verdict into reports only when a UI plan exists.
3. Add `stele ui capture`, manifest validation, and results storage.
4. Add `stele ui show`, `UiReviewV1`, and the terminal output.
5. Update the `stele-plan` skill template, docs, the diagnostics catalogue, and the changelog.
6. When `mcp-review-interface` lands, embed `UiReviewV1` fragments and the UI approval mutation there.

Rollback: remove the `ui` command group and ignore `ui-verification-plan.json`, `ui-inventories/`, and `artifacts/ui/`. Linkage plans, evidence, and reports without a UI plan are untouched. Older Stele versions ignore these files, and for `@presents` and `@captures` they only fail to recognize the new tags; they report nothing because the anchor regex does not match.

## Open Questions

- The exact secret-pattern list and hard caps. The defaults above are adequate, and tuning them does not change the specs.
- Whether `stele index` should later expose UI scopes for editor lenses. `UiReviewV1` covers review for now, and an additive index field can follow.
- Which concrete adapter is built first and which export format it uses. All concrete adapters are outside this change.

## Verification strategy

Status: **approved by jensvansteen on 2026-09-21 via agent-confirmed**.

- **IDs.** The 13 requirements and 52 scenarios received their `Verification-ID`s from `stele ids --change ui-verification`. Each row below has a matching unapproved entry in `linkage-plan.json`.
- **Levels.** Most risks are pure plan, inventory comparison, digest, linkage, and composition rules, so they are unit tests with temporary files and injected seams, as `package stele` already does. Integration is used only where a real outside tool is the risk: a real Git repository, and the synthetic Node adapter as a real child process. End-to-end is used for the installed-CLI journey and the release-compatibility comparison.
- **Placement** is advisory. It follows the co-located `*_test.go` convention and the existing `tests/cli.test.mts` suite.

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
|---|---|---|---|---|
| Require only the planned variants | unit | `scn.uiverification.fb6ba4142c6a.unit` | `internal/stele/ui_plan_test.go` | Required-capture derivation is pure; proves no Cartesian expansion. |
| Reject malformed UI scopes and inventories | unit | `scn.uiverification.fc10ea964edd.unit` | `internal/stele/ui_plan_test.go` | Strict decoding and field validation are pure and table-testable. |
| Reject UI scopes for unknown identities | unit | `scn.uiverification.50b4054eebcf.unit` | `internal/stele/ui_plan_test.go` | Joining specs, linkage plan, and targets is in-process. |
| Leave behavior without UI scopes untouched | unit | `scn.uiverification.3b955bb096ab.unit` | `internal/stele/ui_plan_test.go` | A with/without comparison in one temporary project. |
| Expand one flow into several screen checkpoints | unit | `scn.uiverification.fa1fa58d0759.unit` | `internal/stele/ui_inventory_test.go` | Pure expansion proves one high-level scope covers an ordered flow without duplicate behavior scenarios. |
| Expand one component set into many components | unit | `scn.uiverification.3588b496a49b.unit` | `internal/stele/ui_inventory_test.go` | Pure expansion proves one scope covers selected component members and states. |
| Make approval stale when the detailed inventory changes | unit | `scn.uiverification.b7f3bace7aa3.unit` | `internal/stele/ui_approve_test.go` | Canonical inventory digest comparison directly proves staleness. |
| Detect component updates during repeated discovery | unit | `scn.uiverification.b0a189e5a7e7.unit` | `internal/stele/ui_inventory_test.go` | Table-driven inventory comparison proves added, removed, moved, and changed deltas. |
| Assign missing identities once | unit | `scn.uiverification.734bf2667c87.unit` | `internal/stele/ui_ids_test.go` | Idempotence is a byte comparison across two in-process runs. |
| Keep an identity when its design changes | unit | `scn.uiverification.a36895d8d930.unit` | `internal/stele/ui_ids_test.go` | Identity stability after editing design fields is in-process. |
| Check identities without writing | unit | `scn.uiverification.65d3f4dd64f6.unit` | `internal/stele/ui_ids_test.go` | In-process `Run` proves the exit code and unchanged bytes. |
| Refuse a reference outside the project | unit | `scn.uiverification.a472be88529e.unit` | `internal/stele/ui_reference_test.go` | A temporary directory, a symlink, and a failing injected reader prove containment. |
| Refuse an unlisted or secret-bearing remote locator | unit | `scn.uiverification.05d0ad6ffaa3.unit` | `internal/stele/ui_reference_test.go` | Validation and redaction are pure; both renderings are asserted. |
| Verify remote design sources without network access | unit | `scn.uiverification.dedddc918274.unit` | `internal/stele/ui_reference_test.go` | Failing transport and dialer recorders prove zero network attempts deterministically. |
| Detect a changed local design file | unit | `scn.uiverification.83e126874807.unit` | `internal/stele/ui_reference_test.go` | Hashing a temporary file is in-process I/O. |
| Ship the contract without a design-tool adapter | unit | `scn.uiverification.1f0737d45671.unit` | `tests/package_install_test.go` | A packed-package dependency and content scan proves the public boundary; the synthetic command separately proves extensibility. |
| Keep generated captures under the artifacts directory | unit | `scn.uiverification.d4b07ded3c43.unit` | `internal/stele/ui_manifest_test.go` | Reference classification is pure. |
| Warn about committed generated media | integration | `scn.uiverification.1519021fc54d.integration` | `internal/stele/ui_git_test.go` | The risk is real Git tracking state; a stub would restate the parser. |
| Accept a committed baseline by project policy | unit | `scn.uiverification.9c39cb9dda5b.unit` | `internal/stele/ui_manifest_test.go` | Policy evaluation is pure. |
| Resolve surfaces and producers | unit | `scn.uiverification.c78835670b72.unit` | `internal/stele/ui_anchors_test.go` | Both scanners run in process over temporary sources. |
| Keep behavioral anchors strict | unit | `scn.uiverification.dd461db9d7aa.unit` | `internal/stele/ui_anchors_test.go` | Proves the grammar extension does not weaken `@implements` or `@verifies`. |
| Report a missing surface or producer | unit | `scn.uiverification.06710551a588.unit` | `internal/stele/ui_anchors_test.go` | Implementation-stage linkage is pure. |
| Reject an anchor for an unplanned capture | unit | `scn.uiverification.f56b97fd9e01.unit` | `internal/stele/ui_anchors_test.go` | The diagnostic with location comes from in-process linkage. |
| Report an unapproved mapping | unit | `scn.uiverification.9df9288386b7.unit` | `internal/stele/ui_approve_test.go` | Approval state derivation is pure. |
| Make an approval stale when the design or mapping changes | unit | `scn.uiverification.e6f8a50f31f4.unit` | `internal/stele/ui_approve_test.go` | Table-driven digest inputs cover every staling field and whitespace-only changes. |
| Record a UI approval confirmed in the conversation | unit | `scn.uiverification.abb9fde76845.unit` | `internal/stele/ui_approve_test.go` | An injected approver and date, with both plan files compared byte for byte. |
| Never infer a UI approval | unit | `scn.uiverification.cccc8149ecec.unit` | `internal/stele/ui_approve_test.go` | An injected capture starter isolates the invariant across commands. |
| Refuse silent UI approval | unit | `scn.uiverification.1f0f00472cd6.unit` | `internal/stele/ui_approve_test.go` | Depends only on options and the injected terminal check. |
| Capture the selected variants | integration | `scn.uiverification.cc1fe22b46de.integration` | `internal/stele/ui_capture_test.go` | The synthetic Node provider as a real child proves the request, spawn, and manifest protocol. |
| Capture the selected variants | e2e | `scn.uiverification.cc1fe22b46de.e2e` | `tests/cli.test.mts` | Distinct risk: the installed `ui` command journey (plan, ids, approve, capture, show, validate) and its exit codes. |
| Discover the detailed inventory of a high-level scope | integration | `scn.uiverification.3c43da0d9b57.integration` | `internal/stele/ui_discover_test.go` | A real synthetic child adapter proves the discovery request, response, validation, storage, and digest boundary. |
| Refresh a remote inventory without coupling Stele to its provider | integration | `scn.uiverification.a4eae5dcc395.integration` | `internal/stele/ui_discover_test.go` | Two adapter runs prove neutral refresh and member delta behavior without provider code in Stele. |
| Record an unavailable provider explicitly | integration | `scn.uiverification.6ee91cb91d35.integration` | `internal/stele/ui_capture_test.go` | A real exit code `3` and a real spawn failure prove the classification at the process boundary. |
| Keep behavioral and capture runs apart | unit | `scn.uiverification.898e48211b89.unit` | `internal/stele/ui_capture_test.go` | Injected runner and starter prove separation without processes. |
| Use the same adapter contract from a review host | integration | `scn.uiverification.8fe6d5131dad.integration` | `internal/stele/ui_capture_test.go` | A synthetic host plus the real child adapter proves the host, core orchestration, manifest, and refreshed review boundary without a proprietary UI. |
| Accept a current matching capture | unit | `scn.uiverification.4237e73a75e7.unit` | `internal/stele/ui_manifest_test.go` | Judging a manifest against temporary media is hashing and comparison. |
| Fail a capture that reports a visual difference | unit | `scn.uiverification.a7d95d88facb.unit` | `internal/stele/ui_manifest_test.go` | Judging and report assembly are in-process. |
| Reject a capture of the wrong design or environment | unit | `scn.uiverification.e0692d81fce1.unit` | `internal/stele/ui_manifest_test.go` | Pure, table-driven comparisons. |
| Mark captures stale after the implementation changes | unit | `scn.uiverification.0e6d07325fcc.unit` | `internal/stele/ui_manifest_test.go` | The UI input digest before and after editing a temporary source. |
| Bound media metadata | unit | `scn.uiverification.40f66954c8fc.unit` | `internal/stele/ui_media_test.go` | Bounds, the allowlist, and header readers are pure and table-tested. |
| Show the intended UI scope at plan review | unit | `scn.uiverification.874ae9d7b5a9.unit` | `internal/stele/ui_show_test.go` | The `UiReviewV1` composer is pure; canonical JSON is compared. |
| Show current evidence at implementation review | unit | `scn.uiverification.d73c6a50648b.unit` | `internal/stele/ui_show_test.go` | Composing over fixture anchors, results, and evidence proves separation. |
| Keep terminal output useful without a UI | unit | `scn.uiverification.c03835575954.unit` | `internal/stele/ui_show_test.go` | Colorless human output is deterministic text. |
| Produce identical output without a UI plan | e2e | `scn.uiverification.e0d99391f32f.e2e` | `tests/cli.test.mts` | Only the installed new binary against the pinned `stele-published` release proves compatibility. |
| Keep linkage plan approvals valid when a UI plan is added | unit | `scn.uiverification.e848d1fec0eb.unit` | `internal/stele/ui_plan_test.go` | Approval states and plan bytes compared in process. |
| Install UI planning guidance | unit | `scn.uiverification.02baa6bd8b1e.unit` | `internal/stele/init_test.go` | The embedded template installed by `init` is read back. |
| Separate a failed execution from passing linkage (existing) | unit | `scn.verify.140b21cbc3f0.unit` | `internal/stele/verify_test.go` (existing) | The UI verdict must not alter this pure path. |
| Treat missing evidence as an incomplete overall verdict (existing) | unit | `scn.verify.a7ae8afade0a.unit` | `internal/stele/verify_test.go` (existing) | Folding in UI must preserve `incomplete`. |
| Report verdicts per target (from `verification-targets`) | unit | `scn.verify.05d59c6b97af.unit` | `internal/stele/targets_test.go` (existing) | The per-target `ui` verdict must keep target verdicts consistent. |
| Keep a visual mismatch apart from passing behavior | unit | `scn.verify.4394ef644471.unit` | `internal/stele/verify_ui_test.go` | Verdict folding and report assembly are pure. |
| Keep failing behavior failed despite matching captures | unit | `scn.verify.b20a6703b8c8.unit` | `internal/stele/verify_ui_test.go` | Pure verdict folding. |
| Treat an unavailable UI provider as incomplete | unit | `scn.verify.f13c27a61a95.unit` | `internal/stele/verify_ui_test.go` | Folding and per-scenario outcomes asserted in process. |
| Omit the UI verdict without a UI plan | unit | `scn.verify.d75b2b5656e1.unit` | `internal/stele/verify_ui_test.go` | An in-process golden; the release-comparison e2e covers the installed boundary. |

This change has no UI of its own, so it has no `ui-verification-plan.json`. The tooling that would author one (`stele ui ids`, `stele ui approve`) does not exist yet. Authoring UI plans is therefore implementation work in `tasks.md`, exercised through the synthetic fixtures above.

## Context

See `proposal.md` for motivation. Stele currently parses behavioral anchors with one regular expression, stores only canonical identities and evidence metadata on `Anchor`, exposes flat implementation locations in the link index, and renders those locations in LSP hover cards. Test execution already groups anchors by exact path and selector, so a named test carrying several evidence anchors executes once and contributes the same execution to every linked entry.

The new syntax must remain compatible with existing requirement IDs and with evidence IDs whose final numeric segment already means a same-level evidence ordinal. It must also remain safe for consumers that only understand the current optional index fields.

## Goals / Non-Goals

**Goals:**

- Parse optional implementation order and human-readable descriptions without changing canonical identities.
- Represent ordered flows deterministically while retaining every physical contributor.
- Preserve existing linkage, exact-test execution, target selection, and evidence aggregation semantics.
- Make the metadata available to CLI, index, and LSP consumers through additive optional fields.

**Non-Goals:**

- Define implementation steps in OpenSpec or make them verification identities.
- Require contiguous or unique step numbers.
- Use prose as evidence, approval, or a behavioral verdict input.
- Add provider, UI-renderer, or editor-client behavior; private review surfaces consume the open index later.
- Change how tests are selected or executed.

## Decisions

### 1. Parse canonical identity and trailing metadata separately

Replace the single behavioral-anchor match builder with a comment-line parser that first identifies `@implements` or `@verifies`, then parses the first whitespace-delimited token and treats the remaining trimmed text as the optional description. Parsing still runs only over comment text produced by the TypeScript lexer or Go comment groups.

For `@implements`, the token is a canonical requirement ID optionally followed by `.<step>`. A valid step is a positive base-10 integer without a leading zero. A numeric-looking or segmented suffix that is not valid produces an internal invalid-flow marker carrying the canonical requirement ID, offending token, and source. Invalid-flow anchors produce `ANCHOR_FLOW_INVALID` and are excluded from linkage, flow composition, navigation, and test grouping.

For `@verifies`, the existing full evidence-ID grammar remains authoritative. A suffix such as `.unit.2` stays part of `EvidenceID`; there is no test-flow step grammar. Text after the token is only a description.

Alternatives considered:

- **A larger regular expression:** compact, but makes the different meanings of numeric implementation steps and evidence ordinals difficult to review and diagnose.
- **A delimiter such as `step=2` or `— description`:** unambiguous, but noisier in source and unnecessary once the token and trailing prose are parsed separately.

### 2. Extend anchors and links with optional metadata

Add optional step and description values to `Anchor`, resolved `Link`, `IndexAnchor`, and index locations used for implementation and test anchors. Step uses a pointer so absence differs from zero; zero is never valid. Description is trimmed at its edges and otherwise preserved exactly. Empty optional fields use `omitempty`, leaving legacy JSON shapes unchanged.

Invalid-flow state remains internal and is never serialized as a resolved relationship. A shared validity helper prevents an invalid anchor from satisfying a requirement even though its canonical prefix is recognizable.

### 3. Add a derived implementation flow without replacing physical locations

`IndexRequirement` gains an optional `implementationFlow` object:

```json
{
  "steps": [
    {
      "step": 1,
      "contributors": [
        {"path": "src/cart.ts", "line": 18, "selector": "validateBasket", "description": "Validate basket"}
      ]
    }
  ],
  "unnumbered": [
    {"path": "src/checkout.ts", "line": 40, "selector": "checkout", "description": "Coordinates checkout"}
  ]
}
```

The field is omitted unless at least one implementation anchor has a step or description. Steps sort numerically. Contributors sort by path, line, selector, then description. Described unnumbered contributors follow the numbered steps. Exact duplicate contributors are collapsed inside this derived flow only; the existing `implementations` and raw `anchors` arrays keep their physical-location behavior. This resolves repeated comments in the review presentation without changing legacy index bytes.

Keeping the flat `implementations` array allows older clients to continue navigating without understanding flows. A replacement schema was rejected because it would force every editor and UI consumer to migrate at once.

### 4. Keep linkage and execution identity-based

All validation and execution matching continues to use canonical `Anchor.ID` and `Anchor.EvidenceID`. Step and description are excluded from linkage, target applicability, execution grouping, input selection, evidence outcome, and approval digests.

The existing `groupScenarioTests` key of path plus selector remains unchanged. Descriptions are carried into the index after grouping but do not become part of the execution key. Existing worst-outcome aggregation for several distinct tests attached to one evidence entry remains unchanged and receives explicit regression coverage.

### 5. Compose the flow once and reuse it in LSP

A pure flow composer in the index layer produces the deterministic groups. LSP requirement hovers render that structure as `Implementation flow`, then fall back to the existing flat implementation section when no flow exists. Anchor hovers read optional step and description from the indexed physical anchor. Definitions and references keep their existing location ordering and return every physical anchor once.

The private `stele-ui` renderer can consume `implementationFlow` through future `ReviewSnapshotV1` composition. This change does not place presentation code in open Stele or in `stele-design`.

### 6. Preserve compatibility with explicit regression fixtures

A fixture containing only legacy anchors is indexed before and after the parser/model change and must produce byte-identical JSON. New fields appear only for new syntax. TypeScript and Go scanner tests cover stacked anchors, declarations shared by several requirements, invalid suffixes, comments versus strings, and described evidence anchors.

Adopting numbered syntax requires a Stele version that supports this grammar. An older binary may recognize only the canonical prefix, so projects should update their pinned `stele-spec` before adding steps. Rollback means reverting the new comment metadata; no stored data migration is required.

## Risks / Trade-offs

- **[Risk] Evidence ordinals are mistaken for implementation steps.** → Parse `@implements` and `@verifies` tokens with separate grammars and cover `.unit.2` explicitly.
- **[Risk] Invalid numbered syntax accidentally satisfies linkage through its requirement prefix.** → Retain invalid parse records only for diagnostics and exclude them from every relationship helper.
- **[Risk] Additive index fields break strict third-party decoders.** → Keep the current flat fields, omit all new fields for legacy syntax, and document the additive contract.
- **[Risk] Long descriptions make hover cards noisy.** → Preserve authored text, group contributors under steps, and leave truncation or expansion to presentation clients.
- **[Risk] Duplicate comments change existing index output.** → Deduplicate only the new derived flow, never legacy physical arrays.

## Migration Plan

1. Add the parser/model fields and diagnostics while keeping old syntax valid.
2. Add deterministic flow composition and additive index fields.
3. Render the new fields in LSP hover cards without changing definitions or references.
4. Document the grammar and pin consumers to a supporting Stele release before adopting numbered anchors.
5. Roll back by removing the optional metadata fields and reverting numbered comments; canonical IDs and evidence files require no migration.

## Verification plan (approved in chat on 2026-09-21)

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
|---|---|---|---|---|
| `scn.execution.d8b2e2e62d1c` Run one test shared by several scenarios once | unit | `scn.execution.d8b2e2e62d1c.unit` | `internal/stele/runner_test.go`, beside exact selector grouping tests | A recording runner proves one execution and result fan-out without an external process. |
| `scn.execution.d87717cf8b1a` Require every test of one evidence entry to pass | unit | `scn.execution.d87717cf8b1a.unit` | `internal/stele/runner_test.go` and `internal/stele/verify_test.go` | Deterministic runner and aggregation fixtures prove both executions and the worst outcome. |
| `scn.execution.8d08205ef4d9` Ignore descriptions when grouping tests | unit | `scn.execution.8d08205ef4d9.unit` | `internal/stele/runner_test.go`, using index fixture helpers | One in-process fixture proves descriptions stay outside the execution key and remain indexed. |
| `scn.gosupport.ed75084ae8b6` Bind a Go implementation flow | unit | `scn.gosupport.ed75084ae8b6.unit` | `internal/stele/goanchors_test.go` | Go comment-group binding is pure over source fixtures. |
| `scn.gosupport.11e895ce1f18` Describe a Go evidence anchor | unit | `scn.gosupport.11e895ce1f18.unit` | `internal/stele/goanchors_test.go` | Direct scanner output proves the full evidence ID, description, and test selector. |
| `scn.implementationflow.33bebf21ad25` Read an ordered implementation flow | unit | `scn.implementationflow.33bebf21ad25.unit` | `internal/stele/anchors_test.go` | Parser assertions prove canonical IDs, numbered suffixes, and descriptions separately. |
| `scn.implementationflow.ab225370e27e` Keep compatible anchors | unit | `scn.implementationflow.ab225370e27e.unit` | `internal/stele/anchors_test.go` | A legacy fixture proves existing anchors remain metadata-free and unchanged. |
| `scn.implementationflow.c63091031885` Describe an unnumbered implementation and evidence | unit | `scn.implementationflow.c63091031885.unit` | `internal/stele/anchors_test.go` | Direct parsing proves prose does not enter either identity. |
| `scn.implementationflow.1f06b4fc2efd` Reject an ambiguous step suffix | unit | `scn.implementationflow.1f06b4fc2efd.unit` | `internal/stele/anchors_test.go` and `internal/stele/validate_test.go` | A shared invalid-suffix table proves diagnostics and exclusion from linkage. |
| `scn.implementationflow.00ecab045bb3` Combine several declarations in one step | unit | `scn.implementationflow.00ecab045bb3.unit` | `internal/stele/index_test.go` | Pure flow composition over shuffled anchors proves grouping and deterministic order. |
| `scn.implementationflow.eeffffa1db0a` Link one declaration to several requirements | unit | `scn.implementationflow.eeffffa1db0a.unit` | `internal/stele/index_test.go` | Direct index construction proves independent membership without collisions. |
| `scn.implementationflow.6a2ec64cc38c` Leave numbering advisory | unit | `scn.implementationflow.6a2ec64cc38c.unit` | `internal/stele/index_test.go` and `internal/stele/validate_test.go` | In-process flow and validation checks prove gaps and repeats display without failing. |
| `scn.implementationflow.85458f0dc457` Do not turn steps into specification identities | unit | `scn.implementationflow.85458f0dc457.unit` | `internal/stele/verify_test.go` | Direct linkage verification proves only the canonical requirement identity exists. |
| `scn.implementationflow.ac2124c8f667` Do not let narrative replace tests | unit | `scn.implementationflow.ac2124c8f667.unit` | `internal/stele/verify_test.go` | A temporary change proves missing executable evidence still fails. |
| `scn.languageserver.a73f2c02b07d` Review a requirement's code flow | unit | `scn.languageserver.a73f2c02b07d.unit` | `internal/stele/lsp_hover_test.go` | Hover rendering is pure over a fixture index and can assert the full ordered card. |
| `scn.languageserver.383f28b505fc` Hover one flow anchor | unit | `scn.languageserver.383f28b505fc.unit` | `internal/stele/lsp_hover_test.go` | An in-process request proves exact step and description content. |
| `scn.languageserver.1a2fca77157d` Navigate all contributors | unit | `scn.languageserver.1a2fca77157d.unit` | `internal/stele/lsp_definition_test.go` and `internal/stele/lsp_references_test.go` | Deterministic location builders prove every physical contributor appears once. |
| `scn.linkindex.7b14de8698a5` Index an ordered implementation flow | unit | `scn.linkindex.7b14de8698a5.unit` | `internal/stele/index_test.go` | Pure BuildIndex output proves numeric ordering, contributors, and descriptions. |
| `scn.linkindex.e48a98a1bfda` Keep a legacy index compatible | e2e | `scn.linkindex.e48a98a1bfda.e2e` | `tests/cli.test.mts`, beside `stele index` compatibility fixtures | The installed executable is the lowest level that proves the public JSON bytes across the release boundary. |
| `scn.linkindex.7f4908ce90b2` Describe a shared test once per evidence anchor | unit | `scn.linkindex.7f4908ce90b2.unit` | `internal/stele/index_test.go` | Direct index construction proves a shared selector retains both descriptions. |
| `scn.tsanchors.273bfac7ed26` Bind stacked flows to one declaration | unit | `scn.tsanchors.273bfac7ed26.unit` | `internal/stele/anchors_test.go` | TypeScript scanner output proves both anchors bind with independent metadata. |
| `scn.tsanchors.f39ae9632175` Ignore described anchor text in strings | unit | `scn.tsanchors.f39ae9632175.unit` | `internal/stele/anchors_test.go` | Lexer fixtures prove only comment text is parsed. |

Requirement implementation anchors are checked during implementation rather than planned as evidence. Suggested homes are `internal/stele/anchors.go` and `goanchors.go` for parsing, `types.go` for optional metadata, `index.go` for flow composition, and the existing LSP hover and navigation modules for presentation.

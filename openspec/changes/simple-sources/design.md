## Context

See proposal.md for the problem. The current state that shapes the approach:

- **rc.18 references are positional and closed.** `sources_refs.go` (`parseSourceValue`) reads a value as exactly a source name, a whitespace-free locator, and an optional relation from a closed set, or `none assumption`. More than three tokens is malformed, so free text cannot be written. `parseSourceLine` reports any `Source:` line outside a heading's metadata block as a `SOURCE_REF_MISPLACED` error and leaves it in the text.
- **Every reference is resolved.** `sources_verify.go` (`sourceChecker.check`) reports `SOURCE_UNKNOWN` as an error for an undeclared name and `SOURCE_UNRESOLVED` for any reference without a lock entry. `sources_config.go` requires an `adapter` for every source. The lock (`sources_lock.go`) is keyed by source and locator, and its format does not depend on how a reference is written.
- **Snapshots were shaped for resolved references.** `ReviewSourceRef` (`sources_snapshot.go`) has a required `relation`, a `locator`, and flat lock fields; `ProjectSourceCoverage` lists locators. The pinned renderer (rc.5) predates rc.18 and reads none of these fields; the snapshot fixtures with sources were added in rc.18.
- **`spec-sources` is merged but not archived.** Its requirements live in `openspec/changes/spec-sources`, not in `openspec/specs`. Like `stored-media` with `artifact-storage`, this change writes MODIFIED blocks that reuse those Verification-IDs, and must be archived after `spec-sources`. OpenSpec's strict validation passes and reports, as information, that archiving would refuse the deltas until then.
- **The CI cross-check reads only spec format v1.** "Verify archived behavior with the published Stele" runs public rc.6, so this change's delta specs use visible `Verification-ID:` lines.

## Goals / Non-Goals

**Goals:**

- Citing a source costs one line and no configuration: a source name and the words the author would use anyway.
- Resolution is opt-in per reference, through one optional, unambiguous last token.
- Projects that wrote rc.18 references or prose `Source:` lines keep passing their checks after the upgrade, and are told how to rewrite them.
- The lock, drift, Git sources, adapters, and the protocol keep working unchanged for references that ask for resolution.

**Non-Goals:**

- Changing the source adapter protocol, the MCP options contract, `stele sources record`, `refresh`, `accept`, or conformance.
- Resolving links. A link is shown, never fetched (see open question 1).
- Pinning a Git revision per reference (see open question 2).
- Converting prose `Source:` or `Refactor:` lines automatically. Stele warns and shows the rewritten line; a person or agent moves it.

## Decisions

### D1. The resolve part is recognized syntactically: a link, or a locator prefixed with its own source name

A value is `<source> <reference> [<resolve>]`. The last token is the resolve part only when the value has at least three tokens and the token starts with `http://` or `https://`, or with the reference's own source name and `:`. Everything between the name and the resolve part is the reference, joined by single spaces.

| Value | Reference | Resolve part |
|---|---|---|
| `notion ADM-CHG-01` | `ADM-CHG-01` | none |
| `notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01-3f2a9c` | `ADM-CHG-01` | link |
| `notion ADM-CHG-01 notion:3f2a9c` | `ADM-CHG-01` | locator `3f2a9c` |
| `legacy rent split legacy:app/models/rent.rb#L10-L42` | `rent split` | locator `app/models/rent.rb#L10-L42` |
| `refactor charge_type (schema/billing/charge-config.ts)` | `charge_type (schema/billing/charge-config.ts)` | none |
| `notion glossary "Charge type"` | `glossary "Charge type"` | none |
| `notion https://www.notion.so/acme/ADM-CHG-03` | the URL (two tokens) | none |
| `notion meeting note:pricing` | `meeting note:pricing` | none (`note` is not the source) |
| `linear ENG-412 notion:3f2a9c` | `ENG-412 notion:3f2a9c` | none (another source's prefix) |
| `none inferred from the legacy admin UI` | reason `inferred from the legacy admin UI` | never (`none` is never resolved) |
| `none see https://example.com/admin` | reason `see https://example.com/admin` | never |
| `notion ADM-CHG-01 https://` | | malformed: a link without a host |
| `legacy rent split legacy:` | | malformed: an empty locator |

- *Alternative: any `<scheme>:` or `<scheme>@` token, as the brief suggested.* Free text often ends in `word:word`, such as `note:pricing`, so references would silently gain a resolve part. Restricting the scheme to the schemes of configured adapters fixes that but makes the split depend on the configuration: adding an adapter would change the reference text of existing lines.
- *Alternative: an explicit delimiter, such as `<https://…>` or ` | `.* This is unambiguous, but it adds punctuation to learn, and in a version 1 file a `<…>` token can be swallowed as HTML by a Markdown renderer.
- *Alternative: `git@<sha>:<path>` for Git.* It reads like an SSH remote, and per-reference revisions change Git semantics (open question 2).

Using the source's own name as the prefix keeps the rule independent of configuration, makes accidental matches rare, and the stripped locator is exactly what rc.18 locked. A source with an adapter receives the same locator as before, the lock key is unchanged, and the protocol and MCP contract need no change. With exactly two tokens the second is always the reference, so a bare URL or `notion:3f2a9c` is never taken for a resolve part with an empty reference.

### D2. A link is shown, a locator is resolved

Only a locator of a source with an adapter is in use for the lock. A link is the reference's `url` whatever the source's configuration, and it is never locked and never drifts. A locator for a source without an adapter is a `SOURCE_NO_ADAPTER` warning, because the author asked for resolution that cannot happen.

- *Alternative: pass links to the source's adapter when it has one.* An `mcp` Notion source could then lock a page given by URL. It needs every adapter to accept URLs as locators and makes the same token mean two things depending on configuration (open question 1).

### D3. The registry is optional, and a source may be only a title

Attribution needs no registry. A registry with `{ "title": "…" }` gives a display name. An undeclared name in a project with a registry is a warning, because a registry signals intent and a typo should be visible, while the line still says where the information came from.

- *Alternative: keep `SOURCE_UNKNOWN` an error when a registry exists.* A project that registers one adapter source would have to register every attribution source too, which is the weight this change removes.

### D4. Relations are removed, with a deprecation window

The relation was the hardest part to write correctly and rarely carried information a reviewer did not get from the requirement text. A deliberate difference from a source belongs in the requirement, where it is approved. `Source: none` keeps the one relation that mattered, an explicit assumption, and may carry a free-text reason (`Source: none inferred from the legacy admin UI`) that snapshots show as the assumption's `note`. Every token after `none` belongs to the reason, so `none` never has a resolve part.

Until Stele 0.1.0, a trailing relation word and `none assumption` are read with a `SOURCE_REF_DEPRECATED` warning that shows the rewritten line. The relation word is removed before the resolve part is recognized, so `notion ADM-CHG-01 https://… dropped` still has its link. A two-token value is never shortened, so `notion contradicts` is the reference `contradicts`.

- *Alternative: reject relation words immediately.* rc.18 is a candidate that shipped hours earlier, but an error would repeat what PR #8 hit.
- *Alternative: keep the words as reference text.* Silent: `contradicts` would read as part of the cited name.

A change-level `dropped` reference no longer applies to nothing. During the window it is an ordinary change-level reference with a warning, and the dropped material is described in the proposal's prose.

### D5. A misplaced line warns and shows its rewrite

`SOURCE_REF_MISPLACED` becomes a warning. The line stays in the requirement's text, as it does today, so approval digests do not change when a project upgrades. The message shows the line as it should be written below the heading, prefixing `<source>` when the value does not start with a source name: `Source: <source> ADM-CHG-01, ADM-CHG-02, glossary "Charge type"`.

- *Alternative: read a misplaced line as a reference.* That would remove it from the text and change approval digests on upgrade, and the value often has no source name.

`Refactor:` lines are not source lines and stay text; the sources guide shows them rewritten as `Source: refactor charge_type (schema/billing/charge-config.ts)`.

### D6. The snapshot reference is reshaped without aliases

```json
{ "source": "legacy", "sourceTitle": "Legacy Rails app", "reference": "rent split",
  "resolve": "legacy:app/models/rent.rb#L10-L42", "url": "https://github.com/acme/legacy/blob/4f2a…/app/models/rent.rb#L10-L42",
  "resolved": { "title": "app/models/rent.rb:10-42", "version": "4f2a…", "digest": "sha256:…",
                "drift": { "status": "changed", "observedAt": "2026-10-03T07:00:00Z" } } }
```

An attribution-only reference is `{ "source": "notion", "reference": "ADM-CHG-01" }`, `none` with a reason is `{ "source": "none", "note": "inferred from the legacy admin UI" }`, a link adds `resolve` and `url`, and a locator without a lock entry has `"unresolved": true`. `sourceCoverage` lists references with their resolve parts and holders, per source name used or configured. `sourceEntries` in the review snapshot is the lock's own shape and does not change.

- *Alternative: keep `locator`, `relation`, and the flat fields as deprecated aliases.* No released renderer reads them: the pinned renderer predates rc.18. Aliases would put two shapes in every digest for a reader that does not exist.

Snapshot schema versions stay at 1, because every source field is still optional and absent in projects without references.

## Risks / Trade-offs

- **rc.18 resolved references become attribution.** `legacy app/models/rent.rb#L10-L42` is now a reference without a resolve part, and the next `stele sources resolve` prunes its lock entry. The changelog and the guide show the rewrite `legacy rent split legacy:app/models/rent.rb#L10-L42`, which keeps the same lock key. Open question 3 asks whether verification should also warn while the old entry exists.
- **A reference that ends in `<source>:…` gains a resolve part.** For `notion see notion:pricing`, `pricing` becomes a locator. This is rare, it is what the author most likely meant, and `SOURCE_NO_ADAPTER` makes it visible when nothing can resolve it.
- **Warnings instead of errors.** Unknown names and misplaced lines no longer fail checks. A project that wants a gate keeps `requireSources: error` for missing references; a stricter gate for these warnings is not part of this change.
- **The deprecation window ends at 0.1.0.** After that, relation words are reference text. The warning names the version.
- **Requirements of an unarchived change are modified.** `spec-sources` keeps its own delta specs and approvals. Its tests are re-anchored to the modified behavior under the same IDs, as `stored-media` did for `artifact-storage`. Archiving in the wrong order fails loudly in OpenSpec.

## Migration Plan

1. Upgrade: rc.18 lines keep passing, with `SOURCE_REF_DEPRECATED` and `SOURCE_REF_MISPLACED` warnings that show each rewrite.
2. Move prose `Source:` lines below their headings with a source name, and rewrite `Refactor:` lines as `Source: refactor …`.
3. Add `<source>:<locator>` to references that should stay resolved, then run `stele sources resolve`.
4. Remove `sources` entries that existed only to satisfy rc.18, or keep them as `{ "title": … }`.

## Verification strategy notes

Only where they explain the design. The tokenizer, the deprecations, and the misplaced hint are pure functions over spec strings, so table-driven unit tests prove every edge case of D1. Git resolution keeps its real-repository integration tests, because the risk is the stripped locator reaching Git unchanged. The archive-to-project path keeps its end-to-end test with the built executable, because the reshaped reference must survive `stele archive` and the bundled OpenSpec.

## Resolved Questions

Answered by Jens on 2026-10-01:

1. A link stays a link: it is never passed to an adapter, locked, or checked for drift, even on a source with an adapter.
2. Git references do not pin their own revision; the configured revision stays the only pin.
3. A changelog note is enough for rc.18 two-token references that lose resolution; verification adds no extra warning.
4. Stele 0.1.0 ends the deprecation window for relation words and `none assumption`.
5. `none` may carry an optional free-text reason, shown as the assumption's `note`. With any tokens after `none` there is no resolve part: `none` is never resolvable.

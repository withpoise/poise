## Context

See `proposal.md` for motivation. RC.7 established `ReviewSnapshotV1` as an additive schema-version-1 contract and published canonical plan and implementation fixtures. The first independent renderer proved that the phase, states, evidence, and actions are sufficient, but it also exposed four data gaps that currently force clients to parse Markdown or inspect Git.

The open Stele repository remains responsible only for deterministic data and actions. Presentation, Markdown rendering, and visual verification remain in `stele-ui`.

## Goals / Non-Goals

**Goals:**

- Add the four enrichments without removing or changing the meaning of an RC.7 field.
- Keep every new collection deterministic, digest-bound, and safe to consume without repository access.
- Make the canonical fixtures the compatibility boundary for downstream clients.

**Non-Goals:**

- Renderer source, renderer embedding, browser hosting, or a `ui://` resource.
- Authored summaries, semantic inference, GitHub metadata, or remote repository access.
- A general Markdown engine or support for resource-loading Markdown constructs.

## Decisions

### 1. Keep `ReviewSnapshotV1` additive

The schema version remains 1. New fields use `omitempty` where the required repository context is unavailable, while existing RC.7 fields and shapes remain intact. Canonical fixture tests prove older content is still represented and downstream readers may ignore the additions.

**Alternative considered:** publish `ReviewSnapshotV2`. Rejected because the changes only add information; a version-1 reader does not misread an existing field.

### 2. Define changed files as the branch diff plus the saved worktree

For a change-scoped implementation review, Stele resolves the default branch from the local repository, finds its merge base with `HEAD`, and compares that base with the saved worktree. The result includes committed, staged, and unstaged tracked changes; untracked files are added separately. Paths are repository-relative, statuses are `added`, `modified`, or `removed`, renames are represented as a removal plus an addition, and results sort by path.

If `HEAD`, a default branch, or their merge base cannot be resolved, the field is omitted. Stele does not contact a remote or guess a base. Focused views retain the enclosing list because it describes the reviewed change, not only the selected requirement.

**Alternative considered:** diff only against `HEAD`. Rejected because committed feature work would disappear. **Alternative considered:** require a new configured base. Deferred because local default-branch resolution covers the ordinary workflow without expanding configuration.

### 3. Add structured plan requirements without removing the flat scenario list

`ReviewPlan` gains a deterministic requirement collection built from the same parsed delta specifications already used by the link index. Each requirement nests structured scenarios and explicit artifact links. The existing flat plan-scenario collection remains for RC.7 compatibility and evidence-plan lookup; both are derived from the same parsed objects and tested for agreement.

### 4. Link artifacts only through exact Verification IDs

The composer scans the saved `design.md` and `tasks.md` belonging to the change for exact requirement-ID tokens. Each occurrence becomes a link with `kind`, repository-relative `path`, and one-based `line`. Results sort by kind, path, and line and are deduplicated. No natural-language or title matching is attempted.

**Alternative considered:** infer links from headings or prose. Rejected because it would make traceability heuristic and allow false links.

### 5. Version the restricted Markdown vocabulary

`ReviewPlan` declares restricted Markdown version 1. Documentation defines its block and inline constructs. The snapshot keeps artifact source text unchanged; rendering and literal fallback stay client responsibilities. This gives clients a compatibility gate without putting a parser or presentation code in open Stele.

### 6. Regenerate every canonical fixture

The fixture generator composes all four snapshots from committed fixture projects after enriching those projects with changed-file, structured-plan, link, and unsupported-Markdown cases. Byte-stability and package inspection remain required.

## Risks / Trade-offs

- **[A local clone has no resolvable default branch]** → Omit changed files explicitly; never return a partial or guessed list.
- **[Default-branch refs can move]** → The resulting list enters the snapshot digest, so an existing review becomes stale rather than silently authorizing the new state.
- **[The same ID appears several times in an artifact]** → Preserve each distinct location; clients may show all traceable references.
- **[Structured and textual specifications could drift]** → Derive both from the same saved files and assert agreement in unit and fixture tests.
- **[Clients implement Markdown differently]** → Publish one numbered vocabulary and test representative included and excluded constructs; presentation conformance remains in `stele-ui`.

## Migration Plan

1. Add the new contract types and deterministic repository/artifact readers.
2. Enrich plan and implementation composition and include the additions in snapshot digests.
3. Regenerate fixtures and update public documentation.
4. Release as `stele-spec@0.1.0-rc.8`; consumers may adopt fields incrementally while continuing to accept RC.7 snapshots.

Rollback removes only the additive fields and restores the RC.7 fixtures; existing readers and stored review records remain valid.

## Verification Plan

Approved by the maintainer in chat on 2026-09-24.

| Scenario | Level | Evidence ID | Advisory placement | Why this is the lowest convincing level |
|---|---|---|---|---|
| Review a scenario with its evidence | unit | `scn.reviewservice.7011d5e54483.unit` | `internal/stele/review_test.go` | Snapshot composition is deterministic in-process joining; a rich fixture directly proves every field without a host. |
| Review an entire change | unit | `scn.reviewservice.cea247479790.unit` | `internal/stele/review_test.go` | Change aggregation and state separation are pure review-model rules. |
| Preserve an ordered implementation flow | unit | `scn.reviewservice.b4ecec656e30.unit` | `internal/stele/review_test.go` | A multi-file fixture directly proves preservation of ordered index data. |
| Keep snapshot output deterministic | unit | `scn.reviewservice.486326f92e9b.unit` | `internal/stele/review_test.go` | Repeated in-process composition proves canonical bytes and digest stability. |
| Carry only repository provenance | unit | `scn.reviewservice.7d8d325fce31.unit` | `internal/stele/review_test.go` | Injected repository state proves no hosted context is invented. |
| Compare sources separately from execution | unit | `scn.reviewservice.e32a76a85bf4.unit` | `internal/stele/review_test.go` | Stored evidence and changed fixture source directly prove the states remain separate. |
| Review a change plan as one bundle | unit | `scn.reviewservice.3e95ea8226fb.unit` | `internal/stele/review_plan_test.go` | Per-artifact mutations directly prove content, order, and digest. |
| Keep suggestions distinct from plan approval | unit | `scn.reviewservice.e3029424031e.unit` | `internal/stele/review_record_test.go` | Recording a plan decision and checking unchanged plan bytes needs no transport. |
| Name the files a change touched | integration | `scn.reviewservice.a5654c5ec0aa.integration` | `internal/stele/review_git_test.go` | The contract depends on real Git merge-base, tracked, removed, and untracked-file behavior; a real temporary repository is the lowest convincing boundary. |
| Link a requirement to its design and its tasks | unit | `scn.reviewservice.e983c5d83728.unit` | `internal/stele/review_links_test.go` | Exact-ID scanning, source locations, sorting, and no-inference behavior are deterministic file-composition rules with injected fixtures. |
| Carry plan requirements as structured data | unit | `scn.reviewservice.c645058146f8.unit` | `internal/stele/review_plan_test.go` | The plan composer already parses saved delta specifications in process; a multi-requirement fixture directly proves structure and agreement with artifact text. |
| Render only the restricted Markdown subset | unit | `scn.reviewservice.d2bce4e8106a.unit` | `internal/stele/review_plan_test.go` | The observable core contract is the versioned vocabulary and unchanged source text; rendering itself belongs to downstream UI verification. |

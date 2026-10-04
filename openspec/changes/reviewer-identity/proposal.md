## Why

A decision should say who made it and how, in words a reviewer would use. Today the record says how in five ways (`cli`, `agent-confirmed`, `mcp-ui`, `local-review`, `remote-review`), and the difference between the last three is about which program drew the screen, not about anything a person or a policy cares about. Who is recorded as one name string, plus a Tailscale `login` on one of the values, although a Tailscale identity says which person is browsing, not who the person is, and the name and email are what Git itself identifies a person by. Stele Cloud, a second review UI, needs to record a decision for a person who may have no Git account, through core, and cannot today: it can only run `stele approve --by NAME`, which records `cli` and is refused by a project that sets `"approval": { "agents": false }`, because a non-interactive command line could be an agent.

Jens asked for it simpler: a person's identity as Git does it, exactly three human-facing ways to decide, and no concept of a host in the record.

## What Changes

- **Who.** Every recorded decision names the person: `reviewer` (the name, as today) and, where known, `email`, and nothing else: there is no `login`. At a terminal or in the local browser review the identity is the Git identity, `user.name` and `user.email`; through the remote browser origin it is the person `review.remote.people` maps the browser's Tailscale identity to, a name and optionally an email, and the Tailscale identity is never recorded; through Stele Cloud it is the signed-in person's Cloud account, their username as `reviewer` and their email. A person who decides in the terminal, the browser, or Stele Cloud is the same `reviewer` string, differing at most in what else is known.
- **How: exactly three values.** `ui` (the person decided in any review UI: the browser review of `stele open`, local or through Tailscale, the in-chat MCP review UI, or a service such as Stele Cloud passing the person's decision to core), `cli` (a person at a terminal or its flags), and `agent-confirmed` (an agent recorded a confirmation a human gave in conversation). New decisions record only these. The list lives in one place so a later change (the planned `approval-policy` change adds `policy`) can add a value.
- **Earlier records read as `ui`.** `local-review`, `remote-review`, and `mcp-ui` are read as `ui` everywhere a `via` is shown or decided on. Files are never rewritten; a decision's ID still covers what was stored.
- **Human-only projects** (`approval.agents: false`) accept `ui` and `cli` decisions and keep refusing `agent-confirmed`. The MCP approval tool stays refused there, as today, because a call to a tool does not show that a person made it.
- **A service records a `ui` decision with `stele decide`.** It takes a small statement of the decision (change, the digest the person saw, the person's name and optionally email, the entries to approve, reject, or skip, the date, and the service's reference for its own request) and records one plan decision `via: ui` through the same decision service as every other surface. No terminal, no network, deterministic; a repeated request reference records nothing.
- **An optional proof, not a new kind of decision.** The statement may carry a proof: an ed25519 signature by a key the project pins in `stele.config.json` (`decisionKeys`). The proof is attached to the `ui` record and shown in the audit. A project that sets `approval.agents: false` requires it for `stele decide`, so an agent with core in its checkout cannot record a decision as a person. A proof that is present but wrong is always refused. Nothing about it appears to the reviewer.
- Documentation (`docs/reference/cli.md`, the provenance and human-only paragraphs, `docs/reference/events.md`), and `CHANGELOG.md`.

## Non-goals

- A `host` concept, or separate values for local, remote, and service. The record has no host.
- Deciding who may approve. Whether a person has the right to approve is the surface's own rule (Stele Cloud's `approver` grant).
- `policy` decisions (`approval-policy`), and rewriting any historical record.
- The `via` of agent requests and advisory requesters, which describe a request's origin, not a decision.
- Review records, UI mapping approvals, and archive through `stele decide`. They record who and how in the new vocabulary, but only plan decisions arrive through the service for now.
- Key discovery, certificates, or a key service. Keys are pinned in the repository.

## Capabilities

### New Capabilities

- `reviewer-identity`: who and how a decision records, the three `via` values and the reading of earlier ones, the human-only rule for them, `stele decide` and its optional proof, the pinned keys, and how decisions are shown.

### Modified Capabilities

None. The provenance list (`verification-strategy`), the human-only policy (`approval-at-scale`), and the event actor (`agent-events`) are unarchived additions of active changes, so this change adds its own requirements and says in its design which sentences it supersedes. The new key is a top-level `decisionKeys` because the human-only requirement makes any other key under `approval` a configuration error.

## Impact

- **Go core (`internal/stele`):** one provenance table and a reader that maps earlier values to `ui` (used by plan validation, verification, the audit, review records, archive records, events, and the review snapshot), the person's `email` on decisions (and no `login`), the `review.remote.people` lookup returning a name and optionally an email, the browser and MCP surfaces recording `ui`, a `decisionKeys` configuration key, and a new `decide_cli.go` with the statement and proof check (`crypto/ed25519`). Standard library only.
- **Review snapshot:** approval records present `ui` for earlier values, and the digest covers what the snapshot presents, so a review digest shown for a plan with earlier `local-review` or `mcp-ui` approvals changes once at the upgrade; fixtures are regenerated.
- **Approval log:** a log holding a decision with the new optional fields (`email`, `requestRef`, `proof`) has `schemaVersion` `3`, so an older Stele refuses it instead of rewriting it without them.
- **Consumers:** Stele Cloud's `github-app` change (its open question 4) runs `stele decide`; the `stele-ui` renderer shows three values.

## Depends on

- agent-events
- approval-at-scale

## Sources

- Source: conversation 2026-10-03 overnight planning brief from Jens Van Steen — the reviewer is the person, tied to their Git identity where they have one, whatever the device or host; human-only projects accept a human decision and refuse agents; core is offline-first and the service never decides verdicts.
- Source: conversation 2026-10-04 review of the first plan from Jens Van Steen — simpler: record who (the person's identity as Git has it) and how, with exactly three human-facing values `ui`, `cli`, and `agent-confirmed`; no hosted or local distinction and no host in the record; earlier `local-review` and `mcp-ui` read as `ui`; Stele Cloud still records a `ui` decision for a person without a Git account; any signature is an optional proof on a `ui` record with the service's key pinned in configuration; leave room for `via: policy`.
- Source: stele-cloud openspec/changes/github-app design.md decision 8, risks, and open question 4 — approvals through the service are recorded `via: cli` and refused by `approval.agents: false`.

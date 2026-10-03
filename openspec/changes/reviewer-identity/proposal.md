## Why

Stele records who decided and how: `cli`, `agent-confirmed`, `mcp-ui`, `local-review`, `remote-review`. The reviewer is meant to be the person, tied to their Git identity where they have one, whatever device or host they used. Two hosts now exist or are coming that act for a person without being a terminal: the browser review of `stele open`, which core runs itself and already records as `local-review` and `remote-review`, and Stele Cloud, an outside service where a signed-in person decides in a hosted workspace. The service can only run `stele approve --all --expect-digest D --by NAME`, which records `via: cli`, claims no more than a command line, and is refused by a project that sets `"approval": { "agents": false }` because a non-interactive command line could be an agent. The project is right to refuse that, and the person is right to be accepted: core has no way to tell the two apart, because nothing in the command says a host vouches for a human.

Core is offline-first and the service never decides verdicts, so the vouching has to be something a host can pass to core and core can check without the network, deterministically, and leave in the record for audit.

## What Changes

- **Trusted hosts are pinned in the project.** A new top-level `decisionHosts` key of `stele.config.json` names each host and the ed25519 public keys that host signs with. The project owner pins a host in a reviewed commit, as they set `approval.agents`; a project that pins none accepts no hosted decision.
- **A host passes a signed decision statement.** `stele decide --change ID --statement FILE` reads a statement (the host's name and key, the person's name as the host knows it and the host's own reference for the person and for this request, the review digest the person saw, the plan entries to approve, reject, or skip, an optional note and start intent, the time) with its signature. Core checks the signature against the pinned key, offline, and records one plan decision through the same decision service as every other surface, bound to the digest the person saw.
- **A new provenance, `hosted`.** The decision, and each approval it writes, records `via: hosted`, the reviewer name as given, and a `host` object (host name, key ID, the host's reference for the person and for the request, the time, and the signature). The signed statement is recoverable from the record, so anyone can check it again.
- **The human-only policy accepts `hosted` and still refuses agents.** With `approval.agents: false`, `stele decide` works and `agent-confirmed`, `mcp-ui`, and a non-interactive command line stay refused. An agent cannot make a statement, because it does not hold the host's private key. Verification re-checks each current `hosted` approval against the pinned keys, so a hand-edited `via: hosted` or a key that was removed counts as unapproved.
- **Rejections and skips work the same way**, since a statement names its entries by outcome. Other decision kinds (implementation review records, UI mapping approvals, archive) are refused as unsupported by `stele decide` for now; the statement has a `kind` so they can follow without a new format.
- **The record shows how.** `stele approvals` lists `hosted` decisions with their host and the person's reference; event actors gain the host name. The same person is the same `reviewer` string whatever host recorded them, and `via` plus `host` say how.
- **Replays are harmless.** A statement is bound to its digest and carries the host's request reference; applying a statement whose reference the log already holds records nothing and says so.
- Documentation: `docs/reference/cli.md` (`stele decide`, `decisionHosts`, the statement format with a signed example), `docs/reference/events.md` (actor host), the human-only policy paragraphs, and `CHANGELOG.md`.

## Non-goals

- Deciding who may approve. Whether a person has the right to approve is the host's own rule (Stele Cloud's `approver` grant); core records that a pinned host vouched for them and never checks the grant.
- Network key discovery, certificates, or a key service. Keys are pinned in the repository.
- Changing `local-review` and `remote-review`. Core is itself the host there; the Tailscale login mapping stays.
- Making an agent's decision count as a human's in any way, or any new path that lets an agent approve.
- `via: service` for implementation review records, UI mapping approvals, and archive, and the service-side work (Stele Cloud's key custody and its use of `stele decide`). Both are follow-ups.

## Capabilities

### New Capabilities

- `reviewer-identity`: pinned decision hosts, the signed decision statement and `stele decide`, the `hosted` provenance and its record, acceptance under the human-only policy and the re-check at verification, refusals, replay behavior, and how decisions are shown.

### Modified Capabilities

None. The human-only policy (`approval-at-scale`, `plan-approval`), the provenance list (`verification-strategy`), and the event actor (`agent-events`) are unarchived additions of active changes, so this change adds its own requirements and says in its design which of their sentences it extends, as `agent-events` did for the approval route. The new key is a separate top-level `decisionHosts` rather than a key under `approval`, because the human-only requirement makes any other key under `approval` a configuration error.

## Impact

- **Go core (`internal/stele`):** a `decisionHosts` configuration key (`types.go`, strict decoding like `agents` and `github`), a new `hosted_decision.go` (statement and envelope, canonical form, ed25519 check), `decide_cli.go` (`stele decide` and its routing and help), `hosted` in the provenance lists (`approve.go`, `plan.go`), `host` in `PlanDecision` and the decided approvals, the verification re-check of `hosted` approvals (`approval_policy.go` and the plan diagnostics), `host` in `EventActor`, and the approvals audit. Standard library only (`crypto/ed25519`).
- **Approval log:** a log that holds a `hosted` decision has `schemaVersion` `3`, so a Stele that does not know the field refuses it instead of rewriting it without it, as for UI mapping decisions.
- **Fixtures:** committed signing test vectors (a fixed seed, the canonical statement bytes, the expected signature), derived and verified by us.
- **Docs:** as above. **Consumers:** the Stele Cloud `github-app` change (`reviewer-identity` is its open question 4) runs `stele decide` with a statement it signs; the `stele-ui` renderer needs nothing.

## Depends on

- agent-events
- approval-at-scale

## Sources

- Source: conversation 2026-10-03 overnight planning brief from Jens Van Steen — the reviewer is the person, tied to their Git identity where they have one, whatever the device or host; a trusted host records the human's identity and how it was given (for example `via: hosted` with the host named), distinct from agent-confirmed and CLI; a human-only project accepts a hosted human decision and still refuses agents; core is offline-first and the service never decides verdicts.
- Source: stele-cloud openspec/changes/github-app design.md decision 8, risks, and open question 4 — approvals through the service are recorded `via: cli` and refused by `approval.agents: false`; rejections, review records, UI mappings, and archive need a non-interactive decision with a structured identity.
- Source: stele-cloud docs/architecture.md, reviewer identity — "a service decision is a human's, made in a signed-in browser session", `{name, email?, github?, service}`.

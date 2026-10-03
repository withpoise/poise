## Context

See proposal.md for the reason. What exists on `feat/agent-events`:

- One decision service, `ApprovePlanEntries` (`internal/stele/approve.go`), serves the command line, MCP, and the browser hosts. It composes the review again under the project mutation lock, refuses a stale digest, writes a `PlanDecision` to `approval-log.json` (the decision's `id` is the digest of the rest of its content, so an edit marks it `altered`) and then each approval, and records events through `recordPlanEvents`.
- Provenance is a closed list in four places: `planApprovalVias` (`approve.go`), `approvalVias` (`plan.go`, used by plan validation), `uiApprovalVias`, and the event actor (`events.go`). `agentDecisionVias` (`requests.go`) lists the agent provenances (`agent-confirmed`, `mcp-ui`, empty) that a claimed request refuses.
- The human-only policy (`approval-at-scale`) refuses `--confirmed-in-chat`, a non-interactive `stele approve`, `stele ui approve`, and the MCP tool, and verification reports `PLAN_APPROVAL_NOT_ALLOWED` for current approvals with `via: agent-confirmed`. It makes any other key under `approval` a configuration error. The browser host records `local-review`, or `remote-review` with a tailnet `login` for a request that Tailscale Serve identified; the project's `review.remote.people` maps that login to the reviewer's name.
- Verification does not read the approval log: an approval is current while its digest matches.
- Stele Cloud (`github-app`) runs `stele approve --all --expect-digest D --by NAME` in a sandbox and so records `via: cli`. It owns the question of who may approve (its `approver` grant) and has no private key material in core.

## Goals / Non-Goals

**Goals:** a person is one `reviewer` whatever surface recorded them; how it was given is a separate, auditable field; a host's claim to act for a human is checkable offline and cannot be made by an agent that lacks the host's key; no new way for an agent to approve.

**Non-Goals:** see proposal.md. In particular core never learns the host's sign-in or grants, and never contacts a host.

## Decisions

### 1. The proof is a signature, checked against a key the project pins

A host proves it acts for a person by signing the statement of that decision with an ed25519 key. The project pins the host's public key in `stele.config.json`, in a reviewed commit. Core verifies with `crypto/ed25519` from the standard library: offline, deterministic, no clock, no network.

Trust statement, to be written into the reference: pinning a host's key is the project owner's decision that this host may speak for the people who sign in to it, as setting `approval.agents` is their decision about agents. Core cannot know whether the host authenticated the person well; it records who vouched, so the vouching is auditable and revocable.

- Alternative: an explicit flag, `--hosted-by NAME`, with the host names allowed in configuration and nothing signed. Smaller (no keys, no canonical form), still offline and recorded. Rejected as the recommendation: the human-only policy exists to stop an agent in the checkout from approving, and an agent can pass the same flag as the service can. The flag proves nothing the agent cannot say; only a secret the agent does not hold does. This is open question 1.
- Alternative: an HMAC with a shared secret in the repository or environment. The secret would sit where the agent runs. Rejected for the same reason; a public key in the repository is safe to commit.
- Alternative: asking the host at decision time (a callback or a token introspection). Not offline, not deterministic. Rejected.

### 2. One statement format, one command, plan decisions first

`stele decide` takes an envelope `{ "statement", "signature" }`. The statement names the host, the key, the host's references for the person and the request, the reviewer name, the time, the change, the digest the person saw, and the entries by outcome (or `all`), with an optional note and start intent, and has a `kind` (`plan` only for now). The signature covers the RFC 8785 canonical form of the statement, recomputed by core from the parsed statement, so a transport that reorders keys or reflows whitespace does not matter, and a host in any language can use a JCS library. The statement has only strings, booleans, string lists, and one small integer, where the canonical form is unambiguous.

The statement carries the person's digest, so a captured envelope cannot be applied to a different state of the plan, and the host's `ref` makes a second application a no-op that says so (the request is already recorded), which is what a service that crashes after the commit but before it records the outcome needs.

`kind` exists so implementation review records, UI mapping approvals, and archive can use the same envelope later without a new format. They are refused by name now, because each writes a different record (`artifacts/review.json`, `ui-inventories`, `archived-by.json`) and deserves its own change and tests. The Stele Cloud design lists them as later work.

- Alternative: new flags on `stele approve` (`--hosted-by`, `--attestation FILE`). Reuses the entry selection flags but mixes interactive-terminal rules with a path that must never need a terminal, and would let a statement and a flag disagree. A separate command whose only input is the signed statement has no such combinations.
- Alternative: an HTTP-style route on the browser host (`api/approve` with a signature). Needs a listening host; the service runs core as a command in a sandbox.

### 3. The record keeps the signed statement

The decision gains `host: { name, keyId, statement, signature }`, where `statement` is the statement as signed. The decision `id` covers it, so editing any part marks the decision `altered`. The approvals written with it carry `via: hosted` and the reviewer as `approver`, and name the decision as every approval does. Keeping the statement makes the record self-verifying: anyone with the repository can check it again against the pinned key, with no host involved. A log that holds a hosted decision is written with `schemaVersion` 3, following the precedent of `approvalLogUIVersion`, so an older Stele refuses it instead of rewriting it without the field. An older Stele also reports `via: hosted` as `PLAN_EVIDENCE_INVALID`, so projects bump their pinned core before a host is pinned, which the reference says.

The recorded date is the UTC date of the statement's `issuedAt`, so the same statement gives the same bytes on every machine. Core does not check freshness: an old statement is bound to a digest that has since moved on, so it is refused as stale, and a statement that is still current is as valid as it was.

### 4. Verification re-checks hosted approvals

Because `via: hosted` is only worth something if an agent cannot write it into a plan file by hand, verification checks each current `hosted` approval: it finds the approval's decision in the log beside the plan (by the decision ID the approval already names), recomputes the decision's content ID, verifies the statement's signature against the pinned keys (retired keys still count for history), and checks that the statement's digest, reviewer, and outcome agree with the decision. Otherwise the entry is `PLAN_APPROVAL_NOT_ALLOWED` and unapproved, as for an `agent-confirmed` approval in a human-only project. This reads the log for hosted approvals only, so every other verification stays as fast and as unchanged as now; ed25519 checks are microseconds. The check applies in every project, not only human-only ones, because the provenance claims something a signature must back.

Key rotation: a key can be marked `retired`, which refuses new statements and keeps its decisions valid; removing a key makes its decisions report `PLAN_APPROVAL_NOT_ALLOWED`, which is the way to revoke a compromised key and re-approve (open question 2).

### 5. Human-only policy and claimed requests

The policy is unchanged for everything but hosted decisions: `hosted` is in neither the refused provenances of the policy nor `agentDecisionVias`, so a hosted decision is accepted in a human-only project and while a request of the change is claimed. The justification in both places is the same: the decision is a person's, vouched for by a host the project pinned, and no agent can produce it. `approval.agents: true` or absent is unchanged except that `hosted` is accepted too (with its signature check).

### 6. Same person, different hosts

`reviewer` is whatever the statement's `reviewer` says; the host is expected to send the person's Git name where it has one (the Stele Cloud design links a GitHub login and otherwise sends a display name, possibly with a verified email, both single lines). Core records the string after the existing reviewer validation, so a person approving locally (`local-review`, name from `git config user.name`), through Tailscale (`review.remote.people`), and through a hosted host shows as one reviewer, differing only in `via`, `login`, and `host`. Making the strings agree is the host's and the project's mapping, not core's; the audit shows any disagreement plainly. The browser hosts stay as they are: core is itself the host there and needs no signature.

### 7. Configuration key

`decisionHosts` is top-level, strictly decoded like `agents` and `github`, because the human-only requirement of `approval-at-scale` makes any other key under `approval` a configuration error and this change does not modify an unarchived requirement. If Jens prefers `approval.hosts`, the requirement would be modified once `approval-at-scale` is archived (open question 4).

### 8. Anchor placement

Each requirement is implemented by its own entry function (config parsing, the statement check and recording in `decide_cli.go`/`hosted_decision.go`, the refusals in the same, the verification re-check in `approval_policy.go`, and the audit and event rendering), so no declaration needs more than six stacked anchors.

## Risks / Trade-offs

- [A host key leaks: whoever holds it can forge any pinned host's decisions] → The trust is explicit and reviewed in git; removing the key revokes its decisions, and the audit lists every hosted decision with its host and request. Key custody is the host's job (Stele Cloud keeps it as a secret outside the sandbox).
- [A malicious or compromised host approves for people who did not decide] → Same trust boundary as pinning it; the `person` and `ref` fields let the host's own audit log be matched to the record.
- [A mistyped host name, key, or an unsorted statement makes valid statements fail] → The configuration error names the host and field; the signed test vector in the fixtures lets a host check its canonical form and signature before use.
- [Verification now reads the log for hosted approvals] → Bounded to those approvals; a missing or unreadable log makes them unapproved with a clear code, never a crash.
- [Older core refuses newer logs] → Intentional (decision 3); documented.
- [Reviewer strings differ between hosts] → Decision 6; shown in the audit.

## Migration Plan

Additive. No project changes behavior until it pins a host. A project that wants a hosted decision pins the host's public key in a reviewed commit and moves its pinned core to a release that contains this change (an older core refuses the log version and the provenance). Rollback: remove the `decisionHosts` key and revert; hosted approvals then report `PLAN_APPROVAL_NOT_ALLOWED` until re-approved, which is the safe direction. The Stele Cloud `github-app` change then replaces its `stele approve --by` call for the pull request flow with `stele decide` and drops its refusal text for `approval.agents: false`.

## Open Questions (for Jens)

1. **Signed statement, or an explicit flag only?** This plan signs (decision 1), because a flag that an agent can pass defeats the human-only policy. The flag is much smaller and would be recorded the same way. Recommended: signed. If you prefer the flag, requirements 2 to 4 shrink to an allowlist of host names and the re-check in decision 4 disappears, but a human-only project would then be trusting an assertion any process in the checkout can make.
2. **Rotation and revocation.** Recommended: `retired` keys keep history valid and refuse new statements; removing a key invalidates its decisions (decision 4). The alternative, never re-checking history, is simpler but leaves a leaked key's past forgeries valid.
3. **How much of the decision surface now?** Recommended: plan decisions only (approve, reject, skip), with `kind` reserved. Implementation review records, UI mapping approvals, and archive through a host each write a different file and are separate changes. Say if you want one included.
4. **`decisionHosts` or `approval.hosts`?** Recommended: top-level `decisionHosts` now (decision 7).
5. **Must a project that does not set `approval.agents: false` also pin a host before it accepts `hosted`?** Recommended: yes, always (decision 4), so `via: hosted` always means a verified host and never an unchecked claim.
6. **Which name does the host send as `reviewer`?** Core records it as given. Recommended rule for the Stele Cloud side: the person's GitHub login or Git name when linked, otherwise the display name, never both forms for the same person; core could later add an optional `email` to the statement if you want the Git email recorded structurally rather than inside the name.

## Verification plan

Proposed, awaiting approval.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Reject an invalid host configuration | unit | `scn.revieweridentity.f5fd77aea21e.unit` | `internal/stele/hosted_decision_test.go`, beside the other configuration parsing tests | Strict decoding of `decisionHosts` is a pure function of configuration bytes; table cases (bad name, bad key length, duplicate ID, unknown field) check the message names the host and field. |
| Keep projects without hosts unchanged | unit | `scn.revieweridentity.fa415962d793.unit` | `internal/stele/hosted_decision_test.go` | Without the key no code path changes; a temporary project with a plan shows `stele decide` refusing every statement and the plan and log bytes untouched, while the existing suite proves the other commands unchanged. |
| Record a hosted approval | unit | `scn.revieweridentity.3c493bd190db.unit` | `internal/stele/hosted_decision_test.go` | The decision service, log writing, and event recording run in process over a temporary repository and a fixed test key; the test reads the written log, plan, and printed digest and checks they are byte-stable. |
| Record a hosted approval | e2e | `scn.revieweridentity.3c493bd190db.e2e` | `tests/cli.test.mts`, beside the installed approve checks | A distinct risk the unit test cannot cover: the built executable must read the envelope file, run with no terminal and no network, write the same files, and exit with the documented codes; a host runs exactly this binary. |
| Record a hosted rejection and skip | unit | `scn.revieweridentity.c4972f35f480.unit` | `internal/stele/hosted_decision_test.go` | Outcome handling is the shared decision service; one statement with three outcomes over a temporary plan checks the decision and which entries stay unapproved. |
| Record a replayed statement once | unit | `scn.revieweridentity.6e36cf59067c.unit` | `internal/stele/hosted_decision_test.go` | Running the command twice in process over a temporary repository and comparing file bytes and the message proves the no-op; no outside tool is involved. |
| Refuse a statement the pinned key did not sign | unit | `scn.revieweridentity.f2a7da1a6752.unit` | `internal/stele/hosted_decision_test.go` | Signature failures are pure cryptographic checks; one case per refusal (unknown host, wrong key, retired key, other key, one altered character) with a snapshot of the repository showing no file written. |
| Refuse a statement made at another digest | unit | `scn.revieweridentity.c8810005eeb0.unit` | `internal/stele/hosted_decision_test.go` | A plan edit between composing the statement and applying it, in a temporary repository, shows the stale refusal and the named current digest. |
| Refuse a decision kind that is not supported yet | unit | `scn.revieweridentity.12ccc26b4ca5.unit` | `internal/stele/hosted_decision_test.go` | A correctly signed statement with each unsupported kind needs only the in-process command and a temporary repository. |
| Accept a hosted decision in a human-only project | unit | `scn.revieweridentity.316c3075d24f.unit` | `internal/stele/approve_policy_test.go`, beside the human-only policy tests | The policy gates and the verification diagnostics are in-process functions; a temporary project with `approval.agents: false` shows decide accepted, then proposal verification clean. |
| Accept a hosted decision in a human-only project | e2e | `scn.revieweridentity.316c3075d24f.e2e` | `tests/cli.test.mts`, beside the installed approve checks | A distinct risk: the whole path a service uses, through the real executable with no terminal in a human-only project, from refusal of the agent flags to a clean `stele verify --stage proposal`; only the built binary shows the policy and the new command agree end to end. |
| Keep refusing agents in a human-only project | unit | `scn.revieweridentity.8ad179733a31.unit` | `internal/stele/approve_policy_test.go` | The agent paths are the existing policy gates plus the signature check; in-process runs show each exits `2`, writes nothing, and keeps its message. |
| Reject a hand-edited hosted approval | unit | `scn.revieweridentity.32d78dbcb70c.unit` | `internal/stele/approve_policy_test.go` | Verification over a temporary plan and log with an edited `via`, an edited decision, or no statement is a pure function of the files and the pinned keys. |
| Follow key rotation | unit | `scn.revieweridentity.80e5be730133.unit` | `internal/stele/hosted_decision_test.go` | Retiring and removing a key between runs over one temporary repository shows refusal of new statements and the change in verification of old decisions, with fixed test keys. |
| List a hosted decision | unit | `scn.revieweridentity.389a1c6e50d5.unit` | `internal/stele/approvals_test.go`, beside the audit tests | The audit is a pure function of the log; one hosted and one `local-review` decision by the same reviewer show the same name and different `via` and `host`. |
| Name the host in the event | unit | `scn.revieweridentity.e4fcb1955c06.unit` | `internal/stele/events_decisions_test.go`, beside the actor tests | The event is written by the decision service in process; reading the file and the unchanged digests of the change is enough. |

## Context

See proposal.md for the reason. What exists on `feat/agent-events`:

- One decision service, `ApprovePlanEntries` (`internal/stele/approve.go`), serves the command line, MCP, and the browser hosts. It composes the review again under the project mutation lock, refuses a stale digest, writes a `PlanDecision` to `approval-log.json` (the decision's `id` is the digest of the rest of its content, so an edit marks it `altered`) and then each approval, and records events.
- `via` is a closed list in several places: `planApprovalVias` (`approve.go`), `approvalVias` (`plan.go`), `uiApprovalVias` (`ui_plan.go`), review records (`ReviewDecision.Via`), archive actors, and the event actor. Five values exist: `cli`, `agent-confirmed`, `mcp-ui`, `local-review`, `remote-review`; `remote-review` also records the Tailscale login the request came from, and `review.remote.people` maps that login to a reviewer name.
- The human-only policy (`approval-at-scale`) refuses `--confirmed-in-chat`, a non-interactive `stele approve`, `stele ui approve`, and the MCP approval tool, and verification reports `PLAN_APPROVAL_NOT_ALLOWED` for current approvals with `via: agent-confirmed`. It makes any other key under `approval` a configuration error. While a request of a change is claimed (`agent-events`), the same paths are refused, decided today by `agentDecisionVias` (`agent-confirmed`, `mcp-ui`, empty).
- A review snapshot lists each plan entry's approval record with its `via`, and the snapshot digest covers it.
- Stele Cloud (`github-app`) runs `stele approve --all --expect-digest D --by NAME` in a sandbox and so records `via: cli`. It owns who may approve (its `approver` grant).

## Goals / Non-Goals

**Goals:** a person is one `reviewer` plus what is known of them, whatever surface recorded them; how is exactly three human-facing values; a service can record a person's decision through core, offline and deterministically; a human-only project accepts people and refuses agents; nothing a reviewer sees changes.

**Non-Goals:** see proposal.md. In particular core never contacts a service, learns its sign-in, or checks its grants, and the record has no host.

## Decisions

### 1. Who: a name, and what else is known, like Git

A person is identified as Git identifies them: a name and an email. `reviewer` stays the person's name (every existing check and display keeps working) and `email` is optional, recorded where the surface knows it. The source depends on the surface:

- at a terminal, and in the browser review of the machine core runs on, the Git identity there (`user.name`, `user.email`; `--by` replaces the name and then no email is read). A person who reaches that machine remotely at a terminal, for example over SSH, is the Git identity of that machine's configuration, as for any Git command run there;
- in the browser review through the remote origin, the person `review.remote.people` maps the browser's Tailscale identity to: a name, and optionally an email;
- through a service, the person the service has signed in, as its statement gives them. For Stele Cloud that is the account's username, as `reviewer`, and the account's email.

**No `login` field.** The first plan added `login` for a GitHub login, because Cloud knows one. Cloud's username fits the `reviewer` string (one line, 200 characters), so a second field only invites two spellings of the same person; the existing stored `login` of earlier remote records is a Tailscale identity, which is never presented. The record is `reviewer` and `email`, as Git's is name and email. If a consumer later needs a stable account reference, an optional field can be added without changing what exists (open question 5). A person who has no Git account is a name, and perhaps an email, in a statement. Core does not verify any of it; it records what the surface identified.

**A Tailscale identity is a lookup key, not an identity.** The tailnet login Tailscale Serve supplies tells core which person is browsing; it is never recorded in a decision, an event, or the audit. `review.remote.people` maps it to the person as it does today, and its value may now be either the name string it is today or `{ "name", "email"? }`, so a mapped person can carry an email. The string form is unchanged. (This extends the value of a map that the unarchived `browser-workspace-host` change defines; the request without a mapped login is still refused as today.)

- Alternative: a structured `identity` object (`{ name, email?, github?: {id, login}, service: {origin, person} }`) as the Stele Cloud architecture sketched. More precise, but it is a second shape beside `reviewer` and invites a `service` part that is the host concept Jens asked to remove. Rejected; two flat strings, the name and the email, carry what Git carries.

### 2. How: three values in one table

`ui`, `cli`, `agent-confirmed`. A single table in one place defines the values, the readers of earlier values, and the human-only rule, replacing the lists in `approve.go`, `plan.go`, `ui_plan.go`, the review record, the archive, and the event actor. The planned `approval-policy` change adds `policy` by adding a row, and the rule for an unknown value (refused) is unchanged, which is the room left for it. Requests and advisory requesters keep their own `via` vocabulary (`mcp`, and so on): it describes where a request came from, not a decision, and this change does not touch it.

New decisions write only the three values: the browser hosts and the MCP review UI write `ui` where they wrote `local-review`, `remote-review`, or `mcp-ui`; a remote request records the mapped person's name and email, never the Tailscale login.

### 3. Earlier values read as `ui`, never rewritten

One reader, applied wherever a `via` is shown, compared, or decided on, maps the three earlier values to `ui`. Stored files are never rewritten, and `decisionID` is computed over the stored content, so history is not reported as altered; the mapping applies after the integrity check. The mapping is documented in the reference page. `remote-review` maps to `ui` as well because the local and the Tailscale browser are the same review UI. The Tailscale login that an earlier `remote-review` record stored stays in the file, but the reader does not present it anywhere, since it is not an identity.

**Review snapshot.** A snapshot's approval records carry `via`, and the digest covers what the snapshot presents. Presenting `ui` for earlier values therefore changes the review digest of a plan that has earlier `local-review` or `mcp-ui` approvals, once, at the upgrade; approvals' own entry digests are unaffected, so no approval goes stale, but a digest a person was shown before the upgrade is refused as stale afterwards and re-shown. Fixtures (`fixtures/review-snapshot/v1`, whose projects hold `mcp-ui` approvals) are regenerated. The alternative, leaving the raw value in the snapshot and mapping in each renderer, avoids the one-time digest change but splits the vocabulary across the contract, so a renderer would hold the mapping Jens wants in core (open question 4).

### 4. Human-only: `ui` and `cli` accepted, `agent-confirmed` refused, tool paths unchanged

Verification already refuses only `agent-confirmed` in human-only projects; that stays. The four refused paths (`--confirmed-in-chat`, non-interactive `stele approve`, `stele ui approve`, the MCP approval tool) stay refused for the reason they were: none shows that a person made the call. Merging `mcp-ui` into `ui` removes the value that identified the MCP path, so the claimed-request guard and the human-only gates are keyed on the surface that is being used, not on the recorded `via`. The in-chat MCP UI is therefore `ui` in the record, and still refused as a tool call in a human-only project; relaxing that would let an agent approve through the tool (open question 2).

### 5. `stele decide`: a service records a person's `ui` decision

A service cannot use `stele approve`: its flags record `cli`, it is refused in human-only projects, and it cannot express a rejection or a skip by an arbitrary person without a terminal. `stele decide` takes one statement of the decision as data: the change, the digest the person saw, who, the date, the entries by outcome (explicit lists in ascending order, so there is one canonical form and no `all` to interpret), an optional note, and the service's reference for its request. It records through the same decision service, so every check (stale digest, entry not pending, mutation lock, events) is the one every surface passes, and what it writes is `via: ui` plus who. The date is given, not read from a clock, so the same envelope writes the same bytes on any machine. The request reference makes a second application a no-op that says so, which a service that crashes between the commit and its own bookkeeping needs. Start-implementation intent is not carried; a service that wants it uses the flag of a later change.

- Alternative: flags on `stele approve` (`--via ui --by ... --email ...`). Any process could then claim `ui`, which for human-only projects is exactly what must not be possible, and it mixes terminal rules with a path that never has one. A separate command whose only input is a statement, and which can demand a proof, is simpler to reason about.
- Alternative: an HTTP route on a core host. The service runs core as a command in a sandbox; there is no listening host.

### 6. The optional proof, and what it protects against

The proof is an ed25519 signature over the canonical statement (RFC 8785, recomputed by core from the parsed statement), made with a key the project pins in `decisionKeys`. It is attached to the `ui` record as `proof: { keyId, signature }`; it is not a different `via`, names no host, and is invisible to the reviewer. Core checks it with `crypto/ed25519`: offline, deterministic, no clock.

**What it protects against.** In a project that sets `approval.agents: false`, the only thing that stops an agent from approving is that the paths an agent can run refuse it. `stele decide` is a path any process in the checkout can run, so without a proof it would let an agent write `via: ui` under a person's name and walk around the policy. The proof closes exactly that: recording a `ui` decision through `stele decide` in a human-only project needs a signature by a key that only the service holds, bound to this change, this digest, this person, and these outcomes, so it cannot be reused on another state of the plan or another person. A present proof that is wrong is refused in every project, so a bad signature is never recorded as good.

**What it does not protect against, and the trust it implies.**
- A service whose key is pinned is trusted to speak for the people who sign in to it; if its key leaks, the holder can record decisions as anyone. Pinning is the project owner's reviewed commit, as setting `approval.agents` is. Removing the key stops new decisions; past decisions stay in history, and the audit shows their proof as `invalid` against the current keys.
- Editing the files by hand. A person or an agent with write access to the repository can still put `via: ui` in a plan or log, exactly as they can put `via: cli` today; git review and the approval digests are what hold there. Verification therefore does not re-check proofs, and the audit reports proof state for people who look.
- The local browser and Tailscale reviews. Core is itself the review UI there, the reviewer is whoever uses that browser on the machine or the person the tailnet identity maps to, and no proof is involved, as today.
- The truth of the name or email in a statement beyond the service's own authentication.

Outside human-only projects a proof is optional on purpose: agents are allowed there already, so there is no policy to walk around, and `via: ui` without a proof from `stele decide` is a claim in the same sense that `cli` is. Open question 1 asks whether to always require one.

- Alternative: no proof, a `--trusted-service` flag. Anything can pass a flag; rejected as the first plan did.
- Alternative: a shared secret (HMAC). The secret would sit where the agent runs. A public key in the repository is safe to commit.
- Alternative: a verification-time re-check of every `ui` approval. Would need a proof on local browser decisions too, which have none, and would add diagnostics for a risk hand edits already pose for `cli`. Rejected to keep this small.

### 7. Configuration key

`decisionKeys` is top-level, strictly decoded like `agents` and `github`, because the human-only requirement of `approval-at-scale` makes any other key under `approval` a configuration error and this change does not modify an unarchived requirement. A key marked `retired` refuses new proofs; removing it does the same, and both leave stored decisions untouched.

### 8. Log compatibility

The new optional fields (`email`, `requestRef`, `proof`) are written only on decisions that have them. An older Stele that appended a decision would rewrite the log without fields it does not know, which would mark earlier decisions `altered`; so a log that holds any of them has `schemaVersion` `3` and an older Stele refuses it, as it does for UI mapping decisions. An older Stele also reports `via: ui` as invalid evidence, so a project moves its pinned core before its tools write `ui` (the Stele Cloud pin and the review UI move together). The migration note in the reference says so.

### 9. Anchor placement

Each requirement is implemented by its own entry function (the provenance table and reader in one file, the human-only gates in `approval_policy.go`, `decide_cli.go` and its proof check, the key parser, and the audit and event rendering), so no declaration needs more than six stacked anchors.

## Risks / Trade-offs

- [A pinned key leaks] → Reviewed pinning, removal stops new decisions, the audit lists every proof and whether it verifies now.
- [One-time review digest change for plans with earlier approvals] → Entry approvals stay current; a shown digest is refused as stale and re-shown; documented in the migration note.
- [Older core refuses newer logs and `ui`] → Intentional (decision 8); documented; the pins move together.
- [An agent with repository write access forges `via: ui` by hand] → The same as `cli` today; named plainly in decision 6 so nobody reads the proof as stronger than it is.
- [Email in a committed log] → It is what a Git commit already carries for the same person, and only where the surface knows it (open question 3).
- [Someone reads `ui` as "a human for certain"] → The reference says `ui` means a person decided in a review UI, and that the MCP tool path stays refused in human-only projects for that reason.

## Migration Plan

Additive for projects: nothing changes behavior until a key is pinned and a service uses `stele decide`, except that new browser and MCP decisions record `ui`, and earlier records read as `ui`. A project (and Stele Cloud, and the review UI) moves its pinned core to a release that contains this change before a tool writes `ui`, `email`, `requestRef`, or `proof`. Rollback: revert; earlier readers refuse logs of version 3 and report `ui` as invalid evidence until those decisions are re-recorded, which is the safe direction. The Stele Cloud `github-app` change then replaces `stele approve --by` for its pull request flow with `stele decide`.

## Open Questions (for Jens)

1. **Require a proof for every `stele decide`, or only in human-only projects?** Recommended: only in human-only projects (decision 6). Always requiring it would make `via: ui` from `stele decide` as strong everywhere, but every project that wants Stele Cloud approvals would have to pin a key even when agents are allowed.
2. **The in-chat MCP UI is `ui` in the record; should the MCP approval tool also be accepted in human-only projects?** Recommended: no. A tool call cannot show a person made it, and accepting it would let an agent approve. The refusal stays and is keyed on the surface (decision 4).
3. **Email by default?** Recommended: record Git's `user.email` at a terminal and in the local browser review when set, as a commit would. The alternative is to record an email only when a surface is given one explicitly (`--by "Name <email>"`-style or a service statement), which keeps emails out of logs for people who did not choose to share them.
4. **Present `ui` in review snapshots (one-time digest change), or keep the stored value there and map in the renderer?** Recommended: present `ui` (decision 3), so the vocabulary is core's.
5. **`login` is dropped; is that right for Stele Cloud?** Cloud's username becomes `reviewer` and its account email becomes `email` (decision 1). Recommended: yes. If Cloud needs a stable account reference beyond the username (usernames can change), say so and it becomes one optional field. Also: `review.remote.people` values may be `{ "name", "email"? }` beside the plain name string, so a person browsing over Tailscale carries their email; the string form stays valid. Recommended: yes.
6. **Should a service be able to carry the start-implementation intent?** Not in this plan; say if Stele Cloud needs it with its first release.

## Verification plan

Proposed, awaiting approval.

| Scenario | Level | Evidence ID | Placement | Rationale |
|---|---|---|---|---|
| Record a decision made in a review UI as ui | unit | `scn.revieweridentity.85657a6f1d26.unit` | `internal/stele/review_host_remote_test.go`, beside the browser host decision tests | The three surfaces (local host, remote host, MCP review tool) run in process through their handlers over a temporary repository; reading the written log shows `via: ui`, the name, the email, no Tailscale identity, and the log version, with no outside tool needed. |
| Keep recording cli and agent-confirmed as they are | unit | `scn.revieweridentity.3c35fa57522c.unit` | `internal/stele/approve_decision_test.go`, beside the decision service tests | The two command paths run in process; comparing the written records with the existing expectations shows nothing else changed. |
| Read earlier records as ui without rewriting them | unit | `scn.revieweridentity.69fcba177d41.unit` | `internal/stele/provenance_test.go (new)`, beside the reader | A temporary project holding earlier values runs verification, the audit, and the review; comparing every file's bytes before and after and the altered flags is a pure in-process check. |
| Refuse an unknown provenance as before | unit | `scn.revieweridentity.159803d3005f.unit` | `internal/stele/provenance_test.go` | The refusal is the table lookup of plan validation; one bad value in a temporary plan shows the diagnostic. |
| Accept ui and cli decisions in a human-only project | unit | `scn.revieweridentity.5a7c8436b3eb.unit` | `internal/stele/approve_policy_test.go`, beside the human-only policy tests | The policy gates and the verification diagnostics are in-process functions; a temporary human-only project with a terminal stub and a browser decision shows both accepted and verification clean. |
| Keep refusing agent-confirmed and the MCP tool | unit | `scn.revieweridentity.89243ea14fdd.unit` | `internal/stele/approve_policy_test.go` | The refusals are the existing gates now keyed on the surface; in-process runs show each approves nothing with its present message, including while a request is claimed. |
| Record a decision for a person without a Git account | unit | `scn.revieweridentity.5d2815823b8c.unit` | `internal/stele/decide_test.go (new)` | The decision service, log, and events run in process over a temporary repository; the test reads the written log and checks the outcomes, the identity fields, the printed digest, and byte-stability on a second repository. |
| Record a decision for a person without a Git account | e2e | `scn.revieweridentity.5d2815823b8c.e2e` | `tests/cli.test.mts`, beside the installed approve checks | A distinct risk the unit test cannot cover: the built executable must read the envelope file, run with no terminal and no network, write the same files, and exit with the documented codes; a service runs exactly this binary. |
| Record a repeated request once | unit | `scn.revieweridentity.b8b7f1db5bfe.unit` | `internal/stele/decide_test.go` | Running the command twice in process and comparing file bytes and the message proves the no-op. |
| Refuse a statement that no longer applies | unit | `scn.revieweridentity.6af7917f3feb.unit` | `internal/stele/decide_test.go` | A plan edit between the statement and its application, a wrong kind, and a non-pending entry in a temporary repository show the refusals, exit code, no written file, and the named current digest. |
| Require a valid proof in a human-only project | unit | `scn.revieweridentity.00b2bc0bf4c0.unit` | `internal/stele/decide_test.go` | Each failure (no proof, other key, retired key, unpinned ID, altered statement) is a pure check against fixed test keys over a temporary human-only project, with a repository snapshot showing no write. |
| Require a valid proof in a human-only project | e2e | `scn.revieweridentity.00b2bc0bf4c0.e2e` | `tests/cli.test.mts`, beside the installed approve checks | A distinct risk: the whole path a service uses in a human-only project through the real executable without a terminal, from the refused agent flags to a valid-proof `stele decide` and a clean `stele verify --stage proposal`; only the built binary shows the policy and the new command agree end to end. |
| Refuse a wrong proof outside human-only projects too | unit | `scn.revieweridentity.eb2033585e3f.unit` | `internal/stele/decide_test.go` | A bad proof in a project without the policy is the same signature check; two in-process runs show the refusal and the recording without it. |
| Reject an invalid key configuration | unit | `scn.revieweridentity.07a49b322a7a.unit` | `internal/stele/decide_test.go`, beside the other configuration parsing tests | Strict decoding of `decisionKeys` is a pure function of configuration bytes; table cases (key length, duplicate and invalid ID, unknown field) check the message names the key. |
| Keep projects without keys unchanged | unit | `scn.revieweridentity.0e01ef4b7d82.unit` | `internal/stele/decide_test.go` | Without the key no other command path changes; a temporary project shows `stele decide` refusing in human-only mode for want of a proof, while the existing suite proves the other commands unchanged. |
| List who decided and how with the proof | unit | `scn.revieweridentity.d8c4b75083a6.unit` | `internal/stele/approvals_test.go`, beside the audit tests | The audit is a pure function of the log and configuration; a log with a terminal, an earlier browser, and a service decision shows the same-shaped identities, the three values, and the proof state. |
| Name the person and how in the event | unit | `scn.revieweridentity.648f9ccc19dd.unit` | `internal/stele/events_decisions_test.go`, beside the actor tests | The event is written by the decision service in process; reading the file and the unchanged digests of the change is enough. |

## Context

See proposal.md for motivation. The pieces exist but are fenced off:

- `internal/stele/review_local.go` holds the loopback host (`localReviewHandler`): token path prefix, loopback peer, exact `Host`, `Origin` checks, a CSP, and `api/snapshot`, `api/run`, `api/approve`, `api/record` routes backed by `mcpReviewBackend`. It is built only with the `localreview || reviewui` tags, so the 100% coverage gate never sees it.
- `review_full_embedded.go` (tag `reviewui`) starts that host for `stele_open_full_review`, after copying the embedded `index.js` and `stylex.css` into a temporary directory. `tools/review-local` (tag `localreview`) serves a local renderer directory for renderer development.
- Release builds already set `STELE_EMBED_REVIEW_UI=1`, which verifies the pinned `@stele/review-ui` asset and embeds it (`review_renderer_embedded.go`). Contributor builds have `reviewUIFiles == nil`.
- `ApprovePlanEntries` accepts only `via: mcp-ui`, and `approvalVias` in `plan.go` accepts only `cli` and `agent-confirmed` (#77).
- Capture media live under `artifacts/ui/` and are referenced, with digest, size, and media type, from `artifacts/ui/results.json` and `artifacts/ui/preview/results.json`; `UiReviewV1` exposes them. `readContained`, `containedPath`, and the media allowlist already exist.
- `ComposeProjectSnapshot` and `stele project` arrive with #76 (`project-snapshot`).

## Goals / Non-Goals

**Goals:**
- One host implementation, compiled into every build, behind `stele open`, `stele_open_full_review`, and `tools/review-local`.
- Every action through the existing services; honest provenance for browser approvals.
- Routes a future renderer needs (UI review, media, project snapshot) with strict containment, without renderer changes now.

**Non-Goals:**
- A project view, media display, or any other renderer change; that work belongs in `stele-ui`, which will read these routes.
- UI discovery, UI capture, or UI mapping approval from the browser.
- Remote, hosted, or multi-user review; Windows.
- Serving several scopes from one host: a host serves one scope and navigates between its phases.

## Decisions

### 1. A separate `stele open` command
`stele open --change ID | --specs [--phase] [--path | --requirement | --scenario] [--no-browser] [--idle-timeout DURATION] [--root PATH]` reuses the review option parser.
- Alternative: `stele review --open`. The `review-service` specification defines `stele review` as printing canonical JSON, two active changes modify that capability, and a flag that turns a pure JSON command into a long-running server changes its exit and output contract. A separate verb keeps `stele review` scriptable and this change's delta narrow.
- `--no-browser` rather than `--no-open`: `stele open --no-open` contradicts itself; `--no-browser` says what is skipped (as Jupyter does).

### 2. Compile the host into every build; tag only the renderer bytes
Move the host into untagged `review_host.go`, serving assets from an `fs.FS` (the embedded renderer, or `os.DirFS` for `tools/review-local`), and delete the temporary-directory copy. `stele_open_full_review` and `stele open` share `startReviewHost`. A build with `reviewUIFiles == nil` refuses `stele open` before composing anything.
- Alternative: keep the build tags. The host would stay outside the coverage gate and the default test run, and `stele open` could not give a clear refusal in contributor builds.
- Tests use an `fstest.MapFS` renderer, so the whole host is covered in the ordinary gate; the release-only suite still proves the real renderer.

### 3. Request guards
Keep the path token (32 bytes from `crypto/rand`, compared in constant time), loopback peer, and exact `Host: 127.0.0.1:<port>` (DNS rebinding sends the attacker's name). Add: `POST` requires the host's own `Origin` and `Content-Type: application/json` (a cross-site form cannot send that type without a preflight the host never answers); reject `Sec-Fetch-Site: cross-site` when present; never send CORS headers. CSP: `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; media-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`, plus `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`. Listen on `tcp4 127.0.0.1:0`, never `localhost`.
- Alternative: exchange a one-time URL token for an `HttpOnly; SameSite=Strict` cookie. Cookies are not isolated by port on `127.0.0.1`, so another local server would receive the cookie; the path token keeps the existing, approved `embed-review-ui` model.

### 4. Host actions and provenance
The handler keeps the granted actions (`requestPhase`, `refresh`, `run`, `approve`, `record`) and pins scope and selection to the host's. Plan approvals from the browser record `via: local-review` whether the host was started by `stele open` or by `stele_open_full_review`; the compact MCP Apps surface keeps `via: mcp-ui`. `ApprovePlanEntries` accepts exactly these two provenances.
- Alternative: reuse `mcp-ui`. A `stele open` approval never touches MCP, so the record would misattribute where the human decided.
- Alternative: one value per launcher. The surface and the guard are the same, so two names would record a difference that does not exist.

### 5. Fix #77 in plan validation
`approvalVias` accepts `cli`, `agent-confirmed`, `mcp-ui`, and `local-review`, and the `PLAN_EVIDENCE_INVALID` message lists them. UI mapping approvals keep `cli` and `agent-confirmed`: nothing records other values there.

### 6. Media by digest
`GET media/<64 hex>` builds, per request, a digest-to-reference index from the scope's stored capture and preview results (the same data `UiReviewV1` shows), requires the reference under `artifacts/ui/` (`placementProblem`), reads it with `readContained` within the declared size, re-hashes it, and serves it from memory with `http.ServeContent` (byte ranges) and the declared, allowlisted media type. Anything else is `404`. `GET api/ui?phase=` returns the scope's `UiReviewV1`, or `404` with `no UI verification plan`.
- Alternative: a static file server over `artifacts/`. It would serve unreferenced files and follow symbolic links out of the project.
- Alternative: serve by reference path. It exposes the layout and moves containment to request parsing.
- Recording size is bounded by the configured UI limits, so serving from memory is bounded.

### 7. Project snapshot route
`GET api/project` with optional `outline=1` or repeated `capability=ID` calls the function behind `stele project` and writes its canonical JSON. The route is read-only and project-wide within the host's root. It lands after #76.

### 8. Lifetime
`stele open` runs under `signal.NotifyContext(SIGINT, SIGTERM)`. A middleware counts in-flight requests and records the last activity; a ticker stops the host when nothing is in flight and the idle timeout (default 30 minutes, `0` disables) has passed. Stopping calls `server.Shutdown` with a short grace, then cancels the server's base context, which cancels an in-flight evidence run (the runner already writes nothing on cancel). Standard output carries only the URL line; standard error carries status and the stop reason. A clean stop exits `0`; failing to listen exits `2`.

### 9. Opening the browser
`open URL` on macOS and `xdg-open URL` on Linux, run with `exec.Command` and the URL as one argument, without waiting for the browser to exit. A failure is reported and the host keeps serving. Tests replace the launcher.

## Risks / Trade-offs

- [The token is in the URL, the browser history, and briefly in the opener's argument list] → it is valid only for one process's lifetime, the host accepts only loopback peers with the exact `Host`, and `--no-browser` avoids the opener.
- [The idle timeout stops the host behind an open tab] → the page shows the failed request; rerunning `stele open` gives a new URL. `--idle-timeout 0` keeps it running.
- [The renderer does not yet read media, UI review, or project routes] → they are contract-first and tested at the HTTP boundary; `stele-ui` adopts them later.
- [Moving the host into every build adds untagged code to the 100% coverage gate] → a fake renderer file system covers every branch.
- [Changing the provenance of approvals from the MCP-started full review] → both values now verify; earlier `mcp-ui` records keep working.
- [#76 is not merged yet] → the project route is implemented after `main` contains it; everything else is independent.

## Migration Plan

No data migration. Existing plans keep verifying; plans with `mcp-ui` approvals, which failed before, now verify. `tools/review-local` keeps its flags. Archive after `mcp-review-interface` (same `verification-strategy` requirement) and `embed-review-ui` (whose host this reuses).

## Open Questions

- Whether a later renderer release should show the reviewer name field prefilled from `git config user.name`; the host can pass it in the bridge without a contract change.

## Verification plan

Approved by jensvansteen on 2026-09-30, confirmed in chat.

Release-only entries run where `STELE_EMBED_REVIEW_UI=1` and the pinned `stele-ui` checkout are available, like the existing `embed-review-ui` browser suites.

| Scenario | Level | Evidence ID | Advisory placement | Rationale |
| --- | --- | --- | --- | --- |
| Open a change's plan review in the browser | integration | `scn.reviewhost.ed442b41c924.integration` | `internal/stele/review_host_test.go` | A real loopback listener with a fake renderer and a recording launcher proves the address, token, launcher argument, and snapshot digest in the ordinary gate. |
| Open a change's plan review in the browser | e2e | `scn.reviewhost.ed442b41c924.e2e` | `tests/review_ui_package_test.go` with `tests/review-ui/local-host.mjs` | Only the installed release binary, a stub `open`/`xdg-open` on `PATH`, and a real browser prove the embedded renderer loads from the URL the command hands the system browser. |
| Print the URL without starting a browser | integration | `scn.reviewhost.dba838f7fcc9.integration` | `internal/stele/review_host_test.go` | The launcher stub shows it is not called with `--no-browser`, a failing launcher leaves the host serving, and HTTP proves the focused selection. |
| Reject an invalid selection before serving | unit | `scn.reviewhost.9f3617fb3c75.unit` | `internal/stele/review_host_test.go` | The command in process with a counting listener stub proves the exit code and that nothing listens. |
| Refuse in a build without a renderer | unit | `scn.reviewhost.e6cecd48bd23.unit` | `internal/stele/review_host_test.go` | Calling the command with a nil renderer is deterministic in every build tag, and stubs prove no composition, port, or browser. |
| Reject rebinding and cross-site requests | integration | `scn.reviewhost.bcb03baf16e8.integration` | `internal/stele/review_host_test.go` | Crafted requests against a real listener with a spying backend and file digests prove rejection before any read or write. |
| Serve every response under a no-network policy | unit | `scn.reviewhost.5d8295fb9acf.unit` | `internal/stele/review_host_test.go` | Headers are a property of the handler, fully observable with a response recorder. |
| Approve plan entries from the browser | integration | `scn.reviewhost.d429b65141dd.integration` | `internal/stele/review_host_test.go` | HTTP approval on a fixture project followed by proposal verification proves the shared service, the `local-review` record, and #77 together. |
| Approve plan entries from the browser | e2e | `scn.reviewhost.d429b65141dd.e2e` | `tests/review_ui_package_test.go` with `tests/review-ui/local-host.mjs` | Only the real renderer clicking Approve proves the host bootstrap maps the renderer's intent to the approval route. |
| Run evidence and record a decision from the browser | integration | `scn.reviewhost.e13e893e1747.integration` | `internal/stele/review_host_test.go` | The exact runner executes a real fixture test and the decision lands in `artifacts/review.json`. |
| Refuse stale and ungranted actions | integration | `scn.reviewhost.528281b4f451.integration` | `internal/stele/review_host_test.go` | Mutating the fixture between display and action proves the conflict and that no record or run happens. |
| Serve a screenshot and a recording by digest | integration | `scn.reviewhost.82e084e925ff.integration` | `internal/stele/review_host_media_test.go` | Real HTTP with a `Range` header against stored capture results proves type, bytes, and partial content. |
| Refuse unknown or unsafe media | unit | `scn.reviewhost.2be8f46fc1c7.unit` | `internal/stele/review_host_media_test.go` | Resolution over temporary files, `..` references, symbolic links, and altered bytes is decidable in process. |
| Serve a capability page of the project | integration | `scn.reviewhost.02995c29bae9.integration` | `internal/stele/review_host_test.go` | Comparing the route's bytes with the `stele project` command on the same fixture proves one source of truth. |
| Stop on interrupt | integration | `scn.reviewhost.b57e5a087589.integration` | `internal/stele/review_host_test.go` | Cancelling the command's context during a real slow fixture run proves shutdown, no evidence, message, and exit code. |
| Stop on interrupt | e2e | `scn.reviewhost.b57e5a087589.e2e` | `tests/review_ui_package_test.go` | Only a real `SIGINT` to the installed executable proves the signal wiring. |
| Stop after the idle timeout | integration | `scn.reviewhost.f0f6d13a8927.integration` | `internal/stele/review_host_test.go` | Real timers with short durations and a slow request prove the idle rule and that work in progress defers it. |
| Report unapproved entries | unit | `scn.verificationstrategy.7efc234ae03e.unit` | `internal/stele/approve_test.go`, existing | The existing proposal diagnostic is in-process plan validation. |
| Report entries changed since approval | unit | `scn.verificationstrategy.9f94fdeabd16.unit` | `internal/stele/approve_test.go`, existing | Digest currentness and whitespace normalization are pure validation rules. |
| Approve entries from the command line | unit | `scn.verificationstrategy.122427afc2f9.unit` | `internal/stele/approve_test.go`, existing | Injected terminal input proves interactive decisions in process. |
| Approve entries from the command line | e2e | `scn.verificationstrategy.122427afc2f9.e2e` | `tests/cli.test.mts`, existing | The built CLI proves the approval command and later validation. |
| Record a confirmation given in the conversation | unit | `scn.verificationstrategy.1eaf664142c0.unit` | `internal/stele/approve_test.go`, existing | Conversation-confirmed mode is option and record logic in process. |
| Record explicit MCP approval | unit | `scn.verificationstrategy.2a32cdda489a.unit` | `internal/stele/approve_test.go`, existing | The shared service owns selection and provenance. |
| Reject stale MCP approval atomically | unit | `scn.verificationstrategy.4988ab3ffb31.unit` | `internal/stele/approve_test.go`, existing | A mutation between read and approval proves atomic rejection. |
| Refuse silent approval | unit | `scn.verificationstrategy.4e5b236cc0c8.unit` | `internal/stele/approve_test.go`, existing | The refusal depends only on options and terminal state. |
| Verify approvals of every recorded provenance | unit | `scn.verificationstrategy.09bee2a82cfa.unit` | `internal/stele/plan_test.go` | Accepting or rejecting a `via` value is a pure plan validation rule. |

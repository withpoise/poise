## Context

`review_host.go` serves one scope and selection (`reviewHostConfig.scope`/`selection`) under a 256-bit path token, with guards in `authorize` (loopback peer, exact `Host` = `127.0.0.1:<port>`, own `Origin`, `Sec-Fetch-Site`, same-origin JSON `POST`), the no-network CSP, and routes `api/snapshot`, `api/record|approve|run`, `api/ui`, `api/project`, `media/<digest>`. Errors are `{"error": "<message>"}`; the embedded `full` renderer's host glue (`localReviewJS`) reads that shape. `stele open` composes the review first, listens on `127.0.0.1:0`, and serves the embedded `full` entry only. Changed files come from `reviewChangedFiles` (merge base of `HEAD` and `origin/HEAD`, tracked diff plus untracked files). Git runs through `executeReviewGit`. `ApprovePlanEntries` takes a `Via`; `ReviewDecision` has no provenance.

The browser workspace (`@stele/review-ui` `workspace` entry, built in parallel) needs the whole project, any change, source, diffs, history, and remote access from a laptop through Tailscale Serve on this machine.

## Goals / Non-Goals

**Goals:**
- One project-wide host mode beside the unchanged scoped mode, reusing the same guards, services, and digest checks.
- Remote access that adds requirements (exact public origin, tailnet identity allowlist) and never removes one.
- Facts the browser needs (changes, source, diff, history) computed by core only.
- A registration point so `change-archive` adds its routes without editing the dispatcher.

**Non-Goals:**
- Hosted, multi-tenant, or internet-facing review; CORS; cookies; OAuth.
- Archive eligibility, UI mapping approval routes, specification change projection (all `change-archive`).
- Media storage fallback (`stored-media`).
- Any AI overview.

## Decisions

### 1. One handler, two modes
`reviewHostConfig` gains `workspace bool`, `remote *reviewHostRemote`, and `port int`. In workspace mode the scope and selection come from each request (`change=<id>` or `specs=1`, `phase`, `requirement`, `scenario`, `path`), and actions take `scope`/`selection` from their body and validate them through `GetReview` exactly as the scoped host validates its fixed ones. The scoped mode keeps its dispatcher, error shape, and `initialDigest` behaviour byte for byte, so the embedded `full` renderer and `stele_open_full_review` are unaffected.
- Alternative: a second handler type. It would duplicate guards and headers, the most security-sensitive code.

### 2. Workspace page and boot contract
`GET /<token>/` in workspace mode serves a host-authored page linking `./workspace/stylex.css` and loading `./workspace-boot.js`, which runs `import { mount } from './workspace/index.js'; mount(document.getElementById('workspace'), { baseUrl: new URL('.', import.meta.url).href })`. The renderer owns its data client and fetches everything relative to `baseUrl`. Query parameters on the page URL (such as `?change=x&phase=plan`) are left to the renderer. `GET api/session` returns `{ "schemaVersion": 1, "mode": "workspace", "remote": bool, "viewer": { "reviewer", "login" }?, "routes": [..] }`; `routes` lists every granted route, including registered extension routes, so the renderer shows an honest unavailable state for anything missing.

### 3. Renderer selection
The renderer is an `fs.FS`: the embedded one or `os.DirFS(EvalSymlinks(DIR))` for `--renderer DIR` (the `dist` directory of a `@stele/review-ui` build, containing `full/` and/or `workspace/`). Validation before listening checks the entry files and, for workspace mode, `workspace/manifest.json` (`{ "assets": ["assets/<name>.<js|css|woff2|svg|png>", …] }`, optional; absent means no assets), each listed file regular and resolving inside `workspace/assets/`. Only validated paths are served; the map of servable paths is built once.
- Alternative: serve the whole directory. It would serve anything a build leaves behind, including source maps and HTML.

### 4. Remote access through Tailscale Serve
Tailscale Serve (`tailscale serve --bg --https=7443 http://127.0.0.1:7420`) terminates TLS on the tailnet, proxies to the loopback listener with the original `Host`, sets `Tailscale-User-Login`/`Tailscale-User-Name` from the tailnet identity, and strips client-supplied copies. With `--origin https://mac-mini-dev-1.tailfd5dff.ts.net:7443`, `authorize` compares `Host` with the origin's host and port (and `Origin` with the origin), still requires a loopback peer and the token, and then requires exactly one `Tailscale-User-Login` value present in `review.remote.people` (`{ "review": { "remote": { "people": { "jensvansteen@icloud.com": "jensvansteen" } } } }`). The request's actor is `{reviewer: people[login], login, via: "remote-review"}`; without `--origin` it is `{via: "local-review"}` and identity headers are never read. A remote action with a `reviewer` that differs from the mapped name is refused; an empty one takes the mapped name. `127.0.0.1:<port>` is refused in remote mode so that one host has one origin, which keeps CSP `'self'` and the `Origin` check exact.
- Alternative: bind the tailnet address directly. The host would then face every tailnet peer without Tailscale's identity headers and would need TLS itself.
- Alternative: trust `Tailscale-User-Name`. It is a display name, not an identity.
- Risk accepted: a local process that knows the session token could forge the header by connecting to the loopback port with the public `Host`. That process can already read the repository and the printed URL; the token remains the capability, as today.

### 5. Attribution
`ApprovePlanEntries` accepts `via: remote-review`; `approvalVias` and the `PLAN_EVIDENCE_INVALID` message list it; `remote-review`, like `local-review`, is a human path and is allowed under `approval.agents: false`. The approval log decision and `ReviewDecision` gain optional `login` (omitted when empty); `ReviewDecision` gains optional `via`, set to `local-review` or `remote-review` by the host (CLI and MCP decisions keep omitting it). Optional fields keep `schemaVersion` 1 and existing digests unchanged.

### 6. Structured workspace errors
Workspace responses use `{ "error": { "code": "unavailable" | "bad_request" | "stale" | "forbidden" | "method_not_allowed" | "failed", "message": "…" } }`, with `currentDigest` beside `error` for `409`. Guard failures in workspace mode are `403` with code `forbidden` and no project data. The scoped mode keeps `{"error": "…"}`.

### 7. Changes, source, diff, history
- `api/changes` pages the project snapshot (`ComposeProjectSnapshot` with the outline) for active changes, stage, and task counts (the stage basis), and scans `openspec/changes/archive/<YYYY-MM-DD>-<id>/` for archived ones (capabilities from `specs/<capability>/spec.md`). `revision` and `dirty` come from the project snapshot.
- `api/source` validates `revision` (`^[0-9a-f]{40}$` or `worktree`) and `path` (relative, cleaned, no `..`, no NUL, no leading `/`), then `git cat-file -t <rev>` must be `commit`, `git ls-tree -z <rev> -- <path>` must give exactly one mode `100644`/`100755` blob, `git cat-file -s` ≤ 1 MiB, content from `git cat-file blob <sha>` valid UTF-8 without NUL. `worktree` requires a dirty tree and `git ls-files` (tracked, or untracked not ignored), then `readContained` with the 1 MiB limit and no symbolic link; `X-Stele-Blob` is `git hash-object` of those bytes. Content type `text/plain; charset=utf-8`.
- `api/diff` composes the change's implementation snapshot for its changed-file list and uses the base from the same helper, refactored to return the merge base with the list, so both come from one computation: `git diff --no-color --no-ext-diff --no-renames <base> -- <path>`, or `git diff --no-index --no-color -- /dev/null <path>` for an untracked addition (exit code 1 is success there). `revision` is the snapshot's revision.
- `api/history` reads only `proposal.md`, `design.md`, `tasks.md`, `linkage-plan.json`, `approval-log.json`, and `specs/<capability>/spec.md` through `readContained` inside the archive folder, each ≤ 1 MiB.
All git calls go through `executeReviewGit` with argument vectors, never a shell.

### 8. Registration point for further workspace routes
```go
// review_host.go
type hostActor struct{ Reviewer, Login, Via string } // Via: local-review | remote-review
type hostRouteContext struct {
	Root    string
	Backend mcpReviewBackend
	Actor   hostActor
}
type hostRoute func(ctx hostRouteContext, response http.ResponseWriter, request *http.Request)
var workspaceHostRoutes = map[string]hostRoute{} // path below the token, e.g. "api/archive"
// Helpers for routes: writeHostJSON, writeWorkspaceError(response, status, code, message),
// writeWorkspaceConflict(response, currentDigest), decodeHostJSON(response, request, &value) bool
// (64 KiB, unknown fields refused), and actor.reviewerFor(requested string) (string, error).
```
`change-archive` registers `api/archive` and `api/ui-approve` from an `init` in its own file. The dispatcher runs every guard before looking up the map, only in workspace mode, and lists registered paths in `api/session`. A registered path never overrides a built-in route.

### 9. Ports and listening
`listenReviewHost` takes the port (`0` for any) and always listens on `tcp4 127.0.0.1`. The `origin` used for guards is `http://127.0.0.1:<port>` locally or the `--origin` value remotely; the printed URL uses the same origin.

## Risks / Trade-offs

- [Tailscale Serve rewrites `Host`] → The exact-`Host` guard would refuse every request. Verified manually once against `tailscale serve` on this machine before release; the guard stays exact rather than widened.
- [Large diffs or history] → Bounded by the 1 MiB limits; larger files are refused with a clear code instead of truncated.
- [Workspace composes on every request] → Acceptable for one reviewer; no caching, so no stale mix of snapshots.
- [Renderer from a local directory] → Development and pre-release only; validated paths, the same CSP, and loopback-only listening apply.

## Migration Plan

No data migration. Existing hosts and records are unchanged; new optional fields appear only in new records.

## Open Questions

- Should the workspace host allow `--origin` together with the loopback origin (two accepted origins)? Proposed: no; one host, one origin.

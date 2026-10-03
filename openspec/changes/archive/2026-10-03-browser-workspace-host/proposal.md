## Why

The Stele browser (the `workspace` entry of `@stele/review-ui`) must let a reviewer browse the whole project, pick any change, review its plan and implementation with source, diffs, and history, and record decisions, from a laptop that reaches the machine holding the repository over a Tailscale tailnet. Today `stele open` serves one scope and selection, on a random loopback port, only to `127.0.0.1`, from the embedded renderer only, and exposes no change list, source, diff, or history. The browser would otherwise have to infer those facts itself, which the product boundary forbids: core owns facts, verification, and decisions; the browser only renders core output and calls core actions.

## What Changes

- Add `stele open --workspace [--port N] [--origin URL] [--renderer DIR] [--no-browser] [--idle-timeout D]`: one project-wide host with no fixed scope, serving the renderer's `workspace` entry. The scoped `stele open --change | --specs` keeps its behaviour; it also accepts `--port` and `--renderer`.
- `--port N` listens on `127.0.0.1:N` (still loopback only). `--renderer DIR` serves the renderer files from a local `@stele/review-ui` build directory, validated like the embedded renderer; the workspace entry is `workspace/index.js` and `workspace/stylex.css` plus the `workspace/assets/*` files its `workspace/manifest.json` lists.
- Remote access through Tailscale Serve: `--origin https://<machine>.<tailnet>.ts.net[:port]` makes the host accept exactly that `Host` and `Origin` instead of `127.0.0.1:<port>`, still only from a loopback peer, and require a single `Tailscale-User-Login` header whose value `review.remote.people` in `stele.config.json` maps to an approver name. A missing or unknown login is refused. Plan approvals and review decisions from a remote request record the mapped approver, `via: remote-review`, and the login; plan validation accepts `remote-review`. Without `--origin`, identity headers are ignored and local decisions record `via: local-review`.
- New read-only workspace routes under the session token: `api/session`, `api/changes`, `api/source`, `api/diff`, `api/history`. `api/snapshot`, `api/ui`, `media/<digest>`, and the `api/record`, `api/approve`, and `api/run` actions take the change (or the current specifications) from the request in workspace mode. Workspace errors are JSON `{ "error": { "code", "message" } }`; an unknown or unsupported target is `404` with code `unavailable`.
- A small registration point for further workspace routes, so the `change-archive` change adds `api/archive` and `api/ui-approve` in its own file behind the same guards and actor attribution.

## Capabilities

### New Capabilities

- `workspace-host`: The project-wide browser workspace host: `stele open --workspace`, renderer selection, remote access through Tailscale Serve with an allowlist and attribution, and the change, review, source, diff, and history routes.

### Modified Capabilities

None. The scoped host requirements of `review-host` (an active change) are unchanged; this change adds behaviour in its own capability so it can archive in either order.

## Impact

- `internal/stele`: `open.go`, `review_host.go` (dispatch, guards, workspace scope selection, structured errors, route registration), new `review_host_workspace.go` (changes, source, diff, history, session), `review_record.go` (optional `via` and `login` on a review decision), approval log and plan validation (`remote-review`, optional `login`), `Config` (`review.remote.people`), `cli.go` help. Standard library and the `git` executable only, as today.
- Docs: `docs/reference/cli.md`, `docs/guide/mcp-review.md` (browser workspace, remote access through Tailscale Serve, routes), `docs/reference/configuration` entry for `review.remote.people`, `CHANGELOG.md`.
- `media/<digest>` only gains the workspace scope parameter; the in-flight `stored-media` change owns media storage.
- Depends on nothing unmerged. `change-archive` builds on the registration point and merges after this change. The `@stele/review-ui` workspace entry is built separately and served with `--renderer` until a pinned release contains it; a build whose embedded renderer lacks the workspace entry refuses `--workspace` without `--renderer`.
- No hosted or multi-tenant review, no CORS, no cookies, no weakening of the token, peer, `Host`/`Origin`, CSP, or same-origin JSON checks.

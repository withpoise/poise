## 1. Workspace mode and renderer

- [ ] 1.1 Add `workspace`, `port`, and renderer directory to `reviewHostConfig`; `listenReviewHost(port)`; parse `--workspace`, `--port`, `--renderer` in `stele open` with the option conflicts; verify `scn.workspacehost.1ff3381b60bd.unit` and the existing `stele open` tests.
- [ ] 1.2 Validate renderer entry files and `workspace/manifest.json` assets before listening; serve only validated paths; refuse an embedded renderer without a workspace entry; verify `scn.workspacehost.78c70eec691d.unit` and `scn.workspacehost.5d264dc91f82.unit`.
- [ ] 1.3 Serve the workspace page, `workspace-boot.js`, and `api/session`; add the `workspaceHostRoutes` registration point and helpers; verify `scn.workspacehost.acc24fce3f2f.integration`.

## 2. Reviewing any change

- [ ] 2.1 Take scope and selection from the request for `api/snapshot`, `api/ui`, `media/<digest>`, and the actions in workspace mode; structured workspace errors with `unavailable`, `stale`, and `forbidden`; verify `scn.workspacehost.3f51e841fcee.unit` and `scn.workspacehost.f43b09a36de5.unit`, and the unchanged scoped host tests.
- [ ] 2.2 Add `api/changes` from the project snapshot and the archive folders; verify `scn.workspacehost.eb0d86cc67a5.unit`.

## 3. Source, diff, history

- [ ] 3.1 Add `api/source` with revision, path, tracked, mode, size, and text checks and `X-Stele-Blob`; verify `scn.workspacehost.0fa839620063.integration` and `scn.workspacehost.5c71cd0b6e8d.integration`.
- [ ] 3.2 Return the merge base with the changed-file list and add `api/diff`; verify `scn.workspacehost.608cd4cdcfdc.integration` and `scn.workspacehost.336fda5cbe14.integration`.
- [ ] 3.3 Add `api/history` for an archived change and for a capability; verify `scn.workspacehost.003b1bf74191.unit` and `scn.workspacehost.b86b486ab214.unit`.

## 4. Remote access

- [ ] 4.1 Parse `review.remote.people` in `stele.config.json` and `--origin`; refuse invalid combinations; verify `scn.workspacehost.a4edc8f429fc.unit`.
- [ ] 4.2 Remote guards (exact origin `Host`/`Origin`, loopback peer, one listed `Tailscale-User-Login`) and the request actor; ignore identity headers without `--origin`; verify `scn.workspacehost.81ee67bec431.unit` and `scn.workspacehost.c58ae540d1f3.unit`.
- [ ] 4.3 Record `via: remote-review` and the login on plan approvals and review decisions (`via: local-review` locally); accept `remote-review` in plan validation; verify `scn.workspacehost.142259186c8a.unit`.

## 5. Documentation and gates

- [ ] 5.1 Document `stele open --workspace`, the options, the routes and error shape, `review.remote.people`, and the Tailscale Serve launch in `docs/reference/cli.md`, `docs/guide/mcp-review.md`, the configuration reference, and `CHANGELOG.md` under Unreleased; verify `npm run docs:build`.
- [ ] 5.2 Anchor every requirement and planned evidence entry; verify `npm run verify` and `npm run stele -- check --change browser-workspace-host`.

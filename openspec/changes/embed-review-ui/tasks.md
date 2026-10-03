The release-packaging tasks depend on the `mcp-review-interface` contract and a private `stele-ui` GitHub Release asset that supports `ReviewSnapshotV1`. The local-first milestone below uses the current renderer build for development only; it does not count as an embedded release or waive the final package checks.

## 0. First working local review

- [x] 0.1 Confirm the current contract, renderer build, and real project change to use for the local journey.
- [x] 0.2 Wire the local full-review host to Stele's guarded snapshot and mutation services, serving the current local renderer build with loopback peer, process token, Host, Origin, root containment, and no-network CSP checks. Keep the existing Tailscale preview read-only.
- [x] 0.3 Exercise Plan Review in a real project: load the snapshot, submit a changes-requested decision with a note, confirm persistence and an authoritative refresh, and verify unauthorized and stale requests fail. Do not record an approval or change-request decision on the maintainer's behalf in this test; use a disposable fixture change.

## 1. Renderer pin and private release fetch

- [x] 1.1 Commit the exact private release tag, asset filename and SHA-256, `@stele/review-ui` version, file digests, and supported snapshot versions from the agreed `review-ui.manifest.json` interface (design, decision 1).
- [x] 1.2 Fetch the exact asset only in release builds using a read-only GitHub token; verify the asset SHA-256 before extraction, the manifest schema, package/version and tagged build revision, the exact `compact`/`full`/`mcp` entries, supported snapshot versions, and every declared file digest; fail before producing an executable on mismatch.
- [x] 1.3 Keep fetched output and credentials out of Git and release artifacts, and ensure contributor builds remain renderer-free.

## 2. Embedded runtime boundary

- [x] 2.1 Embed verified compact and full bundles only in release executables.
- [x] 2.2 Expose `ui://stele/review/v1` only when a verified renderer is present.
- [x] 2.3 Add `stele_open_full_review` and the loopback-only host with token, origin, host, containment, CSP, and digest checks.
- [x] 2.4 Preserve structured MCP behavior when no renderer is embedded.

## 3. Compatibility and installed packaging

- [x] 3.1 Render every canonical plan and implementation fixture through compact and full surfaces, checking the agreed `data-stele-*` root, state, attention, action, decision, and input markers (design, decision 5).
- [x] 3.2 Run the installed-package offline test with npm and network unavailable.
- [x] 3.3 Verify the packed npm/native release contains only the declared renderer files.

## 4. MCP Apps and visual evidence

- [x] 4.1 Run the installed-server MCP Apps journey: open review, run evidence, approve selected entries, record a decision, and open full review. The browser journey passes against a disposable npm-installed Stele package and the locally built corrected renderer (2026-09-27); repeat it against the signed, pinned renderer release in task 5.1.
- [ ] 4.2 Run the journey in an available real MCP Apps host and record it under `$(rec-path stele-mcp-review)`; report the `record-url` result. The live Codex MCP server now opens both phases and hands off to reachable server-owned full-review pages; an interactive host recording is still pending. (Waiting for a host, checked 2026-10-03: the build machine has no MCP Apps host that can be driven from it. Claude Desktop is not installed there, the Codex CLI does not render MCP Apps resources, ChatGPT accepts only remote HTTPS MCP servers, which Stele does not offer (`stele mcp` is stdio only), and VS Code runs on the maintainer's laptop over remote SSH. Needed: Claude Desktop, or another host that renders `ui://` resources, on a machine where the maintainer adds `stele mcp --root <fixture project>` to its MCP configuration and either records the journey himself or lets an agent drive and record it with the recordings convention. Use a disposable fixture change, never a real decision. The renderer-dependent evidence already passes against the recording MCP Apps host (tasks 4.1 and 5.1).)
- [x] 4.3 Keep rendered presentation evidence and accessibility checks in `stele-ui`; keep this change focused on the integration boundary.

## 5. Final verification

- [x] 5.1 Run the contract and renderer compatibility checks, `npm run verify`, `npm run docs:build`, and the release-only review UI suite. All gates passed against rc.3 on 2026-09-27, including 16 canonical render views and the installed MCP Apps journey.
- [x] 5.2 Confirm every renderer-dependent scenario has current evidence and link the private `stele-ui` renderer release and its pinned asset digest. `stele validate --change embed-review-ui` passed 10/10 scenarios and 11/11 tests with the verified rc.3 asset. Private release: `https://github.com/jensvansteen/stele-ui/releases/tag/review-ui-v0.1.0-rc.3`; asset SHA-256: `2a0629ae98904dca83f8934dfe28aa403d44bd5581f7e690dac069967734b754`.

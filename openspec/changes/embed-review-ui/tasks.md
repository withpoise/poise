The release-packaging tasks depend on the `mcp-review-interface` contract and a private `stele-ui` GitHub Release asset that supports `ReviewSnapshotV1`. The local-first milestone below uses the current renderer build for development only; it does not count as an embedded release or waive the final package checks.

## 0. First working local review

- [x] 0.1 Confirm the current contract, renderer build, and real project change to use for the local journey.
- [x] 0.2 Wire the local full-review host to Stele's guarded snapshot and mutation services, serving the current local renderer build with loopback peer, process token, Host, Origin, root containment, and no-network CSP checks. Keep the existing Tailscale preview read-only.
- [x] 0.3 Exercise Plan Review in a real project: load the snapshot, submit a changes-requested decision with a note, confirm persistence and an authoritative refresh, and verify unauthorized and stale requests fail. Do not record an approval or change-request decision on the maintainer's behalf in this test; use a disposable fixture change.

## 1. Renderer pin and private release fetch

- [x] 1.1 Commit the exact private release tag, asset filename and SHA-256, `@stele/review-ui` version, file digests, and supported snapshot versions from the agreed `review-ui.manifest.json` interface (design, decision 1).
- [ ] 1.2 Fetch the exact asset only in release builds using a read-only GitHub token; verify the asset SHA-256 before extraction, the manifest schema, package/version and tagged build revision, the exact `compact`/`full`/`mcp` entries, supported snapshot versions, and every declared file digest; fail before producing an executable on mismatch.
- [ ] 1.3 Keep fetched output and credentials out of Git and release artifacts, and ensure contributor builds remain renderer-free.

## 2. Embedded runtime boundary

- [ ] 2.1 Embed verified compact and full bundles only in release executables.
- [ ] 2.2 Expose `ui://stele/review/v1` only when a verified renderer is present.
- [ ] 2.3 Add `stele_open_full_review` and the loopback-only host with token, origin, host, containment, CSP, and digest checks.
- [ ] 2.4 Preserve structured MCP behavior when no renderer is embedded.

## 3. Compatibility and installed packaging

- [ ] 3.1 Render every canonical plan and implementation fixture through compact and full surfaces, checking the agreed `data-stele-*` root, state, attention, action, decision, and input markers (design, decision 5).
- [ ] 3.2 Run the installed-package offline test with npm and network unavailable.
- [ ] 3.3 Verify the packed npm/native release contains only the declared renderer files.

## 4. MCP Apps and visual evidence

- [ ] 4.1 Run the installed-server MCP Apps journey: open review, run evidence, approve selected entries, record a decision, and open full review.
- [ ] 4.2 Run the journey in an available real MCP Apps host and record it under `$(rec-path stele-mcp-review)`; report the `record-url` result.
- [ ] 4.3 Keep rendered presentation evidence and accessibility checks in `stele-ui`; keep this change focused on the integration boundary.

## 5. Final verification

- [ ] 5.1 Run the contract and renderer compatibility checks, `npm run verify`, `npm run docs:build`, and the release-only review UI suite.
- [ ] 5.2 Confirm every renderer-dependent scenario has current evidence and link the private `stele-ui` renderer release and its pinned asset digest.

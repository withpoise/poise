## 1. Media source selection

- [ ] 1.1 Add `media` (`"local"` | `"storage"`) to `reviewConfig` with strict validation in `review_host_remote.go`, and `--media` to `stele open` in `cli.go`/`open.go`, resolving option over setting over `local`; verify the unknown-value scenario with exit code `2` naming `--media` or `review.media`
- [ ] 1.2 Check a `storage` choice in `openCommand` before resolving the renderer, listening, or printing a URL, with the existing no-request configuration and credential checks, exiting `2` with a message naming `artifactStorage` or the missing variables; verify the refusal scenario for scoped and `--workspace` hosts with an empty fake S3 log

## 2. Storage-first media

- [ ] 2.1 Pass the media source to `reviewHostHandler` and make `ReviewMedia` defer the local read in `storage` mode; resolve a medium as session file, fetch, local file only after `404`, unavailable on any other failure; verify the storage-first, local-on-absence, and storage-failure scenarios against the fake S3 for scoped and workspace hosts
- [ ] 2.2 Record `404` per digest for the status only, add `stored` to `reviewMediaStatus` in `storage` mode with `source` as the plan describes, sending no request, and leave `local` mode's answer byte-identical; verify the status fields in the scenarios above and that `UiReviewV1` and snapshot digests are unchanged
- [ ] 2.3 Verify the cache-reuse scenario: one `GET` per object over repeated requests and ranges, session directory removed on stop; verify the override scenario end to end through `Run(["open", …])`

## 3. Documentation

- [ ] 3.1 Document `--media` and `review.media` in `docs/reference/cli.md`; the storage-first order, `404`-only local fallback, startup refusal, and `stored` status field in "Media from artifact storage" of `docs/guide/mcp-review.md`; and a remote review example (`stele open --workspace --media storage --origin …` with credentials loaded from a private environment file, never committed) in `docs/guide/continuous-integration.md`; verify with `npm run docs:build`
- [ ] 3.2 Add the change to `CHANGELOG.md` under "Unreleased"

## 4. Verification

- [ ] 4.1 Run `npm run verify`, `npm run docs:build`, and `npm run stele -- check --change media-from-storage` until green, with the renderer tests (`STELE_EMBED_REVIEW_UI=1`) since the change touches the review host

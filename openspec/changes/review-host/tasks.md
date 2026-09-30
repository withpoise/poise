## 1. Approval provenance (#77)

- [x] 1.1 Accept `mcp-ui` and `local-review` in plan validation and list every accepted value in the `PLAN_EVIDENCE_INVALID` message; let `ApprovePlanEntries` accept exactly `mcp-ui` and `local-review`; verify with the new provenance test in `internal/stele/plan_test.go` and the existing `approve_test.go` suite.

## 2. One host in every build

- [x] 2.1 Move the host from `review_local.go` into untagged `review_host.go`, serving renderer files from an `fs.FS`; keep `ServeLocalReview` for `tools/review-local` behind the `localreview` tag through `os.DirFS`; verify the existing `review_http_test.go` cases pass untagged and `go run -tags localreview ./tools/review-local --help` still builds.
- [x] 2.2 Rebuild `stele_open_full_review` on the shared host starter without temporary copies; verify the release-only `TestEmbedded*` tests with `STELE_EMBED_REVIEW_UI=1`.
- [x] 2.3 Harden request guards and headers: constant-time token, `POST` with own `Origin` and JSON content type, `Sec-Fetch-Site`, CSP with `media-src` and `object-src`, `X-Frame-Options`; verify the rebinding, cross-site, and header tests.
- [x] 2.4 Record browser plan approvals with `via: local-review` for both launchers; verify the approval-then-verify host test.

## 3. Host routes

- [x] 3.1 Add `api/ui?phase=` serving the scope's `UiReviewV1`, and `media/<digest>` resolving only digests referenced by stored capture and preview results under `artifacts/ui/`, within size, re-hashed, with the declared type and byte ranges; verify `review_host_media_test.go`.
- [x] 3.2 After `main` contains #76, merge it and add `api/project` with `outline` and `capability` pages; verify byte equality with `stele project --json` and the unknown-capability rejection.

## 4. `stele open`

- [x] 4.1 Add the command and help text: scope, phase, and selection options, `--no-browser`, `--idle-timeout`; refuse without a renderer; compose before listening; print the URL on standard output; verify the unit and integration tests for selection errors, the refusal, and the URL.
- [x] 4.2 Launch the system browser with the URL as one argument, report launcher failures and keep serving; verify with the recording and failing launcher stubs.
- [x] 4.3 Add signal handling, idle tracking with in-flight requests, graceful shutdown that cancels a running evidence run, and exit codes; verify the interrupt and idle tests.

## 5. Release journey

- [x] 5.1 Add `tests/review-ui/local-host.mjs` and its release-only Go driver: installed binary, stub opener on `PATH`, Playwright loads the recorded URL, approves plan entries, proposal verification passes, and `SIGINT` exits `0`; verify with `STELE_EMBED_REVIEW_UI=1`, `STELE_VERIFY_RENDERER_FIXTURES=1`, and the pinned `stele-ui` checkout.

## 6. Documentation and gates

- [x] 6.1 Document `stele open` in `docs/reference/cli.md`, the browser review and host routes in `docs/guide/mcp-review.md`, the new provenance where approvals are described, and `CHANGELOG.md` under Unreleased (referencing #77); verify `npm run docs:build`.
- [x] 6.2 Anchor every requirement and planned evidence entry; verify `npm run verify`, `npm run stele -- check --change review-host`, and the release-only renderer tests.

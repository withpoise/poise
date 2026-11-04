## Investigation

The approval path is `api/record` to `RecordReviewDecision`, which atomically writes the served project's `artifacts/review.json` before writing an event and recomposing the snapshot. Archive provenance is a later artifact. A response failure after the decision write does not prove that no decision exists.

A disposable browser probe uses the pinned renderer rc.15 and real Go host against an eligible fixture with its existing implementation decision removed. Scoped local, workspace local, and simulated remote workspace all returned 200, wrote whole-change implementation approval, and displayed it after reload. The remote probe forwards browser requests from the public HTTPS origin to the loopback host with the expected Host and mapped Tailscale identity. It does not test actual Tailscale Serve.

The published rc.30 and rc.31 binaries both passed all three browser modes on 2 November 2026: HTTP 200, whole-change approval on disk, and approval visible after reload. Workspace archive eligibility was eligible after linking the bundled OpenSpec into the fixture. The test invocation used `-count=1` for the rc.31 comparison to prevent test-cache reuse. The pilot's failing command, request, response and checkout remain needed to identify its cause.

## Scoped bridge

Read each response body once, parsing JSON opportunistically. Extract only strings from the supported error forms. Include status and a fallback when the body has no usable message. Distinguish HTTP conflicts by status rather than matching the word `changed` in arbitrary error text. Keep the refreshed snapshot authoritative and catch a failed conflict refresh explicitly.

Check a mismatched client digest separately from the pending-action guard. Display a refresh instruction for a mismatch; keep duplicate pending submissions suppressed. Preserve successful response parsing and every server guard.

## Verification boundary

Execute the actual bridge JavaScript with Node and stub only the DOM, renderer mount, and fetch responses to isolate the diagnostic branches. A real browser adds distinct risk at the renderer action/payload/host/persistence boundary, so extend the existing release-only installed browser harness for implementation review instead of introducing another UI dependency into Stele. Go host tests cover disk-write and read-only refusals; release browser checks establish visible errors and persistence where the renderer is required.

The browser regression should inspect the stored phase, scope, empty selection, digest, and UI provenance, reload the page, and confirm `REVIEW_MISSING` is absent from the same fixture's archive eligibility. Complete an eligible fixture archive and check `archived-by.json`. Include local and simulated remote identity modes. Existing archive tests remain responsible for the archive engine's independent failure modes.

## Scope and remaining evidence

Do not relax security or archive checks. Do not patch generated renderer code. Do not describe this as the pilot's functional fix until a failing pilot path is reproduced. If that requires a renderer change, prepare a separate UI task and consume its reviewed release.

## Implementation evidence

The executable bridge regressions fail against the original served module: a plain-text 403 displays a JSON parser error instead of `HTTP 403: Forbidden`, and a mismatched digest leaves the previous status untouched. Both pass with the diagnostic change.

The installed released-renderer journeys pass for scoped local, workspace local and simulated remote workspace sessions. Each checks the whole-change decision on disk, approval after reload, eligible archive at the same digest, and `archived-by.json` naming the reviewer with `via: ui`. A separate real-browser test changes only the request token, receives the real host's plain-text 403, checks its visible status and message, and proves no decision file was created. No pilot repository was mutated.

A further real-browser probe found that the scoped host's status stayed above the viewport after confirmation: the error occupied vertical coordinates -336 to -318 in a 720-pixel viewport. Failure reporting now scrolls that status into view on the next animation frame, after the dialog restores focus. The browser regression checks that the message remains inside the viewport after two frames.

Read-only follow-up covered every failure PR listed by #171 (203, 246, 247, 252, 253, 255, 263, 280, 282 and 283), plus the earlier successful archive report in 193. They do not supply a failing browser request, response status/body, or concrete review URL. The offscreen-status defect is independently reproduced and fixed; these reports still do not establish the pilot's functional cause.

## Validation

- `npm run verify` passed, including exactly 100% Go core statement coverage (24,255/24,255), lint, types, race tests, CLI tests and packed-package smoke tests. Focused bridge tests and Go lint passed after the final viewport change.
- `npm run verify:self` passed all 551 selected tests in the release renderer context.
- `npm run check:changes` passed all 39 active changes on the frozen final code. This change passed all five approved evidence entries, including actual browser viewport visibility and approval through archive in scoped, workspace and simulated remote modes.
- The release context matches `.github/workflows/ci.yml`: embedded and preserved renderer, fixture verification, pinned UI tooling checkout, verified archive, and renderer asset root. An ordinary contributor build omits the renderer and cannot execute release-only browser evidence.
- Documentation build passed. Human implementation review and archive confirmation remain pending; the pilot's exact failing request remains unknown.

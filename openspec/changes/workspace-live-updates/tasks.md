## 1. Review and protect the existing boundary

- [x] 1.1 Present the current linkage-plan.json levels and digest to Jens and obtain explicit approval before implementation; verify the approved plan with `stele verify --stage proposal --change workspace-live-updates` without approving on his behalf.
- [x] 1.2 Add a retained-entry observation operation in the validated cache/backend, with requirement anchors, that compares the project identity pair and validates inputs without starting a flight; verify cold, evicted, mismatched, failed validation and cache replacement cases with the planned unit evidence.

## 2. Serve a conservative workspace hint

- [x] 2.1 Add the typed `api/freshness` response, exact query validation, workspace route registration and session grant; verify current and changed input responses, duplicate/missing query rejection, scoped-host exclusion and local/remote guard tests.
- [x] 2.2 Exercise all saved-input invalidation cases, including replacement with restored modification time and changes without notifications; verify the planned unit cases all return refresh and introduce no false unchanged result.
- [x] 2.3 Exercise real Git HEAD, working-tree and missing-object changes in isolated temporary repositories; verify the planned integration evidence and preserve all existing snapshot fixture bytes.
- [x] 2.4 Add deterministic work counters and a barrier-controlled in-flight composition test; verify zero new compositions, parsing, adapters, execution, remote fetches and writes, one validation per recorded Git query, and a hint that completes without waiting for the blocked flight.

## 3. Verify distribution and hand over the renderer work

- [x] 3.1 Extend the external packed-package smoke test with an owned workspace-host process and a temporary project; verify installed route discovery, unchanged then refresh hints after an edit, unchanged legacy contracts and absence of approval/execution writes, cleaning up only the test's own process.
- [x] 3.2 Document the route and the companion UI fallback/refresh sequence, and record operation counts before recommending any shorter poll cadence; verify documentation with `npm run docs:build` and deliver the stele-ui consumer handover without claiming the renderer UX implemented.
- [x] 3.3 Run `stele validate --change workspace-live-updates`, `stele check --change workspace-live-updates` and `npm run verify`, fixing reported implementation failures; verify anchors, planned execution, race checks, exact core coverage and packed-package smoke before requesting human implementation review.

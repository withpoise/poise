## 1. Reproduction and plan

- [x] 1.1 Inspect issue #171, the earliest pilot report, the host and pinned renderer source.
- [x] 1.2 Probe scoped, workspace and simulated remote browser implementation approval against the current source and pinned renderer; record persistence and reload outcomes.
- [x] 1.3 Compare the published rc.30 and rc.31 binaries in the same disposable browser fixture.
- [ ] 1.4 Obtain the pilot's failing request/response or reproduce its failure; identify the functional cause before claiming issue #171 fixed.
- [x] 1.5 Review and approve the evidence entries.

## 2. Scoped diagnostics

- [x] 2.1 Parse string/structured JSON, plain-text and empty/unrecognized failures with status and a useful fallback.
- [x] 2.2 Show mismatched digest guidance, preserve pending suppression, and contain a conflict refresh failure.
- [x] 2.3 Add failing-before executable JavaScript bridge regressions.

## 3. Real-host regression

- [x] 3.1 Extend the installed release browser journey to whole-change implementation approval, persistence after reload, same-root archive eligibility, and archive provenance.
- [x] 3.2 Cover scoped local, workspace local and simulated remote workspace modes, plus relevant visible refusal paths.
- [ ] 3.3 Add the pilot's exact failing path once reproduced.

## 4. Verification and review

- [x] 4.1 Run focused regressions, `npm run verify`, `npm run verify:self`, and `npm run check:changes`.
- [x] 4.2 Record investigation limits and prepare the PR for review; do not claim an unresolved pilot failure is fixed.
- [ ] 4.3 Obtain human implementation review and archive confirmation through Stele.

## Implementation
- [x] Add advisory discovery context to missing evidence messages without changing resolution.
- [x] Test outside roots, no adapter, discovered without matching anchor, missing files, resolved evidence and proposal mode.
- [x] Run focused tests, lint, typecheck and repository verification where offline dependencies permit.
- [x] Attempt the normal local commit; leave staged when the hook is blocked by the network sandbox.

## Validation results
- Focused discovery and existing linkage tests pass, including the race detector.
- All statements in evidence_discovery.go are covered by the focused tests.
- Lint, formatting, Go/TypeScript typecheck and TypeScript type coverage pass.
- Full repository verification stops in existing automatic-upload tests: httptest cannot bind [::1]:0 (operation not permitted in the network sandbox). All four coverage shards encounter that restriction before a complete coverage result.
- The normal git commit hook failed on the same loopback bind restriction in existing automatic-upload tests. No commit was created; changes remain staged. No hook was bypassed.

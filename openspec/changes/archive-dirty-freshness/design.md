## Approach
Index saved input sets by execution digest during review composition. Compare current test bytes to the recorded SHA-256 before the legacy revision early return. Assigning an empty revision before that return preserves the omitted JSON field. Existing revisionOf filtering continues to hide the uncommitted sentinel from review revision links. Verify still evaluates recorded input freshness; approval records are neither read differently nor rewritten.

Use tracked-only Git status for execution provenance, while preserving gitState's existing all-path policy for archive and other callers. Git excludes ignored files, and existing event/request exclusions still apply. Untracked test files remain covered by their input-set hashes.

Regression tests use real Git with existing fixture runners and direct review composition. Archive blockers are checked from the composed review independently of approvals and dirty-worktree blockers. Legacy evidence continues to use revision blobs. No new dependencies or schema changes.

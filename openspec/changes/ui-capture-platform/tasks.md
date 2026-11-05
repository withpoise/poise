## 1. Core contract

- [x] 1.1 Freeze rc.32 mapping and capture input digests for plans without platform and verify regression fixtures before implementation.
- [x] 1.2 Add flat platform fields, validation and inheritance; verify unit tests for web/ios/android, default overrides, omission, invalid values and nested environment rejection.
- [x] 1.3 Bind platform into existing digest and result checks; verify stale mapping/captures and explicitly planned result mismatch tests while legacy fixtures retain their digests.
- [x] 1.4 Prove the process boundary with a synthetic adapter receiving environment.platform=ios and verify the integration test passes.

## 2. Documentation and verification

- [x] 2.1 Update core plan documentation and fixtures; verify npm run docs:build.
- [x] 2.2 Inspect adapter README at a86cd9d; if necessary correct examples in a separate worktree under ~/Projects/stele/worktrees, run adapter checks and land a separate green PR; otherwise document why no adapter change is required.
- [x] 2.3 Add implementation/evidence anchors, run stele validate, npm run verify and npm run verify:self with pinned tool versions; verify required gates and document the known local renderer skip.

## 3. Landing and release

- [ ] 3.1 Push and open the fix PR, wait for every CI gate including renderer, merge using the recent PR method and record URL and merge SHA.
- [ ] 3.2 Poll gh release view languages-v0.1.0-rc.4 --repo jensvansteen/stele-languages before release preparation; after three hours absent, send STELE-PM: stuck and stop.
- [ ] 3.3 Prepare rc.33 like #183 with version/changelog updates and verified rc.4 pin, run verification, land the release-prep PR after green CI and record its merge SHA.
- [ ] 3.4 Tag rc.33, watch release.yml, confirm GitHub Packages @jensvansteen/stele-spec@0.1.0-rc.33, and report PR, merge SHA, tag, release URL and workflow run ID.

Adapter documentation follow-up: https://github.com/jensvansteen/stele-adapters/pull/27 merged as d551f4f16bb3f6aac3ffe1d3e98d7e238c6c95b8 after all CI passed. Native dispatch already reads environment.platform; runtime code is unchanged.

Local validation: npm run verify passes (core statement coverage 24320/24320, CLI tests and packed-package tests pass); npm run docs:build passes; stele validate --change ui-capture-platform passes all five evidence tests. npm run verify:self runs 551 tests: 550 pass; the sole non-pass is the known release-only renderer test-skipped. PR CI is the required renderer gate, as authorized.

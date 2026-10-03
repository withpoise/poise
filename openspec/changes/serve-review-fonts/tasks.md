## 1. Pin and release check

- [x] 1.1 Re-pin `internal/stele/review-ui.pin.json` to `review-ui-v0.1.0-rc.11` from the packed manifest and the asset SHA-256.
- [x] 1.2 Limit the pinned `full` entry's files and embed them whole in `scripts/review-ui-release.mts` and `scripts/build-go.mts`; verify `scn.reviewuiembedding.3d736acc1cc0.unit` and `.integration`.

## 2. Single-review host

- [x] 2.1 Serve the assets the `full` manifest lists, and check them before listening; verify `scn.reviewuiembedding.3b740ce6a8a2.unit` and `scn.reviewuiembedding.c40d46e9cf94.unit`.

## 3. Documentation and gates

- [ ] 3.1 Add the `CHANGELOG.md` entry under Unreleased and run `npm run docs:build`.
- [ ] 3.2 Approve the plan, then run `npm run verify` and `npm run stele -- check --change serve-review-fonts`.

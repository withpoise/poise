## 0. Plan approval

- [x] 0.1 Present the four proposed evidence levels to the maintainer, record explicit approval with `stele approve --change review-contract-enrichment --confirmed-in-chat`, and verify proposal-stage Stele verification passes

## 1. Additive review contract

- [x] 1.1 Add the changed-file, artifact-link, structured plan requirement/scenario, and restricted-Markdown-version types as additive `ReviewSnapshotV1` fields, and verify JSON omission and RC.7 compatibility cases pass
- [x] 1.2 Scan saved design and task artifacts for exact requirement Verification IDs, compose deterministic artifact links for plan and implementation requirements, and verify `scn.reviewservice.e983c5d83728.unit` passes
- [x] 1.3 Compose nested structured plan requirements and scenarios from the same parsed delta specifications as the canonical artifact text, declare restricted Markdown version 1, and verify `scn.reviewservice.c645058146f8.unit` and `scn.reviewservice.d2bce4e8106a.unit` pass

## 2. Repository changed files

- [x] 2.1 Resolve the local default-branch merge base without network access and collect committed, staged, unstaged, removed, and untracked paths with deterministic statuses, omitting the field when the base is unavailable; verify focused Git helper tests pass
- [x] 2.2 Attach the complete changed-file list to change-scoped implementation snapshots and their focused lenses, include it in the snapshot digest, and verify `scn.reviewservice.a5654c5ec0aa.integration` passes against a real temporary Git repository

## 3. Fixtures and documentation

- [x] 3.1 Extend the committed fixture project to exercise every enrichment, regenerate all canonical `ReviewSnapshotV1` fixtures, and verify the generator is byte-stable and package inspection includes the updated corpus
- [x] 3.2 Document changed-file base resolution, structured plan behavior, explicit artifact links, and restricted Markdown version 1, and verify `npm run docs:build` passes

## 4. Final verification

- [x] 4.1 Add every required `@implements` and `@verifies` anchor, run focused tests, and verify `stele validate --change review-contract-enrichment` passes with all four scenarios selected and current
- [x] 4.2 Run strict OpenSpec validation and `npm run verify`, inspect the generated evidence matrix, and verify the branch is ready for the RC.8 implementation pull request

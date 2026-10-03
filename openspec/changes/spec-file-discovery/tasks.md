## 0. Plan approval

- [x] 0.1 Present the proposed evidence levels, record approval with `stele approve --change spec-file-discovery --confirmed-in-chat` only after an explicit yes, and verify `stele verify --stage proposal --change spec-file-discovery` passes (Done 2026-10-03, bookkeeping only: the approval was already recorded before implementation. `linkage-plan.json` and `approval-log.json` hold all 7 evidence entries as approved by jensvansteen, confirmed in chat (`agent-confirmed`), on 2026-10-01 and 2026-10-02 for the two re-approved entries; `stele verify --stage proposal --change spec-file-discovery` passes with 7/7 approved.)

## 1. Specification discovery

- [x] 1.1 Add `isSpecFile` and use it in `SpecFiles` and `ArchivedSpecFiles` with `@implements req.backend.61e87e5f7061`; drop the flat-file branch of `Capability()` and `capabilityOf()` and update the two path tests; verify `scn.backend.91d3cf6d3052.unit` and `scn.backend.6a9f86eea401.unit` pass
- [x] 1.2 Restrict `declaredIdentities` to specification files, and verify `scn.backend.2924d9289e3e.unit` passes
- [x] 1.3 Verify `stele ids` and `stele annotate` leave README bytes unchanged with `scn.backend.41f33a0e2776.unit`; leave `IdentityFiles` broad
- [x] 1.4 Search remaining `.md` walks under `openspec/` (index, LSP, review plan artifacts, migrate, summary) and confirm each reaches specifications only through the backend

## 2. Project snapshot folders

- [x] 2.1 Add `ProjectFolder` and `ProjectReadme`, compose `folders` in `internal/stele/project_folders.go` with `@implements req.projectsnapshot.c4699b7984e9`, include them in the digest, strip README text from outline and capability pages, and verify `scn.projectsnapshot.b82cb6dcf197.unit`, `scn.projectsnapshot.69379e6fefb6.unit`, and `scn.projectsnapshot.f7062a5a724c.unit` pass
- [x] 2.2 Add a README-only folder, a root README, and a README beside a spec to `fixtures/project-snapshot/v1/projects/bookshop`, regenerate the fixtures, and keep `TestCommittedFixturesAreCurrent` green

## 3. Documentation and release

- [x] 3.1 Document `folders` in `docs/reference/project-snapshot.md` and specification discovery (only `spec.md`) in the OpenSpec/spec-format docs
- [x] 3.2 Add a CHANGELOG "Unreleased" entry, including the removed flat `specs/<name>.md` form and that `Verification-ID` lines outside `spec.md` no longer declare identities
- [x] 3.3 Run targeted Go tests and lint for touched files, `stele check --change spec-file-discovery`, and push

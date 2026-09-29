## 1. Fixtures

- [x] 1.1 Add the Playwright runner fixture project, the captured report, and the report schema under `fixtures/test-runner/v1/`.
- [x] 1.2 Add the UI fixture project with one flow scope, `members.json`, and the request, inventory, and result schemas under `fixtures/ui-adapter/v1/`.

## 2. Generator

- [x] 2.1 Add `tools/adapterfixtures`: copy and commit each project deterministically, run `stele test` and `stele ui discover`, `ui approve`, `ui capture` with itself as runner and adapter, normalize paths, and write or `--check` the recorded files.
- [x] 2.2 Test the recorded files, a stale file, the committed files, and the #53 sentinel.

## 3. Package and documentation

- [x] 3.1 Ship both directories in the package and check them in the packed-package test.
- [x] 3.2 Document the fixtures in the UI verification guide, the CLI reference, the architecture page, and the changelog.
- [x] 3.3 Run `npm run verify` and `npm run docs:build`.

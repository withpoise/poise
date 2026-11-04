# Verification

Verified in the authorized worktree on 2026-11-04 after the user authorized downloading the pinned adapters. The release archive and its published checksum were downloaded through the configured interactive-zsh GitHub wrapper into this worktree's cache. `npm run languages:stage` verified the archive against the committed pin and staged the adapters. No authentication configuration was changed.

Go commands used `MISE_GO_VERSION=1.24.13 mise exec --` and `GOCACHE=/private/tmp/stele-kotlin-go-cache`. Lint used the installed `MISE_GOLANGCI_LINT_VERSION=2.13.2` and `GOLANGCI_LINT_CACHE=/private/tmp/stele-kotlin-lint-cache`. Tests ran with the sandbox escalation needed for runtime caches and local test servers.

## Passing checks

- `npm run verify`: passed, including Go/TypeScript lint (0 Go lint issues), formatting, Go vet, TypeScript checking, type coverage, race-enabled Go coverage, native build, CLI tests, and package integration tests.
- Core Go coverage: all 1,576 top-level tests passed in four shards of 394; 100.0% statement coverage (24,257 / 24,257). The tools test packages also passed.
- TypeScript type coverage: 100.00% (11,901 / 11,901).
- CLI Node tests: 66 passed, 0 failed, 2 skipped (release-only renderer archive checks).
- Package integration suite: passed (`go test -race -timeout=30m -tags=integration ./tests`).
- `npm run docs:build`: passed.
- `node node_modules/@fission-ai/openspec/bin/openspec.js validate kotlin-external-imports --strict`: passed.
- `go run ./cmd/stele check --change kotlin-external-imports`: passed strict validation, IDs, annotations, plan approval, linkage, and 2/2 selected unit tests. The task's jensvs approval was recorded through `stele approve --confirmed-in-chat --expect-digest ... --by jensvs --no-start`; its generated approval log, event, and plan metadata are retained.
- Focused Kotlin/Swift regression run from the initial implementation: 3 passed, 0 failed.
- `git diff --check`: passed.

## Initial offline attempts

Before the adapters were available, `go test -json -timeout=30m ./...` recorded 282 test/subtest passes and 196 failures; recursive selection also included two intentionally invalid adapter fixture packages that fail setup/build. The repository package selection recorded 280 passes and 196 failures with missing adapters. The successful full repository verification above supersedes those environmental failures; raw `./...` remains unsuitable because it includes the intentionally invalid fixtures.

The initial local commit attempt failed in pre-commit while downloading the missing adapters offline. After network authorization and successful verification, the local conventional commit is made with the unchanged hooks enabled; pre-commit runs the repository's `npm test` gate again. No hook bypass, push, tag, release, or remote write is part of this task.

The broader Gradle-build rule remains deferred as described in design.md.

## Why

The first pilot of Stele 0.1.0-rc.9 in a TypeScript pnpm monorepo (Vitest, `node --test`, and Playwright evidence) reported friction that blocks everyday use. Most declarations reviewers care about are `const` declarations, which cannot carry `@implements`. Anchors above long JSDoc blocks silently fail to attach. Formatter-wrapped test titles cannot be anchored. `stele test` followed by `stele verify` reports every scenario as not run. The verify summary shows every test passed next to an overall verdict of not run. Wrapper commands for long Playwright runs lack an environment and a sign of life. `stele init` writes `"change": ""`, leaves Claude Code without the skills when `.claude/skills` exists, and the packed manifest ships development scripts. The approval fix text invites agents to approve.

## What Changes

- Resolve TypeScript code anchors to variable (`const`, `let`, `var`), type, interface, enum, default-exported, generator, and abstract declarations, on the line that names them.
- Skip comment lines of any length between an anchor and its declaration, still skipping at most six blank lines.
- Read test and describe titles that a formatter wrapped onto the next line.
- Store the evidence of every `stele test` run without `--evidence-file`, merged into `artifacts/test-results.json`.
- Count scenarios without execution on the report's test execution line and mark it as a warning.
- Add a strictly decoded `env` map to runner entries, pass `STELE_TEST_FILE` and `STELE_TEST_NAMES` to configured runners, and print a `RUNNING` heartbeat every 30 seconds while a batch runs.
- `stele init`: omit an empty `change`, and link each skill into an existing `.claude/skills` directory.
- Strip development scripts from the packed `package.json`.
- Ask a human to approve in the `PLAN_UNAPPROVED` and `UI_MAPPING_UNAPPROVED` fix text.

## Capabilities

### New Capabilities

- `distribution`: What the packed npm package's manifest contains.

### Modified Capabilities

- `ts-anchors`: declaration kinds, comment skipping, and wrapped titles (added requirements).
- `execution`: evidence storage of whole-scope runs (added requirement).
- `terminal-report`: scenarios not run on the test execution line (added requirement).
- `test-runners`: runner environments and batch heartbeats (added requirements; the capability is introduced by the `configurable-test-runners` change).
- `init`: no empty default change (added requirement).
- `workflow-schema`: skill links into an existing `.claude/skills` directory (modified requirement).
- `verification-strategy`: approval guidance (added requirement).

## Impact

- Anchors that were unresolved because they preceded a `const` or a long comment now resolve; link-index and report output change only for them.
- `stele test` without `--evidence-file` writes `artifacts/test-results.json`.
- Configured runners' processes get three kinds of new environment variables; the built-in Node runner is unchanged.
- The packed manifest changes; `prepack` strips it and `postpack` restores the repository's file.
- No change to evidence schemas, plans, approvals, or exit codes.

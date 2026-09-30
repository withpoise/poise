<!-- stele: spec v1 -->
## Purpose

Finish a change only through core: core decides from saved repository state whether a change may be archived, archives it only at the implementation review a human approved, and keeps every piece of history.

## ADDED Requirements

### Requirement: Compute archive eligibility in core
Verification-ID: req.changearchive.7aba6611ea54

The archive service SHALL compute, from the saved repository state of one active change, an eligibility result `{ eligible, digest, blockers }`. `digest` SHALL be the digest of the change's current whole-change implementation review snapshot, as `stele review --change <change> --json` reports it. Each blocker SHALL have a stable `code`, a human-readable `message`, and, when one exists, a `target` naming the evidence entry, scenario, requirement, decision, or path it concerns. The change SHALL be eligible exactly when there is no blocker. The service SHALL report every blocker that applies, in a deterministic order, from these conditions:

- `PLAN_UNAPPROVED` for each verification-plan entry without a current approval, including an approval the project's `approval.agents` policy refuses, and `PLAN_APPROVAL_STALE` for each entry whose approval no longer matches;
- `EVIDENCE_FAILED`, `EVIDENCE_NOT_RUN`, and `EVIDENCE_STALE` for each evidence entry whose stored run failed, has no run, or is stale for its current inputs or test sources;
- `CHECK_FAILED` for each other error that `stele check --change <change>` reports;
- `REVIEW_MISSING` when no implementation-phase human review decision `approved` exists for the whole change, `REVIEW_STALE` when the newest such decision was recorded against another digest, and `REVIEW_CHANGES_REQUESTED` for each implementation-phase `changes-requested` decision on the change, at any selection, recorded after that approval;
- `WORKTREE_DIRTY` for each uncommitted path in the change's directory, in the current specification of a capability the change touches, or among the change's changed files.

Eligibility SHALL NOT be inferred from task completion, from a plan approval alone, or from a renderer. Computing it SHALL write nothing. An unknown or archived change SHALL be an error, not a blocker.

#### Scenario: Report an eligible change
Verification-ID: scn.changearchive.f72656fc4676

- **WHEN** a change's plan is approved, `stele check --change <change>` passes, every evidence entry passed on current inputs, the newest implementation decision for the whole change is `approved` at the current digest, and its files are committed, and `stele archive --change <change> --dry-run --json` runs
- **THEN** it prints `eligible: true`, the digest that `stele review --change <change> --json` reports, and no blockers, exits with code `0`, and changes no file

#### Scenario: Block on the verification plan
Verification-ID: scn.changearchive.3646e5f8ca7c

- **WHEN** one plan entry of the change has no approval, another's approval is stale, and the project sets `"approval": { "agents": false }` while a third carries an approval with `via: agent-confirmed`
- **THEN** the result is not eligible and lists `PLAN_UNAPPROVED` for the first and third entries and `PLAN_APPROVAL_STALE` for the second, each targeting its evidence ID

#### Scenario: Block on failing or stale evidence
Verification-ID: scn.changearchive.6ff7a86217fb

- **WHEN** one evidence entry's last run failed, one has never run, one passed before its test source changed, and `stele check --change <change>` reports an anchor error
- **THEN** the result lists `EVIDENCE_FAILED`, `EVIDENCE_NOT_RUN`, and `EVIDENCE_STALE` for those entries and `CHECK_FAILED` for the anchor error

#### Scenario: Block on the human review
Verification-ID: scn.changearchive.3696890315c3

- **WHEN** the change has no implementation decision, or its newest whole-change approval was recorded against an older digest, or a `changes-requested` decision on one of its scenarios was recorded after the approval at the current digest
- **THEN** the result lists `REVIEW_MISSING`, `REVIEW_STALE`, or `REVIEW_CHANGES_REQUESTED` respectively, the last targeting the scenario of that decision

#### Scenario: Block on uncommitted files
Verification-ID: scn.changearchive.54a74d5bd31f

- **WHEN** a delta specification of the change and an implementation file it changed have uncommitted edits, while an unrelated file elsewhere in the project is also modified
- **THEN** the result lists `WORKTREE_DIRTY` for the two change paths only

### Requirement: Archive a change only at the reviewed digest
Verification-ID: req.changearchive.c6ddece3b48c

The archive service SHALL archive a change only when given an expected digest. Holding the project's mutation lock, it SHALL recompute eligibility. When the current digest differs from the expected one, it SHALL refuse with a stale conflict that names the current digest. When blockers apply, it SHALL refuse with those blockers. A refusal SHALL write nothing. Otherwise it SHALL run the bundled pinned OpenSpec `archive <change> --yes`, then restore the Stele annotation and targets of the current specifications as `stele annotate --specs --targets-from <archive-dir>` does, and report the archive directory it created and the current specification files it updated. When OpenSpec fails, the service SHALL report its output and SHALL NOT run the repair.

Archiving SHALL NOT delete or rewrite an earlier archived change, and SHALL NOT delete the change's plan, approval log, or any recorded review decision: the archive directory SHALL hold every file of the change directory unchanged. Archiving SHALL NOT commit.

#### Scenario: Archive an eligible change
Verification-ID: scn.changearchive.a3f7c7ce034c

- **WHEN** an eligible change is archived at its current digest in a project that already has an archived change and recorded review decisions
- **THEN** OpenSpec moves the change to `openspec/changes/archive/<date>-<change>/` with every file byte-identical, including `linkage-plan.json` and `approval-log.json`, the current specifications contain the change's requirements with their Verification-IDs and the Stele annotation, `stele validate --specs` passes, the earlier archived change and `artifacts/review.json` are byte-identical, and the result names the archive directory

#### Scenario: Refuse an archive at a stale digest
Verification-ID: scn.changearchive.3dde2c09af7e

- **WHEN** a delta specification of an otherwise eligible change is edited and committed after the digest was shown, and the archive runs with that digest
- **THEN** it refuses with a stale conflict naming the current digest, and no file changes

#### Scenario: Refuse to archive a blocked change
Verification-ID: scn.changearchive.b238359747b2

- **WHEN** the archive runs at the current digest of a change with an unapproved plan entry
- **THEN** it refuses with the `PLAN_UNAPPROVED` blocker, OpenSpec is not run, and no file changes

### Requirement: Archive from the command line
Verification-ID: req.changearchive.540af75d581b

The `stele archive --change <change>` command SHALL use the archive service. `--dry-run` SHALL print the eligibility result, write nothing, and exit with `0` when eligible and `1` when blocked. `--json` SHALL print the eligibility or archive result as canonical JSON. Without `--dry-run`, the command SHALL decide with the confirmation rules of `stele approve`:

- in an interactive terminal it shows the eligibility result and digest and asks for confirmation before archiving at the shown digest;
- `--yes` with `--expect-digest <digest>` archives without a prompt;
- `--confirmed-in-chat` with `--expect-digest <digest>` records that a human confirmed the archive in an agent conversation;
- otherwise it archives nothing and exits with code `2`.

When the project sets `"approval": { "agents": false }`, it SHALL accept only an interactive terminal and SHALL refuse `--confirmed-in-chat` and non-interactive use with the human-only approval message. A blocked change or a stale digest SHALL exit with code `1`.

#### Scenario: Show a blocked change without archiving
Verification-ID: scn.changearchive.180362303f2d

- **WHEN** `stele archive --change <change> --dry-run` runs for a change with blockers
- **THEN** it lists each blocker's code, target, and message and the digest, exits with code `1`, and changes no file

#### Scenario: Refuse to archive without a confirmation
Verification-ID: scn.changearchive.30ebdd8a368d

- **WHEN** `stele archive --change <change>` runs without an interactive terminal and without `--yes` or `--confirmed-in-chat`, or with one of them but without `--expect-digest`
- **THEN** it archives nothing, explains how to confirm, and exits with code `2`

#### Scenario: Refuse an agent archive in a human-only project
Verification-ID: scn.changearchive.b55e43bfcf0e

- **WHEN** the project sets `"approval": { "agents": false }` and `stele archive --change <change> --confirmed-in-chat --expect-digest <digest>` runs for an eligible change
- **THEN** it archives nothing, prints the human-only approval message, and exits with code `2`

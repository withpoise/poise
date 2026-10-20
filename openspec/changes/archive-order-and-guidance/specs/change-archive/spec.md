<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Say what clears each archive blocker
Verification-ID: req.changearchive.3de4bafac5b3

The text output of `stele archive --dry-run`, and of a refused `stele archive`, SHALL group the blockers by code in the order the codes first appear, print each code with its count, then one line saying what clears blockers of that code, then at most five of its blockers with their targets and messages, and `… N more (--json)` for the rest. The line SHALL name the command for the change: `stele approve` for plan blockers; `stele test` (and `stele ui capture` for UI scopes) for evidence blockers, saying for evidence that has no stored run that runs are stored in `artifacts/`, which Git does not share; `stele check` for check findings; and for a missing or stale implementation review, that a person approves it in the browser with `stele open --change <change> --phase implementation` after the tests pass, because no terminal command records it. The JSON output SHALL list the blockers of an eligible change as an empty list.

#### Scenario: Group blockers and say what clears them
Verification-ID: scn.changearchive.3c48d973026d
- **WHEN** a change has one check finding and seven pieces of evidence without a stored run, and `stele archive --change c --dry-run` runs
- **THEN** it prints `CHECK_FAILED ×1` with the `stele check --change c` line and its finding, then `EVIDENCE_NOT_RUN ×7` with the `stele test --change c` line, five of the seven, and `… 2 more (--json)`, and for an eligible change `--json` prints `"blockers": []`

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Name selected validation paths in human output
Verification-ID: req.terminalreport.a056460c36c7

A path-scoped validation report SHALL name the normalized selected paths deterministically in its header, alongside selected targets when present, and SHALL list only the selected capabilities and their applicable evidence. Rerun guidance SHALL retain path selection when recommending a supported path-scoped validation command. Without paths the human output SHALL remain unchanged. Machine-readable schemas SHALL remain unchanged.

#### Scenario: Identify selected paths deterministically
Verification-ID: scn.terminalreport.3a79dfa215cc
- **WHEN** equivalent path selections are supplied in different orders and with duplicates, together with a target selection
- **THEN** the report names the normalized paths once in deterministic order and names the selected target

#### Scenario: Preserve selected rerun guidance
Verification-ID: scn.terminalreport.8aef26ab4208
- **WHEN** a path-scoped validation report recommends rerunning validation for failed selected evidence
- **THEN** its validation command retains the selected paths and does not suggest unsupported path options on other commands

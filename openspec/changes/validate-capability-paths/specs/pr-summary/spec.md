<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Identify path-scoped validation summaries
Verification-ID: req.prsummary.b6ff4e6f0c49

Markdown and GitHub step summaries of path-scoped validation SHALL name the normalized selected paths deterministically and summarize the selected behavior, so the result cannot be mistaken for validation of all current specifications. Without paths, summary output SHALL remain unchanged.

#### Scenario: Label a partial validation summary
Verification-ID: scn.prsummary.a3cc3880bf88
- **WHEN** path-scoped validation writes a Markdown summary and a GitHub step summary
- **THEN** both name the selected paths and summarize only the selected behavior

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Never invite agents to approve on their own
Verification-ID: req.verificationstrategy.93b7bcbcfbd6

The fix guidance of `PLAN_UNAPPROVED` and `UI_MAPPING_UNAPPROVED` SHALL ask a human to review and approve the plan with the approval command, and SHALL state that an agent never approves without the human's explicit yes. It SHALL NOT name `--confirmed-in-chat` or another command for an agent to run.

#### Scenario: Ask a human to approve
Verification-ID: scn.verificationstrategy.1a9227d92021

- **WHEN** a report shows `PLAN_UNAPPROVED` or `UI_MAPPING_UNAPPROVED`
- **THEN** the fix line asks a human to review and approve with `stele approve` or `stele ui approve`, says that an agent never approves without the human's explicit yes, and does not mention `--confirmed-in-chat`

# Planned-screens approvals

Human: **jensvs**, authorisation relayed in this thread for **13 November 2026, approximately 12:56 Europe/Paris**. See approval-context.md. Recorded using Stele’s normal command, not by editing approval JSON.

Review digest: `sha256:d0a954bda1d89e793bfe706a8dfae5e0e4d90b2d5fa6e37e60b4c610f59dc81f`.

Command: `stele approve --change planned-screens --confirmed-in-chat --expect-digest sha256:d0a954bda1d89e793bfe706a8dfae5e0e4d90b2d5fa6e37e60b4c610f59dc81f --by jensvs`.

## Reviewed evidence

```text
Plan approval, change planned-screens
2 entries to decide: 2 unapproved · 2 unit

design-coverage · openspec/changes/planned-screens/specs/design-coverage/spec.md
  Requirement: Retain planned screens without designs (req.designcoverage.ead23c685814)
    Scenario: Review a wholly undesigned member (scn.designcoverage.e445097a5d17)
      - **WHEN** a screen is planned with an empty design reference
      - **THEN** it remains visible as missing in each applicable variant according to scope policy
      ○ scn.designcoverage.e445097a5d17.unit · unit · unapproved
          Rationale: Direct composition or validation with local fixtures proves the state and message without an external service.
          Placement: internal/stele/ui_coverage_test.go and review_host_media_test.go (advisory)
    Scenario: Explain an invalid UI plan (scn.designcoverage.ea83cb60ee6a)
      - **WHEN** a UI plan has an invalid design.digest or unsupported version
      - **THEN** the review host returns the plan diagnostic instead of a successful empty review
      ○ scn.designcoverage.ea83cb60ee6a.unit · unit · unapproved
          Rationale: Direct composition or validation with local fixtures proves the state and message without an external service.
          Placement: internal/stele/ui_coverage_test.go and review_host_media_test.go (advisory)

Review digest: sha256:d0a954bda1d89e793bfe706a8dfae5e0e4d90b2d5fa6e37e60b4c610f59dc81f
Approve exactly these entries: stele approve --change planned-screens --all --expect-digest sha256:d0a954bda1d89e793bfe706a8dfae5e0e4d90b2d5fa6e37e60b4c610f59dc81f

Statements (a requirement with all of its evidence):
  pending            req.designcoverage.ead23c685814  sha256:803ed257fd3877650aca7b6125a7d81edf2186dc816f596c60b51614477d8578  Retain planned screens without designs
```

## Recording result

```text
✓ approved scn.designcoverage.e445097a5d17.unit by jensvs (via agent-confirmed)
✓ approved scn.designcoverage.ea83cb60ee6a.unit by jensvs (via agent-confirmed)
Recorded decision sha256:9cbff6dfa68f214f72548467a10719bb91a16b2b0a73fac9c80985f1e3ba488b in approval-log.json
Review digest now: sha256:24598a7bf1edd12e5a65b0dc09791df6def6cbd96b7121818f099471a5ff7733
```

The generated linkage-plan.json approvals, approval-log.json decisions and events (where supported by the pinned Stele) are the authoritative records. This does not sign an implementation review, approve UI mappings or authorise a release.

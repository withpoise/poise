<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Report linkage and execution verdicts separately
Verification-ID: req.verify.27a52b8cfbd6

Verification reports SHALL contain a `verdicts` object with a `linkage` verdict from the diagnostics, an `execution` verdict from the current evidence, and an `overall` verdict. Linkage SHALL include the UI plan, UI approval, and UI anchor diagnostics.

When the scope has a UI verification plan, the object SHALL also contain a `ui` verdict from the current UI capture results, with one of these values:

- `failed` when any required capture failed;
- `stale` when any required capture is stale;
- `unavailable` when any required capture is unavailable;
- `not-run` when any required capture has no result;
- `passed` only when every required capture passed.

When several apply, the first value in that list SHALL be reported. When the scope has no UI plan, the `ui` verdict SHALL be absent and the report SHALL be unchanged.

In the implementation stage, the `overall` verdict:

- SHALL be `fail` when linkage fails, execution failed, or `ui` is `failed`;
- SHALL be `pass` only when linkage passes, execution passed, and `ui` is absent or `passed`;
- SHALL otherwise be `incomplete`.

A UI verdict SHALL never change the `execution` verdict or any scenario's execution outcome. The top-level `verdict` field SHALL equal the overall verdict.

When the scope has targeted specifications, the report SHALL also contain a `targets` object. For each covered target, ordered by name, it SHALL hold that target's `linkage`, `execution`, and `overall` verdicts, computed from that target's evidence and diagnostics. It SHALL add a `ui` verdict for a target that has UI verification scopes, folded in the same way. A scope without targeted specifications SHALL have no `targets` field. `stele validate` SHALL require a `passed` UI verdict in addition to its existing checks when the scope has a UI plan. Human output SHALL name each verdict, including the UI verdict when present.

#### Scenario: Separate a failed execution from passing linkage
Verification-ID: scn.verify.140b21cbc3f0

- **WHEN** an implementation report has no linkage errors and its current evidence records a failed scenario
- **THEN** the report has linkage `pass`, execution `failed`, and overall and `verdict` `fail`, and the human summary names the execution failure

#### Scenario: Treat missing evidence as an incomplete overall verdict
Verification-ID: scn.verify.a7ae8afade0a

- **WHEN** an implementation report has no linkage errors and no current evidence
- **THEN** the report has linkage `pass`, execution `not-run`, and overall and `verdict` `incomplete`

#### Scenario: Report verdicts per target
Verification-ID: scn.verify.05d59c6b97af
- **WHEN** an implementation report covers targets `api` and `web`, every `api` test passes, and one `web` test fails
- **THEN** the `targets` object has overall `pass` for `api` and execution `failed` and overall `fail` for `web`, and the top-level `verdict` is `fail`

#### Scenario: Keep a visual mismatch apart from passing behavior
Verification-ID: scn.verify.4394ef644471
- **WHEN** an implementation report has passing linkage and passing execution, and one required capture failed
- **THEN** the report has execution `passed`, ui `failed`, and overall `fail`, every scenario keeps its passing execution outcome, and the human summary names the failed capture separately from test execution

#### Scenario: Keep failing behavior failed despite matching captures
Verification-ID: scn.verify.b20a6703b8c8
- **WHEN** every required capture passed and a scenario's behavioral test failed
- **THEN** the report has ui `passed`, execution `failed`, and overall `fail`

#### Scenario: Treat an unavailable UI provider as incomplete
Verification-ID: scn.verify.f13c27a61a95
- **WHEN** linkage and execution pass and a required capture is `unavailable`
- **THEN** the report has ui `unavailable` and overall `incomplete`, names the unavailable provider, and every scenario without a linked UI scope keeps its own outcome

#### Scenario: Omit the UI verdict without a UI plan
Verification-ID: scn.verify.d75b2b5656e1
- **WHEN** a scope has no UI verification plan
- **THEN** its report contains no `ui` verdict and no other field this change introduces

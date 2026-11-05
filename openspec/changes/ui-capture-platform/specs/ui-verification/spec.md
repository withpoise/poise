<!-- stele: spec v2 -->
## ADDED Requirements

### Requirement: Carry capture platforms from UI plans to adapters
<!-- id: req.uiverification.4ec46d0ae456 -->

UI scope defaults and variants SHALL accept optional `platform` with exactly `web`, `ios`, or `android`. A variant's platform SHALL override the default; omission in both SHALL leave the resolved platform absent. Unknown platform values SHALL produce `UI_PLAN_INVALID`. Capture requests SHALL include the resolved platform in each capture's `environment.platform`. A planned platform SHALL participate in UI mapping digests and capture freshness, and an observed platform that differs from an explicitly planned platform SHALL produce `UI_RESULT_ENVIRONMENT_MISMATCH`. Plans omitting platform SHALL preserve their prior mapping and capture input digests and approval validity. Nested variant `environment` SHALL remain invalid; platform SHALL follow the existing flat environment field convention.

#### Scenario: Resolve platform inheritance and overrides
<!-- id: scn.uiverification.03107224c826 -->

- **WHEN** defaults specify `ios` and variants omit platform or override it with `android` or `web`
- **THEN** the resolved platforms are respectively `ios`, `android`, and `web`

#### Scenario: Reject unsupported planned platforms
<!-- id: scn.uiverification.45fc678f5ec8 -->

- **WHEN** a default or variant specifies a platform outside `web`, `ios`, and `android`
- **THEN** plan validation reports `UI_PLAN_INVALID` naming the invalid field

#### Scenario: Deliver an iOS platform to the adapter
<!-- id: scn.uiverification.efdbfba360fc -->

- **WHEN** capture runs for a variant specifying `platform: "ios"`
- **THEN** the external adapter receives `environment.platform` equal to `ios` for that variant's captures

#### Scenario: Bind explicit platform changes to approval and results
<!-- id: scn.uiverification.7c773675325c -->

- **WHEN** an approved mapping's planned platform changes
- **THEN** its mapping digest changes, approval and prior captures become stale, and a newly submitted result with a different platform fails with `UI_RESULT_ENVIRONMENT_MISMATCH`

#### Scenario: Preserve legacy platform omission
<!-- id: scn.uiverification.603fde07dfaa -->

- **WHEN** a plan omits platform from defaults and variants
- **THEN** platform stays absent in capture requests, mapping and input digests retain their pre-change values, existing approvals remain valid, and provider-reported platform remains unconstrained

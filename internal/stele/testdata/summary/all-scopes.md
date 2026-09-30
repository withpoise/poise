| Stele scope | Verdict |
|---|---|
| current specifications | **PASSED** · 1 warning |
| change `broken` | **FAILED** — linkage (anchors) (1 unimplemented requirement, 1 untested scenario) · 2 warnings |
| change `draft` | **FAILED** — could not be checked; see the job log |
| change `example` | **PASSED** · 1 warning |

**FAILED** 2 of 4 scopes failed · check: verification-ids (change draft has no delta specs), annotations (2 files without a valid annotation; run \`stele annotate\`)

#### change `broken` · FAILED

**FAILED** — linkage (anchors) (1 unimplemented requirement, 1 untested scenario) · 2 warnings

Linkage **fail** · Tests **not run** · Human review **not reviewed**

**Needs attention**

- ✗ `LINK_CODE_MISSING` ×1 — No code has \`@&#8203;implements\` for a requirement.
  - `req.broken.111111111111` Broken `openspec/changes/broken/specs/broken/spec.md:1`
- ✗ `LINK_TEST_MISSING` ×1 — No test has \`@&#8203;verifies\` for a scenario.
  - `scn.broken.222222222222` Broken `openspec/changes/broken/specs/broken/spec.md:3`
- ! `PLAN_V1_DEPRECATED` ×1 — The linkage plan uses schema version 1, supported until 0.2.0.
  - `artifacts/linkage-plan.json:1`
- ! `SPEC_ANNOTATION_MISSING` ×1 — A specification file has no Stele annotation.
  - `openspec/changes/broken/specs/broken/spec.md:1`

**Behavior delta**

<details><summary><b>broken</b> · +1 ~0 −0 requirements · +1 ~0 −0 scenarios</summary>

| | Behavior | Plan | Evidence |
|---|---|---|---|
| `+` | **Requirement:** Broken `req.broken.111111111111` |  |  |
| `+` | ↳ Broken `scn.broken.222222222222` | – | not run |

</details>

#### change `draft` · FAILED

**FAILED** — could not be checked; see the job log

#### change `example` · PASSED

**PASSED** · 1 warning

Linkage **pass** · Tests **passed** · Human review **not reviewed**

**Needs attention**

- ! `PLAN_V1_DEPRECATED` ×1 — The linkage plan uses schema version 1, supported until 0.2.0.
  - `artifacts/linkage-plan.json:1`

**Behavior delta**

<details><summary><b>demo</b> · +0 ~1 −0 requirements · +0 ~0 −0 scenarios</summary>

| | Behavior | Plan | Evidence |
|---|---|---|---|
| `~` | **Requirement:** Return value `req.demo.aaaaaaaaaaaa` |  |  |
| `=` | ↳ Value is returned `scn.demo.bbbbbbbbbbbb` | – | passed |

</details>

<details><summary>current specifications · PASSED</summary>

**PASSED** · 1 warning

Linkage **pass** · Tests **passed** · Human review **not reviewed**

**Needs attention**

- ! `SPEC_ANNOTATION_MISSING` ×1 — A specification file has no Stele annotation.
  - `openspec/specs/demo/spec.md:1`

**Capabilities**

- **demo** · 1 requirement · 1 scenario · 1 passed

</details>

<sub>stele 0.0.0-dev</sub>

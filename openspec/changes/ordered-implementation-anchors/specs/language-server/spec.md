<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Present ordered implementation flows
Verification-ID: req.languageserver.80fca8e387f2
When a requirement has ordered or described implementation anchors, its hover card and summary presentation SHALL show an `Implementation flow` section ordered numerically, with each step's contributor description, declaration selector, and workspace-relative location. Contributors that share a step SHALL be grouped under it. Described unnumbered contributors SHALL follow the ordered steps. Hovering an anchor SHALL also show that anchor's step and description. Definition and reference requests SHALL keep returning every physical anchor location, each once, using their existing deterministic location order.

#### Scenario: Review a requirement's code flow
Verification-ID: scn.languageserver.a73f2c02b07d
- **WHEN** a requirement has steps 1 and 3 and two contributors at step 2
- **THEN** hovering its heading shows steps 1, 2, and 3 in order, both step-2 contributors, and every available description and location

#### Scenario: Hover one flow anchor
Verification-ID: scn.languageserver.383f28b505fc
- **WHEN** the cursor is on a step-2 implementation anchor with a description
- **THEN** the hover shows the linked requirement text together with `Step 2` and that description

#### Scenario: Navigate all contributors
Verification-ID: scn.languageserver.1a2fca77157d
- **WHEN** a requirement has two contributors at one step and another contributor at a later step
- **THEN** definition and reference requests return all three anchor locations once

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Export specification links
Verification-ID: req.linkindex.ce69c97ad037
The link index SHALL give every requirement that declares `Relies on:` lines a `reliesOn` list, and every requirement that an indexed requirement relies on a `reliedOnBy` list, as the `spec-links` capability defines links. Each `reliesOn` entry SHALL carry the named ID, the title written on the line or `null`, and a status of `linked` or `unknown`; a `linked` entry SHALL also carry the relied-on requirement's scope, capability path, title, and source location, resolved as verification resolves it. Each `reliedOnBy` entry SHALL carry the relying requirement's ID, scope, capability path, title, and source location. `reliesOn` SHALL follow line order, and `reliedOnBy` SHALL follow the index's scope order, then path, then line. A requirement without links in a direction SHALL have no field for it. Links SHALL be computed by one in-process component used by verification, the index, and the review service, which a later project-wide snapshot can reuse, and `--target` SHALL NOT narrow them.

#### Scenario: Index links in both directions
Verification-ID: scn.linkindex.b2a2eb482b8f
- **WHEN** `stele index --change <change>` runs for a change whose `apps/web/screen` requirement relies on a current `domain/rules` requirement and on an ID that no specification declares
- **THEN** the change's requirement has a `reliesOn` list with the rules requirement as `linked` with scope `specs`, capability path `domain/rules`, title, and location, followed by the undeclared ID as `unknown` without a location, and the rules requirement has a `reliedOnBy` list naming the change's requirement with the change ID as its scope

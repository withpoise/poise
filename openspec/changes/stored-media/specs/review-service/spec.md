<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Present test attachments with their executions
Verification-ID: req.reviewservice.b76a884310f0
An implementation-phase review snapshot SHALL present, with each stored execution of a test it shows, the attachments that the stored evidence records for that execution, in the evidence's order: each with its name, content type, repository-relative path, and, when recorded, its digest and byte size. It SHALL NOT present a `remote` object, a link, or an attachment's content. An attachment without a digest SHALL be presented without one, so a client can tell that it cannot be requested by digest. A plan-phase snapshot SHALL present no attachments. Attachments SHALL be part of the snapshot's content and digest like the rest of the stored execution, and a snapshot of evidence without attachments SHALL be byte-identical to the snapshot before this requirement.

#### Scenario: Show a Playwright video and trace beside the test that recorded them
Verification-ID: scn.reviewservice.db23fa27cea1
- **WHEN** an implementation-phase review is requested for a scenario whose stored evidence has one Playwright execution with a video and a trace attachment that carry digests, and another execution whose attachment has none
- **THEN** the first execution presents both attachments with name, content type, path, digest, and bytes in the evidence's order, the second presents its attachment without a digest, no `remote` object or URL appears, and the plan-phase review of the same change presents no attachments

#### Scenario: Keep snapshots without attachments unchanged
Verification-ID: scn.reviewservice.9d9b2be674c8
- **WHEN** the canonical review snapshot fixtures, whose evidence has no attachments, are composed again
- **THEN** they are byte-identical to the committed fixtures, digests included

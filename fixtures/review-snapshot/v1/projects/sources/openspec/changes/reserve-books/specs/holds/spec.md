<!-- stele: spec v2 -->
## ADDED Requirements

### Requirement: Reserve books for a customer
<!-- id: req.holds.3c4d5e6f7a8b -->
<!-- source: legacy reserve rule legacy:app/models/hold.rb#L1-L8 -->
<!-- source: refactor hold_days (schema/shop/hold-config.ts) -->
The system SHALL reserve each requested book for the customer while copies are in stock.

#### Scenario: Reserve from several copies
<!-- id: scn.holds.4d5e6f7a8b9c -->
<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->
- **WHEN** a book is reserved of which 3 copies are in stock
- **THEN** 2 copies stay available on the shelf

#### Scenario: Reserve the last copy
<!-- id: scn.holds.5e6f7a8b9c0d -->
<!-- source: none inferred from the legacy admin UI -->
<!-- source: notion stock glossary https://www.notion.so/acme/stock-glossary -->
- **WHEN** a book is reserved of which 1 copy is in stock
- **THEN** no copy stays available and the copy is held for the customer

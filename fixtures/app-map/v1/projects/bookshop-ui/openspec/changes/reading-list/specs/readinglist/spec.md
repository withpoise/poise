<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Keep a reading list
Verification-ID: req.readinglist.0d1e2f3a4b5c

The storefront SHALL let a reader keep an ordered list of books to read next.

#### Scenario: Add a book to the list
Verification-ID: scn.readinglist.1e2f3a4b5c6d

- **WHEN** a reader adds a book to the reading list
- **THEN** the book appears on the list

#### Scenario: Reorder the list
Verification-ID: scn.readinglist.2f3a4b5c6d7e

- **WHEN** a reader moves a book on the list
- **THEN** the list shows the new order

### Requirement: Choose who sees a list
Verification-ID: req.readinglist.3a4b5c6d7e8f

The storefront SHALL let a reader keep a reading list private.

#### Scenario: Keep a list private
Verification-ID: scn.readinglist.4b5c6d7e8f9a

- **WHEN** a reader marks the list private
- **THEN** only that reader can open it

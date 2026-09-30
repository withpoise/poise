<!-- stele: spec v1 -->
# catalog Specification

## Purpose

Let shoppers find the books the shop sells.

## Requirements

### Requirement: List books
Verification-ID: req.catalog.1a2b3c4d5e6f

The catalog SHALL load the books in stock and list them by title.

#### Scenario: List books by title
Verification-ID: scn.catalog.2b3c4d5e6f7a

- **WHEN** a shopper opens the catalog
- **THEN** the books in stock are listed by title

#### Scenario: Show an empty catalog
Verification-ID: scn.catalog.3c4d5e6f7a8b

- **WHEN** no book is in stock
- **THEN** the catalog says that it is empty

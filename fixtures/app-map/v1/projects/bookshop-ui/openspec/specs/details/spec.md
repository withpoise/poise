<!-- stele: spec v1 -->
# details Specification

## Purpose

Show a book's page and the results of a search for books.

## Requirements

### Requirement: Show a book
Verification-ID: req.details.4d5e6f7a8b9c

The storefront SHALL show the title, author, and summary of a book.

#### Scenario: Open the page of a book
Verification-ID: scn.details.5e6f7a8b9c0d

- **WHEN** a reader opens a book
- **THEN** its title, author, and summary are shown

### Requirement: Search the books
Verification-ID: req.details.6f7a8b9c0d1e

The storefront SHALL list the books whose title matches a search.

#### Scenario: Search by title
Verification-ID: scn.details.7a8b9c0d1e2f

- **WHEN** a reader searches for a title
- **THEN** the matching books are listed

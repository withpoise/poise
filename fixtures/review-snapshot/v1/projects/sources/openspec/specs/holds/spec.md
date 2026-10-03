<!-- stele: spec v2 -->
# holds Specification

## Purpose

Hold books in the shop for the customers who reserved them.

## Requirements

### Requirement: Release held books
<!-- id: req.holds.1a2b3c4d5e6f -->
The system SHALL release a held book on the eighth day after it was reserved.

#### Scenario: Release on the eighth day
<!-- id: scn.holds.2b3c4d5e6f7a -->
- **WHEN** a book was reserved seven days ago
- **THEN** the book is released to the shelf

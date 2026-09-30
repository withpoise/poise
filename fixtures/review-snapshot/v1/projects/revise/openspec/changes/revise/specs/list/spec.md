<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Clear the list
Verification-ID: req.list.8b9c0d1e2f3a

The list SHALL remove every item at once.

#### Scenario: Clear every item
Verification-ID: scn.list.9c0d1e2f3a4b

- **WHEN** a shopper clears a list of three items
- **THEN** the list is empty

## MODIFIED Requirements

### Requirement: Add an item
Verification-ID: req.list.1a2b3c4d5e6f

The list SHALL add an item with a name, ignoring surrounding whitespace.

#### Scenario: Add a named item
Verification-ID: scn.list.2b3c4d5e6f7a

- **WHEN** a shopper adds " milk "
- **THEN** the list shows "milk"

### Requirement: Show the item total
Verification-ID: req.list.6f7a8b9c0d1e

The list SHALL show how many items it holds.

#### Scenario: Show the count
Verification-ID: scn.list.7a8b9c0d1e2f

- **WHEN** the list holds two items
- **THEN** it shows "2 items"

## REMOVED Requirements

### Requirement: Archive old lists
**Reason**: Shoppers keep their lists by hand.
**Migration**: None.

## RENAMED Requirements

- FROM: `### Requirement: Count items`
- TO: `### Requirement: Show the item total`

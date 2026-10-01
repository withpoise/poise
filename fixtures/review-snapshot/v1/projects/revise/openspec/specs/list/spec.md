<!-- stele: spec v1 -->
# list Specification

## Purpose

Keep a shopping list.

## Requirements

### Requirement: Add an item
Verification-ID: req.list.1a2b3c4d5e6f

The list SHALL add an item with a name.

#### Scenario: Add a named item
Verification-ID: scn.list.2b3c4d5e6f7a

- **WHEN** a shopper adds "milk"
- **THEN** the list shows "milk"

### Requirement: Archive old lists
Verification-ID: req.list.3c4d5e6f7a8b

The app SHALL archive lists older than a month.

#### Scenario: Archive a stale list
Verification-ID: scn.list.4d5e6f7a8b9c

- **WHEN** a list is older than a month
- **THEN** it moves to the archive

#### Scenario: Keep a recent list
Verification-ID: scn.list.5e6f7a8b9c0d

- **WHEN** a list is younger than a month
- **THEN** it stays on the home screen

### Requirement: Count items
Verification-ID: req.list.6f7a8b9c0d1e

The list SHALL show how many items it holds.

#### Scenario: Show the count
Verification-ID: scn.list.7a8b9c0d1e2f

- **WHEN** the list holds two items
- **THEN** it shows "2 items"

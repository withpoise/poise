<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Pin a note
Verification-ID: req.notes.1a2b3c4d5e6f

The app SHALL let a person pin a note.

#### Scenario: Pin a note from its menu
Verification-ID: scn.notes.2b3c4d5e6f7a

- **WHEN** the person chooses Pin in a note's menu
- **THEN** the note is marked as pinned

### Requirement: Unpin a note
Verification-ID: req.notes.3c4d5e6f7a8b

The app SHALL let a person unpin a pinned note.

#### Scenario: Unpin a pinned note
Verification-ID: scn.notes.4d5e6f7a8b9c

- **WHEN** the person chooses Unpin in a pinned note's menu
- **THEN** the note is no longer marked as pinned

### Requirement: Keep pinned notes first
Verification-ID: req.notes.5e6f7a8b9c0d

The app SHALL list pinned notes before the other notes.

#### Scenario: List a pinned note first
Verification-ID: scn.notes.6f7a8b9c0d1e

- **WHEN** a list holds two notes and the second is pinned
- **THEN** the pinned note is listed first

### Requirement: Limit pinned notes
Verification-ID: req.notes.7a8b9c0d1e2f

The app SHALL refuse to pin more than three notes.

#### Scenario: Refuse a fourth pin
Verification-ID: scn.notes.8b9c0d1e2f3a

- **WHEN** three notes are pinned and the person pins a fourth
- **THEN** the fourth note stays unpinned and the app says why

### Requirement: Show the pin count
Verification-ID: req.notes.9c0d1e2f3a4b

The app SHALL show how many notes are pinned.

#### Scenario: Count pinned notes
Verification-ID: scn.notes.0d1e2f3a4b5c

- **WHEN** two notes are pinned
- **THEN** the list header shows 2 pinned

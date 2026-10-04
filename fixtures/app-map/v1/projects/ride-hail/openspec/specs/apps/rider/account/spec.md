<!-- stele: spec v1 -->
# account Specification

## Purpose

Keep the rider's account settings and the way into other apps.

## Requirements

### Requirement: Show the rider account
Verification-ID: req.appsrideraccount.814929439879

The rider app SHALL show the account of a rider with its settings and entries.

#### Scenario: Open the account
Verification-ID: scn.appsrideraccount.e2dbad8ce9e2

- **WHEN** a rider opens the account tab
- **THEN** the account entries are listed

### Requirement: Offer a way to drive
Verification-ID: req.appsrideraccount.49bea3a2f583

The rider app SHALL offer a rider a way into the driver app.

#### Scenario: Open the driver app
Verification-ID: scn.appsrideraccount.0b7b800539da

- **WHEN** a rider chooses to drive from the account
- **THEN** the driver app opens on its offline screen

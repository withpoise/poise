<!-- stele: spec v1 -->
# cart Specification

## Purpose

Let shoppers collect the books they want to buy.

## Requirements

### Requirement: Add a book to the cart
Verification-ID: req.cart.4d5e6f7a8b9c
Relies on: catalog
Relies on: loyalty

The cart SHALL add a known book and SHALL refuse a book the catalog does not list.

#### Scenario: Add a book
Verification-ID: scn.cart.5e6f7a8b9c0d

- **WHEN** a shopper adds a listed book
- **THEN** the cart contains it once

#### Scenario: Refuse an unknown book
Verification-ID: scn.cart.6f7a8b9c0d1e

- **WHEN** a shopper adds a book the catalog does not list
- **THEN** the cart refuses it with a readable reason

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Show past orders
Verification-ID: req.orderhistory.1e2f3a4b5c6d
Relies on: req.giftcards.9c0d1e2f3a4b

The account SHALL list a shopper's past orders, newest first.

#### Scenario: List past orders newest first
Verification-ID: scn.orderhistory.2f3a4b5c6d7e

- **WHEN** a shopper opens their order history
- **THEN** their past orders are listed newest first

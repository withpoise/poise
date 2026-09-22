<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Authorize the payment
Verification-ID: req.payment.5e6f7a8b9c0d

The checkout SHALL authorize the card before it records the order.

#### Scenario: Decline an expired card
Verification-ID: scn.payment.6f7a8b9c0d1e

- **WHEN** a shopper pays with an expired card
- **THEN** the payment is declined and no order is recorded

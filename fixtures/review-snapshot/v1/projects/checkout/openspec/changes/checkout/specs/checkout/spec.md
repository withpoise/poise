<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Place an order
Verification-ID: req.checkout.1a2b3c4d5e6f

The checkout SHALL validate the basket, reserve the stock of every item, and record the order.

#### Scenario: Place a valid order
Verification-ID: scn.checkout.2b3c4d5e6f7a

- **WHEN** a shopper places an order for items in stock
- **THEN** the order is recorded and the stock of every item is reserved

#### Scenario: Reject an empty basket
Verification-ID: scn.checkout.3c4d5e6f7a8b

- **WHEN** a shopper places an order with an empty basket
- **THEN** the order is rejected with a readable reason

#### Scenario: Reserve the last item once
Verification-ID: scn.checkout.4d5e6f7a8b9c

- **WHEN** two shoppers order the last item at the same time
- **THEN** only one order reserves it

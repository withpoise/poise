<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Redeem a gift card
Verification-ID: req.giftcards.9c0d1e2f3a4b

The checkout SHALL subtract a valid gift card balance from the total.

#### Scenario: Redeem a valid gift card
Verification-ID: scn.giftcards.0d1e2f3a4b5c

- **WHEN** a shopper redeems a valid gift card
- **THEN** the total drops by its balance

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Check out a basket
Verification-ID: req.checkout.fa1cebaebdc2

The storefront SHALL let a shopper pay for a basket, decline a card, refund an order, and top up a wallet.

#### Scenario: Pay for a basket
Verification-ID: scn.checkout.cd8888601042

- **WHEN** a shopper pays with a valid card
- **THEN** the order is paid and a receipt is attached

#### Scenario: Decline a card
Verification-ID: scn.checkout.3f23f09f9d3c

- **WHEN** a shopper pays with a declined card
- **THEN** the payment is refused

#### Scenario: Refund an order
Verification-ID: scn.checkout.6c726fdb1df2

- **WHEN** a shopper asks for a refund
- **THEN** the order is refunded

#### Scenario: Pay without a card on file
Verification-ID: scn.checkout.875b8f957071

- **WHEN** a shopper has no card on file
- **THEN** the payment page asks for one

#### Scenario: Top up a wallet
Verification-ID: scn.checkout.f9747018487b

- **WHEN** a shopper tops up their wallet
- **THEN** the balance grows

<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Checkout journey
Verification-ID: req.storefront.1a2b3c4d5e6f

The storefront SHALL take a shopper from the cart to a confirmed order.

#### Scenario: Complete a purchase
Verification-ID: scn.storefront.2b3c4d5e6f7a

- **WHEN** a shopper pays for the cart
- **THEN** the order is confirmed

### Requirement: Storefront components
Verification-ID: req.storefront.3c4d5e6f7a8b

The storefront SHALL build its screens from the design-system components.

#### Scenario: Components render as designed
Verification-ID: scn.storefront.4d5e6f7a8b9c

- **WHEN** a component is shown in the light or dark theme
- **THEN** it renders as its design shows

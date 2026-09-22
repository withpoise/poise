## Why

Shoppers can fill a basket but cannot place an order. Checkout must validate the basket, reserve stock exactly once, and authorize the card before an order exists.

## What Changes

- Add order placement with basket validation and stock reservation.
- Authorize the card before recording the order.

## Impact

- New `src/checkout`, `src/stock`, and `src/payment` modules.

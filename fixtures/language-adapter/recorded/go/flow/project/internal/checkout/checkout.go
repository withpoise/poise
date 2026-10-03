package checkout

// Checkout reserves stock and authorizes the card.
//
// @implements req.checkout.123456789abc.2 Reserve inventory
// @implements req.payment.abcdef012345.1 Authorize the card
func Checkout() {}

/* @implements req.checkout.123456789abc.3 Confirm the order */
func Confirm() {}

// @implements req.checkout.1a2b3c4d5e6f.1 Validate the basket
export function validateBasket(items: readonly string[]): void {
  if (items.length === 0) {
    throw new Error("The basket is empty.");
  }
}

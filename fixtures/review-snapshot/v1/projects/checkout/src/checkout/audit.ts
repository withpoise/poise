const orders: string[][] = [];

// @implements req.checkout.1a2b3c4d5e6f Records every placed order
export function recordOrder(items: readonly string[]): number {
  orders.push([...items]);
  return orders.length;
}

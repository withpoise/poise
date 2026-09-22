const reserved = new Set<string>();

// @implements req.checkout.1a2b3c4d5e6f.2 Lock the stock row once
export function lockStock(item: string): string {
  if (reserved.has(item)) {
    throw new Error(`${item} is already reserved.`);
  }
  reserved.add(item);
  return item;
}

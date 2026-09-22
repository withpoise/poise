import { lockStock } from "../stock/lock.ts";

// @implements req.checkout.1a2b3c4d5e6f.2 Reserve every item
export function reserveItems(items: readonly string[]): string[] {
  return items.map((item) => lockStock(item));
}

// @implements req.storefront.1a2b3c4d5e6f
// @presents ui.storefront.701e258f646e
export function confirmOrder(items: string[]): boolean {
  return items.length > 0;
}

// @implements req.storefront.3c4d5e6f7a8b
// @presents ui.storefront.536940dd0110
export function componentFor(name: string): string {
  return `storefront-${name}`;
}

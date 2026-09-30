// @implements req.cart.4d5e6f7a8b9c
export function addBook(cart: readonly string[], book: string, catalog: readonly string[]): string[] {
  if (!catalog.includes(book)) {
    throw new Error(`${book} is not in the catalog.`);
  }
  return cart.includes(book) ? [...cart] : [...cart, book];
}

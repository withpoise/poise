// @implements req.catalog.1a2b3c4d5e6f.1 Load the books in stock
export function loadBooks(stock: readonly string[]): string[] {
  return [...stock];
}

// @implements req.catalog.1a2b3c4d5e6f.2 Sort them by title
export function sortByTitle(books: readonly string[]): string[] {
  return [...books].sort((left, right) => left.localeCompare(right));
}

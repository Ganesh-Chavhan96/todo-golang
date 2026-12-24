/**
 * Adds a page to a list. An item that is already in the list moves to the place
 * the server gives it, which happens after an item was appended locally.
 */
export function mergePage<T extends { id: string }>(items: readonly T[], page: readonly T[]): T[] {
  const incoming = new Set(page.map((item) => item.id));
  return [...items.filter((item) => !incoming.has(item.id)), ...page];
}

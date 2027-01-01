interface Item { readonly value: number; next?: Item }
export function last(first: Item, visit: (item: Item) => void): number { let count = 0; let item: Item | undefined = first; while (item !== undefined) { visit(item); count += 1; item = item.next; } return count; }

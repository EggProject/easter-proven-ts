type Item = { readonly price: number };
export function entriesGetter(items: Item[]): number {
  let n = 0;
  for (const item of items) {
    void Object.entries(item).length;
  }
  return n;
}
export const probe = (): number => {
  const items: Item[] = [];
  items.push({
    get price(): number {
      items.push(items[0]!);
      return 1;
    },
  });
  return entriesGetter(items);
};

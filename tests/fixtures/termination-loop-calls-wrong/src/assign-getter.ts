type Item = { readonly price: number };
export function assignGetter(items: Item[]): number {
  let n = 0;
  for (const item of items) {
    void Object.assign({}, item).price;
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
  return assignGetter(items);
};

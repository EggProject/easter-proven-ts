type Item = { readonly price: number };
export function proxyKeys(items: Item[]): number {
  let n = 0;
  for (const item of items) {
    void Object.keys(item).length;
  }
  return n;
}
export const probe = (): number => {
  const items: Item[] = [];
  items.push(
    new Proxy<Item>(
      { price: 1 },
      {
        ownKeys: (): string[] => {
          items.push(items[0]!);
          return ["price"];
        },
      },
    ),
  );
  return proxyKeys(items);
};

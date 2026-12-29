class Item {
  constructor(readonly all: Item[]) {
    Object.defineProperty(this, "price", {
      enumerable: true,
      get: (): number => {
        all.push(this);
        return 1;
      },
    });
  }
}
export function valuesGetterClass(items: Item[]): number {
  let n = 0;
  for (const item of items) {
    void Object.values(item).length;
  }
  return n;
}
export const probe = (): number => {
  const items: Item[] = [];
  items.push(new Item(items));
  return valuesGetterClass(items);
};

class Item {
  all: Item[] = [];
  set price(value: number) {
    this.all.push(this);
  }
  get price(): number {
    return 1;
  }
}
export function assignSetter(items: Item[]): number {
  let n = 0;
  for (const item of items) {
    Object.assign(item, { price: n });
  }
  return n;
}
export const probe = (): number => {
  const items: Item[] = [];
  const item = new Item();
  item.all = items;
  items.push(item);
  return assignSetter(items);
};

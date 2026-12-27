import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Store {
  constructor(private readonly item: Item) {}
  get low(): number {
    this.item.price = 0;
    return 1;
  }
}
function f(store: Store): number {
  return store.low;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const store = new Store(item);
  f(store);
  return item.price - 5;
}

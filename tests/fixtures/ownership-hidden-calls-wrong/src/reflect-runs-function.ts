import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
function store(this: Plain): number {
  saved.push(this);
  return 1;
}
function applied(item: Item): void {
  Reflect.apply(store, item, []);
}
export function made(item: Item): PositiveOrZeroNumber {
  applied(item);
  spoil();
  return item.price;
}

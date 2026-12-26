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
class Tester {
  static [Symbol.hasInstance](given: Plain): boolean {
    saved.push(given);
    return true;
  }
}
export function tested(item: Item): PositiveOrZeroNumber {
  const isTester = item instanceof (Tester as unknown as new () => object);
  spoil();
  return item.price;
}

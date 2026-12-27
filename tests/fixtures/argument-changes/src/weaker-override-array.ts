import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item {
  price: PositiveOrZeroNumber;
}
interface Loose {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class T {
  step(items: Item[]): void {
    items.length = 0;
  }
}
class L extends T {
  override step(items: Loose[]): void {
    items[0] = { price: -5 };
  }
}
const t: T = new L();
export function use(): PositiveOrZeroNumber {
  const items: Item[] = [{ price: 5 }];
  t.step(items);
  return items[0]?.price ?? 0;
}

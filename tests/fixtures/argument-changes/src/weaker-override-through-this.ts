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
  step(item: Item): void {
    item.price = 1;
  }
  run(): PositiveOrZeroNumber {
    const item: Item = { price: 5 };
    this.step(item);
    return item.price;
  }
}
class L extends T {
  override step(item: Loose): void {
    item.price = -5;
  }
}
export function use(): PositiveOrZeroNumber {
  return new L().run();
}

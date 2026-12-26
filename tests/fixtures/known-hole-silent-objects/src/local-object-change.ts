import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function byAssign(): number {
  const item: Item = { price: 1 };
  Object.assign(item, { price: -1 });
  return item.price;
}
export class Basket {
  readonly item: Item = { price: 1 };
  lower(): void {
    Object.assign(this.item, { price: -1 });
  }
}

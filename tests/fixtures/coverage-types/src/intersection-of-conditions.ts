import type { Percent, PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveInteger } & { price: PositiveOrZeroNumber };
export function percent(): PositiveInteger & Percent {
  return 20;
}
export function percentWrong(): PositiveInteger & Percent {
  return 200;
}
export function field(item: Item): PositiveInteger {
  item.price = 1;
  return item.price;
}
export function fieldWrong(item: Item): void {
  item.price = 0;
}

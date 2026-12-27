import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
const shared: Item = { price: 5 };

function lower(item: { price: number }): void {
  item.price = -1;
}
export function changed(): PositiveOrZeroNumber {
  shared.price = 1;
  return shared.price;
}
export function changedWrong(): void {
  lower(shared);
}

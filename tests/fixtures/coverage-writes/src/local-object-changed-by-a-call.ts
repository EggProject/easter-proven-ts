import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lower(item: { price: number }): void {
  item.price = -1;
}
function read(item: { price: number }): number {
  return item.price;
}
export function changed(): number {
  const item: { price: PositiveOrZeroNumber } = { price: 1 };
  return read(item) + item.price;
}
export function changedWrong(): number {
  const item: { price: PositiveOrZeroNumber } = { price: 1 };
  lower(item);
  return item.price;
}

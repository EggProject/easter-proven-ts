import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): number {
  const item: { price: PositiveOrZeroNumber } = { price: 1 };
  const alias: { price: number } = item;
  alias.price = -1;
  return item.price;
}
export function changedElement(): number {
  const prices: PositiveOrZeroNumber[] = [1];
  const alias: number[] = prices;
  alias[0] = -1;
  return prices[0] ?? 0;
}
function lower(item: { price: number }): void {
  item.price = -1;
}
export function changedByACall(): number {
  const item: { price: PositiveOrZeroNumber } = { price: 1 };
  lower(item);
  return item.price;
}

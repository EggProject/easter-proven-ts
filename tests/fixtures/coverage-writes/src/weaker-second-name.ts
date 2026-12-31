import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): number {
  const item: { price: PositiveOrZeroNumber } = { price: 1 };
  const alias: { price: number } = item;
  alias.price = 5;
  return item.price;
}
export function changedWrong(): number {
  const item: { price: PositiveOrZeroNumber } = { price: 1 };
  const alias: { price: number } = item;
  alias.price = -1;
  return item.price;
}
export function changedElementWrong(): number {
  const prices: PositiveOrZeroNumber[] = [1];
  const alias: number[] = prices;
  alias[0] = -1;
  return prices[0] ?? 0;
}
export function addedElementWrong(): number {
  const prices: PositiveOrZeroNumber[] = [];
  const alias: number[] = prices;
  alias.push(-1);
  return prices[0] ?? 0;
}

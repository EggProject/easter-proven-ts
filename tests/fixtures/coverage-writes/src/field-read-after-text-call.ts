import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function searched(item: Item, text: string): PositiveOrZeroNumber {
  const before = item.price;
  const isFound = text.includes("a") || text.replace("b", "c").startsWith("c");
  return isFound ? before - item.price : 0;
}
export function written(item: Item, rate: number): PositiveOrZeroNumber {
  const before = item.price;
  const text = rate.toFixed(2);
  return text === "" ? 0 : before - item.price;
}
export function searchedWrong(item: Item, text: string): PositiveOrZeroNumber {
  const before = item.price;
  const isFound = text.includes("a");
  return isFound ? before - item.price - 1 : 0;
}

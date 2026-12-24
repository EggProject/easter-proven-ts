import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(): PositiveOrZeroNumber {
  const prices = new Map<string, PositiveOrZeroNumber>([["tea", 1]]);
  prices.set("milk", 2);
  prices.delete("tea");
  const price = prices.get("milk");
  return price === undefined ? 0 : price;
}
export function counted(prices: ReadonlyMap<string, PositiveOrZeroNumber>): PositiveOrZeroNumber {
  return prices.has("tea") ? prices.size - 1 : prices.size;
}

import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function count<Value extends PositiveOrZeroNumber>(value: Value): string {
  return value >= 0 ? "count" : "impossible";
}
interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function priceOf<Priced extends Item>(item: Priced): number {
  return item.price;
}
export function firstOf<Prices extends readonly PositiveOrZeroNumber[]>(prices: Prices): number {
  return prices[0] ?? 0;
}

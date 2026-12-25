import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

function same<Value>(value: Value): Value {
  return value;
}

function show(item: Item): void {
  const price: number = same(item).price;
  console.log(price);
}

export function shownPrice(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  show(item);
  return item.price;
}

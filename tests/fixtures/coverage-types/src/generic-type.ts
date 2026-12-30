import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Box<Value> = { value: Value };

export function boxed(): Box<Item> {
  return { value: { price: 1 } };
}

export function boxedWrong(): Box<Item> {
  return { value: { price: -1 } };
}

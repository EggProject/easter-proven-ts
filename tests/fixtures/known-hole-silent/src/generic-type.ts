import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };
type Box<Value> = { value: Value };

export function boxed(): Box<Item> {
  return { value: { price: -1 } };
}

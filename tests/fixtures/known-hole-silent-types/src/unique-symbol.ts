import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const key: unique symbol = Symbol("price");
interface Item {
  readonly [key]: PositiveOrZeroNumber;
}
export function item(): Item {
  return { [key]: -1 };
}

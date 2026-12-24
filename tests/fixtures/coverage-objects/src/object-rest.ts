import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}
export function priceOf(item: Item): PositiveOrZeroNumber {
  const { name: _name, ...rest } = item;
  return rest.price;
}

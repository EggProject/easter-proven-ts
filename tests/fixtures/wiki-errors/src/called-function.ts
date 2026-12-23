import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

function lower(target: { price: number }): void {
  target.price = target.price - 1;
}

export function loweredPrice(item: Item): PositiveOrZeroNumber {
  lower(item);
  return item.price;
}

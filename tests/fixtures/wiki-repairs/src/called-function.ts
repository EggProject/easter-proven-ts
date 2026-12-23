import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

function lower(target: Item): void {
  target.price = target.price > 1 ? target.price - 1 : 0;
}

export function loweredPrice(item: Item): PositiveOrZeroNumber {
  lower(item);
  return item.price;
}
